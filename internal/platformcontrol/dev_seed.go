package platformcontrol

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/bootstrap"
)

// Dev platform operator for local ostoul-control (make seed / make simday).
// Login skips MFA enrollment/challenge when OSTOUL_ENV=development (see platformcontrol/auth).
const (
	DevPlatformOperatorID       = "pop_dev_admin"
	DevPlatformOperatorEmail    = "admin@ostoul.dev"
	DevPlatformOperatorName     = "Dev Control Admin"
	DevPlatformOperatorPassword = "password"
)

// IsDevPlatformOperator reports whether id is the local dev control operator.
func IsDevPlatformOperator(id string) bool {
	return id == DevPlatformOperatorID
}

// EnsureDevPlatformOperator upserts the local ostoul-control Owner (no MFA enrolled).
// Safe to call from make seed; not for production bootstrap.
func EnsureDevPlatformOperator(ctx context.Context, tx pgx.Tx) error {
	roles := []string{RoleOwner}
	_, err := tx.Exec(ctx, `
		INSERT INTO platform_operators (
			id, email, name, password_hash, roles, status, mfa_enabled, mfa_secret, password_reset_required
		) VALUES ($1,$2,$3,$4,$5,$6,false,'',false)
		ON CONFLICT (id) DO UPDATE SET
			email=EXCLUDED.email,
			name=EXCLUDED.name,
			password_hash=EXCLUDED.password_hash,
			roles=EXCLUDED.roles,
			status='active',
			mfa_enabled=false,
			mfa_secret='',
			password_reset_required=false,
			updated_at=now()`,
		DevPlatformOperatorID,
		DevPlatformOperatorEmail,
		DevPlatformOperatorName,
		bootstrap.DevPasswordHash,
		roles,
		StatusActive,
	)
	if err != nil {
		return fmt.Errorf("dev platform operator: %w", err)
	}
	return nil
}
