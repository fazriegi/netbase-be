package cron

import (
	"log"
	"os"
	"time"

	"github.com/fazriegi/netbase-be/internal/infrastructure/yahoo"
	"github.com/fazriegi/netbase-be/internal/repository"
	"github.com/fazriegi/netbase-be/internal/usecase"
	"github.com/go-co-op/gocron"
	"github.com/jmoiron/sqlx"
)

func Start(db *sqlx.DB, logger *log.Logger) func() {
	s := gocron.NewScheduler(time.Local)
	txManager := repository.NewTransactionManager(db)

	// Refresh Token
	userRepo := repository.NewUserRepository(db)
	userUC := usecase.NewUserUsecase(logger, userRepo, txManager)
	RefreshTokenCleanup(s, userUC, logger)

	// Networth
	networthRepo := repository.NewNetworthRepository(db)
	networthUC := usecase.NewNetworthUsecase(logger, networthRepo)
	NetworthCalculate(s, networthUC, logger)

	// Stock
	yahooProvider := yahoo.NewYahooProvider(os.Getenv("RAPID_API_KEY"))
	assetRepo := repository.NewAssetRepository(db)
	assetUC := usecase.NewAssetUsecase(logger, assetRepo, yahooProvider, txManager)
	UpdateStockPrice(s, assetUC, logger)

	s.StartAsync()

	return s.Stop
}
