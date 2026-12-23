package cron

import (
	"os"
	"time"

	"github.com/fazriegi/netbase-be/internal/infrastructure/yahoo"
	"github.com/fazriegi/netbase-be/internal/repository"
	"github.com/fazriegi/netbase-be/internal/usecase"
	"github.com/go-co-op/gocron"
	"github.com/jmoiron/sqlx"
)

func Start(db *sqlx.DB) func() {
	s := gocron.NewScheduler(time.Local)
	txManager := repository.NewTransactionManager(db)

	// Refresh Token
	userRepo := repository.NewUserRepository(db)
	userUC := usecase.NewUserUsecase(userRepo, txManager)
	RefreshTokenCleanup(s, userUC)

	// Networth
	networthRepo := repository.NewNetworthRepository(db)
	networthUC := usecase.NewNetworthUsecase(networthRepo)
	NetworthCalculate(s, networthUC)

	// Stock
	yahooProvider := yahoo.NewYahooProvider(os.Getenv("RAPID_API_KEY"))
	assetRepo := repository.NewAssetRepository(db)
	assetUC := usecase.NewAssetUsecase(assetRepo, yahooProvider, txManager)
	UpdateStockPrice(s, assetUC)

	s.StartAsync()

	return s.Stop
}
