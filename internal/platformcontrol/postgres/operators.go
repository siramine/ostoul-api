package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	platformauth "github.com/ostoul/ostoul-api/internal/platformcontrol/auth"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// OperatorRepo loads platform_operators rows.
type OperatorRepo struct{ Pool *pgxpool.Pool }

func (r *OperatorRepo) FindByEmail(ctx context.Context, email string) (platformcontrol.Operator, error) {
	return r.scanOne(ctx, `
		SELECT id, email, name, password_hash, roles, status, mfa_secret, mfa_enabled,
		       created_at, updated_at, last_login_at
		FROM platform_operators WHERE lower(email)=lower($1)`, email)
}

func (r *OperatorRepo) FindByID(ctx context.Context, id string) (platformcontrol.Operator, error) {
	return r.scanOne(ctx, `
		SELECT id, email, name, password_hash, roles, status, mfa_secret, mfa_enabled,
		       created_at, updated_at, last_login_at
		FROM platform_operators WHERE id=$1`, id)
}

func (r *OperatorRepo) UpdateLastLogin(ctx context.Context, id string, at time.Time) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE platform_operators SET last_login_at=$2, updated_at=now() WHERE id=$1`, id, at.UTC())
	return err
}

func (r *OperatorRepo) SetMFAPending(ctx context.Context, id, secretEncrypted string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE platform_operators SET mfa_secret=$2, mfa_enabled=false, updated_at=now()
		WHERE id=$1 AND mfa_enabled=false`, id, secretEncrypted)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.Conflict("mfa already enabled")
	}
	return nil
}

func (r *OperatorRepo) ConfirmMFA(ctx context.Context, id string, enabledAt time.Time) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE platform_operators SET mfa_enabled=true, updated_at=now()
		WHERE id=$1 AND mfa_secret <> '' AND mfa_enabled=false`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.Conflict("mfa already enabled or pending secret missing")
	}
	_ = enabledAt
	return nil
}

func (r *OperatorRepo) scanOne(ctx context.Context, q string, arg any) (platformcontrol.Operator, error) {
	var op platformcontrol.Operator
	var lastLogin *time.Time
	err := r.Pool.QueryRow(ctx, q, arg).Scan(
		&op.ID, &op.Email, &op.Name, &op.PasswordHash, &op.Roles, &op.Status,
		&op.MFASecret, &op.MFAEnabled, &op.CreatedAt, &op.UpdatedAt, &lastLogin,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return platformcontrol.Operator{}, apperr.NotFound("platform operator")
		}
		return platformcontrol.Operator{}, err
	}
	op.LastLoginAt = lastLogin
	return op, nil
}

var _ platformauth.OperatorStore = (*OperatorRepo)(nil)
