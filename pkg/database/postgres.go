package database

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

func ConnectPostgres(appLogger *log.Logger) (*sqlx.DB, error) {
	appLogger.Println("Connecting to PostgreSQL...")

	dbDSN := os.Getenv("DATABASE_URL")
	if dbDSN == "" {
		appLogger.Println("Failed to connect to PostgreSQL: DATABASE_URL environment variable is not set")
		return nil, fmt.Errorf("database_url is not set")
	}

	db, err := sqlx.Connect("postgres", dbDSN)
	if err != nil {
		appLogger.Printf("Failed to connect to PostgreSQL: %v", err)
		return nil, err
	}

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	return db, nil
}
