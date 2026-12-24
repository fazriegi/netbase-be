package handler

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/fazriegi/netbase-be/internal/delivery/http/middleware"
	"github.com/fazriegi/netbase-be/internal/infrastructure/yahoo"
	"github.com/fazriegi/netbase-be/internal/repository"
	"github.com/fazriegi/netbase-be/internal/usecase"
	"github.com/fazriegi/netbase-be/pkg"
	"github.com/jmoiron/sqlx"

	"github.com/rs/cors"
)

func New(db *sqlx.DB) http.Handler {
	txManager := repository.NewTransactionManager(db)

	// USER
	userRepo := repository.NewUserRepository(db)
	authUC := usecase.NewUserUsecase(userRepo, txManager)

	// ASSET
	yahooProvider := yahoo.NewYahooProvider(os.Getenv("RAPID_API_KEY"))
	assetRepo := repository.NewAssetRepository(db)
	assetUC := usecase.NewAssetUsecase(assetRepo, yahooProvider, txManager)

	// LIABILITY
	liabilityRepo := repository.NewLiabilityRepository(db)
	liabilityUC := usecase.NewLiabilityUsecase(liabilityRepo)

	// NETWORTH
	networthRepo := repository.NewNetworthRepository(db)
	networthUC := usecase.NewNetworthUsecase(networthRepo)

	// TRANSACTION
	transactionRepo := repository.NewTransactionRepository(db)
	transactionUC := usecase.NewTransactionUsecase(transactionRepo, txManager, assetRepo, liabilityRepo)

	// MILESTONE
	milestoneRepo := repository.NewMilestoneRepository(db)
	milestoneUC := usecase.NewMilestoneUsecase(milestoneRepo, networthRepo, txManager)

	// DASHBOARD
	dashboardUC := usecase.NewDashboardUsecase(transactionRepo, milestoneRepo, networthRepo, userRepo)

	mux := http.NewServeMux()

	NewUserHandler(mux, authUC)
	NewAssetHandler(mux, assetUC)
	NewLiabilityHandler(mux, liabilityUC)
	NewNetworthHandler(mux, networthUC)
	NewTransactionHandler(mux, transactionUC)
	NewMilestoneHandler(mux, milestoneUC)
	NewDashboardHandler(mux, dashboardUC)

	// HEALTHCHECK
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(`{"status":"alive"}` + "\n"))
	})

	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")

		requestID, _ := pkg.RequestIDFromContext(r.Context())

		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := db.PingContext(ctx); err != nil {
			slog.Warn("Readiness check failed", "error", err, "request_id", requestID)
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"not ready"}` + "\n"))
			return
		}
		_, _ = w.Write([]byte(`{"status":"ready"}` + "\n"))
	})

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
		AllowedMethods:   []string{"POST", "GET", "OPTIONS", "PUT", "DELETE", "PATCH"},
		AllowedHeaders:   []string{"Content-Type", "Authorization", "X-Requested-With"},
		AllowCredentials: allowCredentials,
		ExposedHeaders:   []string{"Retry-After", "X-Request-ID"},
	})

	recovery := middleware.Recovery()
	security := middleware.RequestSecurity(allowedOrigins)
	return middleware.RequestIDMiddleware(middleware.LoggingMiddleware(recovery(c.Handler(security(mux)))))
}
