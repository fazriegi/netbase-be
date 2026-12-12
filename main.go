package main

import (
	"context"
	"errors"
	"log"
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
		log.Println("Warning: Error loading .env file:", err)
	}

	logFilename := os.Getenv("LOG_FILE")
	if logFilename == "" {
		logFilename = "app.log"
	}

	appLogger, logOutput := logger.SetupLogger(logFilename)

	defer func() {
		if err := logOutput.Close(); err != nil {
			log.Printf("Error closing log file: %v", err)
		}
	}()

	appLogger.Println("Starting application...")

	if err := token.InitSecretKey(); err != nil {
		appLogger.Printf("Security configuration error: %v\n", err)
		return err
	}

	db, err := database.ConnectPostgres(appLogger)
	if err != nil {
		return err
	}
	defer db.Close()

	stopCron := cron.Start(db, appLogger)
	defer func() {
		appLogger.Println("Stopping cron schedulers...")
		stopCron()
	}()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	httpHandler := handler.New(db, appLogger)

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

	appLogger.Println("Server running on port", port)

	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		appLogger.Printf("Could not start server: %v\n", err)
		return err
	case <-ctx.Done():
		stop()
		appLogger.Println("Shutdown signal received...")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		appLogger.Printf("forced shutdown due to timeout: %v", err)
		_ = srv.Close()
		return err
	}

	appLogger.Println("Server exited cleanly")
	return nil
}
