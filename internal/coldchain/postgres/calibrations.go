package postgres

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/coldchain"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func scanCalibration(row pgx.Row) (coldchain.Calibration, error) {
	var c coldchain.Calibration
	err := row.Scan(
		&c.ID, &c.TenantID, &c.VehicleID, &c.ProbeID, &c.ChannelKey,
		&c.CalibratedAt, &c.DueAt, &c.CertificateObjectKey, &c.CertificateName,
		&c.Notes, &c.DueNotifiedAt, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return c, err
	}
	c.HasCertificate = strings.TrimSpace(c.CertificateObjectKey) != ""
	return c, nil
}

func normalizeCalChannel(key string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(key))
	if k == "" {
		return telemetry.ChannelTempC, nil
	}
	switch k {
	case telemetry.ChannelTempC, "temp", "temperature":
		return telemetry.ChannelTempC, nil
	case telemetry.ChannelHumidityPct, "humidity", "hum":
		return telemetry.ChannelHumidityPct, nil
	default:
		return "", apperr.Validation("invalid channelKey", apperr.FieldIssue{
			Field: "channelKey", Issue: "must be temp_c or humidity_pct",
		})
	}
}

func (s *Service) GetCalibration(ctx context.Context, tenantID, id string) (coldchain.Calibration, error) {
	c, err := scanCalibration(s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, vehicle_id, probe_id, channel_key, calibrated_at, due_at,
			certificate_object_key, certificate_name, notes, due_notified_at, created_at, updated_at
		FROM coldchain_calibrations WHERE tenant_id=$1 AND id=$2`, tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return coldchain.Calibration{}, apperr.NotFound("calibration")
		}
		return coldchain.Calibration{}, err
	}
	return c, nil
}

func (s *Service) ListCalibrations(ctx context.Context, tenantID string, opts coldchain.ListCalibrationsOpts) ([]coldchain.Calibration, error) {
	limit := opts.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `
		SELECT id, tenant_id, vehicle_id, probe_id, channel_key, calibrated_at, due_at,
			certificate_object_key, certificate_name, notes, due_notified_at, created_at, updated_at
		FROM coldchain_calibrations
		WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if opts.VehicleID != "" {
		q += ` AND vehicle_id=$` + strconv.Itoa(n)
		args = append(args, strings.TrimSpace(opts.VehicleID))
		n++
	}
	if opts.DueOnly {
		q += ` AND due_at IS NOT NULL AND due_at <= now()`
	}
	q += ` ORDER BY COALESCE(due_at, calibrated_at) ASC LIMIT $` + strconv.Itoa(n)
	args = append(args, limit)

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []coldchain.Calibration
	for rows.Next() {
		c, err := scanCalibration(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if out == nil {
		out = []coldchain.Calibration{}
	}
	return out, rows.Err()
}

func (s *Service) CreateCalibration(ctx context.Context, tenantID string, in coldchain.CreateCalibrationInput) (coldchain.Calibration, error) {
	vehicleID := strings.TrimSpace(in.VehicleID)
	if vehicleID == "" {
		return coldchain.Calibration{}, apperr.Validation("vehicleId required", apperr.FieldIssue{Field: "vehicleId", Issue: "required"})
	}
	if err := s.ensureVehicle(ctx, tenantID, vehicleID); err != nil {
		return coldchain.Calibration{}, err
	}
	ch, err := normalizeCalChannel(in.ChannelKey)
	if err != nil {
		return coldchain.Calibration{}, err
	}
	calAt := in.CalibratedAt.UTC()
	if calAt.IsZero() {
		calAt = time.Now().UTC()
	}
	var dueAt *time.Time
	if in.DueAt != nil && !in.DueAt.IsZero() {
		t := in.DueAt.UTC()
		dueAt = &t
	}
	id := ids.New("cca")
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO coldchain_calibrations (
			id, tenant_id, vehicle_id, probe_id, channel_key, calibrated_at, due_at,
			certificate_object_key, certificate_name, notes
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		id, tenantID, vehicleID, strings.TrimSpace(in.ProbeID), ch, calAt, dueAt,
		strings.TrimSpace(in.CertificateObjectKey), strings.TrimSpace(in.CertificateName),
		strings.TrimSpace(in.Notes))
	if err != nil {
		return coldchain.Calibration{}, err
	}
	c, err := s.GetCalibration(ctx, tenantID, id)
	if err != nil {
		return coldchain.Calibration{}, err
	}
	if dueAt != nil && !dueAt.After(time.Now().UTC()) {
		_ = s.notifyCalibrationDue(ctx, c)
	}
	return c, nil
}

func (s *Service) PatchCalibration(ctx context.Context, tenantID, id string, in coldchain.PatchCalibrationInput) (coldchain.Calibration, error) {
	cur, err := s.GetCalibration(ctx, tenantID, id)
	if err != nil {
		return coldchain.Calibration{}, err
	}
	if in.ProbeID != nil {
		cur.ProbeID = strings.TrimSpace(*in.ProbeID)
	}
	if in.ChannelKey != nil {
		ch, err := normalizeCalChannel(*in.ChannelKey)
		if err != nil {
			return coldchain.Calibration{}, err
		}
		cur.ChannelKey = ch
	}
	if in.CalibratedAt != nil && !in.CalibratedAt.IsZero() {
		cur.CalibratedAt = in.CalibratedAt.UTC()
	}
	if in.ClearDueAt {
		cur.DueAt = nil
		cur.DueNotifiedAt = nil
	} else if in.DueAt != nil {
		if in.DueAt.IsZero() {
			cur.DueAt = nil
			cur.DueNotifiedAt = nil
		} else {
			t := in.DueAt.UTC()
			cur.DueAt = &t
			cur.DueNotifiedAt = nil // re-notify if still/newly due
		}
	}
	if in.CertificateObjectKey != nil {
		cur.CertificateObjectKey = strings.TrimSpace(*in.CertificateObjectKey)
	}
	if in.CertificateName != nil {
		cur.CertificateName = strings.TrimSpace(*in.CertificateName)
	}
	if in.Notes != nil {
		cur.Notes = strings.TrimSpace(*in.Notes)
	}
	_, err = s.Pool.Exec(ctx, `
		UPDATE coldchain_calibrations SET
			probe_id=$3, channel_key=$4, calibrated_at=$5, due_at=$6,
			certificate_object_key=$7, certificate_name=$8, notes=$9,
			due_notified_at=$10, updated_at=now()
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, cur.ProbeID, cur.ChannelKey, cur.CalibratedAt, cur.DueAt,
		cur.CertificateObjectKey, cur.CertificateName, cur.Notes, cur.DueNotifiedAt)
	if err != nil {
		return coldchain.Calibration{}, err
	}
	out, err := s.GetCalibration(ctx, tenantID, id)
	if err != nil {
		return coldchain.Calibration{}, err
	}
	if out.DueAt != nil && !out.DueAt.After(time.Now().UTC()) && out.DueNotifiedAt == nil {
		_ = s.notifyCalibrationDue(ctx, out)
		return s.GetCalibration(ctx, tenantID, id)
	}
	return out, nil
}

func (s *Service) notifyCalibrationDue(ctx context.Context, c coldchain.Calibration) error {
	if c.DueAt == nil {
		return nil
	}
	dueStr := c.DueAt.UTC().Format(time.RFC3339)
	s.publish(ctx, eventbus.TypeColdchainCalibrationDue, c.TenantID, "cc.caldue:"+c.ID+":"+dueStr, map[string]any{
		"calibrationId": c.ID,
		"vehicleId":     c.VehicleID,
		"probeId":       c.ProbeID,
		"channel":       c.ChannelKey,
		"dueAt":         dueStr,
	})
	if s.Alerts != nil {
		_, _ = s.Alerts.Create(ctx, alerts.Alert{
			TenantID:  c.TenantID,
			Severity:  alerts.SeverityWarning,
			Type:      "calibration_due",
			VehicleID: c.VehicleID,
			Status:    alerts.StatusActive,
			CreatedAt: time.Now().UTC(),
		})
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE coldchain_calibrations SET due_notified_at=now(), updated_at=now()
		WHERE tenant_id=$1 AND id=$2 AND due_notified_at IS NULL`, c.TenantID, c.ID)
	return err
}

// RunDueCalibrations emits calibration_due for overdue rows not yet notified (hourly ticker).
func (s *Service) RunDueCalibrations(ctx context.Context) (int, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, vehicle_id, probe_id, channel_key, calibrated_at, due_at,
			certificate_object_key, certificate_name, notes, due_notified_at, created_at, updated_at
		FROM coldchain_calibrations
		WHERE due_at IS NOT NULL AND due_at <= now() AND due_notified_at IS NULL
		ORDER BY due_at ASC
		LIMIT 200`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		c, err := scanCalibration(rows)
		if err != nil {
			return n, err
		}
		if err := s.notifyCalibrationDue(ctx, c); err != nil {
			return n, err
		}
		n++
	}
	return n, rows.Err()
}

func (s *Service) ComplianceReport(ctx context.Context, tenantID string, opts coldchain.ComplianceReportOpts) (coldchain.ComplianceReport, error) {
	to := opts.To
	if to.IsZero() {
		to = time.Now().UTC()
	}
	from := opts.From
	if from.IsZero() {
		from = to.Add(-7 * 24 * time.Hour)
	}
	if !to.After(from) {
		return coldchain.ComplianceReport{}, apperr.Validation("to must be after from", apperr.FieldIssue{Field: "to", Issue: "invalid"})
	}
	vehicleID := strings.TrimSpace(opts.VehicleID)
	if vehicleID != "" {
		if err := s.ensureVehicle(ctx, tenantID, vehicleID); err != nil {
			return coldchain.ComplianceReport{}, err
		}
	}

	excursions, err := s.ListExcursions(ctx, tenantID, coldchain.ListExcursionsOpts{
		VehicleID: vehicleID,
		From:      from,
		To:        to,
		Limit:     500,
	})
	if err != nil {
		return coldchain.ComplianceReport{}, err
	}

	// Calibrations: for vehicles in the excursion set (or filter), include register rows
	// calibrated or due within the window — plus any overdue at report time for those vehicles.
	calQ := `
		SELECT id, tenant_id, vehicle_id, probe_id, channel_key, calibrated_at, due_at,
			certificate_object_key, certificate_name, notes, due_notified_at, created_at, updated_at
		FROM coldchain_calibrations
		WHERE tenant_id=$1 AND (
			(calibrated_at >= $2 AND calibrated_at < $3)
			OR (due_at IS NOT NULL AND due_at >= $2 AND due_at < $3)
			OR (due_at IS NOT NULL AND due_at <= $3)
		)`
	calArgs := []any{tenantID, from, to}
	if vehicleID != "" {
		calQ += ` AND vehicle_id=$4`
		calArgs = append(calArgs, vehicleID)
	}
	calQ += ` ORDER BY vehicle_id, calibrated_at DESC LIMIT 500`
	calRows, err := s.Pool.Query(ctx, calQ, calArgs...)
	if err != nil {
		return coldchain.ComplianceReport{}, err
	}
	defer calRows.Close()
	var calibrations []coldchain.Calibration
	for calRows.Next() {
		c, err := scanCalibration(calRows)
		if err != nil {
			return coldchain.ComplianceReport{}, err
		}
		calibrations = append(calibrations, c)
	}
	if err := calRows.Err(); err != nil {
		return coldchain.ComplianceReport{}, err
	}
	if calibrations == nil {
		calibrations = []coldchain.Calibration{}
	}

	vehicles := map[string]struct{}{}
	openCount := 0
	for _, e := range excursions {
		vehicles[e.VehicleID] = struct{}{}
		if e.Status == coldchain.StatusOpen || e.Status == coldchain.StatusForming {
			openCount++
		}
	}
	dueCount := 0
	now := time.Now().UTC()
	for _, c := range calibrations {
		vehicles[c.VehicleID] = struct{}{}
		if c.DueAt != nil && !c.DueAt.After(now) {
			dueCount++
		}
	}

	report := coldchain.ComplianceReport{
		From:        from,
		To:          to,
		VehicleID:   vehicleID,
		GeneratedAt: now,
		Summary: coldchain.ComplianceReportSummary{
			ExcursionCount:      len(excursions),
			OpenExcursionCount:  openCount,
			VehicleCount:        len(vehicles),
			CalibrationCount:    len(calibrations),
			CalibrationDueCount: dueCount,
		},
		Excursions:   excursions,
		Calibrations: calibrations,
	}

	if opts.Persist {
		exportID := ids.New("cce")
		format := strings.ToLower(strings.TrimSpace(opts.Format))
		if format == "" {
			format = "json"
		}
		_, err = s.Pool.Exec(ctx, `
			INSERT INTO coldchain_compliance_exports (
				id, tenant_id, from_at, to_at, vehicle_id, format, created_by, excursion_count, calibration_count
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			exportID, tenantID, from, to, vehicleID, format, strings.TrimSpace(opts.CreatedBy),
			len(excursions), len(calibrations))
		if err != nil {
			return coldchain.ComplianceReport{}, err
		}
		for _, e := range excursions {
			_, _ = s.Pool.Exec(ctx, `
				INSERT INTO coldchain_export_rows (export_id, excursion_id) VALUES ($1,$2)
				ON CONFLICT DO NOTHING`, exportID, e.ID)
		}
		report.ExportID = exportID
	}
	return report, nil
}
