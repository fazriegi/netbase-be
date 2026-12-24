package cron

import (
	"context"
	"log/slog"
	"time"

	"github.com/fazriegi/netbase-be/internal/usecase"
	"github.com/go-co-op/gocron"
)

func UpdateStockPrice(s *gocron.Scheduler, assetUC usecase.AssetUsecase) {
	_, err := s.Every(1).Day().At("17:00").Do(func() {
		safeExecute("UpdateStockPrice", func() {
			today := time.Now().Weekday()
			if today == time.Saturday || today == time.Sunday {
				slog.Info("Skipping scheduled stock price update: It's the weekend.")
				return
			}

			slog.Info("Starting scheduled stock price update...")

			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Minute)
			defer cancel()

			err := assetUC.UpdateStockPrices(ctx)
			if err != nil {
				slog.Error("Failed to update stock prices", "error", err)
				return
			}

			slog.Info("Stock prices updated")
		})
	})

	if err != nil {
		slog.Error("Failed to schedule UpdateStockPrice job", "error", err)
		return
	}

	slog.Info("Stock price update scheduler is active.")
}
