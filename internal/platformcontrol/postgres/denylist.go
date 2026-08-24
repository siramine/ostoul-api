package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	platformauth "github.com/ostoul/ostoul-api/internal/platformcontrol/auth"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// DenylistRepo stores revoked platform JWT ids.
type DenylistRepo struct{ Pool *pgxpool.Pool }

func (r *DenylistRepo) IsRevoked(ctx context.Context, jti string) (bool, error) {
	if jti == "" {
		return false, nil
	}
	var one int
	err := r.Pool.QueryRow(ctx, `
		SELECT 1 FROM platform_token_denylist WHERE jti=$1 AND expires_at > now()`, jti).Scan(&one)
	if err == nil {
		return true, nil
	}
	return false, nil
}

func (r *DenylistRepo) Revoke(ctx context.Context, jti string, expiresAt time.Time) error {
	if jti == "" {
		return apperr.Validation("jti required")
	}
	if expiresAt.IsZero() {
		expiresAt = time.Now().UTC().Add(24 * time.Hour)
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO platform_token_denylist (jti, expires_at)
		VALUES ($1,$2)
		ON CONFLICT (jti) DO NOTHING`, jti, expiresAt.UTC())
	return err
}

var _ platformauth.TokenDenylist = (*DenylistRepo)(nil)
