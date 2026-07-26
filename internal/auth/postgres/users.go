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
		SELECT id, email, name, password_hash, status FROM users WHERE email=$1`, email).
		Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Status)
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
