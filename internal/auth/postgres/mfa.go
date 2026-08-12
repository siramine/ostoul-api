package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// MFARepo persists user_mfa (TOTP enrollment source of truth).
type MFARepo struct {
	Pool *pgxpool.Pool
}

func (r *MFARepo) Get(ctx context.Context, userID string) (auth.MFARecord, error) {
	var rec auth.MFARecord
	var enabledAt *time.Time
	var hashes []string
	err := r.Pool.QueryRow(ctx, `
		SELECT user_id, secret_encrypted, enabled_at, COALESCE(backup_codes_hash, '{}'), updated_at
		FROM user_mfa WHERE user_id=$1`, userID).
		Scan(&rec.UserID, &rec.SecretEncrypted, &enabledAt, &hashes, &rec.UpdatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return auth.MFARecord{}, apperr.NotFound("mfa")
		}
		return auth.MFARecord{}, err
	}
	rec.EnabledAt = enabledAt
	rec.BackupCodesHash = hashes
	if rec.BackupCodesHash == nil {
		rec.BackupCodesHash = []string{}
	}
	return rec, nil
}

func (r *MFARepo) UpsertPending(ctx context.Context, userID, secretEncrypted string) error {
	rec, err := r.Get(ctx, userID)
	if err == nil && rec.EnabledAt != nil {
		return apperr.Conflict("mfa already enabled")
	}
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	_, err = r.Pool.Exec(ctx, `
		INSERT INTO user_mfa (user_id, secret_encrypted, enabled_at, backup_codes_hash, updated_at)
		VALUES ($1, $2, NULL, '{}', now())
		ON CONFLICT (user_id) DO UPDATE SET
			secret_encrypted = EXCLUDED.secret_encrypted,
			enabled_at = NULL,
			backup_codes_hash = '{}',
			updated_at = now()`, userID, secretEncrypted)
	return err
}

func (r *MFARepo) Confirm(ctx context.Context, userID string, backupHashes []string, enabledAt time.Time) error {
	if backupHashes == nil {
		backupHashes = []string{}
	}
	tag, err := r.Pool.Exec(ctx, `
		UPDATE user_mfa
		SET enabled_at=$2, backup_codes_hash=$3, updated_at=now()
		WHERE user_id=$1 AND enabled_at IS NULL`,
		userID, enabledAt.UTC(), backupHashes)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.Conflict("mfa already enabled or setup missing")
	}
	return nil
}

func (r *MFARepo) Disable(ctx context.Context, userID string) error {
	tag, err := r.Pool.Exec(ctx, `DELETE FROM user_mfa WHERE user_id=$1`, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("mfa")
	}
	return nil
}

func (r *MFARepo) ReplaceBackupHashes(ctx context.Context, userID string, hashes []string) error {
	if hashes == nil {
		hashes = []string{}
	}
	tag, err := r.Pool.Exec(ctx, `
		UPDATE user_mfa SET backup_codes_hash=$2, updated_at=now() WHERE user_id=$1`,
		userID, hashes)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("mfa")
	}
	return nil
}

func (r *MFARepo) SetOrgUserMFACache(ctx context.Context, userID string, enabled bool) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE org_users SET mfa=$2 WHERE user_id=$1`, userID, enabled)
	return err
}

func (r *MFARepo) TenantMFARequired(ctx context.Context, tenantID string) (bool, error) {
	var required bool
	err := r.Pool.QueryRow(ctx, `
		SELECT COALESCE(mfa_required, false) FROM tenants WHERE id=$1`, tenantID).Scan(&required)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	return required, nil
}
