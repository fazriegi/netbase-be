package pkg

import (
	"context"

	"github.com/google/uuid"
)

type ctxKey string

// use unexported custom type to prevent collision
const userIDKey ctxKey = "user_id"

func WithUserID(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, userIDKey, userID)
}

func UserIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(userIDKey).(uuid.UUID)
	return id, ok
}
