package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/support"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type Service struct {
	Pool   *pgxpool.Pool
	Mailer support.Mailer
	// NotifyTo is optional recipient for create/resolve emails.
	NotifyTo string
}

func (s *Service) CreateTicket(ctx context.Context, tenantID, actorID string, in support.CreateTicketInput) (support.Ticket, error) {
	subject := strings.TrimSpace(in.Subject)
	if subject == "" {
		return support.Ticket{}, apperr.Validation("subject required", apperr.FieldIssue{Field: "subject", Issue: "required"})
	}
	severity := strings.TrimSpace(in.Severity)
	if severity == "" {
		severity = support.SeverityMedium
	}
	vehicleID := strings.TrimSpace(in.VehicleID)
	deviceID := strings.TrimSpace(in.DeviceID)
	if vehicleID != "" {
		if err := s.requireVehicle(ctx, tenantID, vehicleID); err != nil {
			return support.Ticket{}, err
		}
	}
	if deviceID != "" {
		if err := s.requireDevice(ctx, tenantID, deviceID); err != nil {
			return support.Ticket{}, err
		}
	}
	now := time.Now().UTC()
	var sla *time.Time
	if in.SLADueAt != nil && !in.SLADueAt.IsZero() {
		t := in.SLADueAt.UTC()
		sla = &t
	} else {
		t := support.DefaultSLADue(severity, now)
		sla = &t
	}
	t := support.Ticket{
		ID: ids.New("tkt"), TenantID: tenantID, Subject: subject,
		Description: strings.TrimSpace(in.Description), Severity: severity, Status: support.StatusOpen,
		AssigneeUserID: strings.TrimSpace(in.AssigneeUserID), VehicleID: vehicleID, DeviceID: deviceID,
		SLADueAt: sla, CreatedBy: actorID, CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO support_tickets (
			id, tenant_id, subject, description, severity, status, assignee_user_id,
			vehicle_id, device_id, sla_due_at, created_by, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),NULLIF($9,''),$10,$11,$12,$13)`,
		t.ID, tenantID, t.Subject, t.Description, t.Severity, t.Status, t.AssigneeUserID,
		vehicleID, deviceID, sla, actorID, now, now,
	)
	if err != nil {
		return support.Ticket{}, err
	}
	s.notify(ctx, "Support ticket created", fmt.Sprintf("Ticket %s: %s (%s)", t.ID, t.Subject, t.Severity))
	return t, nil
}

func (s *Service) GetTicket(ctx context.Context, tenantID, id string) (support.Ticket, error) {
	return s.loadTicket(ctx, tenantID, id)
}

func (s *Service) ListTickets(ctx context.Context, tenantID string, f support.ListFilter) ([]support.Ticket, error) {
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	q := `SELECT id, tenant_id, subject, description, severity, status, assignee_user_id,
		COALESCE(vehicle_id,''), COALESCE(device_id,''), sla_due_at, resolved_at, created_by, created_at, updated_at
		FROM support_tickets WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if f.Status != "" {
		q += fmt.Sprintf(` AND status=$%d`, n)
		args = append(args, f.Status)
		n++
	}
	if f.Severity != "" {
		q += fmt.Sprintf(` AND severity=$%d`, n)
		args = append(args, f.Severity)
		n++
	}
	if f.VehicleID != "" {
		q += fmt.Sprintf(` AND vehicle_id=$%d`, n)
		args = append(args, f.VehicleID)
		n++
	}
	if f.OpenOnly {
		q += ` AND status IN ('open', 'in_progress', 'waiting')`
	}
	q += fmt.Sprintf(` ORDER BY created_at DESC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]support.Ticket, 0)
	for rows.Next() {
		t, err := scanTicket(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) PatchTicket(ctx context.Context, tenantID, id string, in support.PatchTicketInput) (support.Ticket, error) {
	t, err := s.loadTicket(ctx, tenantID, id)
	if err != nil {
		return support.Ticket{}, err
	}
	if t.Status == support.StatusClosed {
		return support.Ticket{}, apperr.Validation("closed tickets cannot be patched")
	}
	if in.Subject != nil {
		sub := strings.TrimSpace(*in.Subject)
		if sub == "" {
			return support.Ticket{}, apperr.Validation("subject required")
		}
		t.Subject = sub
	}
	if in.Description != nil {
		t.Description = strings.TrimSpace(*in.Description)
	}
	if in.Severity != nil {
		t.Severity = strings.TrimSpace(*in.Severity)
	}
	if in.Status != nil {
		t.Status = strings.TrimSpace(*in.Status)
	}
	if in.AssigneeUserID != nil {
		t.AssigneeUserID = strings.TrimSpace(*in.AssigneeUserID)
	}
	if in.VehicleID != nil {
		vid := strings.TrimSpace(*in.VehicleID)
		if vid != "" {
			if err := s.requireVehicle(ctx, tenantID, vid); err != nil {
				return support.Ticket{}, err
			}
		}
		t.VehicleID = vid
	}
	if in.DeviceID != nil {
		did := strings.TrimSpace(*in.DeviceID)
		if did != "" {
			if err := s.requireDevice(ctx, tenantID, did); err != nil {
				return support.Ticket{}, err
			}
		}
		t.DeviceID = did
	}
	t.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE support_tickets SET subject=$1, description=$2, severity=$3, status=$4, assignee_user_id=$5,
			vehicle_id=NULLIF($6,''), device_id=NULLIF($7,''), updated_at=$8
		WHERE id=$9 AND tenant_id=$10`,
		t.Subject, t.Description, t.Severity, t.Status, t.AssigneeUserID, t.VehicleID, t.DeviceID, t.UpdatedAt, id, tenantID,
	)
	return t, err
}

func (s *Service) ResolveTicket(ctx context.Context, tenantID, id string) (support.Ticket, error) {
	t, err := s.loadTicket(ctx, tenantID, id)
	if err != nil {
		return support.Ticket{}, err
	}
	if t.Status == support.StatusClosed || t.Status == support.StatusResolved {
		return t, nil
	}
	now := time.Now().UTC()
	t.Status = support.StatusResolved
	t.ResolvedAt = &now
	t.UpdatedAt = now
	_, err = s.Pool.Exec(ctx, `
		UPDATE support_tickets SET status=$1, resolved_at=$2, updated_at=$3 WHERE id=$4 AND tenant_id=$5`,
		t.Status, now, now, id, tenantID,
	)
	if err != nil {
		return support.Ticket{}, err
	}
	s.notify(ctx, "Support ticket resolved", fmt.Sprintf("Ticket %s resolved: %s", t.ID, t.Subject))
	return t, nil
}

func (s *Service) CloseTicket(ctx context.Context, tenantID, id string) (support.Ticket, error) {
	t, err := s.loadTicket(ctx, tenantID, id)
	if err != nil {
		return support.Ticket{}, err
	}
	if t.Status == support.StatusClosed {
		return t, nil
	}
	now := time.Now().UTC()
	t.Status = support.StatusClosed
	t.UpdatedAt = now
	if t.ResolvedAt == nil {
		t.ResolvedAt = &now
	}
	_, err = s.Pool.Exec(ctx, `
		UPDATE support_tickets SET status=$1, resolved_at=COALESCE(resolved_at,$2), updated_at=$3 WHERE id=$4 AND tenant_id=$5`,
		t.Status, now, now, id, tenantID,
	)
	return t, err
}

func (s *Service) ListNotes(ctx context.Context, tenantID, ticketID string) ([]support.Note, error) {
	if _, err := s.loadTicket(ctx, tenantID, ticketID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, ticket_id, author_user_id, body, internal, created_at
		FROM support_ticket_notes WHERE tenant_id=$1 AND ticket_id=$2 ORDER BY created_at`, tenantID, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]support.Note, 0)
	for rows.Next() {
		var n support.Note
		if err := rows.Scan(&n.ID, &n.TenantID, &n.TicketID, &n.AuthorUserID, &n.Body, &n.Internal, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Service) AddNote(ctx context.Context, tenantID, ticketID, actorID string, in support.AddNoteInput) (support.Note, error) {
	if _, err := s.loadTicket(ctx, tenantID, ticketID); err != nil {
		return support.Note{}, err
	}
	body := strings.TrimSpace(in.Body)
	if body == "" {
		return support.Note{}, apperr.Validation("body required", apperr.FieldIssue{Field: "body", Issue: "required"})
	}
	internal := true
	if in.Internal != nil {
		internal = *in.Internal
	}
	now := time.Now().UTC()
	n := support.Note{
		ID: ids.New("tkn"), TenantID: tenantID, TicketID: ticketID,
		AuthorUserID: actorID, Body: body, Internal: internal, CreatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO support_ticket_notes (id, tenant_id, ticket_id, author_user_id, body, internal, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		n.ID, tenantID, ticketID, actorID, body, internal, now,
	)
	return n, err
}

func (s *Service) loadTicket(ctx context.Context, tenantID, id string) (support.Ticket, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, subject, description, severity, status, assignee_user_id,
		COALESCE(vehicle_id,''), COALESCE(device_id,''), sla_due_at, resolved_at, created_by, created_at, updated_at
		FROM support_tickets WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	t, err := scanTicket(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return support.Ticket{}, apperr.NotFound("ticket")
	}
	return t, err
}

type scannable interface{ Scan(dest ...any) error }

func scanTicket(row scannable) (support.Ticket, error) {
	var t support.Ticket
	err := row.Scan(&t.ID, &t.TenantID, &t.Subject, &t.Description, &t.Severity, &t.Status, &t.AssigneeUserID,
		&t.VehicleID, &t.DeviceID, &t.SLADueAt, &t.ResolvedAt, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt)
	return t, err
}

func (s *Service) requireVehicle(ctx context.Context, tenantID, id string) error {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT 1 FROM vehicles WHERE id=$1 AND tenant_id=$2`, id, tenantID).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("vehicle")
	}
	return err
}

func (s *Service) requireDevice(ctx context.Context, tenantID, id string) error {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT 1 FROM devices WHERE id=$1 AND tenant_id=$2`, id, tenantID).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("device")
	}
	return err
}

func (s *Service) notify(ctx context.Context, subject, body string) {
	if s.Mailer == nil || strings.TrimSpace(s.NotifyTo) == "" {
		return
	}
	if err := s.Mailer.SendEmail(ctx, s.NotifyTo, subject, body); err != nil {
		slog.Warn("support email notify failed", "err", err)
	}
}
