package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/branches"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type Service struct {
	Pool *pgxpool.Pool
}

func validateCoords(lat, lng *float64) error {
	if lat == nil && lng == nil {
		return nil
	}
	if lat == nil || lng == nil {
		return apperr.Validation("lat and lng must both be set", apperr.FieldIssue{Field: "lat", Issue: "pair_required"})
	}
	if *lat < -90 || *lat > 90 {
		return apperr.Validation("lat out of range", apperr.FieldIssue{Field: "lat", Issue: "range"})
	}
	if *lng < -180 || *lng > 180 {
		return apperr.Validation("lng out of range", apperr.FieldIssue{Field: "lng", Issue: "range"})
	}
	return nil
}

func (s *Service) Create(ctx context.Context, tenantID string, in branches.CreateInput) (branches.Branch, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return branches.Branch{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
	}
	if err := validateCoords(in.Lat, in.Lng); err != nil {
		return branches.Branch{}, err
	}
	now := time.Now().UTC()
	b := branches.Branch{
		ID: ids.New("brn"), TenantID: tenantID, Name: name,
		Code: strings.TrimSpace(in.Code), Address: strings.TrimSpace(in.Address),
		City: strings.TrimSpace(in.City), Contact: strings.TrimSpace(in.Contact),
		Notes: strings.TrimSpace(in.Notes), Lat: in.Lat, Lng: in.Lng,
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO branches (id, tenant_id, name, code, address, city, contact, notes, lat, lng, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		b.ID, tenantID, b.Name, b.Code, b.Address, b.City, b.Contact, b.Notes, b.Lat, b.Lng, now, now)
	if err != nil {
		if isUniqueViolation(err) {
			return branches.Branch{}, apperr.Conflict("branch name already exists")
		}
		return branches.Branch{}, err
	}
	return b, nil
}

func (s *Service) Get(ctx context.Context, tenantID, id string) (branches.Branch, error) {
	return s.load(ctx, tenantID, id)
}

func (s *Service) List(ctx context.Context, tenantID string, f branches.ListFilter) ([]branches.Branch, error) {
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, name, code, address, city, contact, notes, lat, lng, created_at, updated_at
		FROM branches WHERE tenant_id=$1 ORDER BY name LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]branches.Branch, 0)
	for rows.Next() {
		b, err := scanBranch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Service) Patch(ctx context.Context, tenantID, id string, in branches.PatchInput) (branches.Branch, error) {
	b, err := s.load(ctx, tenantID, id)
	if err != nil {
		return branches.Branch{}, err
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return branches.Branch{}, apperr.Validation("name required")
		}
		b.Name = name
	}
	if in.Code != nil {
		b.Code = strings.TrimSpace(*in.Code)
	}
	if in.Address != nil {
		b.Address = strings.TrimSpace(*in.Address)
	}
	if in.City != nil {
		b.City = strings.TrimSpace(*in.City)
	}
	if in.Contact != nil {
		b.Contact = strings.TrimSpace(*in.Contact)
	}
	if in.Notes != nil {
		b.Notes = strings.TrimSpace(*in.Notes)
	}
	// Coord patch: both lat and lng must be present together (non-nil). Omitted = leave unchanged.
	if in.Lat != nil || in.Lng != nil {
		if err := validateCoords(in.Lat, in.Lng); err != nil {
			return branches.Branch{}, err
		}
		b.Lat, b.Lng = in.Lat, in.Lng
	}
	b.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE branches SET name=$3, code=$4, address=$5, city=$6, contact=$7, notes=$8, lat=$9, lng=$10, updated_at=$11
		WHERE id=$1 AND tenant_id=$2`,
		id, tenantID, b.Name, b.Code, b.Address, b.City, b.Contact, b.Notes, b.Lat, b.Lng, b.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return branches.Branch{}, apperr.Conflict("branch name already exists")
		}
		return branches.Branch{}, err
	}
	return b, nil
}

func (s *Service) Delete(ctx context.Context, tenantID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM branches WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("branch")
	}
	return nil
}

func (s *Service) ListMembers(ctx context.Context, tenantID, branchID string) ([]branches.Member, error) {
	if _, err := s.load(ctx, tenantID, branchID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT tenant_id, branch_id, user_id, created_at
		FROM branch_members WHERE tenant_id=$1 AND branch_id=$2 ORDER BY user_id`, tenantID, branchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]branches.Member, 0)
	for rows.Next() {
		var m branches.Member
		if err := rows.Scan(&m.TenantID, &m.BranchID, &m.UserID, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) SetMembers(ctx context.Context, tenantID, branchID string, userIDs []string) ([]branches.Member, error) {
	if _, err := s.load(ctx, tenantID, branchID); err != nil {
		return nil, err
	}
	seen := map[string]struct{}{}
	clean := make([]string, 0, len(userIDs))
	for _, id := range userIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		clean = append(clean, id)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM branch_members WHERE tenant_id=$1 AND branch_id=$2`, tenantID, branchID); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	for _, uid := range clean {
		if _, err := tx.Exec(ctx, `
			INSERT INTO branch_members (tenant_id, branch_id, user_id, created_at)
			VALUES ($1,$2,$3,$4)`, tenantID, branchID, uid, now); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.ListMembers(ctx, tenantID, branchID)
}

func (s *Service) MemberBranchIDs(ctx context.Context, tenantID, userID string) ([]string, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT branch_id FROM branch_members WHERE tenant_id=$1 AND user_id=$2 ORDER BY branch_id`,
		tenantID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Service) load(ctx context.Context, tenantID, id string) (branches.Branch, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, code, address, city, contact, notes, lat, lng, created_at, updated_at
		FROM branches WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	b, err := scanBranch(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return branches.Branch{}, apperr.NotFound("branch")
		}
		return branches.Branch{}, err
	}
	return b, nil
}

func scanBranch(row pgx.Row) (branches.Branch, error) {
	var b branches.Branch
	err := row.Scan(&b.ID, &b.TenantID, &b.Name, &b.Code, &b.Address, &b.City, &b.Contact, &b.Notes, &b.Lat, &b.Lng, &b.CreatedAt, &b.UpdatedAt)
	return b, err
}

func isUniqueViolation(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "branches_tenant_name_uidx") ||
		strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "duplicate"))
}

// EnsureBranchExists validates branch belongs to tenant when id is non-empty.
func (s *Service) EnsureBranchExists(ctx context.Context, tenantID, branchID string) error {
	branchID = strings.TrimSpace(branchID)
	if branchID == "" {
		return nil
	}
	_, err := s.load(ctx, tenantID, branchID)
	return err
}

// SQLInBranchScope returns a SQL fragment and args for branch filtering.
// When branchIDs is empty (non-admin with no memberships), only unassigned rows match.
func SQLInBranchScope(column string, startArg int, branchIDs []string) (string, []any) {
	if len(branchIDs) == 0 {
		return fmt.Sprintf(` AND (%s='' OR %s IS NULL)`, column, column), nil
	}
	return fmt.Sprintf(` AND (%s='' OR %s = ANY($%d))`, column, column, startArg), []any{branchIDs}
}
