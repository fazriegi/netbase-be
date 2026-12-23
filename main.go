package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/fazriegi/netbase-be/internal/delivery/cron"
	"github.com/fazriegi/netbase-be/internal/delivery/http/handler"
	"github.com/fazriegi/netbase-be/pkg/database"
	"github.com/fazriegi/netbase-be/pkg/logger"
	"github.com/fazriegi/netbase-be/pkg/token"
	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

func run() error {
	err := godotenv.Load(".env")
	if err != nil {
		slog.Warn("Failed loading .env file", "error", err)
	}

	logFilename := os.Getenv("LOG_FILE")
	if logFilename == "" {
		logFilename = "app.log"
	}

	logOutput := logger.SetupLogger(logFilename)
	defer func() {
		if err := logOutput.Close(); err != nil {
			slog.Error("Failed closing log file", "error", err)
		}
	}()

	slog.Info("Starting application...")

	if err := token.InitSecretKey(); err != nil {
		slog.Error("Security configuration error", "error", err)
		return err
	}

	db, err := database.ConnectPostgres()
	if err != nil {
		return err
	}
	defer db.Close()

	stopCron := cron.Start(db)
	defer func() {
		slog.Info("Stopping cron schedulers...")
		stopCron()
	}()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	httpHandler := handler.New(db)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           httpHandler,
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	slog.Info("Server running...", "port", port)

	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		slog.Error("Could not start server", "error", err)
		return err
	case <-ctx.Done():
		stop()
		slog.Info("Shutdown signal received...")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Warn("Forced shutdown due to timeout", "error", err)
		_ = srv.Close()
		return err
	}

	slog.Info("Server exited cleanly")
	return nil
}
