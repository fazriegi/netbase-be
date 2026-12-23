package cron

import (
	"context"
	"log/slog"
	"time"

	"github.com/fazriegi/netbase-be/internal/usecase"
	"github.com/go-co-op/gocron"
)

func NetworthCalculate(s *gocron.Scheduler, networthUC usecase.NetworthUsecase) {
	_, err := s.Every(1).Day().At("23:59").Do(func() {
		safeExecute("NetworthCalculate", func() {
			slog.Info("Starting scheduled net worth calculation...")

			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			err := networthUC.CalculateDailyNetworth(ctx)
			if err != nil {
				slog.Error("Failed to calculate net worth", "error", err)
				return
			}

			slog.Info("Net worth recorded")
		})
	})

	if err != nil {
		slog.Error("Failed to schedule NetworthCalculate job", "error", err)
		return
	}

	slog.Info("Net worth scheduler is active.")
}
