package main

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"infra3d/internal/auth"
	"infra3d/internal/config"
)

// bootstrapAdmin creates the first administrator only when the users table is empty.
// The password comes from ADMIN_INITIAL_PASSWORD and must be changed at first login.
func bootstrapAdmin(ctx context.Context, cfg config.Config, db *pgxpool.Pool) error {
	var n int64
	if err := db.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if err := auth.ValidatePassword(cfg.AdminInitialPassword); err != nil {
		return errors.New("ADMIN_INITIAL_PASSWORD is missing or too weak: " + err.Error())
	}
	h, err := auth.HashPassword(cfg.AdminInitialPassword)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO users (username, password_hash, role, must_change_password) VALUES ('admin', $1, 'admin', true) ON CONFLICT DO NOTHING`, h)
	if err == nil {
		slog.Info("bootstrap admin created", "username", "admin")
	}
	return err
}
