package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/gdpr"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// Store claims GDPR request rows.
type Store struct {
	Pool *pgxpool.Pool
}

func (s *Store) ClaimQueued(ctx context.Context, limit int) ([]gdpr.Request, error) {
	if limit <= 0 {
		limit = 5
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT id, tenant_id, type, subject, status, requested, due,
		       COALESCE(error,''), COALESCE(result_summary,''), processed_at
		FROM gdpr_requests
		WHERE status = 'queued'
		ORDER BY requested
		FOR UPDATE SKIP LOCKED
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []gdpr.Request
	var ids []string
	for rows.Next() {
		var g gdpr.Request
		var processed *time.Time
		if err := rows.Scan(&g.ID, &g.TenantID, &g.Type, &g.Subject, &g.Status, &g.Requested, &g.Due, &g.Error, &g.ResultSummary, &processed); err != nil {
			return nil, err
		}
		if processed != nil {
			g.ProcessedAt = processed.UTC().Format(time.RFC3339)
		}
		out = append(out, g)
		ids = append(ids, g.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx, `UPDATE gdpr_requests SET status='processing' WHERE id = ANY($1)`, ids); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Status = "processing"
	}
	return out, nil
}

func (s *Store) MarkCompleted(ctx context.Context, id, summary string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE gdpr_requests
		SET status='completed', result_summary=$2, error='', processed_at=now()
		WHERE id=$1`, id, summary)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("gdpr request")
	}
	return nil
}

func (s *Store) MarkHeld(ctx context.Context, id, errMsg string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE gdpr_requests
		SET status='held', error=$2, processed_at=now()
		WHERE id=$1`, id, errMsg)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("gdpr request")
	}
	return nil
}

// Processor performs skeleton export/erase against Postgres.
type Processor struct {
	Pool *pgxpool.Pool
}

func (p *Processor) Process(ctx context.Context, req gdpr.Request) (string, error) {
	switch strings.ToLower(strings.TrimSpace(req.Type)) {
	case "export", "":
		return p.exportSubject(ctx, req)
	case "deletion", "erase", "erasure":
		return p.eraseSubject(ctx, req)
	default:
		return "", fmt.Errorf("unknown gdpr type %q", req.Type)
	}
}

func (p *Processor) exportSubject(ctx context.Context, req gdpr.Request) (string, error) {
	kind, ref := splitSubject(req.Subject)
	switch kind {
	case "user":
		var email, name, status string
		err := p.Pool.QueryRow(ctx, `
			SELECT email, name, status FROM users WHERE email=$1 OR id=$1`, ref).
			Scan(&email, &name, &status)
		if err != nil {
			return "", fmt.Errorf("user subject not found: %s", ref)
		}
		return fmt.Sprintf("export user email=%s name=%s status=%s", email, name, status), nil
	case "driver":
		var name, phone, status string
		err := p.Pool.QueryRow(ctx, `
			SELECT COALESCE(name,''), COALESCE(phone,''), COALESCE(status,'')
			FROM drivers WHERE id=$1 AND tenant_id=$2`, ref, req.TenantID).
			Scan(&name, &phone, &status)
		if err != nil {
			// Drivers table may use different columns; fall back to id-only existence.
			var id string
			err2 := p.Pool.QueryRow(ctx, `SELECT id FROM drivers WHERE id=$1 AND tenant_id=$2`, ref, req.TenantID).Scan(&id)
			if err2 != nil {
				return "", fmt.Errorf("driver subject not found: %s", ref)
			}
			return fmt.Sprintf("export driver id=%s", id), nil
		}
		return fmt.Sprintf("export driver id=%s name=%s status=%s", ref, name, status), nil
	default:
		return fmt.Sprintf("export subject=%s (no structured matcher; recorded)", req.Subject), nil
	}
}

func (p *Processor) eraseSubject(ctx context.Context, req gdpr.Request) (string, error) {
	kind, ref := splitSubject(req.Subject)
	switch kind {
	case "user":
		tag, err := p.Pool.Exec(ctx, `
			UPDATE users
			SET name = 'erased',
			    email = 'erased_' || id || '@invalid.local',
			    password_hash = '',
			    status = 'erased'
			WHERE email=$1 OR id=$1`, ref)
		if err != nil {
			return "", err
		}
		if tag.RowsAffected() == 0 {
			return "", fmt.Errorf("user subject not found: %s", ref)
		}
		return fmt.Sprintf("erased user %s", ref), nil
	case "driver":
		tag, err := p.Pool.Exec(ctx, `
			UPDATE drivers
			SET name = 'erased', phone = '', status = 'erased'
			WHERE id=$1 AND tenant_id=$2`, ref, req.TenantID)
		if err != nil {
			return "", err
		}
		if tag.RowsAffected() == 0 {
			return "", fmt.Errorf("driver subject not found: %s", ref)
		}
		return fmt.Sprintf("erased driver %s", ref), nil
	default:
		return "", fmt.Errorf("unsupported erase subject %q (use user:… or driver:…)", req.Subject)
	}
}

func splitSubject(subject string) (kind, ref string) {
	s := strings.TrimSpace(subject)
	if i := strings.Index(s, ":"); i > 0 {
		return strings.ToLower(s[:i]), strings.TrimSpace(s[i+1:])
	}
	if strings.Contains(s, "@") {
		return "user", s
	}
	return "unknown", s
}
