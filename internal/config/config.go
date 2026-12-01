package config

import (
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv, PublicURL, ViteURL                                                      string
	TrustedProxies                                                                  []netip.Prefix
	PoolMax, PoolMin                                                                int32
	JoinLimit, StartLimit, AnswerLimit, CredentialLimit, ResolveLimit, ResolveTotal int
	RequestTimeout, ParticipantTTL                                                  time.Duration
	Addr                                                                            string
	DatabaseURL                                                                     string
	CookieSecure                                                                    bool
	SessionTTL                                                                      time.Duration
	TempOwnerTTL                                                                    time.Duration
	LogLevel                                                                        string
	ResultSweepInterval                                                             time.Duration
}

func Load() (Config, error) {
	c := Config{Addr: env("ADDR", "127.0.0.1:8080"), DatabaseURL: os.Getenv("DATABASE_URL"), LogLevel: env("LOG_LEVEL", "info"), AppEnv: env("APP_ENV", "development"), PublicURL: os.Getenv("PUBLIC_URL"), ViteURL: env("VITE_URL", "http://127.0.0.1:5173")}
	if c.AppEnv != "development" && c.AppEnv != "production" {
		return c, fmt.Errorf("APP_ENV must be development or production")
	}
	var logLevel slog.Level
	if err := logLevel.UnmarshalText([]byte(c.LogLevel)); err != nil {
		return c, fmt.Errorf("LOG_LEVEL is invalid")
	}
	if c.PublicURL != "" || c.AppEnv == "production" {
		parsed, err := url.Parse(c.PublicURL)
		if err != nil || parsed.Host == "" || parsed.User != nil || (parsed.Scheme != "https" && (c.AppEnv == "production" || parsed.Scheme != "http")) || (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
			return c, fmt.Errorf("PUBLIC_URL must be an origin (HTTPS in production)")
		}
	}
	var err error
	if c.ResultSweepInterval, err = duration("RESULT_SWEEP_INTERVAL", "10s"); err != nil {
		return c, err
	}
	secure, err := strconv.ParseBool(env("COOKIE_SECURE", strconv.FormatBool(c.AppEnv == "production")))
	if err != nil {
		return c, fmt.Errorf("COOKIE_SECURE: %w", err)
	}
	c.CookieSecure = secure
	if c.AppEnv == "production" && !secure {
		return c, fmt.Errorf("COOKIE_SECURE must be true in production")
	}
	if c.SessionTTL, err = duration("SESSION_TTL", "720h"); err != nil {
		return c, err
	}
	if c.TempOwnerTTL, err = duration("TEMP_OWNER_TTL", "24h"); err != nil {
		return c, err
	}
	if c.ParticipantTTL, err = duration("PARTICIPANT_TTL", "24h"); err != nil {
		return c, err
	}
	if c.RequestTimeout, err = duration("REQUEST_TIMEOUT", "10s"); err != nil {
		return c, err
	}
	if c.SessionTTL <= 0 || c.TempOwnerTTL <= 0 || c.ParticipantTTL < time.Second || c.RequestTimeout <= 0 || c.ResultSweepInterval <= 0 {
		return c, fmt.Errorf("session TTLs must be positive")
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is required")
	}
	for _, value := range strings.Split(os.Getenv("TRUSTED_PROXY"), ",") {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			address, parseErr := netip.ParseAddr(value)
			if parseErr != nil {
				return c, fmt.Errorf("TRUSTED_PROXY contains an invalid IP or CIDR")
			}
			prefix = netip.PrefixFrom(address, address.BitLen())
		}
		if prefix.Bits() == 0 {
			return c, fmt.Errorf("TRUSTED_PROXY cannot trust every address")
		}
		c.TrustedProxies = append(c.TrustedProxies, prefix)
	}
	for _, item := range []struct {
		key      string
		fallback int
		target   *int
	}{
		{"RATE_JOIN", 600, &c.JoinLimit}, {"RATE_START", 300, &c.StartLimit}, {"RATE_ANSWER", 180, &c.AnswerLimit}, {"RATE_CREDENTIAL", 20, &c.CredentialLimit}, {"RATE_RESOLVE", 120, &c.ResolveLimit}, {"RATE_RESOLVE_TOTAL", 1800, &c.ResolveTotal},
	} {
		value, err := strconv.Atoi(env(item.key, strconv.Itoa(item.fallback)))
		if err != nil || value <= 0 {
			return c, fmt.Errorf("%s must be a positive integer", item.key)
		}
		*item.target = value
	}
	maximum, err := strconv.Atoi(env("DB_POOL_MAX", "20"))
	if err != nil || maximum < 1 || maximum > 1000 {
		return c, fmt.Errorf("DB_POOL_MAX must be 1–1000")
	}
	minimum, err := strconv.Atoi(env("DB_POOL_MIN", "2"))
	if err != nil || minimum < 0 || minimum > maximum {
		return c, fmt.Errorf("DB_POOL_MIN must be between zero and DB_POOL_MAX")
	}
	c.PoolMax, c.PoolMin = int32(maximum), int32(minimum)
	return c, nil
}
func env(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
func duration(k, fallback string) (time.Duration, error) {
	v, err := time.ParseDuration(env(k, fallback))
	if err != nil {
		return 0, fmt.Errorf("%s: %w", k, err)
	}
	return v, nil
}
