package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type UserRepo struct{ Pool *pgxpool.Pool }

func (r *UserRepo) FindByEmail(ctx context.Context, email string) (auth.UserRecord, error) {
	var u auth.UserRecord
	err := r.Pool.QueryRow(ctx, `
		SELECT id, email, name, password_hash, status, COALESCE(driver_id,'')
		FROM users WHERE email=$1`, email).
		Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Status, &u.DriverID)
	if err != nil {
		return auth.UserRecord{}, apperr.NotFound("user")
	}
	return u, nil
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
			INSERT INTO users (id, email, name, password_hash, status)
			VALUES ($1,$2,$3,'','active')`, userID, email, name); err != nil {
			return auth.UserRecord{}, err
		}
	} else {
		if _, err := tx.Exec(ctx, `
			UPDATE users SET name=$2, status='active' WHERE id=$1`, userID, name); err != nil {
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
	return auth.UserRecord{ID: userID, Email: email, Name: name, Status: "active"}, nil
}
