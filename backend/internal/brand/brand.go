// Package brand holds the system's configurable display name (Boshqaruv → Brending).
package brand

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Default is used while no name is configured.
const Default = "Infra3D"

// nameRe: letters (any script), digits, spaces and a few punctuation marks. No quotes,
// colons, angle brackets or control characters, because the name ends up in PDF text,
// e-mail/SIP display names and the otpauth:// URI.
var nameRe = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} .,&()'’_+-]{0,39}$`)

// Validate trims and checks a name; "" means "back to the default".
func Validate(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "", nil
	}
	if !nameRe.MatchString(s) {
		return "", errors.New("Tizim nomi 1–40 belgi: harflar, raqamlar, bo'sh joy va . , & ( ) ' _ + - belgilari")
	}
	return s, nil
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Name reads the configured name (Default on any error or when unset).
func Name(ctx context.Context, db querier) string {
	var n *string
	if err := db.QueryRow(ctx, `SELECT app_name FROM branding WHERE id=1`).Scan(&n); err != nil || n == nil || *n == "" {
		return Default
	}
	return *n
}
