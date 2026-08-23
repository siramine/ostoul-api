package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/fieldservice"
	"github.com/ostoul/ostoul-api/internal/platform/storage"
	"github.com/ostoul/ostoul-api/internal/portal"
	"github.com/ostoul/ostoul-api/internal/trackinglinks"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// Service implements fieldservice.Service (O13 FS1–FS3 + COMP-13 templates).
type Service struct {
	Pool    *pgxpool.Pool
	Bus     eventbus.Bus
	Jobs    fieldservice.JobCreator
	Links   fieldservice.TrackingLinkCreator
	Storage storage.Store
	// Portal is optional; when set, customer tracking links inherit tenant portal defaults.
	Portal portal.Service
}

func (s *Service) publish(ctx context.Context, typ eventbus.Type, tenantID, idem string, payload map[string]any) {
	if s.Bus == nil {
		return
	}
	_ = s.Bus.Publish(ctx, eventbus.Envelope{
		ID:             ids.New("evt"),
		Type:           typ,
		TenantID:       tenantID,
		OccurredAt:     time.Now().UTC(),
		IdempotencyKey: idem,
		Producer:       "fieldservice",
		Payload:        payload,
	})
}

func (s *Service) ListPresets(ctx context.Context, tenantID string) ([]fieldservice.Preset, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, name, industry, customer_name, priority, notes, branch_id,
		       sla_hours, default_window_minutes, stops, active, created_at, updated_at
		FROM field_service_presets
		WHERE tenant_id=$1
		ORDER BY name
		LIMIT 500`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]fieldservice.Preset, 0)
	for rows.Next() {
		p, err := scanPreset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) GetPreset(ctx context.Context, tenantID, id string) (fieldservice.Preset, error) {
	p, err := s.scanPresetRow(ctx, `
		SELECT id, tenant_id, name, industry, customer_name, priority, notes, branch_id,
		       sla_hours, default_window_minutes, stops, active, created_at, updated_at
		FROM field_service_presets
		WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return fieldservice.Preset{}, apperr.NotFound("field service preset")
	}
	return p, err
}

func (s *Service) CreatePreset(ctx context.Context, tenantID string, in fieldservice.CreatePresetInput) (fieldservice.Preset, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return fieldservice.Preset{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
	}
	priority := strings.TrimSpace(in.Priority)
	if priority == "" {
		priority = "Medium"
	}
	if in.SLAHours < 0 {
		return fieldservice.Preset{}, apperr.Validation("slaHours must be >= 0", apperr.FieldIssue{Field: "slaHours", Issue: "invalid"})
	}
	if in.DefaultWindowMinutes < 0 {
		return fieldservice.Preset{}, apperr.Validation("defaultWindowMinutes must be >= 0", apperr.FieldIssue{Field: "defaultWindowMinutes", Issue: "invalid"})
	}
	stops := in.Stops
	if stops == nil {
		stops = []fieldservice.PresetStop{}
	}
	raw, err := json.Marshal(stops)
	if err != nil {
		return fieldservice.Preset{}, apperr.Validation("invalid stops")
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	now := time.Now().UTC()
	id := ids.New("fsp")
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO field_service_presets (
			id, tenant_id, name, industry, customer_name, priority, notes, branch_id,
			sla_hours, default_window_minutes, stops, active, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$13)`,
		id, tenantID, name, strings.TrimSpace(in.Industry), strings.TrimSpace(in.CustomerName),
		priority, strings.TrimSpace(in.Notes), strings.TrimSpace(in.BranchID),
		in.SLAHours, in.DefaultWindowMinutes, raw, active, now)
	if err != nil {
		return fieldservice.Preset{}, err
	}
	return s.GetPreset(ctx, tenantID, id)
}

func (s *Service) PatchPreset(ctx context.Context, tenantID, id string, in fieldservice.PatchPresetInput) (fieldservice.Preset, error) {
	cur, err := s.GetPreset(ctx, tenantID, id)
	if err != nil {
		return fieldservice.Preset{}, err
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" {
			return fieldservice.Preset{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
		}
		cur.Name = n
	}
	if in.Industry != nil {
		cur.Industry = strings.TrimSpace(*in.Industry)
	}
	if in.CustomerName != nil {
		cur.CustomerName = strings.TrimSpace(*in.CustomerName)
	}
	if in.Priority != nil {
		p := strings.TrimSpace(*in.Priority)
		if p == "" {
			p = "Medium"
		}
		cur.Priority = p
	}
	if in.Notes != nil {
		cur.Notes = strings.TrimSpace(*in.Notes)
	}
	if in.BranchID != nil {
		cur.BranchID = strings.TrimSpace(*in.BranchID)
	}
	if in.SLAHours != nil {
		if *in.SLAHours < 0 {
			return fieldservice.Preset{}, apperr.Validation("slaHours must be >= 0", apperr.FieldIssue{Field: "slaHours", Issue: "invalid"})
		}
		cur.SLAHours = *in.SLAHours
	}
	if in.DefaultWindowMinutes != nil {
		if *in.DefaultWindowMinutes < 0 {
			return fieldservice.Preset{}, apperr.Validation("defaultWindowMinutes must be >= 0", apperr.FieldIssue{Field: "defaultWindowMinutes", Issue: "invalid"})
		}
		cur.DefaultWindowMinutes = *in.DefaultWindowMinutes
	}
	if in.Stops != nil {
		cur.Stops = *in.Stops
	}
	if in.Active != nil {
		cur.Active = *in.Active
	}
	if cur.Stops == nil {
		cur.Stops = []fieldservice.PresetStop{}
	}
	raw, err := json.Marshal(cur.Stops)
	if err != nil {
		return fieldservice.Preset{}, apperr.Validation("invalid stops")
	}
	now := time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE field_service_presets
		SET name=$3, industry=$4, customer_name=$5, priority=$6, notes=$7, branch_id=$8,
		    sla_hours=$9, default_window_minutes=$10, stops=$11, active=$12, updated_at=$13
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, cur.Name, cur.Industry, cur.CustomerName, cur.Priority, cur.Notes, cur.BranchID,
		cur.SLAHours, cur.DefaultWindowMinutes, raw, cur.Active, now)
	if err != nil {
		return fieldservice.Preset{}, err
	}
	return s.GetPreset(ctx, tenantID, id)
}

func (s *Service) CreateJob(ctx context.Context, tenantID string, in fieldservice.CreateJobInput) (fieldservice.CreatedJob, error) {
	if s.Jobs == nil {
		return fieldservice.CreatedJob{}, apperr.Unavailable("dispatch unavailable")
	}
	presetID := strings.TrimSpace(in.PresetID)
	if presetID == "" {
		return fieldservice.CreatedJob{}, apperr.Validation("presetId required", apperr.FieldIssue{Field: "presetId", Issue: "required"})
	}
	preset, err := s.GetPreset(ctx, tenantID, presetID)
	if err != nil {
		return fieldservice.CreatedJob{}, err
	}
	if !preset.Active {
		return fieldservice.CreatedJob{}, apperr.Validation("preset is inactive", apperr.FieldIssue{Field: "presetId", Issue: "inactive"})
	}

	customerName := strings.TrimSpace(in.CustomerName)
	if customerName == "" {
		customerName = preset.CustomerName
	}
	priority := strings.TrimSpace(in.Priority)
	if priority == "" {
		priority = preset.Priority
	}
	if priority == "" {
		priority = "Medium"
	}
	notes := strings.TrimSpace(in.Notes)
	if notes == "" {
		notes = preset.Notes
	}
	branchID := strings.TrimSpace(in.BranchID)
	if branchID == "" {
		branchID = preset.BranchID
	}

	stops := make([]dispatch.StopInput, 0, len(preset.Stops))
	for i, st := range preset.Stops {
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
		Reference:      strings.TrimSpace(in.Reference),
		CustomerName:   customerName,
		Priority:       priority,
		Notes:          notes,
		VehicleID:      strings.TrimSpace(in.VehicleID),
		DriverID:       strings.TrimSpace(in.DriverID),
		AssetID:        strings.TrimSpace(in.AssetID),
		BranchID:       branchID,
		ScheduledStart: in.ScheduledStart,
		ScheduledEnd:   in.ScheduledEnd,
		CreatedBy:      in.CreatedBy,
		Stops:          stops,
	})
	if err != nil {
		return fieldservice.CreatedJob{}, err
	}

	now := time.Now().UTC()
	anchor := now
	if in.ScheduledStart != nil {
		anchor = in.ScheduledStart.UTC()
	}

	slaDue := in.SLADueAt
	if slaDue == nil && preset.SLAHours > 0 {
		t := anchor.Add(time.Duration(preset.SLAHours) * time.Hour)
		slaDue = &t
	}

	winStart := in.ServiceWindowStart
	winEnd := in.ServiceWindowEnd
	if winStart == nil && in.ScheduledStart != nil {
		t := in.ScheduledStart.UTC()
		winStart = &t
	}
	if winEnd == nil {
		if in.ScheduledEnd != nil {
			t := in.ScheduledEnd.UTC()
			winEnd = &t
		} else if winStart != nil && preset.DefaultWindowMinutes > 0 {
			t := winStart.Add(time.Duration(preset.DefaultWindowMinutes) * time.Minute)
			winEnd = &t
		}
	}

	ext := fieldservice.JobExt{
		JobID:              job.ID,
		TenantID:           tenantID,
		PresetID:           preset.ID,
		SLADueAt:           slaDue,
		CustomerRef:        strings.TrimSpace(in.CustomerRef),
		ServiceWindowStart: winStart,
		ServiceWindowEnd:   winEnd,
		Priority:           priority,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO field_service_job_ext (
			job_id, tenant_id, preset_id, sla_due_at, customer_ref,
			service_window_start, service_window_end, priority, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$9)`,
		ext.JobID, ext.TenantID, ext.PresetID, ext.SLADueAt, ext.CustomerRef,
		ext.ServiceWindowStart, ext.ServiceWindowEnd, ext.Priority, now)
	if err != nil {
		return fieldservice.CreatedJob{}, err
	}

	s.publish(ctx, eventbus.TypeFieldServiceJobCreated, tenantID, "fsjob:"+job.ID, map[string]any{
		"jobId": job.ID, "presetId": preset.ID, "customerRef": ext.CustomerRef,
	})

	return fieldservice.CreatedJob{Job: job, Ext: ext}, nil
}

func (s *Service) Board(ctx context.Context, tenantID string, opts fieldservice.BoardOpts) ([]fieldservice.BoardItem, error) {
	day := opts.Date
	if day.IsZero() {
		day = time.Now().UTC()
	}
	dayStart := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	dayEnd := dayStart.Add(24 * time.Hour)
	limit := opts.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}

	args := []any{tenantID, dayStart, dayEnd}
	q := `
		SELECT j.id, j.reference, j.customer_name, j.status, COALESCE(NULLIF(e.priority,''), j.priority),
		       j.branch_id, j.vehicle_id, j.driver_id, j.scheduled_start, j.scheduled_end,
		       e.preset_id, e.customer_ref, e.sla_due_at, e.service_window_start, e.service_window_end,
		       EXISTS(SELECT 1 FROM job_pods p WHERE p.job_id = j.id AND p.tenant_id = j.tenant_id),
		       EXISTS(SELECT 1 FROM field_service_sla_events se
		              WHERE se.tenant_id = e.tenant_id AND se.job_id = e.job_id AND se.kind = 'breached'),
		       EXISTS(SELECT 1 FROM field_service_sla_events se
		              WHERE se.tenant_id = e.tenant_id AND se.job_id = e.job_id AND se.kind = 'rescued')
		FROM field_service_job_ext e
		INNER JOIN jobs j ON j.id = e.job_id AND j.tenant_id = e.tenant_id
		WHERE e.tenant_id=$1
		  AND (
		    (j.scheduled_start IS NOT NULL AND j.scheduled_start >= $2 AND j.scheduled_start < $3)
		    OR (e.service_window_start IS NOT NULL AND e.service_window_start >= $2 AND e.service_window_start < $3)
		    OR (j.scheduled_start IS NULL AND e.service_window_start IS NULL AND j.created_at >= $2 AND j.created_at < $3)
		  )`
	if bid := strings.TrimSpace(opts.BranchID); bid != "" {
		args = append(args, bid)
		q += ` AND j.branch_id=$` + strconv.Itoa(len(args))
	}
	if st := strings.TrimSpace(opts.Status); st != "" {
		args = append(args, st)
		q += ` AND j.status=$` + strconv.Itoa(len(args))
	}
	if pr := strings.TrimSpace(opts.Priority); pr != "" {
		args = append(args, pr)
		q += ` AND COALESCE(NULLIF(e.priority,''), j.priority)=$` + strconv.Itoa(len(args))
	}
	args = append(args, limit)
	q += ` ORDER BY COALESCE(e.sla_due_at, j.scheduled_start, j.created_at) ASC LIMIT $` + strconv.Itoa(len(args))

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := time.Now().UTC()
	wantSLA := strings.TrimSpace(strings.ToLower(opts.SLA))
	out := make([]fieldservice.BoardItem, 0)
	for rows.Next() {
		var item fieldservice.BoardItem
		if err := rows.Scan(
			&item.JobID, &item.Reference, &item.CustomerName, &item.Status, &item.Priority,
			&item.BranchID, &item.VehicleID, &item.DriverID, &item.ScheduledStart, &item.ScheduledEnd,
			&item.PresetID, &item.CustomerRef, &item.SLADueAt, &item.ServiceWindowStart, &item.ServiceWindowEnd,
			&item.HasPOD, &item.HasSLABreach, &item.HasSLARescue,
		); err != nil {
			return nil, err
		}
		item.SLAState = fieldservice.ComputeSLAState(item.Status, item.SLADueAt, now, item.HasSLABreach, item.HasSLARescue)
		if wantSLA != "" && item.SLAState != wantSLA {
			continue
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Service) GetJobExt(ctx context.Context, tenantID, jobID string) (fieldservice.JobExt, error) {
	var ext fieldservice.JobExt
	err := s.Pool.QueryRow(ctx, `
		SELECT job_id, tenant_id, preset_id, sla_due_at, customer_ref,
		       service_window_start, service_window_end, priority, created_at, updated_at
		FROM field_service_job_ext
		WHERE tenant_id=$1 AND job_id=$2`, tenantID, jobID).Scan(
		&ext.JobID, &ext.TenantID, &ext.PresetID, &ext.SLADueAt, &ext.CustomerRef,
		&ext.ServiceWindowStart, &ext.ServiceWindowEnd, &ext.Priority, &ext.CreatedAt, &ext.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return fieldservice.JobExt{}, apperr.NotFound("field service job")
	}
	return ext, err
}

func (s *Service) CreateCustomerTrackingLink(ctx context.Context, tenantID, jobID, actorID string, in trackinglinks.CreateInput) (trackinglinks.Link, error) {
	if s.Links == nil {
		return trackinglinks.Link{}, apperr.Unavailable("tracking links unavailable")
	}
	ext, err := s.GetJobExt(ctx, tenantID, jobID)
	if err != nil {
		return trackinglinks.Link{}, err
	}
	if s.Portal != nil {
		if settings, err := s.Portal.GetSettings(ctx, tenantID); err == nil {
			in = portal.ApplyToCreate(in, settings)
		}
	}
	var reference string
	_ = s.Pool.QueryRow(ctx, `SELECT reference FROM jobs WHERE id=$1 AND tenant_id=$2`, jobID, tenantID).Scan(&reference)
	defaults := fieldservice.CustomerTrackingDefaults(ext.CustomerRef, reference)
	if in.VisibilityHours <= 0 {
		in.VisibilityHours = defaults.VisibilityHours
	}
	if in.LocationPrecisionM <= 0 {
		in.LocationPrecisionM = defaults.LocationPrecisionM
	}
	if in.ShowPOD == nil {
		in.ShowPOD = defaults.ShowPOD
	}
	if in.ShowVehicleApprox == nil {
		in.ShowVehicleApprox = defaults.ShowVehicleApprox
	}
	if strings.TrimSpace(in.Label) == "" {
		in.Label = defaults.Label
	}
	return s.Links.Create(ctx, tenantID, jobID, actorID, in)
}

func (s *Service) BuildProofPack(ctx context.Context, tenantID, jobID, templateID string) (fieldservice.ProofPack, error) {
	ext, err := s.GetJobExt(ctx, tenantID, jobID)
	if err != nil {
		return fieldservice.ProofPack{}, err
	}
	var reference, customerName, status, priority string
	err = s.Pool.QueryRow(ctx, `
		SELECT reference, customer_name, status, priority
		FROM jobs WHERE id=$1 AND tenant_id=$2`, jobID, tenantID).Scan(
		&reference, &customerName, &status, &priority,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return fieldservice.ProofPack{}, apperr.NotFound("job")
	}
	if err != nil {
		return fieldservice.ProofPack{}, err
	}
	if strings.TrimSpace(ext.Priority) != "" {
		priority = ext.Priority
	}

	var tenantName, reportHeader, reportFooter string
	_ = s.Pool.QueryRow(ctx, `
		SELECT name, COALESCE(report_header,''), COALESCE(report_footer,'')
		FROM tenants WHERE id=$1`, tenantID).Scan(&tenantName, &reportHeader, &reportFooter)

	rows, err := s.Pool.Query(ctx, `
		SELECT id, stop_id, signed_by, notes, COALESCE(photo_key,''), COALESCE(signature_key,''),
		       COALESCE(lat,0), COALESCE(lng,0), captured_at, COALESCE(captured_by,'')
		FROM job_pods
		WHERE tenant_id=$1 AND job_id=$2
		ORDER BY captured_at ASC`, tenantID, jobID)
	if err != nil {
		return fieldservice.ProofPack{}, err
	}
	defer rows.Close()

	pods := make([]fieldservice.PODEvidence, 0)
	blobs := map[string][]byte{}
	for rows.Next() {
		var p fieldservice.PODEvidence
		if err := rows.Scan(
			&p.ID, &p.StopID, &p.SignedBy, &p.Notes, &p.PhotoKey, &p.SignatureKey,
			&p.Lat, &p.Lng, &p.CapturedAt, &p.CapturedBy,
		); err != nil {
			return fieldservice.ProofPack{}, err
		}
		p.HasPhoto = p.PhotoKey != ""
		p.HasSignature = p.SignatureKey != ""
		if p.HasPhoto && s.Storage != nil {
			if data, err := s.readBlob(ctx, p.PhotoKey); err == nil {
				path := fieldservice.BlobPathForPOD(p.ID, "photo", p.PhotoKey)
				blobs[path] = data
			}
		}
		if p.HasSignature && s.Storage != nil {
			if data, err := s.readBlob(ctx, p.SignatureKey); err == nil {
				path := fieldservice.BlobPathForPOD(p.ID, "signature", p.SignatureKey)
				blobs[path] = data
			}
		}
		pods = append(pods, p)
	}
	if err := rows.Err(); err != nil {
		return fieldservice.ProofPack{}, err
	}

	tmpl, err := s.resolveProofPackTemplate(ctx, tenantID, templateID)
	if err != nil {
		return fieldservice.ProofPack{}, err
	}

	meta := fieldservice.ProofPackMeta{
		JobID:        jobID,
		Reference:    reference,
		CustomerName: customerName,
		CustomerRef:  ext.CustomerRef,
		Status:       status,
		Priority:     priority,
		TenantName:   tenantName,
		ReportHeader: reportHeader,
		ReportFooter: reportFooter,
		GeneratedAt:  time.Now().UTC(),
		PODs:         pods,
		Locale:       tmpl.Locale,
	}
	return fieldservice.BuildProofPackArchive(meta, blobs, tmpl)
}

func (s *Service) readBlob(ctx context.Context, key string) ([]byte, error) {
	obj, err := s.Storage.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer obj.Body.Close()
	return io.ReadAll(obj.Body)
}

// ListDueSLABreaches returns open jobs past sla_due_at with no breach event yet (worker poll).
func (s *Service) ListDueSLABreaches(ctx context.Context, limit int) ([]fieldservice.DueSLABreach, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	now := time.Now().UTC()
	rows, err := s.Pool.Query(ctx, `
		SELECT e.tenant_id, e.job_id, COALESCE(j.vehicle_id,''), j.reference, j.status, e.sla_due_at
		FROM field_service_job_ext e
		INNER JOIN jobs j ON j.id = e.job_id AND j.tenant_id = e.tenant_id
		WHERE e.sla_due_at IS NOT NULL
		  AND e.sla_due_at < $1
		  AND LOWER(j.status) NOT IN ('completed', 'cancelled', 'failed')
		  AND NOT EXISTS (
		    SELECT 1 FROM field_service_sla_events se
		    WHERE se.tenant_id = e.tenant_id AND se.job_id = e.job_id AND se.kind = 'breached'
		  )
		ORDER BY e.sla_due_at ASC
		LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]fieldservice.DueSLABreach, 0)
	for rows.Next() {
		var d fieldservice.DueSLABreach
		if err := rows.Scan(&d.TenantID, &d.JobID, &d.VehicleID, &d.Reference, &d.Status, &d.SLADueAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ListDueSLARescues returns completed jobs with a breach but no rescue yet.
func (s *Service) ListDueSLARescues(ctx context.Context, limit int) ([]fieldservice.DueSLARescue, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT e.tenant_id, e.job_id, COALESCE(j.vehicle_id,''), j.reference, j.status, e.sla_due_at, j.updated_at
		FROM field_service_job_ext e
		INNER JOIN jobs j ON j.id = e.job_id AND j.tenant_id = e.tenant_id
		WHERE LOWER(j.status) = 'completed'
		  AND EXISTS (
		    SELECT 1 FROM field_service_sla_events se
		    WHERE se.tenant_id = e.tenant_id AND se.job_id = e.job_id AND se.kind = 'breached'
		  )
		  AND NOT EXISTS (
		    SELECT 1 FROM field_service_sla_events se
		    WHERE se.tenant_id = e.tenant_id AND se.job_id = e.job_id AND se.kind = 'rescued'
		  )
		ORDER BY j.updated_at ASC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]fieldservice.DueSLARescue, 0)
	for rows.Next() {
		var d fieldservice.DueSLARescue
		if err := rows.Scan(&d.TenantID, &d.JobID, &d.VehicleID, &d.Reference, &d.Status, &d.SLADueAt, &d.CompletedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// LookupOpenJobForRescue returns rescue candidate when job is completed with prior breach.
func (s *Service) LookupOpenJobForRescue(ctx context.Context, tenantID, jobID string) (fieldservice.DueSLARescue, bool, error) {
	var d fieldservice.DueSLARescue
	err := s.Pool.QueryRow(ctx, `
		SELECT e.tenant_id, e.job_id, COALESCE(j.vehicle_id,''), j.reference, j.status, e.sla_due_at, j.updated_at
		FROM field_service_job_ext e
		INNER JOIN jobs j ON j.id = e.job_id AND j.tenant_id = e.tenant_id
		WHERE e.tenant_id=$1 AND e.job_id=$2
		  AND LOWER(j.status) = 'completed'
		  AND EXISTS (
		    SELECT 1 FROM field_service_sla_events se
		    WHERE se.tenant_id = e.tenant_id AND se.job_id = e.job_id AND se.kind = 'breached'
		  )
		  AND NOT EXISTS (
		    SELECT 1 FROM field_service_sla_events se
		    WHERE se.tenant_id = e.tenant_id AND se.job_id = e.job_id AND se.kind = 'rescued'
		  )`, tenantID, jobID).Scan(
		&d.TenantID, &d.JobID, &d.VehicleID, &d.Reference, &d.Status, &d.SLADueAt, &d.CompletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return fieldservice.DueSLARescue{}, false, nil
	}
	if err != nil {
		return fieldservice.DueSLARescue{}, false, err
	}
	return d, true, nil
}

// RecordSLAEvent inserts once by dedupe_key. Returns created=false on conflict.
func (s *Service) RecordSLAEvent(ctx context.Context, tenantID string, in fieldservice.RecordSLAEventInput) (fieldservice.SLAEvent, bool, error) {
	dedupe := strings.TrimSpace(in.DedupeKey)
	if dedupe == "" {
		return fieldservice.SLAEvent{}, false, apperr.Validation("dedupeKey required")
	}
	kind := strings.TrimSpace(in.Kind)
	if kind != fieldservice.SLAEventBreached && kind != fieldservice.SLAEventRescued {
		return fieldservice.SLAEvent{}, false, apperr.Validation("kind must be breached or rescued")
	}
	jobID := strings.TrimSpace(in.JobID)
	if jobID == "" {
		return fieldservice.SLAEvent{}, false, apperr.Validation("jobId required")
	}
	occurred := in.OccurredAt.UTC()
	if occurred.IsZero() {
		occurred = time.Now().UTC()
	}
	now := time.Now().UTC()
	ev := fieldservice.SLAEvent{
		ID: ids.New("fse"), TenantID: tenantID, JobID: jobID, Kind: kind,
		SLADueAt: in.SLADueAt, AlertID: strings.TrimSpace(in.AlertID), DedupeKey: dedupe,
		OccurredAt: occurred, CreatedAt: now,
	}
	tag, err := s.Pool.Exec(ctx, `
		INSERT INTO field_service_sla_events (
			id, tenant_id, job_id, kind, sla_due_at, alert_id, dedupe_key, occurred_at, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (tenant_id, dedupe_key) DO NOTHING`,
		ev.ID, tenantID, ev.JobID, ev.Kind, ev.SLADueAt, ev.AlertID, ev.DedupeKey, ev.OccurredAt, ev.CreatedAt,
	)
	if err != nil {
		return fieldservice.SLAEvent{}, false, err
	}
	if tag.RowsAffected() == 0 {
		return fieldservice.SLAEvent{}, false, nil
	}
	return ev, true, nil
}

func (s *Service) SetSLAEventAlertID(ctx context.Context, tenantID, eventID, alertID string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE field_service_sla_events SET alert_id=$3
		WHERE tenant_id=$1 AND id=$2`, tenantID, eventID, strings.TrimSpace(alertID))
	return err
}

// SLAReport aggregates field-service jobs with SLA due in [from, to).
func (s *Service) SLAReport(ctx context.Context, tenantID string, opts fieldservice.SLAReportOpts) (fieldservice.SLAReport, error) {
	from := opts.From.UTC()
	to := opts.To.UTC()
	if from.IsZero() || to.IsZero() || !to.After(from) {
		return fieldservice.SLAReport{}, apperr.Validation("from/to required and to must be after from")
	}
	now := time.Now().UTC()
	rows, err := s.Pool.Query(ctx, `
		SELECT j.id, j.reference, j.customer_name, e.customer_ref, j.status,
		       COALESCE(NULLIF(e.priority,''), j.priority), e.sla_due_at, j.updated_at,
		       (SELECT MIN(se.occurred_at) FROM field_service_sla_events se
		        WHERE se.tenant_id = e.tenant_id AND se.job_id = e.job_id AND se.kind = 'breached'),
		       (SELECT MIN(se.occurred_at) FROM field_service_sla_events se
		        WHERE se.tenant_id = e.tenant_id AND se.job_id = e.job_id AND se.kind = 'rescued')
		FROM field_service_job_ext e
		INNER JOIN jobs j ON j.id = e.job_id AND j.tenant_id = e.tenant_id
		WHERE e.tenant_id=$1
		  AND e.sla_due_at IS NOT NULL
		  AND e.sla_due_at >= $2 AND e.sla_due_at < $3
		ORDER BY e.sla_due_at ASC
		LIMIT 2000`, tenantID, from, to)
	if err != nil {
		return fieldservice.SLAReport{}, err
	}
	defer rows.Close()

	report := fieldservice.SLAReport{
		From: from, To: to, Items: make([]fieldservice.SLAReportRow, 0),
	}
	for rows.Next() {
		var row fieldservice.SLAReportRow
		var updatedAt time.Time
		if err := rows.Scan(
			&row.JobID, &row.Reference, &row.CustomerName, &row.CustomerRef, &row.Status,
			&row.Priority, &row.SLADueAt, &updatedAt, &row.BreachedAt, &row.RescuedAt,
		); err != nil {
			return fieldservice.SLAReport{}, err
		}
		st := strings.ToLower(strings.TrimSpace(row.Status))
		done := st == "completed" || st == "cancelled" || st == "failed"
		switch {
		case row.RescuedAt != nil:
			row.Outcome = "rescued"
			report.Rescued++
			if st == "completed" {
				t := updatedAt.UTC()
				row.CompletedAt = &t
			}
		case row.BreachedAt != nil && done:
			row.Outcome = "breached"
			report.Breached++
			if st == "completed" {
				t := updatedAt.UTC()
				row.CompletedAt = &t
			}
		case row.BreachedAt != nil || (row.SLADueAt != nil && !done && now.After(row.SLADueAt.UTC())):
			row.Outcome = "open_breached"
			report.OpenBreached++
		case done:
			row.Outcome = "on_time"
			report.OnTime++
			if st == "completed" {
				t := updatedAt.UTC()
				row.CompletedAt = &t
			}
		default:
			row.Outcome = "open_ok"
			report.OpenOK++
		}
		report.JobsWithSLA++
		report.Items = append(report.Items, row)
	}
	if err := rows.Err(); err != nil {
		return fieldservice.SLAReport{}, err
	}
	closed := report.OnTime + report.Breached + report.Rescued
	if closed > 0 {
		rate := float64(report.OnTime) / float64(closed) * 100
		report.OnTimeRatePct = &rate
	}
	return report, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPreset(row rowScanner) (fieldservice.Preset, error) {
	var p fieldservice.Preset
	var raw []byte
	if err := row.Scan(
		&p.ID, &p.TenantID, &p.Name, &p.Industry, &p.CustomerName, &p.Priority, &p.Notes, &p.BranchID,
		&p.SLAHours, &p.DefaultWindowMinutes, &raw, &p.Active, &p.CreatedAt, &p.UpdatedAt,
	); err != nil {
		return fieldservice.Preset{}, err
	}
	p.Stops = []fieldservice.PresetStop{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &p.Stops)
	}
	return p, nil
}

func (s *Service) scanPresetRow(ctx context.Context, q string, args ...any) (fieldservice.Preset, error) {
	row := s.Pool.QueryRow(ctx, q, args...)
	return scanPreset(row)
}

func (s *Service) resolveProofPackTemplate(ctx context.Context, tenantID, templateID string) (fieldservice.ProofPackTemplate, error) {
	templateID = strings.TrimSpace(templateID)
	if templateID != "" {
		return s.GetProofPackTemplate(ctx, tenantID, templateID)
	}
	var id string
	err := s.Pool.QueryRow(ctx, `
		SELECT id FROM field_service_proof_pack_templates
		WHERE tenant_id=$1 AND is_default=true LIMIT 1`, tenantID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return fieldservice.LegacyProofPackTemplate(), nil
	}
	if err != nil {
		return fieldservice.ProofPackTemplate{}, err
	}
	return s.GetProofPackTemplate(ctx, tenantID, id)
}

func (s *Service) ListProofPackTemplates(ctx context.Context, tenantID string) ([]fieldservice.ProofPackTemplate, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, name, locale, is_default, include_branding, include_customer,
		       include_reference, include_priority, include_pod_notes, include_pod_geo,
		       include_summary_pdf, created_at, updated_at
		FROM field_service_proof_pack_templates
		WHERE tenant_id=$1
		ORDER BY is_default DESC, name ASC
		LIMIT 100`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]fieldservice.ProofPackTemplate, 0)
	for rows.Next() {
		t, err := scanProofPackTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) GetProofPackTemplate(ctx context.Context, tenantID, id string) (fieldservice.ProofPackTemplate, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, locale, is_default, include_branding, include_customer,
		       include_reference, include_priority, include_pod_notes, include_pod_geo,
		       include_summary_pdf, created_at, updated_at
		FROM field_service_proof_pack_templates
		WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	t, err := scanProofPackTemplate(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return fieldservice.ProofPackTemplate{}, apperr.NotFound("proof pack template")
	}
	return t, err
}

func (s *Service) CreateProofPackTemplate(ctx context.Context, tenantID string, in fieldservice.CreateProofPackTemplateInput) (fieldservice.ProofPackTemplate, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return fieldservice.ProofPackTemplate{}, apperr.Validation("name is required", apperr.FieldIssue{Field: "name", Issue: "required"})
	}
	if len(name) > 120 {
		return fieldservice.ProofPackTemplate{}, apperr.Validation("name is too long", apperr.FieldIssue{Field: "name", Issue: "too_long"})
	}
	locale, err := normalizeTemplateLocale(in.Locale)
	if err != nil {
		return fieldservice.ProofPackTemplate{}, err
	}
	var count int
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM field_service_proof_pack_templates WHERE tenant_id=$1`, tenantID).Scan(&count); err != nil {
		return fieldservice.ProofPackTemplate{}, err
	}
	if count >= fieldservice.MaxProofPackTemplates {
		return fieldservice.ProofPackTemplate{}, apperr.Validation("too many proof pack templates", apperr.FieldIssue{Field: "name", Issue: "limit"})
	}
	tmpl := fieldservice.LegacyProofPackTemplate()
	tmpl.ID = ids.New("ppt")
	tmpl.TenantID = tenantID
	tmpl.Name = name
	tmpl.Locale = locale
	tmpl.IsDefault = in.IsDefault != nil && *in.IsDefault
	applyBoolPtr := func(dst *bool, src *bool) {
		if src != nil {
			*dst = *src
		}
	}
	applyBoolPtr(&tmpl.IncludeBranding, in.IncludeBranding)
	applyBoolPtr(&tmpl.IncludeCustomer, in.IncludeCustomer)
	applyBoolPtr(&tmpl.IncludeReference, in.IncludeReference)
	applyBoolPtr(&tmpl.IncludePriority, in.IncludePriority)
	applyBoolPtr(&tmpl.IncludePodNotes, in.IncludePodNotes)
	applyBoolPtr(&tmpl.IncludePodGeo, in.IncludePodGeo)
	applyBoolPtr(&tmpl.IncludeSummaryPdf, in.IncludeSummaryPdf)
	now := time.Now().UTC()
	tmpl.CreatedAt = now
	tmpl.UpdatedAt = now

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return fieldservice.ProofPackTemplate{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if tmpl.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE field_service_proof_pack_templates SET is_default=false WHERE tenant_id=$1 AND is_default=true`, tenantID); err != nil {
			return fieldservice.ProofPackTemplate{}, err
		}
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO field_service_proof_pack_templates (
			id, tenant_id, name, locale, is_default, include_branding, include_customer,
			include_reference, include_priority, include_pod_notes, include_pod_geo,
			include_summary_pdf, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		tmpl.ID, tenantID, tmpl.Name, tmpl.Locale, tmpl.IsDefault, tmpl.IncludeBranding, tmpl.IncludeCustomer,
		tmpl.IncludeReference, tmpl.IncludePriority, tmpl.IncludePodNotes, tmpl.IncludePodGeo,
		tmpl.IncludeSummaryPdf, now, now,
	)
	if err != nil {
		return fieldservice.ProofPackTemplate{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return fieldservice.ProofPackTemplate{}, err
	}
	return tmpl, nil
}

func (s *Service) PatchProofPackTemplate(ctx context.Context, tenantID, id string, in fieldservice.PatchProofPackTemplateInput) (fieldservice.ProofPackTemplate, error) {
	cur, err := s.GetProofPackTemplate(ctx, tenantID, id)
	if err != nil {
		return fieldservice.ProofPackTemplate{}, err
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return fieldservice.ProofPackTemplate{}, apperr.Validation("name is required", apperr.FieldIssue{Field: "name", Issue: "required"})
		}
		cur.Name = name
	}
	if in.Locale != nil {
		loc, err := normalizeTemplateLocale(*in.Locale)
		if err != nil {
			return fieldservice.ProofPackTemplate{}, err
		}
		cur.Locale = loc
	}
	if in.IsDefault != nil {
		cur.IsDefault = *in.IsDefault
	}
	apply := func(dst *bool, src *bool) {
		if src != nil {
			*dst = *src
		}
	}
	apply(&cur.IncludeBranding, in.IncludeBranding)
	apply(&cur.IncludeCustomer, in.IncludeCustomer)
	apply(&cur.IncludeReference, in.IncludeReference)
	apply(&cur.IncludePriority, in.IncludePriority)
	apply(&cur.IncludePodNotes, in.IncludePodNotes)
	apply(&cur.IncludePodGeo, in.IncludePodGeo)
	apply(&cur.IncludeSummaryPdf, in.IncludeSummaryPdf)
	now := time.Now().UTC()

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return fieldservice.ProofPackTemplate{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if cur.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE field_service_proof_pack_templates SET is_default=false WHERE tenant_id=$1 AND is_default=true AND id<>$2`, tenantID, id); err != nil {
			return fieldservice.ProofPackTemplate{}, err
		}
	}
	_, err = tx.Exec(ctx, `
		UPDATE field_service_proof_pack_templates SET
			name=$3, locale=$4, is_default=$5, include_branding=$6, include_customer=$7,
			include_reference=$8, include_priority=$9, include_pod_notes=$10, include_pod_geo=$11,
			include_summary_pdf=$12, updated_at=$13
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, cur.Name, cur.Locale, cur.IsDefault, cur.IncludeBranding, cur.IncludeCustomer,
		cur.IncludeReference, cur.IncludePriority, cur.IncludePodNotes, cur.IncludePodGeo,
		cur.IncludeSummaryPdf, now,
	)
	if err != nil {
		return fieldservice.ProofPackTemplate{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return fieldservice.ProofPackTemplate{}, err
	}
	cur.UpdatedAt = now
	return cur, nil
}

func (s *Service) DeleteProofPackTemplate(ctx context.Context, tenantID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM field_service_proof_pack_templates WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("proof pack template")
	}
	return nil
}

func scanProofPackTemplate(row rowScanner) (fieldservice.ProofPackTemplate, error) {
	var t fieldservice.ProofPackTemplate
	err := row.Scan(
		&t.ID, &t.TenantID, &t.Name, &t.Locale, &t.IsDefault, &t.IncludeBranding, &t.IncludeCustomer,
		&t.IncludeReference, &t.IncludePriority, &t.IncludePodNotes, &t.IncludePodGeo,
		&t.IncludeSummaryPdf, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return fieldservice.ProofPackTemplate{}, err
	}
	t.CreatedAt = t.CreatedAt.UTC()
	t.UpdatedAt = t.UpdatedAt.UTC()
	return t, nil
}

func normalizeTemplateLocale(v string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "en":
		return "en", nil
	case "fr":
		return "fr", nil
	case "ar":
		return "ar", nil
	default:
		return "", apperr.Validation("locale must be en, fr, or ar", apperr.FieldIssue{Field: "locale", Issue: "invalid"})
	}
}
