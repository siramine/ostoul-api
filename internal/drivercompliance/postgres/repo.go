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
	"github.com/ostoul/ostoul-api/internal/drivercompliance"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type Service struct {
	Pool   *pgxpool.Pool
	Mailer drivercompliance.Mailer
	Log    *slog.Logger
}

func (s *Service) ensureDriver(ctx context.Context, tenantID, driverID string) error {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT 1 FROM drivers WHERE id=$1 AND tenant_id=$2`, driverID, tenantID).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("driver")
	}
	return err
}

func (s *Service) ListDocuments(ctx context.Context, tenantID, driverID string) ([]drivercompliance.Document, error) {
	if err := s.ensureDriver(ctx, tenantID, driverID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, driver_id, kind, label, expiry, storage_key, original_name, mime_type, size_bytes, notes, created_at
		FROM driver_documents WHERE tenant_id=$1 AND driver_id=$2 ORDER BY created_at DESC LIMIT 200`, tenantID, driverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]drivercompliance.Document, 0)
	for rows.Next() {
		var d drivercompliance.Document
		if err := rows.Scan(&d.ID, &d.TenantID, &d.DriverID, &d.Kind, &d.Label, &d.Expiry, &d.StorageKey,
			&d.OriginalName, &d.MimeType, &d.SizeBytes, &d.Notes, &d.CreatedAt); err != nil {
			return nil, err
		}
		if d.StorageKey != "" {
			d.DownloadURL = "/api/v1/drivers/" + driverID + "/documents/" + d.ID + "/download"
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) GetDocument(ctx context.Context, tenantID, driverID, id string) (drivercompliance.Document, error) {
	var d drivercompliance.Document
	err := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, driver_id, kind, label, expiry, storage_key, original_name, mime_type, size_bytes, notes, created_at
		FROM driver_documents WHERE id=$1 AND tenant_id=$2 AND driver_id=$3`, id, tenantID, driverID).
		Scan(&d.ID, &d.TenantID, &d.DriverID, &d.Kind, &d.Label, &d.Expiry, &d.StorageKey,
			&d.OriginalName, &d.MimeType, &d.SizeBytes, &d.Notes, &d.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return drivercompliance.Document{}, apperr.NotFound("document")
	}
	if err != nil {
		return drivercompliance.Document{}, err
	}
	if d.StorageKey != "" {
		d.DownloadURL = "/api/v1/drivers/" + driverID + "/documents/" + d.ID + "/download"
	}
	return d, nil
}

func (s *Service) CreateDocument(ctx context.Context, tenantID, driverID string, in drivercompliance.CreateDocumentInput) (drivercompliance.Document, error) {
	if err := s.ensureDriver(ctx, tenantID, driverID); err != nil {
		return drivercompliance.Document{}, err
	}
	label := strings.TrimSpace(in.Label)
	if label == "" {
		return drivercompliance.Document{}, apperr.Validation("label required")
	}
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		kind = "other"
	}
	now := time.Now().UTC()
	d := drivercompliance.Document{
		ID: ids.New("ddoc"), TenantID: tenantID, DriverID: driverID,
		Kind: kind, Label: label, Expiry: strings.TrimSpace(in.Expiry),
		StorageKey: strings.TrimSpace(in.StorageKey), OriginalName: strings.TrimSpace(in.OriginalName),
		MimeType: strings.TrimSpace(in.MimeType), SizeBytes: in.SizeBytes,
		Notes: strings.TrimSpace(in.Notes), CreatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO driver_documents (id, tenant_id, driver_id, kind, label, expiry, storage_key, original_name, mime_type, size_bytes, notes, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		d.ID, tenantID, driverID, d.Kind, d.Label, d.Expiry, d.StorageKey, d.OriginalName, d.MimeType, d.SizeBytes, d.Notes, now)
	if err != nil {
		return drivercompliance.Document{}, err
	}
	if d.StorageKey != "" {
		d.DownloadURL = "/api/v1/drivers/" + driverID + "/documents/" + d.ID + "/download"
	}
	return d, nil
}

func (s *Service) DeleteDocument(ctx context.Context, tenantID, driverID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM driver_documents WHERE id=$1 AND tenant_id=$2 AND driver_id=$3`, id, tenantID, driverID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("document")
	}
	return nil
}

func (s *Service) ListTraining(ctx context.Context, tenantID, driverID string) ([]drivercompliance.Training, error) {
	if err := s.ensureDriver(ctx, tenantID, driverID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, driver_id, course_name, provider, completed_at, expires_at, notes, created_at, updated_at
		FROM driver_training WHERE tenant_id=$1 AND driver_id=$2 ORDER BY completed_at DESC, created_at DESC LIMIT 200`, tenantID, driverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]drivercompliance.Training, 0)
	for rows.Next() {
		var t drivercompliance.Training
		if err := rows.Scan(&t.ID, &t.TenantID, &t.DriverID, &t.CourseName, &t.Provider, &t.CompletedAt, &t.ExpiresAt, &t.Notes, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) CreateTraining(ctx context.Context, tenantID, driverID string, in drivercompliance.CreateTrainingInput) (drivercompliance.Training, error) {
	if err := s.ensureDriver(ctx, tenantID, driverID); err != nil {
		return drivercompliance.Training{}, err
	}
	name := strings.TrimSpace(in.CourseName)
	if name == "" {
		return drivercompliance.Training{}, apperr.Validation("courseName required")
	}
	now := time.Now().UTC()
	t := drivercompliance.Training{
		ID: ids.New("dtrn"), TenantID: tenantID, DriverID: driverID,
		CourseName: name, Provider: strings.TrimSpace(in.Provider),
		CompletedAt: strings.TrimSpace(in.CompletedAt), ExpiresAt: strings.TrimSpace(in.ExpiresAt),
		Notes: strings.TrimSpace(in.Notes), CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO driver_training (id, tenant_id, driver_id, course_name, provider, completed_at, expires_at, notes, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		t.ID, tenantID, driverID, t.CourseName, t.Provider, t.CompletedAt, t.ExpiresAt, t.Notes, now, now)
	return t, err
}

func (s *Service) PatchTraining(ctx context.Context, tenantID, driverID, id string, in drivercompliance.PatchTrainingInput) (drivercompliance.Training, error) {
	cur, err := s.getTraining(ctx, tenantID, driverID, id)
	if err != nil {
		return drivercompliance.Training{}, err
	}
	if in.CourseName != nil {
		v := strings.TrimSpace(*in.CourseName)
		if v == "" {
			return drivercompliance.Training{}, apperr.Validation("courseName required")
		}
		cur.CourseName = v
	}
	if in.Provider != nil {
		cur.Provider = strings.TrimSpace(*in.Provider)
	}
	if in.CompletedAt != nil {
		cur.CompletedAt = strings.TrimSpace(*in.CompletedAt)
	}
	if in.ExpiresAt != nil {
		cur.ExpiresAt = strings.TrimSpace(*in.ExpiresAt)
	}
	if in.Notes != nil {
		cur.Notes = strings.TrimSpace(*in.Notes)
	}
	cur.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE driver_training SET course_name=$4, provider=$5, completed_at=$6, expires_at=$7, notes=$8, updated_at=$9
		WHERE id=$1 AND tenant_id=$2 AND driver_id=$3`,
		id, tenantID, driverID, cur.CourseName, cur.Provider, cur.CompletedAt, cur.ExpiresAt, cur.Notes, cur.UpdatedAt)
	return cur, err
}

func (s *Service) getTraining(ctx context.Context, tenantID, driverID, id string) (drivercompliance.Training, error) {
	var t drivercompliance.Training
	err := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, driver_id, course_name, provider, completed_at, expires_at, notes, created_at, updated_at
		FROM driver_training WHERE id=$1 AND tenant_id=$2 AND driver_id=$3`, id, tenantID, driverID).
		Scan(&t.ID, &t.TenantID, &t.DriverID, &t.CourseName, &t.Provider, &t.CompletedAt, &t.ExpiresAt, &t.Notes, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return drivercompliance.Training{}, apperr.NotFound("training")
	}
	return t, err
}

func (s *Service) DeleteTraining(ctx context.Context, tenantID, driverID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM driver_training WHERE id=$1 AND tenant_id=$2 AND driver_id=$3`, id, tenantID, driverID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("training")
	}
	return nil
}

func (s *Service) ListIncidents(ctx context.Context, tenantID, driverID string) ([]drivercompliance.Incident, error) {
	if err := s.ensureDriver(ctx, tenantID, driverID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, driver_id, occurred_at, severity, category, description, status, notes, created_at, updated_at
		FROM driver_incidents WHERE tenant_id=$1 AND driver_id=$2 ORDER BY occurred_at DESC, created_at DESC LIMIT 200`, tenantID, driverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]drivercompliance.Incident, 0)
	for rows.Next() {
		var i drivercompliance.Incident
		if err := rows.Scan(&i.ID, &i.TenantID, &i.DriverID, &i.OccurredAt, &i.Severity, &i.Category, &i.Description, &i.Status, &i.Notes, &i.CreatedAt, &i.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (s *Service) CreateIncident(ctx context.Context, tenantID, driverID string, in drivercompliance.CreateIncidentInput) (drivercompliance.Incident, error) {
	if err := s.ensureDriver(ctx, tenantID, driverID); err != nil {
		return drivercompliance.Incident{}, err
	}
	sev := strings.TrimSpace(in.Severity)
	if sev == "" {
		sev = "medium"
	}
	cat := strings.TrimSpace(in.Category)
	if cat == "" {
		cat = "other"
	}
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = drivercompliance.IncidentOpen
	}
	now := time.Now().UTC()
	i := drivercompliance.Incident{
		ID: ids.New("dinc"), TenantID: tenantID, DriverID: driverID,
		OccurredAt: strings.TrimSpace(in.OccurredAt), Severity: sev, Category: cat,
		Description: strings.TrimSpace(in.Description), Status: status,
		Notes: strings.TrimSpace(in.Notes), CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO driver_incidents (id, tenant_id, driver_id, occurred_at, severity, category, description, status, notes, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		i.ID, tenantID, driverID, i.OccurredAt, i.Severity, i.Category, i.Description, i.Status, i.Notes, now, now)
	return i, err
}

func (s *Service) PatchIncident(ctx context.Context, tenantID, driverID, id string, in drivercompliance.PatchIncidentInput) (drivercompliance.Incident, error) {
	cur, err := s.getIncident(ctx, tenantID, driverID, id)
	if err != nil {
		return drivercompliance.Incident{}, err
	}
	if in.OccurredAt != nil {
		cur.OccurredAt = strings.TrimSpace(*in.OccurredAt)
	}
	if in.Severity != nil {
		cur.Severity = strings.TrimSpace(*in.Severity)
	}
	if in.Category != nil {
		cur.Category = strings.TrimSpace(*in.Category)
	}
	if in.Description != nil {
		cur.Description = strings.TrimSpace(*in.Description)
	}
	if in.Status != nil {
		cur.Status = strings.TrimSpace(*in.Status)
	}
	if in.Notes != nil {
		cur.Notes = strings.TrimSpace(*in.Notes)
	}
	cur.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE driver_incidents SET occurred_at=$4, severity=$5, category=$6, description=$7, status=$8, notes=$9, updated_at=$10
		WHERE id=$1 AND tenant_id=$2 AND driver_id=$3`,
		id, tenantID, driverID, cur.OccurredAt, cur.Severity, cur.Category, cur.Description, cur.Status, cur.Notes, cur.UpdatedAt)
	return cur, err
}

func (s *Service) getIncident(ctx context.Context, tenantID, driverID, id string) (drivercompliance.Incident, error) {
	var i drivercompliance.Incident
	err := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, driver_id, occurred_at, severity, category, description, status, notes, created_at, updated_at
		FROM driver_incidents WHERE id=$1 AND tenant_id=$2 AND driver_id=$3`, id, tenantID, driverID).
		Scan(&i.ID, &i.TenantID, &i.DriverID, &i.OccurredAt, &i.Severity, &i.Category, &i.Description, &i.Status, &i.Notes, &i.CreatedAt, &i.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return drivercompliance.Incident{}, apperr.NotFound("incident")
	}
	return i, err
}

func (s *Service) DeleteIncident(ctx context.Context, tenantID, driverID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM driver_incidents WHERE id=$1 AND tenant_id=$2 AND driver_id=$3`, id, tenantID, driverID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("incident")
	}
	return nil
}

func (s *Service) GetReminderSettings(ctx context.Context, tenantID string) (drivercompliance.ReminderSettings, error) {
	var r drivercompliance.ReminderSettings
	err := s.Pool.QueryRow(ctx, `
		SELECT tenant_id, days_before, recipients, active, last_run_at, updated_at
		FROM driver_reminder_settings WHERE tenant_id=$1`, tenantID).
		Scan(&r.TenantID, &r.DaysBefore, &r.Recipients, &r.Active, &r.LastRunAt, &r.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return drivercompliance.ReminderSettings{
			TenantID: tenantID, DaysBefore: 30, Recipients: []string{}, Active: true, UpdatedAt: time.Now().UTC(),
		}, nil
	}
	if r.Recipients == nil {
		r.Recipients = []string{}
	}
	return r, err
}

func (s *Service) PatchReminderSettings(ctx context.Context, tenantID string, in drivercompliance.PatchReminderInput) (drivercompliance.ReminderSettings, error) {
	cur, err := s.GetReminderSettings(ctx, tenantID)
	if err != nil {
		return drivercompliance.ReminderSettings{}, err
	}
	if in.DaysBefore != nil {
		if *in.DaysBefore < 0 || *in.DaysBefore > 365 {
			return drivercompliance.ReminderSettings{}, apperr.Validation("daysBefore must be 0-365")
		}
		cur.DaysBefore = *in.DaysBefore
	}
	if in.Recipients != nil {
		cur.Recipients = *in.Recipients
	}
	if in.Active != nil {
		cur.Active = *in.Active
	}
	cur.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO driver_reminder_settings (tenant_id, days_before, recipients, active, last_run_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (tenant_id) DO UPDATE SET
			days_before=EXCLUDED.days_before, recipients=EXCLUDED.recipients,
			active=EXCLUDED.active, updated_at=EXCLUDED.updated_at`,
		tenantID, cur.DaysBefore, cur.Recipients, cur.Active, cur.LastRunAt, cur.UpdatedAt)
	return cur, err
}

func (s *Service) RunDueReminders(ctx context.Context) (int, error) {
	if s.Mailer == nil {
		return 0, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT tenant_id, days_before, recipients FROM driver_reminder_settings
		WHERE active=TRUE AND cardinality(recipients) > 0`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	sent := 0
	for rows.Next() {
		var tid string
		var days int
		var recipients []string
		if err := rows.Scan(&tid, &days, &recipients); err != nil {
			return sent, err
		}
		deadline := time.Now().UTC().AddDate(0, 0, days).Format("2006-01-02")
		var body strings.Builder
		body.WriteString("Driver documents / licences due soon:\n")
		n := 0

		licRows, err := s.Pool.Query(ctx, `
			SELECT id, name, license_expiry FROM drivers
			WHERE tenant_id=$1 AND license_expiry <> '' AND license_expiry <= $2
			  AND employment_status NOT IN ('terminated')
			ORDER BY license_expiry LIMIT 50`, tid, deadline)
		if err == nil {
			for licRows.Next() {
				var id, name, exp string
				if err := licRows.Scan(&id, &name, &exp); err != nil {
					continue
				}
				fmt.Fprintf(&body, "- Licence %s (%s) expires %s\n", name, id, exp)
				n++
			}
			licRows.Close()
		}

		docRows, err := s.Pool.Query(ctx, `
			SELECT d.id, dr.name, d.label, d.expiry
			FROM driver_documents d
			JOIN drivers dr ON dr.id=d.driver_id AND dr.tenant_id=d.tenant_id
			WHERE d.tenant_id=$1 AND d.expiry <> '' AND d.expiry <= $2
			ORDER BY d.expiry LIMIT 50`, tid, deadline)
		if err == nil {
			for docRows.Next() {
				var id, name, label, exp string
				if err := docRows.Scan(&id, &name, &label, &exp); err != nil {
					continue
				}
				fmt.Fprintf(&body, "- Doc %s for %s (%s) expires %s\n", label, name, id, exp)
				n++
			}
			docRows.Close()
		}

		trnRows, err := s.Pool.Query(ctx, `
			SELECT t.id, dr.name, t.course_name, t.expires_at
			FROM driver_training t
			JOIN drivers dr ON dr.id=t.driver_id AND dr.tenant_id=t.tenant_id
			WHERE t.tenant_id=$1 AND t.expires_at <> '' AND t.expires_at <= $2
			ORDER BY t.expires_at LIMIT 50`, tid, deadline)
		if err == nil {
			for trnRows.Next() {
				var id, name, course, exp string
				if err := trnRows.Scan(&id, &name, &course, &exp); err != nil {
					continue
				}
				fmt.Fprintf(&body, "- Training %s for %s (%s) expires %s\n", course, name, id, exp)
				n++
			}
			trnRows.Close()
		}

		if n == 0 {
			continue
		}
		for _, to := range recipients {
			to = strings.TrimSpace(to)
			if to == "" {
				continue
			}
			if err := s.Mailer.SendEmail(ctx, to, "Ostoul driver expiry reminders", body.String()); err != nil {
				if s.Log != nil {
					s.Log.Warn("driver reminder email failed", "to", to, "err", err)
				}
				continue
			}
			sent++
		}
		now := time.Now().UTC()
		_, _ = s.Pool.Exec(ctx, `UPDATE driver_reminder_settings SET last_run_at=$2 WHERE tenant_id=$1`, tid, now)
	}
	return sent, rows.Err()
}
