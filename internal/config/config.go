package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	defaultAddr               = ":8080"
	defaultTimestampTolerance = 5 * time.Minute
	defaultMaxBodyBytes       = int64(1 << 20)
)

// Config contains runtime settings for the webhook service.
type Config struct {
	Secret             []byte
	Addr               string
	TimestampTolerance time.Duration
	MaxBodyBytes       int64
}

// LoadFromEnv builds Config from environment variables.
func LoadFromEnv() (Config, error) {
	secret, ok := os.LookupEnv("WEBHOOK_SECRET")
	if !ok || secret == "" {
		return Config{}, fmt.Errorf("WEBHOOK_SECRET is required")
	}

	addr := strings.TrimSpace(os.Getenv("ADDR"))
	if addr == "" {
		addr = defaultAddr
	}

	tolerance := defaultTimestampTolerance
	rawTolerance := strings.TrimSpace(os.Getenv("TIMESTAMP_TOLERANCE"))
	if rawTolerance != "" {
		parsed, err := time.ParseDuration(rawTolerance)
		if err != nil {
			return Config{}, fmt.Errorf("parse TIMESTAMP_TOLERANCE: %w", err)
		}
		if parsed <= 0 {
			return Config{}, fmt.Errorf("TIMESTAMP_TOLERANCE must be positive")
		}
		tolerance = parsed
	}

	return Config{
		Secret:             []byte(secret),
		Addr:               addr,
		TimestampTolerance: tolerance,
		MaxBodyBytes:       defaultMaxBodyBytes,
	}, nil
}
