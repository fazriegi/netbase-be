package cron

import (
	"context"
	"log/slog"
	"time"

	"github.com/fazriegi/netbase-be/internal/usecase"
	"github.com/go-co-op/gocron"
)

func RefreshTokenCleanup(s *gocron.Scheduler, userUC usecase.UserUsecase) {
	_, err := s.Every(1).Day().At("03:00").Do(func() {
		safeExecute("RefreshTokenCleanup", func() {
			slog.Info("Starting expired refresh token cleanup...")

			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Minute)
			defer cancel()

			err := userUC.CleanupExpiredTokens(ctx)
			if err != nil {
				slog.Error("Failed to remove expired tokens", "error", err)
				return
			}

			slog.Info("Expired refresh tokens cleaned up")
		})
	})

	if err != nil {
		slog.Error("Failed to schedule RefreshTokenCleanup job", "error", err)
		return
	}

	slog.Info("Token cleanup scheduler is active.")
}
