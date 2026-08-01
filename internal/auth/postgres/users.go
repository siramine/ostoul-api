package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/pkg/apperr"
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
