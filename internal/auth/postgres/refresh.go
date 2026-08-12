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

// RefreshRepo stores hashed rotatable refresh tokens.
type RefreshRepo struct{ Pool *pgxpool.Pool }

func (r *RefreshRepo) Create(ctx context.Context, tenantID, subjectType, subjectID string, ttl time.Duration, meta map[string]any) (string, auth.RefreshRecord, error) {
	raw, err := auth.NewRawToken()
	if err != nil {
		return "", auth.RefreshRecord{}, apperr.Internal("refresh token generate", err)
	}
	if ttl <= 0 {
		ttl = auth.DefaultRefreshTTL
	}
	id := ids.New("arf")
	expires := time.Now().UTC().Add(ttl)
	metaJSON := []byte("{}")
	if meta != nil {
		if b, err := json.Marshal(meta); err == nil {
			metaJSON = b
		}
	}
	if _, err := r.Pool.Exec(ctx, `
		INSERT INTO auth_refresh_tokens (id, tenant_id, subject_type, subject_id, token_hash, expires_at, meta)
		VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb)`,
		id, tenantID, subjectType, subjectID, auth.HashToken(raw), expires, string(metaJSON)); err != nil {
		return "", auth.RefreshRecord{}, apperr.Internal("refresh token insert", err)
	}
	return raw, auth.RefreshRecord{
		ID: id, TenantID: tenantID, SubjectType: subjectType, SubjectID: subjectID, ExpiresAt: expires,
	}, nil
}

func (r *RefreshRepo) Consume(ctx context.Context, rawToken string) (auth.RefreshRecord, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return auth.RefreshRecord{}, apperr.Validation("refreshToken is required", apperr.FieldIssue{Field: "refreshToken", Issue: "required"})
	}
	hash := auth.HashToken(rawToken)
	var rec auth.RefreshRecord
	var revokedAt *time.Time
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, subject_type, subject_id, expires_at, revoked_at, COALESCE(replaced_by, '')
		FROM auth_refresh_tokens WHERE token_hash=$1`, hash).
		Scan(&rec.ID, &rec.TenantID, &rec.SubjectType, &rec.SubjectID, &rec.ExpiresAt, &revokedAt, &rec.ReplacedBy)
	if err != nil {
		return auth.RefreshRecord{}, apperr.Unauthorized("invalid or expired refresh token")
	}
	rec.RevokedAt = revokedAt
	if revokedAt != nil {
		return auth.RefreshRecord{}, apperr.Unauthorized("invalid or expired refresh token")
	}
	if time.Now().UTC().After(rec.ExpiresAt) {
		return auth.RefreshRecord{}, apperr.Unauthorized("invalid or expired refresh token")
	}
	// Rotate: revoke this token; caller inserts replacement.
	tag, err := r.Pool.Exec(ctx, `
		UPDATE auth_refresh_tokens SET revoked_at=now(), last_used_at=now()
		WHERE id=$1 AND revoked_at IS NULL`, rec.ID)
	if err != nil || tag.RowsAffected() == 0 {
		return auth.RefreshRecord{}, apperr.Unauthorized("invalid or expired refresh token")
	}
	now := time.Now().UTC()
	rec.RevokedAt = &now
	return rec, nil
}

func (r *RefreshRepo) RevokeAllForSubject(ctx context.Context, subjectType, subjectID string) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE auth_refresh_tokens SET revoked_at=COALESCE(revoked_at, now())
		WHERE subject_type=$1 AND subject_id=$2 AND revoked_at IS NULL`, subjectType, subjectID)
	return err
}
