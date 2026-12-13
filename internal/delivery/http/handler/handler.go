package handler

import (
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/fazriegi/netbase-be/internal/delivery/http/middleware"
	"github.com/fazriegi/netbase-be/internal/infrastructure/yahoo"
	"github.com/fazriegi/netbase-be/internal/repository"
	"github.com/fazriegi/netbase-be/internal/usecase"
	"github.com/jmoiron/sqlx"

	"github.com/rs/cors"
)

func New(db *sqlx.DB, logger *log.Logger) http.Handler {
	txManager := repository.NewTransactionManager(db)

	// USER
	userRepo := repository.NewUserRepository(db)
	authUC := usecase.NewUserUsecase(logger, userRepo, txManager)

	// ASSET
	yahooProvider := yahoo.NewYahooProvider(os.Getenv("RAPID_API_KEY"))
	assetRepo := repository.NewAssetRepository(db)
	assetUC := usecase.NewAssetUsecase(logger, assetRepo, yahooProvider, txManager)

	// LIABILITY
	liabilityRepo := repository.NewLiabilityRepository(db)
	liabilityUC := usecase.NewLiabilityUsecase(logger, liabilityRepo)

	// NETWORTH
	networthRepo := repository.NewNetworthRepository(db)
	networthUC := usecase.NewNetworthUsecase(logger, networthRepo)

	// TRANSACTION
	transactionRepo := repository.NewTransactionRepository(db)
	transactionUC := usecase.NewTransactionUsecase(logger, transactionRepo, txManager, assetRepo, liabilityRepo)

	// MILESTONE
	milestoneRepo := repository.NewMilestoneRepository(db)
	milestoneUC := usecase.NewMilestoneUsecase(logger, milestoneRepo, networthRepo, txManager)

	// DASHBOARD
	dashboardUC := usecase.NewDashboardUsecase(logger, transactionRepo, milestoneRepo, networthRepo, userRepo)

	mux := http.NewServeMux()

	NewUserHandler(mux, authUC, logger)
	NewAssetHandler(mux, assetUC, logger)
	NewLiabilityHandler(mux, liabilityUC, logger)
	NewNetworthHandler(mux, networthUC, logger)
	NewTransactionHandler(mux, transactionUC, logger)
	NewMilestoneHandler(mux, milestoneUC, logger)
	NewDashboardHandler(mux, dashboardUC, logger)

	origin := strings.TrimSpace(os.Getenv("ALLOWED_ORIGIN"))
	if origin == "" {
		origin = "http://localhost:5173,http://127.0.0.1:5173"
	}

	rawOrigins := strings.Split(origin, ",")
	var allowedOrigins []string
	allowCredentials := true
	for _, o := range rawOrigins {
		trimmed := strings.TrimSpace(o)
		if trimmed == "*" {
			allowCredentials = false
		}
		if trimmed != "" {
			allowedOrigins = append(allowedOrigins, trimmed)
		}
	}

	c := cors.New(cors.Options{
		AllowedOrigins:   allowedOrigins,
		AllowedMethods:   []string{"POST", "GET", "OPTIONS", "PUT", "DELETE"},
		AllowedHeaders:   []string{"Content-Type", "Authorization", "X-Requested-With"},
		AllowCredentials: allowCredentials,
	})

	recovery := middleware.Recovery(logger)
	security := middleware.RequestSecurity(allowedOrigins)
	return recovery(c.Handler(security(mux)))
}
