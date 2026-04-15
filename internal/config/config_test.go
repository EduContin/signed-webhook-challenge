package config

import (
	"testing"
	"time"
)

func TestLoadFromEnvDefaults(t *testing.T) {
	t.Setenv("WEBHOOK_SECRET", "secret")
	t.Setenv("ADDR", "")
	t.Setenv("TIMESTAMP_TOLERANCE", "")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv returned error: %v", err)
	}

	if string(cfg.Secret) != "secret" {
		t.Fatalf("expected secret to be loaded")
	}
	if cfg.Addr != ":8080" {
		t.Fatalf("expected default addr :8080, got %q", cfg.Addr)
	}
	if cfg.TimestampTolerance != 5*time.Minute {
		t.Fatalf("expected default tolerance 5m, got %s", cfg.TimestampTolerance)
	}
	if cfg.MaxBodyBytes != 1<<20 {
		t.Fatalf("expected default max body bytes 1MiB, got %d", cfg.MaxBodyBytes)
	}
}

func TestLoadFromEnvCustomValues(t *testing.T) {
	t.Setenv("WEBHOOK_SECRET", "secret")
	t.Setenv("ADDR", "127.0.0.1:9090")
	t.Setenv("TIMESTAMP_TOLERANCE", "90s")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv returned error: %v", err)
	}

	if cfg.Addr != "127.0.0.1:9090" {
		t.Fatalf("expected custom addr, got %q", cfg.Addr)
	}
	if cfg.TimestampTolerance != 90*time.Second {
		t.Fatalf("expected custom tolerance 90s, got %s", cfg.TimestampTolerance)
	}
}

func TestLoadFromEnvRejectsInvalidConfig(t *testing.T) {
	tests := []struct {
		name      string
		secret    string
		tolerance string
	}{
		{
			name:      "missing secret",
			secret:    "",
			tolerance: "",
		},
		{
			name:      "invalid tolerance",
			secret:    "secret",
			tolerance: "not-a-duration",
		},
		{
			name:      "negative tolerance",
			secret:    "secret",
			tolerance: "-1s",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("WEBHOOK_SECRET", test.secret)
			t.Setenv("TIMESTAMP_TOLERANCE", test.tolerance)

			if _, err := LoadFromEnv(); err == nil {
				t.Fatal("expected LoadFromEnv to reject invalid configuration")
			}
		})
	}
}
