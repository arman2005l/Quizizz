package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"quickquiz/internal/config"
	httpapi "quickquiz/internal/http"
	"quickquiz/internal/store"
	"quickquiz/web"
)

var version = "dev"
var commit = "unknown"

func main() {
	if len(os.Args) > 1 {
		if os.Args[1] == "version" {
			fmt.Println(version, commit)
			return
		}
		if os.Args[1] == "migrate" {
			if err := migrate(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, "migration failed:", err)
				os.Exit(1)
			}
			return
		}
		fmt.Fprintln(os.Stderr, "usage: server [version|migrate up|down|status]")
		os.Exit(1)
	}
	var level slog.LevelVar
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: &level}))
	if err := run(log, &level); err != nil {
		log.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger, level *slog.LevelVar) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		return fmt.Errorf("LOG_LEVEL: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return errors.New("DATABASE_URL is invalid")
	}
	poolConfig.ConnConfig.RuntimeParams["timezone"] = "UTC"
	poolConfig.MaxConns = cfg.PoolMax
	poolConfig.MinConns = cfg.PoolMin
	poolConfig.ConnConfig.ConnectTimeout = 5 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return fmt.Errorf("create database pool: %w", err)
	}
	defer pool.Close()
	if cfg.AppEnv == "production" {
		if web.Assets() == nil {
			return errors.New("production requires embedded frontend")
		}
		probe, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := pool.Ping(probe)
		cancel()
		if err != nil {
			return errors.New("database unavailable")
		}
	}

	authStore := store.NewAuth(pool)
	quizzes := store.NewQuizzes(pool)
	studentStore := quizzes.Students()
	auth := httpapi.NewAuth(authStore, log, cfg.CookieSecure, cfg.SessionTTL, cfg.TempOwnerTTL)
	auth.ConfigureLimits(httpapi.RateLimits{Join: cfg.JoinLimit, Start: cfg.StartLimit, Answer: cfg.AnswerLimit, Credential: cfg.CredentialLimit, Resolve: cfg.ResolveLimit, ResolveTotal: cfg.ResolveTotal}, cfg.ParticipantTTL)
	mux := http.NewServeMux()
	mux.Handle("/api/", auth.Routes(quizzes))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("GET /api/config", publicConfig(cfg.PublicURL))
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		probeCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		if err := pool.Ping(probeCtx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"unavailable"}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	if assets := web.Assets(); assets != nil {
		mux.Handle("/", frontend(assets))
	} else {
		target, err := url.Parse(cfg.ViteURL)
		if err != nil || target.Host == "" {
			return errors.New("invalid VITE_URL")
		}
		mux.Handle("/", httputil.NewSingleHostReverseProxy(target))
	}
	srv := &http.Server{
		Addr: cfg.Addr, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
		BaseContext: func(net.Listener) context.Context { return ctx },
		Handler:     middleware(mux, cfg.TrustedProxies, cfg.AppEnv == "production", cfg.RequestTimeout),
	}
	cleanupDone := make(chan struct{})
	go func() {
		defer close(cleanupDone)
		cleanup(ctx, authStore, studentStore, cfg.ResultSweepInterval, log)
	}()
	defer func() { stop(); <-cleanupDone }()
	serverErr := make(chan error, 1)
	go func() { serverErr <- srv.ListenAndServe() }()
	log.Info("server starting", "addr", cfg.Addr, "secure_cookies", cfg.CookieSecure, "version", version, "commit", commit)
	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			_ = srv.Close()
			return fmt.Errorf("graceful shutdown: %w", err)
		}
		log.Info("server stopped")
		return nil
	}
}

func cleanup(ctx context.Context, db *store.Auth, students *store.StudentStore, interval time.Duration, log *slog.Logger) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for ctx.Err() == nil {
		cleanupCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		if retentionErr := students.ExtendInstantRetention(cleanupCtx); retentionErr != nil && ctx.Err() == nil {
			log.Warn("retention extension failed", "error_type", fmt.Sprintf("%T", retentionErr))
		}
		err := db.Cleanup(cleanupCtx)
		if sweepErr := students.Sweep(cleanupCtx); sweepErr != nil && ctx.Err() == nil {
			log.Warn("result sweep failed", "error_type", fmt.Sprintf("%T", sweepErr))
		}
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Warn("expiry cleanup failed", "error_type", fmt.Sprintf("%T", err))
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
