package postgres

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/auth"
	platformauth "github.com/ostoul/ostoul-api/internal/platformcontrol/auth"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// RefreshRepo stores hashed platform refresh tokens.
type RefreshRepo struct{ Pool *pgxpool.Pool }

func (r *RefreshRepo) Create(ctx context.Context, operatorID string, ttl time.Duration, ip, userAgent string) (string, platformcontrol.RefreshRecord, error) {
	raw, err := auth.NewRawToken()
	if err != nil {
		return "", platformcontrol.RefreshRecord{}, apperr.Internal("refresh token generate", err)
	}
	if ttl <= 0 {
		ttl = platformcontrol.DefaultRefreshTTL
	}
	id := ids.New("prf")
	expires := time.Now().UTC().Add(ttl)
	if _, err := r.Pool.Exec(ctx, `
		INSERT INTO platform_refresh_tokens (id, operator_id, token_hash, expires_at, ip, user_agent)
		VALUES ($1,$2,$3,$4,$5,$6)`,
		id, operatorID, auth.HashToken(raw), expires, strings.TrimSpace(ip), strings.TrimSpace(userAgent)); err != nil {
		return "", platformcontrol.RefreshRecord{}, apperr.Internal("refresh token insert", err)
	}
	return raw, platformcontrol.RefreshRecord{
		ID: id, OperatorID: operatorID, ExpiresAt: expires, IP: ip, UserAgent: userAgent,
	}, nil
}

func (r *RefreshRepo) Consume(ctx context.Context, rawToken string) (platformcontrol.RefreshRecord, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return platformcontrol.RefreshRecord{}, apperr.Validation("refreshToken is required", apperr.FieldIssue{Field: "refreshToken", Issue: "required"})
	}
	hash := auth.HashToken(rawToken)
	var rec platformcontrol.RefreshRecord
	var revokedAt *time.Time
	err := r.Pool.QueryRow(ctx, `
		SELECT id, operator_id, expires_at, revoked_at, COALESCE(ip, ''), COALESCE(user_agent, '')
		FROM platform_refresh_tokens WHERE token_hash=$1`, hash).
		Scan(&rec.ID, &rec.OperatorID, &rec.ExpiresAt, &revokedAt, &rec.IP, &rec.UserAgent)
	if err != nil {
		return platformcontrol.RefreshRecord{}, apperr.Unauthorized("invalid or expired refresh token")
	}
	rec.RevokedAt = revokedAt
	if revokedAt != nil {
		return platformcontrol.RefreshRecord{}, apperr.Unauthorized("invalid or expired refresh token")
	}
	if time.Now().UTC().After(rec.ExpiresAt) {
		return platformcontrol.RefreshRecord{}, apperr.Unauthorized("invalid or expired refresh token")
	}
	tag, err := r.Pool.Exec(ctx, `
		UPDATE platform_refresh_tokens SET revoked_at=now(), last_used_at=now()
		WHERE id=$1 AND revoked_at IS NULL`, rec.ID)
	if err != nil || tag.RowsAffected() == 0 {
		return platformcontrol.RefreshRecord{}, apperr.Unauthorized("invalid or expired refresh token")
	}
	now := time.Now().UTC()
	rec.RevokedAt = &now
	return rec, nil
}

func (r *RefreshRepo) RevokeAllForOperator(ctx context.Context, operatorID string) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE platform_refresh_tokens SET revoked_at=COALESCE(revoked_at, now())
		WHERE operator_id=$1 AND revoked_at IS NULL`, operatorID)
	return err
}

var _ platformauth.RefreshStore = (*RefreshRepo)(nil)
