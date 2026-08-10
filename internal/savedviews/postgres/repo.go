package postgres

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/savedviews"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type Service struct {
	Pool *pgxpool.Pool
}

func (s *Service) List(ctx context.Context, tenantID, userID, viewKey string) ([]savedviews.View, error) {
	viewKey = strings.TrimSpace(viewKey)
	if viewKey == "" {
		return nil, apperr.Validation("view is required", apperr.FieldIssue{Field: "view", Issue: "required"})
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, user_id, view_key, name, query, filters, hidden_columns, created_at, updated_at
		FROM saved_list_views
		WHERE tenant_id=$1 AND user_id=$2 AND view_key=$3
		ORDER BY name ASC, created_at ASC`, tenantID, userID, viewKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []savedviews.View{}
	for rows.Next() {
		v, err := scanView(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Service) Create(ctx context.Context, tenantID, userID string, in savedviews.CreateInput) (savedviews.View, error) {
	viewKey := strings.TrimSpace(in.View)
	name := strings.TrimSpace(in.Name)
	if viewKey == "" {
		return savedviews.View{}, apperr.Validation("view is required", apperr.FieldIssue{Field: "view", Issue: "required"})
	}
	if name == "" {
		return savedviews.View{}, apperr.Validation("name is required", apperr.FieldIssue{Field: "name", Issue: "required"})
	}
	if len(name) > 120 {
		return savedviews.View{}, apperr.Validation("name is too long", apperr.FieldIssue{Field: "name", Issue: "too_long"})
	}
	now := time.Now().UTC()
	v := savedviews.View{
		ID: ids.New("sv"), TenantID: tenantID, UserID: userID,
		View: viewKey, Name: name, Query: in.Query,
		Filters: normalizeFilters(in.Filters), HiddenColumns: normalizeColumns(in.HiddenColumns),
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO saved_list_views
			(id, tenant_id, user_id, view_key, name, query, filters, hidden_columns, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		v.ID, tenantID, userID, v.View, v.Name, v.Query,
		savedviews.FiltersJSON(v.Filters), savedviews.ColumnsJSON(v.HiddenColumns), now, now)
	if err != nil {
		return savedviews.View{}, err
	}
	return v, nil
}

func (s *Service) Patch(ctx context.Context, tenantID, userID, id string, in savedviews.PatchInput) (savedviews.View, error) {
	existing, err := s.get(ctx, tenantID, userID, id)
	if err != nil {
		return savedviews.View{}, err
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return savedviews.View{}, apperr.Validation("name is required", apperr.FieldIssue{Field: "name", Issue: "required"})
		}
		if len(name) > 120 {
			return savedviews.View{}, apperr.Validation("name is too long", apperr.FieldIssue{Field: "name", Issue: "too_long"})
		}
		existing.Name = name
	}
	if in.Query != nil {
		existing.Query = *in.Query
	}
	if in.Filters != nil {
		existing.Filters = normalizeFilters(*in.Filters)
	}
	if in.HiddenColumns != nil {
		existing.HiddenColumns = normalizeColumns(*in.HiddenColumns)
	}
	existing.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE saved_list_views
		SET name=$4, query=$5, filters=$6, hidden_columns=$7, updated_at=$8
		WHERE id=$1 AND tenant_id=$2 AND user_id=$3`,
		id, tenantID, userID, existing.Name, existing.Query,
		savedviews.FiltersJSON(existing.Filters), savedviews.ColumnsJSON(existing.HiddenColumns),
		existing.UpdatedAt)
	if err != nil {
		return savedviews.View{}, err
	}
	return existing, nil
}

func (s *Service) Delete(ctx context.Context, tenantID, userID, id string) error {
	tag, err := s.Pool.Exec(ctx, `
		DELETE FROM saved_list_views WHERE id=$1 AND tenant_id=$2 AND user_id=$3`,
		id, tenantID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("saved view")
	}
	return nil
}

func (s *Service) get(ctx context.Context, tenantID, userID, id string) (savedviews.View, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, user_id, view_key, name, query, filters, hidden_columns, created_at, updated_at
		FROM saved_list_views
		WHERE id=$1 AND tenant_id=$2 AND user_id=$3`, id, tenantID, userID)
	v, err := scanView(row)
	if err != nil {
		if err == pgx.ErrNoRows {
			return savedviews.View{}, apperr.NotFound("saved view")
		}
		return savedviews.View{}, err
	}
	return v, nil
}

type scannable interface {
	Scan(dest ...any) error
}

func scanView(row scannable) (savedviews.View, error) {
	var v savedviews.View
	var filters, cols []byte
	err := row.Scan(
		&v.ID, &v.TenantID, &v.UserID, &v.View, &v.Name, &v.Query,
		&filters, &cols, &v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		return savedviews.View{}, err
	}
	v.Filters = savedviews.ParseFilters(filters)
	v.HiddenColumns = savedviews.ParseColumns(cols)
	return v, nil
}

func normalizeFilters(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		out[k] = v
	}
	return out
}

func normalizeColumns(cols []string) []string {
	if cols == nil {
		return []string{}
	}
	out := make([]string, 0, len(cols))
	seen := map[string]bool{}
	for _, c := range cols {
		c = strings.TrimSpace(c)
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	return out
}
