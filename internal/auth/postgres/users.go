package postgres

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type UserRepo struct{ Pool *pgxpool.Pool }

func (r *UserRepo) FindByEmail(ctx context.Context, email string) (auth.UserRecord, error) {
	var u auth.UserRecord
	var verifiedAt *time.Time
	err := r.Pool.QueryRow(ctx, `
		SELECT id, email, name, password_hash, status, COALESCE(driver_id,''), email_verified_at
		FROM users WHERE email=$1`, email).
		Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Status, &u.DriverID, &verifiedAt)
	if err != nil {
		return auth.UserRecord{}, apperr.NotFound("user")
	}
	u.EmailVerified = verifiedAt != nil
	return u, nil
}

func (r *UserRepo) FindByID(ctx context.Context, userID string) (auth.UserRecord, error) {
	var u auth.UserRecord
	var verifiedAt *time.Time
	err := r.Pool.QueryRow(ctx, `
		SELECT id, email, name, password_hash, status, COALESCE(driver_id,''), email_verified_at
		FROM users WHERE id=$1`, userID).
		Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Status, &u.DriverID, &verifiedAt)
	if err != nil {
		return auth.UserRecord{}, apperr.NotFound("user")
	}
	u.EmailVerified = verifiedAt != nil
	return u, nil
}

func (r *UserRepo) UpdatePasswordHash(ctx context.Context, userID, passwordHash string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE users SET password_hash=$2 WHERE id=$1`, userID, passwordHash)
	if err != nil {
		return apperr.Internal("update password", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("user")
	}
	return nil
}

func (r *UserRepo) MarkEmailVerified(ctx context.Context, userID string) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE users SET email_verified_at=COALESCE(email_verified_at, now()) WHERE id=$1`, userID)
	if err != nil {
		return apperr.Internal("mark email verified", err)
	}
	return nil
}

func (r *UserRepo) ActivateInvitedUser(ctx context.Context, userID, name string) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if name != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE users SET name=$2, status='active', email_verified_at=COALESCE(email_verified_at, now())
			WHERE id=$1`, userID, name); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE org_users SET name=$2, status='active' WHERE user_id=$1`, userID, name); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(ctx, `
			UPDATE users SET status='active', email_verified_at=COALESCE(email_verified_at, now())
			WHERE id=$1`, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE org_users SET status='active' WHERE user_id=$1`, userID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *UserRepo) HasMembership(ctx context.Context, userID, tenantID string) (string, bool, error) {
	var role string
	err := r.Pool.QueryRow(ctx, `
		SELECT role FROM tenant_memberships WHERE user_id=$1 AND tenant_id=$2`, userID, tenantID).
		Scan(&role)
	if err != nil {
		return "", false, nil
	}
	return role, true, nil
}

func (r *UserRepo) PrimaryMembership(ctx context.Context, userID string) (string, string, error) {
	var tenantID, role string
	err := r.Pool.QueryRow(ctx, `
		SELECT tenant_id, role FROM tenant_memberships WHERE user_id=$1 ORDER BY tenant_id LIMIT 1`, userID).
		Scan(&tenantID, &role)
	if err != nil {
		return "", "", err
	}
	return tenantID, role, nil
}

func (r *UserRepo) ListOrgs(ctx context.Context, userID string) ([]auth.Org, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT t.id, t.name, COALESCE(t.plan, ''), m.role
		FROM tenant_memberships m
		JOIN tenants t ON t.id = m.tenant_id
		WHERE m.user_id = $1
		ORDER BY t.name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []auth.Org
	for rows.Next() {
		var o auth.Org
		if err := rows.Scan(&o.ID, &o.Name, &o.Plan, &o.Role); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	if out == nil {
		out = []auth.Org{}
	}
	return out, rows.Err()
}

// GetOrg loads a tenant row by id (display name + plan).
func (r *UserRepo) GetOrg(ctx context.Context, tenantID string) (auth.Org, error) {
	var o auth.Org
	err := r.Pool.QueryRow(ctx, `
		SELECT id, name, COALESCE(plan, '')
		FROM tenants WHERE id=$1`, tenantID).Scan(&o.ID, &o.Name, &o.Plan)
	if err != nil {
		if err == pgx.ErrNoRows {
			return auth.Org{}, apperr.NotFound("organization")
		}
		return auth.Org{}, err
	}
	return o, nil
}

// UpdateOrg updates the organization display name for tenantID.
func (r *UserRepo) UpdateOrg(ctx context.Context, tenantID, name string) (auth.Org, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return auth.Org{}, apperr.Validation("name is required")
	}
	if len(name) > 120 {
		return auth.Org{}, apperr.Validation("name is too long")
	}
	tag, err := r.Pool.Exec(ctx, `UPDATE tenants SET name=$2 WHERE id=$1`, tenantID, name)
	if err != nil {
		return auth.Org{}, err
	}
	if tag.RowsAffected() == 0 {
		return auth.Org{}, apperr.NotFound("organization")
	}
	return r.GetOrg(ctx, tenantID)
}

// ProvisionSSOUser creates users + tenant_memberships + org_users for JIT SSO.
func (r *UserRepo) ProvisionSSOUser(ctx context.Context, tenantID, email, name, role string) (auth.UserRecord, error) {
	if email == "" || tenantID == "" {
		return auth.UserRecord{}, apperr.Validation("email and tenant required")
	}
	if name == "" {
		name = email
	}
	if role == "" {
		role = "Viewer"
	}
	role = auth.NormalizeRole(role)

	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return auth.UserRecord{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var existingID string
	_ = tx.QueryRow(ctx, `SELECT id FROM users WHERE email=$1`, email).Scan(&existingID)
	userID := existingID
	if userID == "" {
		userID = ids.New("usr")
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, email, name, password_hash, status, email_verified_at)
			VALUES ($1,$2,$3,'','active',now())`, userID, email, name); err != nil {
			return auth.UserRecord{}, err
		}
	} else {
		if _, err := tx.Exec(ctx, `
			UPDATE users SET name=$2, status='active', email_verified_at=COALESCE(email_verified_at, now()) WHERE id=$1`, userID, name); err != nil {
			return auth.UserRecord{}, err
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO tenant_memberships (tenant_id, user_id, role)
		VALUES ($1,$2,$3)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		tenantID, userID, role); err != nil {
		return auth.UserRecord{}, err
	}

	var orgID string
	_ = tx.QueryRow(ctx, `
		SELECT id FROM org_users WHERE tenant_id=$1 AND lower(email)=lower($2)`, tenantID, email).Scan(&orgID)
	if orgID == "" {
		orgID = ids.New("usr")
		if _, err := tx.Exec(ctx, `
			INSERT INTO org_users (id, tenant_id, user_id, name, email, role, status, mfa, last_active)
			VALUES ($1,$2,$3,$4,$5,$6,'active',false,'')`,
			orgID, tenantID, userID, name, email, role); err != nil {
			return auth.UserRecord{}, err
		}
	} else {
		if _, err := tx.Exec(ctx, `
			UPDATE org_users SET user_id=$3, name=$4, role=$5, status='active'
			WHERE id=$1 AND tenant_id=$2`,
			orgID, tenantID, userID, name, role); err != nil {
			return auth.UserRecord{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return auth.UserRecord{}, err
	}
	return auth.UserRecord{ID: userID, Email: email, Name: name, Status: "active", EmailVerified: true}, nil
}
