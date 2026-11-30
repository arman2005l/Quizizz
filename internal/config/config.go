package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Addr                string
	DatabaseURL         string
	CookieSecure        bool
	SessionTTL          time.Duration
	TempOwnerTTL        time.Duration
	LogLevel            string
	ResultSweepInterval time.Duration
}

func Load() (Config, error) {
	c := Config{Addr: env("ADDR", ":8080"), DatabaseURL: os.Getenv("DATABASE_URL"), LogLevel: env("LOG_LEVEL", "info")}
	var err error
	if c.ResultSweepInterval, err = duration("RESULT_SWEEP_INTERVAL", "10s"); err != nil {
		return c, err
	}
	secure, err := strconv.ParseBool(env("COOKIE_SECURE", "true"))
	if err != nil {
		return c, fmt.Errorf("COOKIE_SECURE: %w", err)
	}
	c.CookieSecure = secure
	if c.SessionTTL, err = duration("SESSION_TTL", "720h"); err != nil {
		return c, err
	}
	if c.TempOwnerTTL, err = duration("TEMP_OWNER_TTL", "24h"); err != nil {
		return c, err
	}
	if c.SessionTTL <= 0 || c.TempOwnerTTL <= 0 {
		return c, fmt.Errorf("session TTLs must be positive")
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is required")
	}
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
