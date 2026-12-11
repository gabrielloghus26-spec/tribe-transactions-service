package config_test

import (
	"testing"
	"time"

	"transactions-routine/internal/config"
)

func env(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func TestLoadDefaults(t *testing.T) {
	t.Parallel()

	got, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://db"}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := config.Config{HTTPAddr: ":8080", DatabaseURL: "postgres://db", ShutdownTimeout: 10 * time.Second}
	if got != want {
		t.Errorf("Load() = %+v, want %+v", got, want)
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Parallel()

	got, err := config.Load(env(map[string]string{
		"DATABASE_URL":     "postgres://db",
		"HTTP_ADDR":        "127.0.0.1:9000",
		"SHUTDOWN_TIMEOUT": "3s",
	}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := config.Config{HTTPAddr: "127.0.0.1:9000", DatabaseURL: "postgres://db", ShutdownTimeout: 3 * time.Second}
	if got != want {
		t.Errorf("Load() = %+v, want %+v", got, want)
	}
}

func TestLoadErrors(t *testing.T) {
	t.Parallel()

	for name, vars := range map[string]map[string]string{
		"missing database url": {},
		"bad timeout":          {"DATABASE_URL": "postgres://db", "SHUTDOWN_TIMEOUT": "soon"},
		"negative timeout":     {"DATABASE_URL": "postgres://db", "SHUTDOWN_TIMEOUT": "-1s"},
	} {
		if _, err := config.Load(env(vars)); err == nil {
			t.Errorf("%s: Load() error = nil, want an error", name)
		}
	}
}
