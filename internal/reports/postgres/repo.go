package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/i18n"
	"github.com/ostoul/ostoul-api/internal/reports"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// HTMLMailer sends HTML email.
type HTMLMailer interface {
	SendHTML(ctx context.Context, to, subject, html string) error
}

// Service stores schedules and generates executive reports.
type Service struct {
	Pool   *pgxpool.Pool
	Mailer HTMLMailer
}

func (s *Service) CreateSchedule(ctx context.Context, tenantID, actor string, in reports.CreateScheduleInput) (reports.Schedule, error) {
	in = normalizeSchedule(in)
	if len(in.Recipients) == 0 {
		return reports.Schedule{}, apperr.Validation("recipients required", apperr.FieldIssue{Field: "recipients", Issue: "required"})
	}
	now := time.Now().UTC()
	sch := reports.Schedule{
		ID:         ids.New("rsch"),
		TenantID:   tenantID,
		Name:       in.Name,
		Cadence:    in.Cadence,
		Timezone:   in.Timezone,
		DayOfWeek:  in.DayOfWeek,
		HourLocal:  in.HourLocal,
		Locale:     in.Locale,
		Recipients: in.Recipients,
		IncludePDF: in.IncludePDF,
		Active:     true,
		CreatedBy:  actor,
		CreatedAt:  now,
		NextRunAt:  nextRunAt(in, now),
	}
	raw, _ := json.Marshal(sch.Recipients)
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO report_schedules (
			id, tenant_id, name, cadence, timezone, day_of_week, hour_local, locale,
			recipients, include_pdf, active, created_by, created_at, next_run_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,true,$11,$12,$13)`,
		sch.ID, tenantID, sch.Name, sch.Cadence, sch.Timezone, sch.DayOfWeek, sch.HourLocal, sch.Locale,
		raw, sch.IncludePDF, actor, now, sch.NextRunAt,
	)
	if err != nil {
		return reports.Schedule{}, err
	}
	return sch, nil
}

func (s *Service) ListSchedules(ctx context.Context, tenantID string) ([]reports.Schedule, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, name, cadence, timezone, day_of_week, hour_local, locale,
		       recipients, include_pdf, active, created_by, created_at, last_run_at, next_run_at
		FROM report_schedules WHERE tenant_id=$1 ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]reports.Schedule, 0)
	for rows.Next() {
		sch, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sch)
	}
	return out, rows.Err()
}

func (s *Service) DeleteSchedule(ctx context.Context, tenantID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM report_schedules WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("report schedule")
	}
	return nil
}

func (s *Service) ListRuns(ctx context.Context, tenantID string, limit int) ([]reports.Run, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, schedule_id, tenant_id, status, period_start, period_end, subject, error, started_at, finished_at, created_at
		FROM report_runs WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]reports.Run, 0)
	for rows.Next() {
		var r reports.Run
		if err := rows.Scan(&r.ID, &r.ScheduleID, &r.TenantID, &r.Status, &r.PeriodStart, &r.PeriodEnd,
			&r.Subject, &r.Error, &r.StartedAt, &r.FinishedAt, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) GetRunHTML(ctx context.Context, tenantID, runID string) (string, string, error) {
	var subject, html string
	err := s.Pool.QueryRow(ctx, `
		SELECT subject, html_body FROM report_runs WHERE id=$1 AND tenant_id=$2`, runID, tenantID).
		Scan(&subject, &html)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", apperr.NotFound("report run")
	}
	return subject, html, err
}

// Preview renders an executive snapshot without creating a run or sending mail.
// cadence daily uses a 24h window; otherwise weekly (7d).
func (s *Service) Preview(ctx context.Context, tenantID, locale, cadence string) (string, string, error) {
	if locale != "fr" && locale != "ar" {
		locale = "en"
	}
	end := time.Now().UTC()
	start := end.Add(-7 * 24 * time.Hour)
	if cadence == reports.CadenceDaily {
		start = end.Add(-24 * time.Hour)
	}
	snap, err := s.buildSnapshot(ctx, tenantID, start, end)
	if err != nil {
		return "", "", err
	}
	subject, htmlBody := renderExecutive(locale, snap)
	return subject, htmlBody, nil
}

func (s *Service) RunNow(ctx context.Context, tenantID, scheduleID string) (reports.Run, error) {
	sch, err := s.getSchedule(ctx, tenantID, scheduleID)
	if err != nil {
		return reports.Run{}, err
	}
	return s.execute(ctx, sch, time.Now().UTC())
}

func (s *Service) RunDue(ctx context.Context, now time.Time) (int, error) {
	due, err := s.claimDue(ctx, now, 20)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range due {
		sch, err := s.getSchedule(ctx, p.tid, p.id)
		if err != nil {
			_ = s.releaseClaim(ctx, p.id, now)
			continue
		}
		if _, err := s.execute(ctx, sch, now); err != nil {
			_ = s.releaseClaim(ctx, p.id, now)
			continue
		}
		n++
	}
	return n, nil
}

type scheduleRef struct{ id, tid string }

// claimDue locks due schedules and pushes next_run_at forward so overlapping tickers skip them.
func (s *Service) claimDue(ctx context.Context, now time.Time, limit int) ([]scheduleRef, error) {
	if limit <= 0 {
		limit = 20
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	leaseUntil := now.UTC().Add(30 * time.Minute)
	rows, err := tx.Query(ctx, `
		WITH due AS (
			SELECT id FROM report_schedules
			WHERE active AND next_run_at <= $1
			ORDER BY next_run_at ASC
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		)
		UPDATE report_schedules s
		SET next_run_at = $3
		FROM due
		WHERE s.id = due.id
		RETURNING s.id, s.tenant_id`, now.UTC(), limit, leaseUntil)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var due []scheduleRef
	for rows.Next() {
		var p scheduleRef
		if err := rows.Scan(&p.id, &p.tid); err != nil {
			return nil, err
		}
		due = append(due, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return due, nil
}

func (s *Service) releaseClaim(ctx context.Context, scheduleID string, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE report_schedules SET next_run_at = $2 WHERE id = $1`, scheduleID, now.UTC())
	return err
}

func (s *Service) execute(ctx context.Context, sch reports.Schedule, now time.Time) (reports.Run, error) {
	periodEnd := now.UTC()
	periodStart := periodEnd.Add(-7 * 24 * time.Hour)
	if sch.Cadence == reports.CadenceDaily {
		periodStart = periodEnd.Add(-24 * time.Hour)
	}
	run := reports.Run{
		ID:          ids.New("rrun"),
		ScheduleID:  sch.ID,
		TenantID:    sch.TenantID,
		Status:      reports.StatusRunning,
		PeriodStart: &periodStart,
		PeriodEnd:   &periodEnd,
		CreatedAt:   now,
		StartedAt:   &now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO report_runs (id, schedule_id, tenant_id, status, period_start, period_end, started_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		run.ID, run.ScheduleID, run.TenantID, run.Status, periodStart, periodEnd, now, now)
	if err != nil {
		return reports.Run{}, err
	}

	if s.Mailer == nil {
		_ = s.failRun(ctx, run.ID, "smtp_not_configured")
		return reports.Run{}, errors.New("smtp_not_configured")
	}

	snap, err := s.buildSnapshot(ctx, sch.TenantID, periodStart, periodEnd)
	if err != nil {
		_ = s.failRun(ctx, run.ID, err.Error())
		return reports.Run{}, err
	}

	byLocale := map[string]struct {
		subject string
		html    string
	}{}
	subject, htmlBody := renderExecutive(sch.Locale, snap)
	byLocale[sch.Locale] = struct {
		subject string
		html    string
	}{subject, htmlBody}
	run.Subject = subject

	sent := 0
	for _, rcpt := range sch.Recipients {
		email := strings.TrimSpace(rcpt.Email)
		if email == "" {
			continue
		}
		loc := rcpt.EffectiveLocale(sch.Locale)
		rendered, ok := byLocale[loc]
		if !ok {
			subj, body := renderExecutive(loc, snap)
			rendered = struct {
				subject string
				html    string
			}{subj, body}
			byLocale[loc] = rendered
		}
		if err := s.Mailer.SendHTML(ctx, email, rendered.subject, rendered.html); err != nil {
			_ = s.failRun(ctx, run.ID, err.Error())
			return reports.Run{}, err
		}
		sent++
	}
	if sent == 0 {
		_ = s.failRun(ctx, run.ID, "no_recipients_sent")
		return reports.Run{}, errors.New("no_recipients_sent")
	}

	finished := time.Now().UTC()
	next := nextRunAt(reports.CreateScheduleInput{
		Cadence: sch.Cadence, Timezone: sch.Timezone, DayOfWeek: sch.DayOfWeek, HourLocal: sch.HourLocal,
	}, finished)
	_, err = s.Pool.Exec(ctx, `
		UPDATE report_runs SET status=$2, subject=$3, html_body=$4, finished_at=$5, error=''
		WHERE id=$1`, run.ID, reports.StatusReady, subject, htmlBody, finished)
	if err != nil {
		return reports.Run{}, err
	}
	_, _ = s.Pool.Exec(ctx, `
		UPDATE report_schedules SET last_run_at=$2, next_run_at=$3 WHERE id=$1`, sch.ID, finished, next)
	run.Status = reports.StatusReady
	run.FinishedAt = &finished
	return run, nil
}

func (s *Service) failRun(ctx context.Context, id, msg string) error {
	finished := time.Now().UTC()
	_, err := s.Pool.Exec(ctx, `
		UPDATE report_runs SET status=$2, error=$3, finished_at=$4 WHERE id=$1`,
		id, reports.StatusFailed, msg, finished)
	return err
}

func (s *Service) buildSnapshot(ctx context.Context, tenantID string, from, to time.Time) (reports.Snapshot, error) {
	var snap reports.Snapshot
	snap.PeriodStart = from
	snap.PeriodEnd = to
	_ = s.Pool.QueryRow(ctx, `
		SELECT name, COALESCE(report_header,''), COALESCE(report_footer,''), COALESCE(logo_storage_key,'')
		FROM tenants WHERE id=$1`, tenantID).
		Scan(&snap.TenantName, &snap.ReportHeader, &snap.ReportFooter, &snap.LogoURL)
	if snap.LogoURL != "" {
		// Marker for render: non-empty means “has logo”; HTML uses cid/relative note.
		snap.LogoURL = "logo"
	}
	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(sum(distance_km),0) FROM analytics_distance_day
		WHERE tenant_id=$1 AND day >= $2::date AND day < $3::date`, tenantID, from, to).Scan(&snap.DistanceKm)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM vehicles WHERE tenant_id=$1`, tenantID).Scan(&snap.ActiveVehicles)
	_ = s.Pool.QueryRow(ctx, `
		SELECT count(*) FROM vehicle_current_state
		WHERE tenant_id=$1 AND (
			presence IN ('offline','stale')
			OR (presence='online' AND updated_at + stale_after < now())
		)`, tenantID).Scan(&snap.StaleOrOffline)
	snap.InactiveVehicles = snap.StaleOrOffline
	_ = s.Pool.QueryRow(ctx, `
		SELECT count(*) FROM jobs WHERE tenant_id=$1 AND status='completed'
		  AND updated_at >= $2 AND updated_at < $3`, tenantID, from, to).Scan(&snap.CompletedJobs)
	_ = s.Pool.QueryRow(ctx, `
		SELECT count(*) FROM job_stops
		WHERE tenant_id=$1 AND window_end IS NOT NULL AND window_end < $3
		  AND status NOT IN ('completed','skipped')
		  AND window_end >= $2`, tenantID, from, to).Scan(&snap.LateJobs)
	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(sum(liters),0), COALESCE(sum(cost_mad),0) FROM fuel_logs
		WHERE tenant_id=$1 AND logged_at >= $2 AND logged_at < $3`, tenantID, from, to).
		Scan(&snap.FuelLiters, &snap.FuelCostMAD)
	_ = s.Pool.QueryRow(ctx, `
		SELECT count(*) FROM work_orders
		WHERE tenant_id=$1 AND status IN ('open','scheduled','in_progress')`, tenantID).Scan(&snap.MaintenanceDue)
	_ = s.Pool.QueryRow(ctx, `
		SELECT count(*) FROM alerts WHERE tenant_id=$1 AND status='active'`, tenantID).Scan(&snap.OpenAlerts)

	if snap.StaleOrOffline > 0 {
		snap.ActionSummary = append(snap.ActionSummary, fmt.Sprintf("%d vehicles are stale or offline", snap.StaleOrOffline))
	}
	if snap.LateJobs > 0 {
		snap.ActionSummary = append(snap.ActionSummary, fmt.Sprintf("%d late stops need attention", snap.LateJobs))
	}
	if snap.MaintenanceDue > 0 {
		snap.ActionSummary = append(snap.ActionSummary, fmt.Sprintf("%d open maintenance work orders", snap.MaintenanceDue))
	}
	if len(snap.ActionSummary) == 0 {
		snap.ActionSummary = append(snap.ActionSummary, "No critical actions — fleet looks healthy")
	}
	return snap, nil
}

func (s *Service) getSchedule(ctx context.Context, tenantID, id string) (reports.Schedule, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, cadence, timezone, day_of_week, hour_local, locale,
		       recipients, include_pdf, active, created_by, created_at, last_run_at, next_run_at
		FROM report_schedules WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	sch, err := scanSchedule(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return reports.Schedule{}, apperr.NotFound("report schedule")
	}
	return sch, err
}

type scanner interface{ Scan(dest ...any) error }

func scanSchedule(row scanner) (reports.Schedule, error) {
	var sch reports.Schedule
	var raw []byte
	err := row.Scan(
		&sch.ID, &sch.TenantID, &sch.Name, &sch.Cadence, &sch.Timezone, &sch.DayOfWeek, &sch.HourLocal, &sch.Locale,
		&raw, &sch.IncludePDF, &sch.Active, &sch.CreatedBy, &sch.CreatedAt, &sch.LastRunAt, &sch.NextRunAt,
	)
	if err != nil {
		return reports.Schedule{}, err
	}
	sch.Recipients = reports.ParseRecipientsJSON(raw)
	return sch, nil
}

func normalizeSchedule(in reports.CreateScheduleInput) reports.CreateScheduleInput {
	if in.Cadence != reports.CadenceDaily {
		in.Cadence = reports.CadenceWeekly
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		if in.Cadence == reports.CadenceDaily {
			in.Name = "Executive daily report"
		} else {
			in.Name = "Executive weekly report"
		}
	}
	if strings.TrimSpace(in.Timezone) == "" {
		in.Timezone = "Africa/Casablanca"
	}
	if in.HourLocal < 0 || in.HourLocal > 23 {
		in.HourLocal = 8
	}
	if in.DayOfWeek < 0 || in.DayOfWeek > 6 {
		in.DayOfWeek = 1
	}
	if in.Locale != "fr" && in.Locale != "ar" {
		in.Locale = "en"
	}
	cleaned := make(reports.RecipientList, 0, len(in.Recipients))
	for _, r := range in.Recipients {
		email := strings.TrimSpace(r.Email)
		if email == "" {
			continue
		}
		loc := strings.ToLower(strings.TrimSpace(r.Locale))
		if loc != "en" && loc != "fr" && loc != "ar" {
			loc = ""
		}
		includePDF := r.IncludePDF
		if !includePDF {
			includePDF = in.IncludePDF
		}
		cleaned = append(cleaned, reports.Recipient{
			Email:      email,
			Locale:     loc,
			IncludePDF: includePDF,
		})
	}
	in.Recipients = cleaned
	return in
}

func nextRunAt(in reports.CreateScheduleInput, from time.Time) time.Time {
	loc, err := time.LoadLocation(in.Timezone)
	if err != nil {
		loc = time.UTC
	}
	local := from.In(loc)
	candidate := time.Date(local.Year(), local.Month(), local.Day(), in.HourLocal, 0, 0, 0, loc)
	if !candidate.After(local) {
		candidate = candidate.Add(24 * time.Hour)
	}
	if in.Cadence == reports.CadenceWeekly {
		for int(candidate.Weekday()) != in.DayOfWeek {
			candidate = candidate.Add(24 * time.Hour)
		}
	}
	return candidate.UTC()
}

func renderExecutive(locale string, snap reports.Snapshot) (subject, body string) {
	name := html.EscapeString(snap.TenantName)
	periodStart := snap.PeriodStart.Format("2006-01-02")
	periodEnd := snap.PeriodEnd.Format("2006-01-02")
	actions := actionList(i18n.LocalizeReportActions(locale, snap.ActionSummary))
	brandHead := brandingHeaderHTML(snap)
	brandFoot := brandingFooterHTML(snap, locale)
	switch locale {
	case "fr":
		subject = fmt.Sprintf("Rapport opérationnel — %s", snap.TenantName)
		body = fmt.Sprintf(`<!DOCTYPE html><html lang="fr"><body style="font-family:sans-serif;color:#222">
%s
<h1>%s</h1>
<p>Période : %s → %s</p>
<ul>
<li>Distance : <strong>%.0f km</strong></li>
<li>Véhicules : <strong>%d</strong> · Hors ligne/périmés : <strong>%d</strong></li>
<li>Courses terminées : <strong>%d</strong> · Retards : <strong>%d</strong></li>
<li>Carburant : <strong>%.0f L</strong> / <strong>%.0f MAD</strong></li>
<li>Maintenance ouverte : <strong>%d</strong> · Alertes actives : <strong>%d</strong></li>
</ul>
<h2>Actions</h2><ul>%s</ul>
%s
</body></html>`, brandHead, name, periodStart, periodEnd,
			snap.DistanceKm, snap.ActiveVehicles, snap.StaleOrOffline, snap.CompletedJobs, snap.LateJobs,
			snap.FuelLiters, snap.FuelCostMAD, snap.MaintenanceDue, snap.OpenAlerts, actions, brandFoot)
		return subject, body
	case "ar":
		subject = fmt.Sprintf("تقرير العمليات — %s", snap.TenantName)
		body = fmt.Sprintf(`<!DOCTYPE html><html lang="ar" dir="rtl"><body style="font-family:sans-serif;color:#222">
%s
<h1>%s</h1>
<p>الفترة: %s → %s</p>
<ul>
<li>المسافة: <strong>%.0f كم</strong></li>
<li>المركبات: <strong>%d</strong> · غير متصلة/قديمة: <strong>%d</strong></li>
<li>المهام المكتملة: <strong>%d</strong> · التوقفات المتأخرة: <strong>%d</strong></li>
<li>الوقود: <strong>%.0f لتر</strong> / <strong>%.0f درهم</strong></li>
<li>الصيانة المفتوحة: <strong>%d</strong> · التنبيهات النشطة: <strong>%d</strong></li>
</ul>
<h2>ملخص الإجراءات</h2><ul>%s</ul>
%s
</body></html>`, brandHead, name, periodStart, periodEnd,
			snap.DistanceKm, snap.ActiveVehicles, snap.StaleOrOffline, snap.CompletedJobs, snap.LateJobs,
			snap.FuelLiters, snap.FuelCostMAD, snap.MaintenanceDue, snap.OpenAlerts, actions, brandFoot)
		return subject, body
	}
	subject = fmt.Sprintf("Executive operations report — %s", snap.TenantName)
	body = fmt.Sprintf(`<!DOCTYPE html><html lang="en"><body style="font-family:sans-serif;color:#222">
%s
<h1>%s</h1>
<p>Period: %s → %s</p>
<ul>
<li>Distance: <strong>%.0f km</strong></li>
<li>Vehicles: <strong>%d</strong> · Stale/offline: <strong>%d</strong></li>
<li>Jobs completed: <strong>%d</strong> · Late stops: <strong>%d</strong></li>
<li>Fuel: <strong>%.0f L</strong> / <strong>%.0f MAD</strong></li>
<li>Open maintenance: <strong>%d</strong> · Open alerts: <strong>%d</strong></li>
</ul>
<h2>Action summary</h2><ul>%s</ul>
%s
</body></html>`, brandHead, name, periodStart, periodEnd,
		snap.DistanceKm, snap.ActiveVehicles, snap.StaleOrOffline, snap.CompletedJobs, snap.LateJobs,
		snap.FuelLiters, snap.FuelCostMAD, snap.MaintenanceDue, snap.OpenAlerts, actionList(snap.ActionSummary), brandFoot)
	return subject, body
}

func brandingHeaderHTML(snap reports.Snapshot) string {
	var b strings.Builder
	if snap.LogoURL != "" {
		b.WriteString(`<p style="margin:0 0 8px"><strong>[Logo]</strong></p>`)
	}
	if h := strings.TrimSpace(snap.ReportHeader); h != "" {
		b.WriteString(`<p style="margin:0 0 12px;color:#444">`)
		b.WriteString(html.EscapeString(h))
		b.WriteString(`</p>`)
	}
	return b.String()
}

func brandingFooterHTML(snap reports.Snapshot, locale string) string {
	defaultFoot := map[string]string{
		"fr": "Ostoul — rapport automatique",
		"ar": "Ostoul — تقرير تلقائي",
	}[locale]
	if defaultFoot == "" {
		defaultFoot = "Ostoul — automated report"
	}
	if f := strings.TrimSpace(snap.ReportFooter); f != "" {
		return `<p style="color:#666;font-size:12px">` + html.EscapeString(f) + `</p>`
	}
	return `<p style="color:#666;font-size:12px">` + html.EscapeString(defaultFoot) + `</p>`
}

func actionList(items []string) string {
	var b strings.Builder
	for _, a := range items {
		b.WriteString("<li>")
		b.WriteString(html.EscapeString(a))
		b.WriteString("</li>")
	}
	return b.String()
}
