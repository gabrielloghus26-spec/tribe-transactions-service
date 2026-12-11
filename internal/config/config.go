// Package config reads settings from env vars.
package config

import (
	"errors"
	"fmt"
	"time"
)

// Config is the app config.
type Config struct {
	HTTPAddr        string        // HTTP_ADDR, default ":8080"
	DatabaseURL     string        // DATABASE_URL, required
	ShutdownTimeout time.Duration // SHUTDOWN_TIMEOUT, default 10s
}

// Load builds a Config. getenv is injected so tests don't have to mess with
// the real environment; pass os.Getenv in main.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		HTTPAddr:        getenv("HTTP_ADDR"),
		DatabaseURL:     getenv("DATABASE_URL"),
		ShutdownTimeout: 10 * time.Second,
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if v := getenv("SHUTDOWN_TIMEOUT"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return Config{}, fmt.Errorf("SHUTDOWN_TIMEOUT must be a positive duration such as 10s, got %q", v)
		}
		cfg.ShutdownTimeout = d
	}
	return cfg, nil
}
