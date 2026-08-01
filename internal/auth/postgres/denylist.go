package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// DenylistRepo stores revoked JWT ids and user-wide revocation watermarks.
type DenylistRepo struct{ Pool *pgxpool.Pool }

func (r *DenylistRepo) IsRevoked(ctx context.Context, jti, userID string, issuedAt time.Time) (bool, error) {
	if jti != "" {
		var one int
		err := r.Pool.QueryRow(ctx, `
			SELECT 1 FROM jwt_denylist WHERE jti=$1 AND expires_at > now()`, jti).Scan(&one)
		if err == nil {
			return true, nil
		}
	}
	if userID == "" {
		return false, nil
	}
	var before time.Time
	err := r.Pool.QueryRow(ctx, `
		SELECT revoked_before FROM jwt_user_revocations WHERE user_id=$1`, userID).Scan(&before)
	if err != nil {
		return false, nil
	}
	if !issuedAt.IsZero() && !issuedAt.After(before) {
		return true, nil
	}
	return false, nil
}

func (r *DenylistRepo) Revoke(ctx context.Context, jti, userID string, expiresAt time.Time) error {
	if jti == "" {
		return apperr.Validation("jti required")
	}
	if expiresAt.IsZero() {
		expiresAt = time.Now().UTC().Add(24 * time.Hour)
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO jwt_denylist (jti, user_id, expires_at)
		VALUES ($1,$2,$3)
		ON CONFLICT (jti) DO NOTHING`, jti, userID, expiresAt.UTC())
	return err
}

func (r *DenylistRepo) RevokeAllForUser(ctx context.Context, userID string, before time.Time) error {
	if userID == "" {
		return apperr.Validation("userId required")
	}
	if before.IsZero() {
		before = time.Now().UTC()
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO jwt_user_revocations (user_id, revoked_before)
		VALUES ($1,$2)
		ON CONFLICT (user_id) DO UPDATE
		SET revoked_before = GREATEST(jwt_user_revocations.revoked_before, EXCLUDED.revoked_before)`,
		userID, before.UTC())
	return err
}

var _ auth.TokenDenylist = (*DenylistRepo)(nil)
