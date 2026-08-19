package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/internal/installations"
	"github.com/ostoul/ostoul-api/internal/platform/storage"
	"github.com/ostoul/ostoul-api/internal/reliability"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// Service persists installation sessions.
type Service struct {
	Pool    *pgxpool.Pool
	Devices devices.Service
	Storage storage.Store
}

func (s *Service) Create(ctx context.Context, tenantID, actorID string, in installations.CreateInput) (installations.Session, error) {
	deviceID := strings.TrimSpace(in.DeviceID)
	if deviceID == "" {
		return installations.Session{}, apperr.Validation("deviceId required", apperr.FieldIssue{Field: "deviceId", Issue: "required"})
	}
	dev, err := s.requireDevice(ctx, tenantID, deviceID)
	if err != nil {
		return installations.Session{}, err
	}
	vehicleID := strings.TrimSpace(in.VehicleID)
	if vehicleID != "" {
		if err := s.requireVehicle(ctx, tenantID, vehicleID); err != nil {
			return installations.Session{}, err
		}
	}
	now := time.Now().UTC()
	checklist := installations.DefaultChecklist()
	// Pre-mark imei when device exists.
	markStep(&checklist, installations.StepIMEI, installations.StepPassed, false, "", now)
	if vehicleID != "" {
		markStep(&checklist, installations.StepVehicle, installations.StepPassed, false, "", now)
	}
	sess := installations.Session{
		ID:              ids.New("ins"),
		TenantID:        tenantID,
		DeviceID:        deviceID,
		VehicleID:       vehicleID,
		InstallerUserID: actorID,
		Status:          installations.StatusDraft,
		Notes:           strings.TrimSpace(in.Notes),
		Lat:             in.Lat,
		Lng:             in.Lng,
		Checklist:       checklist,
		CreatedAt:       now,
		UpdatedAt:       now,
		DeviceIMEI:      dev.IMEI,
	}
	raw, err := json.Marshal(sess.Checklist)
	if err != nil {
		return installations.Session{}, err
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO installation_sessions (
			id, tenant_id, device_id, vehicle_id, installer_user_id, status,
			lat, lng, notes, checklist, created_at, updated_at
		) VALUES ($1,$2,$3,NULLIF($4,''),$5,$6,$7,$8,$9,$10,$11,$12)`,
		sess.ID, tenantID, deviceID, vehicleID, actorID, sess.Status,
		sess.Lat, sess.Lng, sess.Notes, raw, now, now,
	)
	if err != nil {
		return installations.Session{}, err
	}
	return s.enrich(ctx, sess)
}

func (s *Service) Get(ctx context.Context, tenantID, id string) (installations.Session, error) {
	sess, err := s.load(ctx, tenantID, id)
	if err != nil {
		return installations.Session{}, err
	}
	return s.enrich(ctx, sess)
}

func (s *Service) List(ctx context.Context, tenantID string, f installations.ListFilter) ([]installations.Session, error) {
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := `
		SELECT id, tenant_id, device_id, COALESCE(vehicle_id,''), installer_user_id, status,
		       started_at, finished_at, lat, lng, notes, report_key, checklist, created_at, updated_at
		FROM installation_sessions
		WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if f.Status != "" {
		q += fmt.Sprintf(` AND status=$%d`, n)
		args = append(args, f.Status)
		n++
	}
	if f.DeviceID != "" {
		q += fmt.Sprintf(` AND device_id=$%d`, n)
		args = append(args, f.DeviceID)
		n++
	}
	if f.VehicleID != "" {
		q += fmt.Sprintf(` AND vehicle_id=$%d`, n)
		args = append(args, f.VehicleID)
		n++
	}
	if f.ActiveOnly {
		q += ` AND status IN ('draft', 'in_progress')`
	}
	q += fmt.Sprintf(` ORDER BY created_at DESC LIMIT $%d`, n)
	args = append(args, limit)

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]installations.Session, 0)
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		enriched, err := s.enrich(ctx, sess)
		if err != nil {
			return nil, err
		}
		out = append(out, enriched)
	}
	return out, rows.Err()
}

func (s *Service) Start(ctx context.Context, tenantID, id, actorID string) (installations.Session, error) {
	sess, err := s.load(ctx, tenantID, id)
	if err != nil {
		return installations.Session{}, err
	}
	if !installations.CanTransition(sess.Status, installations.StatusInProgress) {
		return installations.Session{}, apperr.Validation(
			fmt.Sprintf("invalid transition from %s to %s", sess.Status, installations.StatusInProgress),
		)
	}
	now := time.Now().UTC()
	sess.Status = installations.StatusInProgress
	sess.StartedAt = &now
	if actorID != "" {
		sess.InstallerUserID = actorID
	}
	sess.UpdatedAt = now
	markStep(&sess.Checklist, installations.StepIMEI, installations.StepPassed, false, "", now)
	if err := s.save(ctx, sess); err != nil {
		return installations.Session{}, err
	}
	return s.enrich(ctx, sess)
}

func (s *Service) UpdateStep(ctx context.Context, tenantID, id, stepID, actorID string, in installations.UpdateStepInput) (installations.Session, error) {
	if !installations.ValidStepID(stepID) {
		return installations.Session{}, apperr.Validation("unknown step", apperr.FieldIssue{Field: "step", Issue: "invalid"})
	}
	sess, err := s.load(ctx, tenantID, id)
	if err != nil {
		return installations.Session{}, err
	}
	if sess.Status != installations.StatusDraft && sess.Status != installations.StatusInProgress {
		return installations.Session{}, apperr.Validation("session is finished")
	}
	now := time.Now().UTC()

	switch stepID {
	case installations.StepVehicle:
		vid := strings.TrimSpace(in.VehicleID)
		if vid == "" && sess.VehicleID == "" {
			return installations.Session{}, apperr.Validation("vehicleId required", apperr.FieldIssue{Field: "vehicleId", Issue: "required"})
		}
		if vid != "" {
			if err := s.requireVehicle(ctx, tenantID, vid); err != nil {
				return installations.Session{}, err
			}
			sess.VehicleID = vid
		}
		markStep(&sess.Checklist, installations.StepVehicle, installations.StepPassed, false, in.Note, now)
	case installations.StepAssign:
		if sess.VehicleID == "" {
			return installations.Session{}, apperr.Validation("vehicle required before assign")
		}
		if s.Devices == nil {
			return installations.Session{}, apperr.Unavailable("devices unavailable")
		}
		reason := "installation:" + sess.ID
		if _, err := s.Devices.Assign(ctx, tenantID, sess.DeviceID, sess.VehicleID, actorID, reason); err != nil {
			return installations.Session{}, err
		}
		markStep(&sess.Checklist, installations.StepAssign, installations.StepPassed, false, in.Note, now)
	case installations.StepNotes:
		if in.Notes != "" {
			sess.Notes = strings.TrimSpace(in.Notes)
		} else if in.Note != "" {
			sess.Notes = strings.TrimSpace(in.Note)
		}
		markStep(&sess.Checklist, installations.StepNotes, installations.StepPassed, false, in.Note, now)
	case installations.StepIMEI:
		markStep(&sess.Checklist, installations.StepIMEI, installations.StepPassed, false, in.Note, now)
	case installations.StepComms, installations.StepGPS, installations.StepExtPower, installations.StepIgnition:
		status := strings.TrimSpace(in.Status)
		if status == "" {
			status = installations.StepManual
		}
		switch status {
		case installations.StepPassed, installations.StepManual, installations.StepFailed:
		default:
			return installations.Session{}, apperr.Validation("invalid step status")
		}
		manual := status == installations.StepManual
		if status == installations.StepManual {
			status = installations.StepPassed
		}
		if status == installations.StepPassed && in.Note == "" && manual {
			in.Note = "manual confirm"
		}
		markStep(&sess.Checklist, stepID, status, manual, in.Note, now)
	case installations.StepPhotos:
		if installations.PhotoCount(sess.Checklist) < 1 {
			return installations.Session{}, apperr.Validation("at least one photo required")
		}
		markStep(&sess.Checklist, installations.StepPhotos, installations.StepPassed, false, in.Note, now)
	case installations.StepResult:
		return installations.Session{}, apperr.Validation("use complete endpoint for result")
	default:
		status := strings.TrimSpace(in.Status)
		if status == "" {
			status = installations.StepPassed
		}
		markStep(&sess.Checklist, stepID, status, false, in.Note, now)
	}

	sess.UpdatedAt = now
	if err := s.save(ctx, sess); err != nil {
		return installations.Session{}, err
	}
	return s.enrich(ctx, sess)
}

func (s *Service) AddPhoto(ctx context.Context, tenantID, id, objectKey string) (installations.Session, error) {
	sess, err := s.load(ctx, tenantID, id)
	if err != nil {
		return installations.Session{}, err
	}
	if sess.Status != installations.StatusDraft && sess.Status != installations.StatusInProgress {
		return installations.Session{}, apperr.Validation("session is finished")
	}
	now := time.Now().UTC()
	for i := range sess.Checklist {
		if sess.Checklist[i].ID == installations.StepPhotos {
			sess.Checklist[i].PhotoKeys = append(sess.Checklist[i].PhotoKeys, objectKey)
			if len(sess.Checklist[i].PhotoKeys) >= 1 && sess.Checklist[i].Status == installations.StepPending {
				sess.Checklist[i].Status = installations.StepPassed
				sess.Checklist[i].CompletedAt = &now
			}
			break
		}
	}
	sess.UpdatedAt = now
	if err := s.save(ctx, sess); err != nil {
		return installations.Session{}, err
	}
	return s.enrich(ctx, sess)
}

func (s *Service) RefreshSignals(ctx context.Context, tenantID, id string) (installations.Session, error) {
	sess, err := s.load(ctx, tenantID, id)
	if err != nil {
		return installations.Session{}, err
	}
	sig, err := s.loadSignals(ctx, tenantID, sess)
	if err != nil {
		return installations.Session{}, err
	}
	now := time.Now().UTC()
	for _, stepID := range []string{
		installations.StepComms, installations.StepGPS, installations.StepExtPower, installations.StepIgnition,
	} {
		st, _ := installations.StepByID(sess.Checklist, stepID)
		if st.Status == installations.StepPassed || st.Status == installations.StepFailed {
			continue
		}
		ok, hasData := installations.EvalSignalStep(stepID, sig, now)
		if ok && hasData {
			markStep(&sess.Checklist, stepID, installations.StepPassed, false, "", now)
		}
	}
	if sig.Lat != nil && sig.Lng != nil {
		sess.Lat = sig.Lat
		sess.Lng = sig.Lng
	}
	sess.UpdatedAt = now
	if err := s.save(ctx, sess); err != nil {
		return installations.Session{}, err
	}
	out, err := s.enrich(ctx, sess)
	if err != nil {
		return installations.Session{}, err
	}
	out.Signals = &sig
	return out, nil
}

func (s *Service) Complete(ctx context.Context, tenantID, id, actorID string, in installations.CompleteInput) (installations.Session, error) {
	result := strings.TrimSpace(strings.ToLower(in.Result))
	if result != installations.StatusPassed && result != installations.StatusFailed {
		return installations.Session{}, apperr.Validation("result must be passed or failed", apperr.FieldIssue{Field: "result", Issue: "invalid"})
	}
	sess, err := s.load(ctx, tenantID, id)
	if err != nil {
		return installations.Session{}, err
	}
	if !installations.CanTransition(sess.Status, result) {
		// Allow complete from draft by auto-starting.
		if sess.Status == installations.StatusDraft && installations.CanTransition(installations.StatusInProgress, result) {
			now := time.Now().UTC()
			sess.Status = installations.StatusInProgress
			sess.StartedAt = &now
		} else {
			return installations.Session{}, apperr.Validation(
				fmt.Sprintf("invalid transition from %s to %s", sess.Status, result),
			)
		}
	}
	if result == installations.StatusPassed && installations.PhotoCount(sess.Checklist) < 1 {
		return installations.Session{}, apperr.Validation("at least one photo required to pass")
	}
	now := time.Now().UTC()
	if strings.TrimSpace(in.Notes) != "" {
		sess.Notes = strings.TrimSpace(in.Notes)
	}
	sess.Status = result
	sess.FinishedAt = &now
	sess.UpdatedAt = now
	if actorID != "" && sess.InstallerUserID == "" {
		sess.InstallerUserID = actorID
	}
	markStep(&sess.Checklist, installations.StepResult, installations.StepPassed, false, result, now)

	enriched, _ := s.enrich(ctx, sess)
	if s.Storage != nil {
		htmlBody := renderReportHTML(enriched)
		key := storage.ObjectKey(tenantID, "installation", sess.ID, "report", "report.html")
		if err := s.Storage.Put(ctx, key, bytes.NewReader([]byte(htmlBody)), int64(len(htmlBody)), "text/html; charset=utf-8"); err == nil {
			sess.ReportKey = key
		}
	}
	if err := s.save(ctx, sess); err != nil {
		return installations.Session{}, err
	}
	return s.enrich(ctx, sess)
}

func (s *Service) ReportKey(ctx context.Context, tenantID, id string) (string, error) {
	sess, err := s.load(ctx, tenantID, id)
	if err != nil {
		return "", err
	}
	if sess.ReportKey == "" {
		return "", apperr.NotFound("report")
	}
	return sess.ReportKey, nil
}

func (s *Service) load(ctx context.Context, tenantID, id string) (installations.Session, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, device_id, COALESCE(vehicle_id,''), installer_user_id, status,
		       started_at, finished_at, lat, lng, notes, report_key, checklist, created_at, updated_at
		FROM installation_sessions
		WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	sess, err := scanSession(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return installations.Session{}, apperr.NotFound("installation")
	}
	return sess, err
}

type scannable interface {
	Scan(dest ...any) error
}

func scanSession(row scannable) (installations.Session, error) {
	var sess installations.Session
	var raw []byte
	err := row.Scan(
		&sess.ID, &sess.TenantID, &sess.DeviceID, &sess.VehicleID, &sess.InstallerUserID, &sess.Status,
		&sess.StartedAt, &sess.FinishedAt, &sess.Lat, &sess.Lng, &sess.Notes, &sess.ReportKey, &raw,
		&sess.CreatedAt, &sess.UpdatedAt,
	)
	if err != nil {
		return installations.Session{}, err
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &sess.Checklist)
	}
	if sess.Checklist == nil {
		sess.Checklist = installations.DefaultChecklist()
	}
	sess.HasReport = sess.ReportKey != ""
	return sess, nil
}

func (s *Service) save(ctx context.Context, sess installations.Session) error {
	raw, err := json.Marshal(sess.Checklist)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `
		UPDATE installation_sessions SET
			device_id=$3, vehicle_id=NULLIF($4,''), installer_user_id=$5, status=$6,
			started_at=$7, finished_at=$8, lat=$9, lng=$10, notes=$11, report_key=$12,
			checklist=$13, updated_at=$14
		WHERE id=$1 AND tenant_id=$2`,
		sess.ID, sess.TenantID, sess.DeviceID, sess.VehicleID, sess.InstallerUserID, sess.Status,
		sess.StartedAt, sess.FinishedAt, sess.Lat, sess.Lng, sess.Notes, sess.ReportKey,
		raw, sess.UpdatedAt,
	)
	return err
}

func (s *Service) enrich(ctx context.Context, sess installations.Session) (installations.Session, error) {
	sess.HasReport = sess.ReportKey != ""
	if s.Devices != nil {
		if d, err := s.Devices.Get(ctx, sess.TenantID, sess.DeviceID); err == nil {
			sess.DeviceIMEI = d.IMEI
		}
	} else {
		_ = s.Pool.QueryRow(ctx, `SELECT imei FROM devices WHERE id=$1 AND tenant_id=$2`, sess.DeviceID, sess.TenantID).Scan(&sess.DeviceIMEI)
	}
	if sess.VehicleID != "" {
		_ = s.Pool.QueryRow(ctx, `SELECT plate FROM vehicles WHERE id=$1 AND tenant_id=$2`, sess.VehicleID, sess.TenantID).Scan(&sess.VehiclePlate)
	}
	sig, err := s.loadSignals(ctx, sess.TenantID, sess)
	if err == nil {
		sess.Signals = &sig
	}
	return sess, nil
}

func (s *Service) loadSignals(ctx context.Context, tenantID string, sess installations.Session) (installations.SignalSnapshot, error) {
	var sig installations.SignalSnapshot
	vehicleID := sess.VehicleID
	if vehicleID == "" {
		_ = s.Pool.QueryRow(ctx, `SELECT COALESCE(vehicle_id,'') FROM devices WHERE id=$1 AND tenant_id=$2`, sess.DeviceID, tenantID).Scan(&vehicleID)
	}
	var deviceState string
	var lastMsg *time.Time
	_ = s.Pool.QueryRow(ctx, `
		SELECT state, last_message_at
		FROM devices WHERE id=$1 AND tenant_id=$2`, sess.DeviceID, tenantID).Scan(&deviceState, &lastMsg)
	sig.DeviceState = deviceState
	sig.LastMessageAt = lastMsg

	if vehicleID == "" {
		if deviceState == string(devices.StateOnline) {
			sig.Presence = "online"
		} else if deviceState != "" {
			sig.Presence = "offline"
		}
		return sig, nil
	}

	var presence string
	var ignition *bool
	var extPower *bool
	var battery, gsm *float64
	var lat, lng *float64
	var lastPos, updatedAt *time.Time
	var staleAfter float64
	err := s.Pool.QueryRow(ctx, `
		SELECT presence, ignition, ext_power, battery_pct, gsm_signal,
		       lat, lng, last_position_at, updated_at,
		       COALESCE(EXTRACT(EPOCH FROM stale_after), 180)
		FROM vehicle_current_state
		WHERE tenant_id=$1 AND vehicle_id=$2`, tenantID, vehicleID).Scan(
		&presence, &ignition, &extPower, &battery, &gsm,
		&lat, &lng, &lastPos, &updatedAt, &staleAfter,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		if deviceState == string(devices.StateOnline) {
			sig.Presence = "online"
		}
		return sig, nil
	}
	if err != nil {
		return sig, err
	}
	now := time.Now().UTC()
	updated := time.Time{}
	if updatedAt != nil {
		updated = *updatedAt
	}
	sig.Presence = reliability.EffectivePresence(presence, updated, staleAfter, now)
	sig.Ignition = ignition
	sig.ExtPower = extPower
	sig.BatteryPct = battery
	sig.GsmSignal = gsm
	sig.Lat = lat
	sig.Lng = lng
	sig.LastPositionAt = lastPos
	return sig, nil
}

func (s *Service) requireDevice(ctx context.Context, tenantID, id string) (devices.Device, error) {
	if s.Devices != nil {
		return s.Devices.Get(ctx, tenantID, id)
	}
	var d devices.Device
	err := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, imei, COALESCE(serial,''), COALESCE(model,''), COALESCE(vehicle_id,''), state::text
		FROM devices WHERE id=$1 AND tenant_id=$2`, id, tenantID).Scan(
		&d.ID, &d.TenantID, &d.IMEI, &d.Serial, &d.Model, &d.VehicleID, &d.State,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return devices.Device{}, apperr.NotFound("device")
	}
	return d, err
}

func (s *Service) requireVehicle(ctx context.Context, tenantID, id string) error {
	var exists bool
	if err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vehicles WHERE id=$1 AND tenant_id=$2)`, id, tenantID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return apperr.NotFound("vehicle")
	}
	return nil
}

func markStep(checklist *[]installations.ChecklistStep, id, status string, manual bool, note string, now time.Time) {
	for i := range *checklist {
		if (*checklist)[i].ID != id {
			continue
		}
		(*checklist)[i].Status = status
		(*checklist)[i].Manual = manual
		if note != "" {
			(*checklist)[i].Note = note
		}
		if status == installations.StepPassed || status == installations.StepFailed || status == installations.StepManual {
			t := now
			(*checklist)[i].CompletedAt = &t
		}
		return
	}
}

func renderReportHTML(sess installations.Session) string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html><html><head><meta charset=\"utf-8\"><title>Install Report ")
	b.WriteString(html.EscapeString(sess.ID))
	b.WriteString("</title><style>body{font-family:system-ui,sans-serif;margin:2rem;color:#222}h1{font-size:1.4rem}table{border-collapse:collapse;width:100%}td,th{border:1px solid #ddd;padding:.5rem;text-align:left}.pass{color:#0a7} .fail{color:#c33}</style></head><body>")
	b.WriteString("<h1>Device installation report</h1>")
	b.WriteString("<p><strong>Status:</strong> <span class=\"")
	if sess.Status == installations.StatusPassed {
		b.WriteString("pass")
	} else {
		b.WriteString("fail")
	}
	b.WriteString("\">")
	b.WriteString(html.EscapeString(sess.Status))
	b.WriteString("</span></p>")
	b.WriteString("<p><strong>Session:</strong> ")
	b.WriteString(html.EscapeString(sess.ID))
	b.WriteString("<br><strong>Device:</strong> ")
	b.WriteString(html.EscapeString(sess.DeviceIMEI))
	b.WriteString(" (")
	b.WriteString(html.EscapeString(sess.DeviceID))
	b.WriteString(")<br><strong>Vehicle:</strong> ")
	b.WriteString(html.EscapeString(sess.VehiclePlate))
	b.WriteString(" (")
	b.WriteString(html.EscapeString(sess.VehicleID))
	b.WriteString(")<br><strong>Installer:</strong> ")
	b.WriteString(html.EscapeString(sess.InstallerUserID))
	b.WriteString("</p>")
	if sess.Notes != "" {
		b.WriteString("<p><strong>Notes:</strong> ")
		b.WriteString(html.EscapeString(sess.Notes))
		b.WriteString("</p>")
	}
	b.WriteString("<h2>Checklist</h2><table><thead><tr><th>Step</th><th>Status</th><th>Note</th></tr></thead><tbody>")
	for _, step := range sess.Checklist {
		b.WriteString("<tr><td>")
		b.WriteString(html.EscapeString(step.Title))
		b.WriteString("</td><td>")
		b.WriteString(html.EscapeString(step.Status))
		if step.Manual {
			b.WriteString(" (manual)")
		}
		b.WriteString("</td><td>")
		b.WriteString(html.EscapeString(step.Note))
		b.WriteString("</td></tr>")
	}
	b.WriteString("</tbody></table></body></html>")
	return b.String()
}
