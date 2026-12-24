package database

import (
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

func ConnectPostgres() (*sqlx.DB, error) {
	slog.Info("Connecting to PostgreSQL...")

	dbDSN := os.Getenv("DATABASE_URL")
	if dbDSN == "" {
		slog.Error("Failed to connect to PostgreSQL: DATABASE_URL environment variable is not set")
		return nil, fmt.Errorf("database_url is not set")
	}

	db, err := sqlx.Connect("postgres", dbDSN)
	if err != nil {
		slog.Error("Failed to connect to PostgreSQL", "error", err)
		return nil, err
	}

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	return db, nil
}
