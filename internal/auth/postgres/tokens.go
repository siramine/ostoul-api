package postgres

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// TokenRepo stores hashed one-time auth tokens.
type TokenRepo struct{ Pool *pgxpool.Pool }

func (r *TokenRepo) Create(ctx context.Context, userID, purpose string, ttl time.Duration, meta map[string]any) (string, auth.TokenRecord, error) {
	raw, err := auth.NewRawToken()
	if err != nil {
		return "", auth.TokenRecord{}, apperr.Internal("token generate", err)
	}
	if ttl <= 0 {
		ttl = time.Hour
	}
	id := ids.New("atk")
	expires := time.Now().UTC().Add(ttl)
	metaJSON := []byte("{}")
	if meta != nil {
		if b, err := json.Marshal(meta); err == nil {
			metaJSON = b
		}
	}
	if _, err := r.Pool.Exec(ctx, `
		INSERT INTO auth_tokens (id, user_id, purpose, token_hash, expires_at, meta)
		VALUES ($1,$2,$3,$4,$5,$6::jsonb)`,
		id, userID, purpose, auth.HashToken(raw), expires, string(metaJSON)); err != nil {
		return "", auth.TokenRecord{}, apperr.Internal("token insert", err)
	}
	return raw, auth.TokenRecord{
		ID: id, UserID: userID, Purpose: purpose, ExpiresAt: expires,
	}, nil
}

func (r *TokenRepo) Consume(ctx context.Context, rawToken, purpose string) (auth.TokenRecord, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return auth.TokenRecord{}, apperr.Validation("token is required", apperr.FieldIssue{Field: "token", Issue: "required"})
	}
	hash := auth.HashToken(rawToken)
	var rec auth.TokenRecord
	var usedAt *time.Time
	err := r.Pool.QueryRow(ctx, `
		SELECT id, user_id, purpose, expires_at, used_at
		FROM auth_tokens WHERE token_hash=$1 AND purpose=$2`, hash, purpose).
		Scan(&rec.ID, &rec.UserID, &rec.Purpose, &rec.ExpiresAt, &usedAt)
	if err != nil {
		return auth.TokenRecord{}, apperr.Unauthorized("invalid or expired token")
	}
	rec.UsedAt = usedAt
	if usedAt != nil {
		return auth.TokenRecord{}, apperr.Unauthorized("invalid or expired token")
	}
	if time.Now().UTC().After(rec.ExpiresAt) {
		return auth.TokenRecord{}, apperr.Unauthorized("invalid or expired token")
	}
	tag, err := r.Pool.Exec(ctx, `
		UPDATE auth_tokens SET used_at=now()
		WHERE id=$1 AND used_at IS NULL`, rec.ID)
	if err != nil || tag.RowsAffected() == 0 {
		return auth.TokenRecord{}, apperr.Unauthorized("invalid or expired token")
	}
	now := time.Now().UTC()
	rec.UsedAt = &now
	return rec, nil
}

func (r *TokenRepo) InvalidateUserPurpose(ctx context.Context, userID, purpose string) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE auth_tokens SET used_at=COALESCE(used_at, now())
		WHERE user_id=$1 AND purpose=$2 AND used_at IS NULL`, userID, purpose)
	return err
}
