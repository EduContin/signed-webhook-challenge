package main

import (
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"signed-webhook-challenge/internal/config"
	"signed-webhook-challenge/internal/server"
	"signed-webhook-challenge/internal/telemetry"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	cfg, err := config.LoadFromEnv()
	if err != nil {
		logger.Error("configuration_failed", "error", err)
		os.Exit(1)
	}

	webhookServer := server.New(server.Config{
		Secret:             cfg.Secret,
		TimestampTolerance: cfg.TimestampTolerance,
		MaxBodyBytes:       cfg.MaxBodyBytes,
		Logger:             logger,
		Metrics:            telemetry.Default(),
	})

	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           webhookServer.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	logger.Info(
		"starting_server",
		"addr", cfg.Addr,
		"timestamp_tolerance", cfg.TimestampTolerance.String(),
		"max_body_bytes", cfg.MaxBodyBytes,
	)

	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server_stopped", "error", err)
		os.Exit(1)
	}
}
