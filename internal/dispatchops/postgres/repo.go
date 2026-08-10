package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/dispatchops"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type Service struct {
	Pool *pgxpool.Pool
	Jobs dispatchops.JobCreator
	Log  *slog.Logger
}

func (s *Service) CreateTemplate(ctx context.Context, tenantID string, in dispatchops.CreateTemplateInput) (dispatchops.Template, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return dispatchops.Template{}, apperr.Validation("name required")
	}
	priority := strings.TrimSpace(in.Priority)
	if priority == "" {
		priority = "Medium"
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	stops := in.Stops
	if stops == nil {
		stops = []dispatchops.TemplateStop{}
	}
	raw, _ := json.Marshal(stops)
	now := time.Now().UTC()
	t := dispatchops.Template{
		ID: ids.New("jtpl"), TenantID: tenantID, Name: name,
		CustomerName: strings.TrimSpace(in.CustomerName), Priority: priority,
		Notes: strings.TrimSpace(in.Notes), BranchID: strings.TrimSpace(in.BranchID),
		RequiredPayloadKg: in.RequiredPayloadKg, RequiredLicenseClass: strings.TrimSpace(in.RequiredLicenseClass),
		Stops: stops, Active: active, CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO job_templates (id, tenant_id, name, customer_name, priority, notes, branch_id,
			required_payload_kg, required_license_class, stops_json, active, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		t.ID, tenantID, t.Name, t.CustomerName, t.Priority, t.Notes, t.BranchID,
		t.RequiredPayloadKg, t.RequiredLicenseClass, raw, t.Active, now, now)
	return t, err
}

func (s *Service) scanTemplate(row pgx.Row) (dispatchops.Template, error) {
	var t dispatchops.Template
	var raw []byte
	err := row.Scan(&t.ID, &t.TenantID, &t.Name, &t.CustomerName, &t.Priority, &t.Notes, &t.BranchID,
		&t.RequiredPayloadKg, &t.RequiredLicenseClass, &raw, &t.Active, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return t, err
	}
	t.Stops = []dispatchops.TemplateStop{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &t.Stops)
	}
	return t, nil
}

func (s *Service) GetTemplate(ctx context.Context, tenantID, id string) (dispatchops.Template, error) {
	t, err := s.scanTemplate(s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, customer_name, priority, notes, branch_id,
			required_payload_kg, required_license_class, stops_json, active, created_at, updated_at
		FROM job_templates WHERE id=$1 AND tenant_id=$2`, id, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return dispatchops.Template{}, apperr.NotFound("template")
	}
	return t, err
}

func (s *Service) ListTemplates(ctx context.Context, tenantID string) ([]dispatchops.Template, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, name, customer_name, priority, notes, branch_id,
			required_payload_kg, required_license_class, stops_json, active, created_at, updated_at
		FROM job_templates WHERE tenant_id=$1 ORDER BY name LIMIT 200`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]dispatchops.Template, 0)
	for rows.Next() {
		t, err := s.scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) PatchTemplate(ctx context.Context, tenantID, id string, in dispatchops.PatchTemplateInput) (dispatchops.Template, error) {
	cur, err := s.GetTemplate(ctx, tenantID, id)
	if err != nil {
		return dispatchops.Template{}, err
	}
	if in.Name != nil {
		v := strings.TrimSpace(*in.Name)
		if v == "" {
			return dispatchops.Template{}, apperr.Validation("name required")
		}
		cur.Name = v
	}
	if in.CustomerName != nil {
		cur.CustomerName = strings.TrimSpace(*in.CustomerName)
	}
	if in.Priority != nil {
		cur.Priority = strings.TrimSpace(*in.Priority)
	}
	if in.Notes != nil {
		cur.Notes = strings.TrimSpace(*in.Notes)
	}
	if in.BranchID != nil {
		cur.BranchID = strings.TrimSpace(*in.BranchID)
	}
	if in.RequiredPayloadKg != nil {
		cur.RequiredPayloadKg = *in.RequiredPayloadKg
	}
	if in.RequiredLicenseClass != nil {
		cur.RequiredLicenseClass = strings.TrimSpace(*in.RequiredLicenseClass)
	}
	if in.Stops != nil {
		cur.Stops = *in.Stops
	}
	if in.Active != nil {
		cur.Active = *in.Active
	}
	cur.UpdatedAt = time.Now().UTC()
	raw, _ := json.Marshal(cur.Stops)
	_, err = s.Pool.Exec(ctx, `
		UPDATE job_templates SET name=$3, customer_name=$4, priority=$5, notes=$6, branch_id=$7,
			required_payload_kg=$8, required_license_class=$9, stops_json=$10, active=$11, updated_at=$12
		WHERE id=$1 AND tenant_id=$2`,
		id, tenantID, cur.Name, cur.CustomerName, cur.Priority, cur.Notes, cur.BranchID,
		cur.RequiredPayloadKg, cur.RequiredLicenseClass, raw, cur.Active, cur.UpdatedAt)
	return cur, err
}

func (s *Service) DeleteTemplate(ctx context.Context, tenantID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM job_templates WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("template")
	}
	return nil
}

func (s *Service) MaterializeTemplate(ctx context.Context, tenantID, templateID string, in dispatchops.MaterializeInput) (dispatch.Job, error) {
	if s.Jobs == nil {
		return dispatch.Job{}, apperr.Unavailable("dispatch unavailable")
	}
	t, err := s.GetTemplate(ctx, tenantID, templateID)
	if err != nil {
		return dispatch.Job{}, err
	}
	stops := make([]dispatch.StopInput, 0, len(t.Stops))
	for i, st := range t.Stops {
		seq := st.Seq
		if seq == 0 {
			seq = i
		}
		kind := st.Kind
		if kind == "" {
			kind = dispatch.StopDelivery
		}
		stops = append(stops, dispatch.StopInput{
			Seq: seq, Kind: kind, Address: st.Address, Lat: st.Lat, Lng: st.Lng, SiteID: st.SiteID,
		})
	}
	job, err := s.Jobs.CreateJob(ctx, tenantID, dispatch.CreateJobInput{
		Reference: in.Reference, CustomerName: t.CustomerName, Priority: t.Priority, Notes: t.Notes,
		VehicleID: in.VehicleID, DriverID: in.DriverID, BranchID: t.BranchID,
		ScheduledStart: in.ScheduledStart, ScheduledEnd: in.ScheduledEnd, CreatedBy: in.CreatedBy,
		Stops: stops,
		RequiredPayloadKg: t.RequiredPayloadKg, RequiredLicenseClass: t.RequiredLicenseClass,
		TemplateID: t.ID,
	})
	return job, err
}

func (s *Service) CreateSchedule(ctx context.Context, tenantID string, in dispatchops.CreateScheduleInput) (dispatchops.Schedule, error) {
	if strings.TrimSpace(in.TemplateID) == "" {
		return dispatchops.Schedule{}, apperr.Validation("templateId required")
	}
	if _, err := s.GetTemplate(ctx, tenantID, in.TemplateID); err != nil {
		return dispatchops.Schedule{}, err
	}
	days := in.IntervalDays
	if days <= 0 {
		days = 7
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	next := time.Now().UTC()
	if in.NextRunAt != nil {
		next = in.NextRunAt.UTC()
	}
	now := time.Now().UTC()
	sc := dispatchops.Schedule{
		ID: ids.New("jrsc"), TenantID: tenantID, TemplateID: in.TemplateID,
		Name: strings.TrimSpace(in.Name), IntervalDays: days, NextRunAt: next,
		Active: active, CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO job_recurring_schedules (id, tenant_id, template_id, name, interval_days, next_run_at, active, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		sc.ID, tenantID, sc.TemplateID, sc.Name, sc.IntervalDays, sc.NextRunAt, sc.Active, now, now)
	return sc, err
}

func (s *Service) ListSchedules(ctx context.Context, tenantID string) ([]dispatchops.Schedule, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, template_id, name, interval_days, next_run_at, active, last_run_at, created_at, updated_at
		FROM job_recurring_schedules WHERE tenant_id=$1 ORDER BY next_run_at LIMIT 200`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]dispatchops.Schedule, 0)
	for rows.Next() {
		var sc dispatchops.Schedule
		if err := rows.Scan(&sc.ID, &sc.TenantID, &sc.TemplateID, &sc.Name, &sc.IntervalDays, &sc.NextRunAt, &sc.Active, &sc.LastRunAt, &sc.CreatedAt, &sc.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

func (s *Service) PatchSchedule(ctx context.Context, tenantID, id string, in dispatchops.PatchScheduleInput) (dispatchops.Schedule, error) {
	var sc dispatchops.Schedule
	err := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, template_id, name, interval_days, next_run_at, active, last_run_at, created_at, updated_at
		FROM job_recurring_schedules WHERE id=$1 AND tenant_id=$2`, id, tenantID).
		Scan(&sc.ID, &sc.TenantID, &sc.TemplateID, &sc.Name, &sc.IntervalDays, &sc.NextRunAt, &sc.Active, &sc.LastRunAt, &sc.CreatedAt, &sc.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return dispatchops.Schedule{}, apperr.NotFound("schedule")
	}
	if err != nil {
		return dispatchops.Schedule{}, err
	}
	if in.Name != nil {
		sc.Name = strings.TrimSpace(*in.Name)
	}
	if in.IntervalDays != nil {
		if *in.IntervalDays <= 0 {
			return dispatchops.Schedule{}, apperr.Validation("intervalDays must be > 0")
		}
		sc.IntervalDays = *in.IntervalDays
	}
	if in.NextRunAt != nil {
		sc.NextRunAt = in.NextRunAt.UTC()
	}
	if in.Active != nil {
		sc.Active = *in.Active
	}
	sc.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE job_recurring_schedules SET name=$3, interval_days=$4, next_run_at=$5, active=$6, updated_at=$7
		WHERE id=$1 AND tenant_id=$2`,
		id, tenantID, sc.Name, sc.IntervalDays, sc.NextRunAt, sc.Active, sc.UpdatedAt)
	return sc, err
}

func (s *Service) DeleteSchedule(ctx context.Context, tenantID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM job_recurring_schedules WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("schedule")
	}
	return nil
}

func (s *Service) RunDueSchedules(ctx context.Context) (int, error) {
	if s.Jobs == nil {
		return 0, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, template_id, interval_days FROM job_recurring_schedules
		WHERE active=TRUE AND next_run_at <= now()
		ORDER BY next_run_at LIMIT 50`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var id, tid, templateID string
		var intervalDays int
		if err := rows.Scan(&id, &tid, &templateID, &intervalDays); err != nil {
			return n, err
		}
		_, err := s.MaterializeTemplate(ctx, tid, templateID, dispatchops.MaterializeInput{
			CreatedBy: "system:recurring",
		})
		if err != nil {
			if s.Log != nil {
				s.Log.Warn("recurring job materialize failed", "schedule", id, "err", err)
			}
			continue
		}
		now := time.Now().UTC()
		next := now.AddDate(0, 0, intervalDays)
		_, _ = s.Pool.Exec(ctx, `
			UPDATE job_recurring_schedules SET last_run_at=$2, next_run_at=$3, updated_at=$2 WHERE id=$1`,
			id, now, next)
		n++
	}
	return n, rows.Err()
}

func (s *Service) CreateFailureReason(ctx context.Context, tenantID string, in dispatchops.CreateFailureReasonInput) (dispatchops.FailureReason, error) {
	code := strings.TrimSpace(in.Code)
	label := strings.TrimSpace(in.Label)
	if code == "" || label == "" {
		return dispatchops.FailureReason{}, apperr.Validation("code and label required")
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	now := time.Now().UTC()
	f := dispatchops.FailureReason{
		ID: ids.New("jfr"), TenantID: tenantID, Code: code, Label: label, Active: active,
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO job_failure_reasons (id, tenant_id, code, label, active, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		f.ID, tenantID, f.Code, f.Label, f.Active, now, now)
	if err != nil && (strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "duplicate")) {
		return dispatchops.FailureReason{}, apperr.Conflict("failure reason code already exists")
	}
	return f, err
}

func (s *Service) ListFailureReasons(ctx context.Context, tenantID string) ([]dispatchops.FailureReason, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, code, label, active, created_at, updated_at
		FROM job_failure_reasons WHERE tenant_id=$1 ORDER BY label LIMIT 200`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]dispatchops.FailureReason, 0)
	for rows.Next() {
		var f dispatchops.FailureReason
		if err := rows.Scan(&f.ID, &f.TenantID, &f.Code, &f.Label, &f.Active, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Service) PatchFailureReason(ctx context.Context, tenantID, id string, in dispatchops.PatchFailureReasonInput) (dispatchops.FailureReason, error) {
	var f dispatchops.FailureReason
	err := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, code, label, active, created_at, updated_at
		FROM job_failure_reasons WHERE id=$1 AND tenant_id=$2`, id, tenantID).
		Scan(&f.ID, &f.TenantID, &f.Code, &f.Label, &f.Active, &f.CreatedAt, &f.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return dispatchops.FailureReason{}, apperr.NotFound("failure reason")
	}
	if err != nil {
		return dispatchops.FailureReason{}, err
	}
	if in.Code != nil {
		v := strings.TrimSpace(*in.Code)
		if v == "" {
			return dispatchops.FailureReason{}, apperr.Validation("code required")
		}
		f.Code = v
	}
	if in.Label != nil {
		v := strings.TrimSpace(*in.Label)
		if v == "" {
			return dispatchops.FailureReason{}, apperr.Validation("label required")
		}
		f.Label = v
	}
	if in.Active != nil {
		f.Active = *in.Active
	}
	f.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE job_failure_reasons SET code=$3, label=$4, active=$5, updated_at=$6 WHERE id=$1 AND tenant_id=$2`,
		id, tenantID, f.Code, f.Label, f.Active, f.UpdatedAt)
	if err != nil && (strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "duplicate")) {
		return dispatchops.FailureReason{}, apperr.Conflict("failure reason code already exists")
	}
	return f, err
}

func (s *Service) DeleteFailureReason(ctx context.Context, tenantID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM job_failure_reasons WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("failure reason")
	}
	return nil
}

func (s *Service) ValidateFailureReason(ctx context.Context, tenantID, code string) error {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil
	}
	var n int
	err := s.Pool.QueryRow(ctx, `
		SELECT 1 FROM job_failure_reasons WHERE tenant_id=$1 AND lower(code)=lower($2) AND active=TRUE`,
		tenantID, code).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.Validation("unknown failure reason code")
	}
	return err
}

func (s *Service) ImportJobsCSV(ctx context.Context, tenantID, actorID string, rows []map[string]string) (dispatchops.ImportResult, error) {
	if s.Jobs == nil {
		return dispatchops.ImportResult{}, apperr.Unavailable("dispatch unavailable")
	}
	res := dispatchops.ImportResult{Jobs: []dispatch.Job{}, Errors: []dispatchops.ImportRowError{}}
	for i, row := range rows {
		line := i + 2 // header is line 1
		stops := []dispatch.StopInput{}
		if addr := strings.TrimSpace(row["pickupAddress"]); addr != "" {
			lat, _ := strconv.ParseFloat(row["pickupLat"], 64)
			lng, _ := strconv.ParseFloat(row["pickupLng"], 64)
			stops = append(stops, dispatch.StopInput{Kind: dispatch.StopPickup, Address: addr, Lat: lat, Lng: lng})
		}
		if addr := strings.TrimSpace(row["deliveryAddress"]); addr != "" {
			lat, _ := strconv.ParseFloat(row["deliveryLat"], 64)
			lng, _ := strconv.ParseFloat(row["deliveryLng"], 64)
			stops = append(stops, dispatch.StopInput{Kind: dispatch.StopDelivery, Address: addr, Lat: lat, Lng: lng})
		}
		var start *time.Time
		if v := strings.TrimSpace(row["scheduledStart"]); v != "" {
			if t, err := time.Parse(time.RFC3339, v); err == nil {
				start = &t
			} else if t, err := time.Parse("2006-01-02", v); err == nil {
				start = &t
			}
		}
		payload, _ := strconv.ParseFloat(strings.TrimSpace(row["requiredPayloadKg"]), 64)
		job, err := s.Jobs.CreateJob(ctx, tenantID, dispatch.CreateJobInput{
			Reference: strings.TrimSpace(row["reference"]),
			CustomerName: strings.TrimSpace(row["customerName"]),
			Priority: strings.TrimSpace(row["priority"]),
			Notes: strings.TrimSpace(row["notes"]),
			BranchID: strings.TrimSpace(row["branchId"]),
			ScheduledStart: start,
			CreatedBy: actorID,
			Stops: stops,
			RequiredPayloadKg: payload,
			RequiredLicenseClass: strings.TrimSpace(row["requiredLicenseClass"]),
		})
		if err != nil {
			res.Failed++
			res.Errors = append(res.Errors, dispatchops.ImportRowError{Line: line, Message: err.Error()})
			continue
		}
		res.Created++
		res.Jobs = append(res.Jobs, job)
	}
	return res, nil
}

// CSVHeaders is the supported jobs import header row.
func CSVHeaders() []string {
	return []string{
		"reference", "customerName", "priority", "notes",
		"pickupAddress", "pickupLat", "pickupLng",
		"deliveryAddress", "deliveryLat", "deliveryLng",
		"scheduledStart", "requiredPayloadKg", "requiredLicenseClass", "branchId",
	}
}
