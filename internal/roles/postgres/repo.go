package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/roles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type Service struct {
	Pool *pgxpool.Pool
}

func (s *Service) Create(ctx context.Context, tenantID string, in roles.CreateInput) (roles.Role, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return roles.Role{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
	}
	if isBuiltinName(name) {
		return roles.Role{}, apperr.Validation("name collides with a built-in role")
	}
	perms, err := normalizePerms(in.Permissions)
	if err != nil {
		return roles.Role{}, err
	}
	now := time.Now().UTC()
	r := roles.Role{
		ID: ids.New("rol"), TenantID: tenantID, Name: name,
		Description: strings.TrimSpace(in.Description), Permissions: perms,
		CreatedAt: now, UpdatedAt: now,
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO custom_roles (id, tenant_id, name, description, permissions, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		r.ID, tenantID, r.Name, r.Description, r.Permissions, now, now)
	if err != nil {
		if isUnique(err) {
			return roles.Role{}, apperr.Conflict("role name already exists")
		}
		return roles.Role{}, err
	}
	return r, nil
}

func (s *Service) Get(ctx context.Context, tenantID, id string) (roles.Role, error) {
	return s.load(ctx, tenantID, id)
}

func (s *Service) List(ctx context.Context, tenantID string, f roles.ListFilter) ([]roles.Role, error) {
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, name, description, permissions, created_at, updated_at
		FROM custom_roles WHERE tenant_id=$1 ORDER BY name LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]roles.Role, 0)
	for rows.Next() {
		r, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) Patch(ctx context.Context, tenantID, id string, in roles.PatchInput) (roles.Role, error) {
	r, err := s.load(ctx, tenantID, id)
	if err != nil {
		return roles.Role{}, err
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return roles.Role{}, apperr.Validation("name required")
		}
		if isBuiltinName(name) {
			return roles.Role{}, apperr.Validation("name collides with a built-in role")
		}
		r.Name = name
	}
	if in.Description != nil {
		r.Description = strings.TrimSpace(*in.Description)
	}
	if in.Permissions != nil {
		perms, err := normalizePerms(*in.Permissions)
		if err != nil {
			return roles.Role{}, err
		}
		r.Permissions = perms
	}
	r.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE custom_roles SET name=$3, description=$4, permissions=$5, updated_at=$6
		WHERE id=$1 AND tenant_id=$2`,
		id, tenantID, r.Name, r.Description, r.Permissions, r.UpdatedAt)
	if err != nil {
		if isUnique(err) {
			return roles.Role{}, apperr.Conflict("role name already exists")
		}
		return roles.Role{}, err
	}
	return r, nil
}

func (s *Service) Delete(ctx context.Context, tenantID, id string) error {
	var assigned int
	_ = s.Pool.QueryRow(ctx, `
		SELECT count(*) FROM tenant_memberships WHERE tenant_id=$1 AND role=$2`, tenantID, id).Scan(&assigned)
	if assigned > 0 {
		return apperr.Conflict("role is assigned to users")
	}
	var orgAssigned int
	_ = s.Pool.QueryRow(ctx, `
		SELECT count(*) FROM org_users WHERE tenant_id=$1 AND role=$2`, tenantID, id).Scan(&orgAssigned)
	if orgAssigned > 0 {
		return apperr.Conflict("role is assigned to org users")
	}
	tag, err := s.Pool.Exec(ctx, `DELETE FROM custom_roles WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("role")
	}
	return nil
}

func (s *Service) ResolvePermissions(ctx context.Context, tenantID, role string) ([]string, error) {
	role = strings.TrimSpace(role)
	if role == "" || isBuiltinName(role) {
		return nil, nil
	}
	// Custom role ids start with rol_ or look up by id.
	r, err := s.load(ctx, tenantID, role)
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Code == apperr.CodeNotFound {
			return nil, nil
		}
		return nil, err
	}
	return r.Permissions, nil
}

func (s *Service) load(ctx context.Context, tenantID, id string) (roles.Role, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, description, permissions, created_at, updated_at
		FROM custom_roles WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	r, err := scanRole(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return roles.Role{}, apperr.NotFound("role")
		}
		return roles.Role{}, err
	}
	return r, nil
}

func scanRole(row pgx.Row) (roles.Role, error) {
	var r roles.Role
	err := row.Scan(&r.ID, &r.TenantID, &r.Name, &r.Description, &r.Permissions, &r.CreatedAt, &r.UpdatedAt)
	if r.Permissions == nil {
		r.Permissions = []string{}
	}
	return r, err
}

func normalizePerms(in []string) ([]string, error) {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, p := range in {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if !roles.ValidPermission(p) {
			return nil, apperr.Validation("unknown permission: " + p)
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out, nil
}

func isBuiltinName(name string) bool {
	switch auth.NormalizeRole(name) {
	case auth.RoleAdmin, auth.RoleDispatcher, auth.RoleManager, auth.RoleViewer, auth.RoleDriver:
		return true
	default:
		return false
	}
}

func isUnique(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "custom_roles_tenant_name_uidx") ||
		strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "duplicate"))
}
