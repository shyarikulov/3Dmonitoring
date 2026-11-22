package api

import (
	"context"

	"infra3d/internal/auth"
)

func withSess(ctx context.Context, s *auth.Session) context.Context {
	return context.WithValue(ctx, sessKey, s)
}
