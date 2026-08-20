package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/geo"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type JobRepo struct{ Pool *pgxpool.Pool }

type Service struct {
	Repo *JobRepo
	Bus  eventbus.Bus
}

func (s *Service) publish(ctx context.Context, typ eventbus.Type, tenantID, idem string, payload map[string]any) {
	if s.Bus == nil {
		return
	}
	_ = s.Bus.Publish(ctx, eventbus.Envelope{
		Type:           typ,
		TenantID:       tenantID,
		OccurredAt:     time.Now().UTC(),
		IdempotencyKey: idem,
		Producer:       "dispatch",
		Payload:        payload,
	})
}

func (s *Service) appendEvent(ctx context.Context, tenantID, jobID, stopID, typ, actorID string, payload map[string]any) error {
	if payload == nil {
		payload = map[string]any{}
	}
	b, _ := json.Marshal(payload)
	_, err := s.Repo.Pool.Exec(ctx, `
		INSERT INTO job_events (id, tenant_id, job_id, stop_id, type, actor_id, payload, at)
		VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,now())`,
		ids.New("jevt"), tenantID, jobID, stopID, typ, actorID, string(b))
	return err
}

const jobCols = `id, tenant_id, reference, customer_name, priority, status, vehicle_id, driver_id, asset_id,
	scheduled_start, scheduled_end, notes, created_by, created_at, updated_at, COALESCE(branch_id,''),
	COALESCE(template_id,''), COALESCE(required_payload_kg,0), COALESCE(required_license_class,''), COALESCE(failure_reason_code,''),
	COALESCE(quoted_revenue,0)`

func scanJob(scan func(dest ...any) error) (dispatch.Job, error) {
	var j dispatch.Job
	var start, end *time.Time
	err := scan(
		&j.ID, &j.TenantID, &j.Reference, &j.CustomerName, &j.Priority, &j.Status,
		&j.VehicleID, &j.DriverID, &j.AssetID, &start, &end, &j.Notes, &j.CreatedBy, &j.CreatedAt, &j.UpdatedAt, &j.BranchID,
		&j.TemplateID, &j.RequiredPayloadKg, &j.RequiredLicenseClass, &j.FailureReasonCode, &j.QuotedRevenue,
	)
	if err != nil {
		return j, err
	}
	j.ScheduledStart = start
	j.ScheduledEnd = end
	return j, nil
}

func (r *JobRepo) getJob(ctx context.Context, tenantID, id string) (dispatch.Job, error) {
	row := r.Pool.QueryRow(ctx, `SELECT `+jobCols+` FROM jobs WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	j, err := scanJob(row.Scan)
	if err != nil {
		return dispatch.Job{}, apperr.NotFound("job")
	}
	return j, nil
}

func (r *JobRepo) listStops(ctx context.Context, tenantID, jobID string) ([]dispatch.Stop, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, job_id, seq, kind, site_id, address, lat, lng,
			window_start, window_end, status, eta_at, arrived_at, completed_at, geofence_id, late_notified
		FROM job_stops WHERE tenant_id=$1 AND job_id=$2 ORDER BY seq`, tenantID, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dispatch.Stop
	for rows.Next() {
		var st dispatch.Stop
		if err := rows.Scan(
			&st.ID, &st.TenantID, &st.JobID, &st.Seq, &st.Kind, &st.SiteID, &st.Address, &st.Lat, &st.Lng,
			&st.WindowStart, &st.WindowEnd, &st.Status, &st.EtaAt, &st.ArrivedAt, &st.CompletedAt, &st.GeofenceID, &st.LateNotified,
		); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	if out == nil {
		out = []dispatch.Stop{}
	}
	return out, rows.Err()
}

func (r *JobRepo) enrichJob(ctx context.Context, j *dispatch.Job) {
	if j.VehicleID != "" {
		_ = r.Pool.QueryRow(ctx, `SELECT plate FROM vehicles WHERE id=$1 AND tenant_id=$2`, j.VehicleID, j.TenantID).Scan(&j.VehiclePlate)
	}
	if j.DriverID != "" {
		_ = r.Pool.QueryRow(ctx, `SELECT name FROM drivers WHERE id=$1 AND tenant_id=$2`, j.DriverID, j.TenantID).Scan(&j.DriverName)
	}
	stops, err := r.listStops(ctx, j.TenantID, j.ID)
	if err == nil {
		for i := range stops {
			pod, err := r.getPODForStop(ctx, j.TenantID, stops[i].ID)
			if err == nil {
				p := pod
				stops[i].POD = &p
			}
		}
		j.Stops = stops
	}
}

func (r *JobRepo) getPODForStop(ctx context.Context, tenantID, stopID string) (dispatch.POD, error) {
	var p dispatch.POD
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, job_id, stop_id, signed_by, notes, photo_key, signature_key, lat, lng, captured_at, captured_by
		FROM job_pods WHERE tenant_id=$1 AND stop_id=$2 ORDER BY captured_at DESC LIMIT 1`, tenantID, stopID).
		Scan(&p.ID, &p.TenantID, &p.JobID, &p.StopID, &p.SignedBy, &p.Notes, &p.PhotoKey, &p.SignatureKey, &p.Lat, &p.Lng, &p.CapturedAt, &p.CapturedBy)
	if err != nil {
		return p, err
	}
	if p.PhotoKey != "" {
		p.PhotoURL = "/api/v1/jobs/pods/" + p.ID + "/photo"
	}
	if p.SignatureKey != "" {
		p.SignatureURL = "/api/v1/jobs/pods/" + p.ID + "/signature"
	}
	return p, nil
}

func (s *Service) ListJobs(ctx context.Context, tenantID string, f dispatch.ListFilter) ([]dispatch.Job, int, error) {
	if f.Limit <= 0 {
		f.Limit = 50
	}
	where := []string{"tenant_id=$1"}
	args := []any{tenantID}
	n := 2
	if f.Status != "" {
		where = append(where, fmt.Sprintf("status=$%d", n))
		args = append(args, f.Status)
		n++
	}
	if f.DriverID != "" {
		where = append(where, fmt.Sprintf("driver_id=$%d", n))
		args = append(args, f.DriverID)
		n++
	}
	if f.VehicleID != "" {
		where = append(where, fmt.Sprintf("vehicle_id=$%d", n))
		args = append(args, f.VehicleID)
		n++
	}
	if f.BranchID != "" {
		where = append(where, fmt.Sprintf("branch_id=$%d", n))
		args = append(args, f.BranchID)
		n++
	} else if f.BranchIDs != nil {
		ids := *f.BranchIDs
		if len(ids) == 0 {
			where = append(where, `(branch_id='' OR branch_id IS NULL)`)
		} else {
			where = append(where, fmt.Sprintf(`(branch_id='' OR branch_id = ANY($%d))`, n))
			args = append(args, ids)
			n++
		}
	}
	clause := strings.Join(where, " AND ")
	var total int
	_ = s.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM jobs WHERE `+clause, args...).Scan(&total)
	args = append(args, f.Limit, f.Offset)
	rows, err := s.Repo.Pool.Query(ctx, fmt.Sprintf(`
		SELECT %s FROM jobs WHERE %s
		ORDER BY updated_at DESC LIMIT $%d OFFSET $%d`, jobCols, clause, n, n+1), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []dispatch.Job
	for rows.Next() {
		j, err := scanJob(rows.Scan)
		if err != nil {
			return nil, 0, err
		}
		s.Repo.enrichJob(ctx, &j)
		out = append(out, j)
	}
	if out == nil {
		out = []dispatch.Job{}
	}
	return out, total, rows.Err()
}

func (s *Service) ListJobsForDriver(ctx context.Context, tenantID, driverID string) ([]dispatch.Job, error) {
	items, _, err := s.ListJobs(ctx, tenantID, dispatch.ListFilter{DriverID: driverID, Limit: 100})
	return items, err
}

func (s *Service) GetJob(ctx context.Context, tenantID, id string) (dispatch.Job, error) {
	j, err := s.Repo.getJob(ctx, tenantID, id)
	if err != nil {
		return j, err
	}
	s.Repo.enrichJob(ctx, &j)
	return j, nil
}

func (s *Service) CreateJob(ctx context.Context, tenantID string, in dispatch.CreateJobInput) (dispatch.Job, error) {
	status := dispatch.StatusDraft
	if in.VehicleID != "" && in.DriverID != "" {
		status = dispatch.StatusAssigned
	} else if in.VehicleID == "" && in.DriverID == "" {
		status = dispatch.StatusUnassigned
	}
	if in.Priority == "" {
		in.Priority = "Medium"
	}
	j := dispatch.Job{
		ID:             ids.New("job"),
		TenantID:       tenantID,
		Reference:      in.Reference,
		CustomerName:   in.CustomerName,
		Priority:       in.Priority,
		Status:         status,
		VehicleID:      in.VehicleID,
		DriverID:       in.DriverID,
		AssetID:        in.AssetID,
		BranchID:       in.BranchID,
		TemplateID:     in.TemplateID,
		RequiredPayloadKg: in.RequiredPayloadKg,
		RequiredLicenseClass: in.RequiredLicenseClass,
		QuotedRevenue:        in.QuotedRevenue,
		ScheduledStart: in.ScheduledStart,
		ScheduledEnd:   in.ScheduledEnd,
		Notes:          in.Notes,
		CreatedBy:      in.CreatedBy,
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}
	if j.Reference == "" {
		j.Reference = strings.ToUpper(j.ID[:8])
	}
	_, err := s.Repo.Pool.Exec(ctx, `
		INSERT INTO jobs (id, tenant_id, reference, customer_name, priority, status, vehicle_id, driver_id, asset_id,
			scheduled_start, scheduled_end, notes, created_by, created_at, updated_at, branch_id,
			template_id, required_payload_kg, required_license_class, quoted_revenue)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`,
		j.ID, j.TenantID, j.Reference, j.CustomerName, j.Priority, j.Status, j.VehicleID, j.DriverID, j.AssetID,
		j.ScheduledStart, j.ScheduledEnd, j.Notes, j.CreatedBy, j.CreatedAt, j.UpdatedAt, j.BranchID,
		j.TemplateID, j.RequiredPayloadKg, j.RequiredLicenseClass, j.QuotedRevenue)
	if err != nil {
		return dispatch.Job{}, err
	}
	for i, st := range in.Stops {
		st.Seq = i
		if _, err := s.insertStop(ctx, tenantID, j.ID, st); err != nil {
			return dispatch.Job{}, err
		}
	}
	_ = s.appendEvent(ctx, tenantID, j.ID, "", "job.created", in.CreatedBy, map[string]any{"reference": j.Reference})
	s.publish(ctx, eventbus.TypeJobCreated, tenantID, "job.created:"+j.ID, map[string]any{
		"jobId": j.ID, "reference": j.Reference,
	})
	return s.GetJob(ctx, tenantID, j.ID)
}

func (s *Service) insertStop(ctx context.Context, tenantID, jobID string, in dispatch.StopInput) (dispatch.Stop, error) {
	kind := in.Kind
	if kind == "" {
		kind = dispatch.StopDelivery
	}
	st := dispatch.Stop{
		ID:          ids.New("jstop"),
		TenantID:    tenantID,
		JobID:       jobID,
		Seq:         in.Seq,
		Kind:        kind,
		SiteID:      in.SiteID,
		Address:     in.Address,
		Lat:         in.Lat,
		Lng:         in.Lng,
		WindowStart: in.WindowStart,
		WindowEnd:   in.WindowEnd,
		Status:      dispatch.StopPending,
		GeofenceID:  in.GeofenceID,
	}
	if in.ID != "" {
		st.ID = in.ID
	}
	_, err := s.Repo.Pool.Exec(ctx, `
		INSERT INTO job_stops (id, tenant_id, job_id, seq, kind, site_id, address, lat, lng,
			window_start, window_end, status, geofence_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		st.ID, st.TenantID, st.JobID, st.Seq, st.Kind, st.SiteID, st.Address, st.Lat, st.Lng,
		st.WindowStart, st.WindowEnd, st.Status, st.GeofenceID)
	return st, err
}

func (s *Service) UpdateJob(ctx context.Context, tenantID, id string, in dispatch.UpdateJobInput) (dispatch.Job, error) {
	j, err := s.Repo.getJob(ctx, tenantID, id)
	if err != nil {
		return j, err
	}
	if in.Reference != nil {
		j.Reference = *in.Reference
	}
	if in.CustomerName != nil {
		j.CustomerName = *in.CustomerName
	}
	if in.Priority != nil {
		j.Priority = *in.Priority
	}
	if in.Notes != nil {
		j.Notes = *in.Notes
	}
	if in.AssetID != nil {
		j.AssetID = *in.AssetID
	}
	if in.QuotedRevenue != nil {
		if *in.QuotedRevenue < 0 {
			return j, apperr.Validation("quotedRevenue must be >= 0", apperr.FieldIssue{Field: "quotedRevenue", Issue: "invalid"})
		}
		j.QuotedRevenue = *in.QuotedRevenue
	}
	if in.ScheduledStart != nil {
		j.ScheduledStart = in.ScheduledStart
	}
	if in.ScheduledEnd != nil {
		j.ScheduledEnd = in.ScheduledEnd
	}
	j.UpdatedAt = time.Now().UTC()
	_, err = s.Repo.Pool.Exec(ctx, `
		UPDATE jobs SET reference=$3, customer_name=$4, priority=$5, notes=$6, asset_id=$7,
			scheduled_start=$8, scheduled_end=$9, updated_at=$10, quoted_revenue=$11
		WHERE id=$1 AND tenant_id=$2`,
		j.ID, tenantID, j.Reference, j.CustomerName, j.Priority, j.Notes, j.AssetID,
		j.ScheduledStart, j.ScheduledEnd, j.UpdatedAt, j.QuotedRevenue)
	if err != nil {
		return j, err
	}
	return s.GetJob(ctx, tenantID, id)
}

func (s *Service) AssignJob(ctx context.Context, tenantID, jobID, vehicleID, driverID, actorID string) (dispatch.Job, []dispatch.Blocker, error) {
	blockers, err := s.CanAssign(ctx, tenantID, vehicleID, driverID)
	if err != nil {
		return dispatch.Job{}, nil, err
	}
	j0, err := s.Repo.getJob(ctx, tenantID, jobID)
	if err != nil {
		return j0, blockers, err
	}
	capBlocks, err := s.capacityGates(ctx, tenantID, j0, vehicleID, driverID)
	if err != nil {
		return dispatch.Job{}, nil, err
	}
	blockers = append(blockers, capBlocks...)
	if dispatch.HasBlockingGate(blockers) {
		return dispatch.Job{}, blockers, apperr.Conflict("assignment blocked")
	}
	j := j0
	if j.Status != dispatch.StatusDraft && j.Status != dispatch.StatusUnassigned && j.Status != dispatch.StatusAssigned {
		return j, blockers, apperr.Validation("job cannot be assigned in status " + j.Status)
	}
	from := j.Status
	j.VehicleID = vehicleID
	j.DriverID = driverID
	j.Status = dispatch.StatusAssigned
	j.UpdatedAt = time.Now().UTC()
	_, err = s.Repo.Pool.Exec(ctx, `
		UPDATE jobs SET vehicle_id=$3, driver_id=$4, status=$5, updated_at=$6 WHERE id=$1 AND tenant_id=$2`,
		jobID, tenantID, vehicleID, driverID, j.Status, j.UpdatedAt)
	if err != nil {
		return j, blockers, err
	}
	// Sync vehicle↔driver when possible.
	_, _ = s.Repo.Pool.Exec(ctx, `UPDATE vehicles SET driver_id=$3, updated_at=now() WHERE id=$1 AND tenant_id=$2`, vehicleID, tenantID, driverID)
	_, _ = s.Repo.Pool.Exec(ctx, `UPDATE drivers SET vehicle_plate=(SELECT plate FROM vehicles WHERE id=$3 AND tenant_id=$2) WHERE id=$1 AND tenant_id=$2`, driverID, tenantID, vehicleID)
	_ = s.appendEvent(ctx, tenantID, jobID, "", "job.assigned", actorID, map[string]any{
		"vehicleId": vehicleID, "driverId": driverID, "from": from,
	})
	s.publish(ctx, eventbus.TypeJobAssigned, tenantID, "job.assigned:"+jobID+":"+j.UpdatedAt.Format(time.RFC3339Nano), map[string]any{
		"jobId": jobID, "vehicleId": vehicleID, "driverId": driverID,
	})
	out, err := s.GetJob(ctx, tenantID, jobID)
	return out, blockers, err
}

func (s *Service) capacityGates(ctx context.Context, tenantID string, job dispatch.Job, vehicleID, driverID string) ([]dispatch.Blocker, error) {
	var blockers []dispatch.Blocker
	if job.RequiredPayloadKg > 0 {
		var capacity float64
		_ = s.Repo.Pool.QueryRow(ctx, `
			SELECT COALESCE(payload_capacity_kg,0) FROM vehicles WHERE id=$1 AND tenant_id=$2`,
			vehicleID, tenantID).Scan(&capacity)
		if capacity > 0 && capacity < job.RequiredPayloadKg {
			blockers = append(blockers, dispatch.Blocker{
				Code: "capacity_insufficient", Message: "vehicle payload capacity below job requirement", Severity: "block",
			})
		}
	}
	if job.RequiredLicenseClass != "" {
		var licenseClass string
		_ = s.Repo.Pool.QueryRow(ctx, `
			SELECT COALESCE(license_class,'') FROM drivers WHERE id=$1 AND tenant_id=$2`,
			driverID, tenantID).Scan(&licenseClass)
		req := strings.ToUpper(strings.TrimSpace(job.RequiredLicenseClass))
		have := strings.ToUpper(strings.TrimSpace(licenseClass))
		if have != req {
			blockers = append(blockers, dispatch.Blocker{
				Code: "license_ineligible", Message: "driver licence class does not meet job requirement", Severity: "block",
			})
		}
	}
	return blockers, nil
}

func (s *Service) SetJobStatus(ctx context.Context, tenantID, jobID, status, reason, actorID string) (dispatch.Job, error) {
	return s.SetJobStatusWithFailure(ctx, tenantID, jobID, status, reason, "", actorID)
}

func (s *Service) SetJobStatusWithFailure(ctx context.Context, tenantID, jobID, status, reason, failureReasonCode, actorID string) (dispatch.Job, error) {
	j, err := s.Repo.getJob(ctx, tenantID, jobID)
	if err != nil {
		return j, err
	}
	if !dispatch.CanTransition(j.Status, status) {
		return j, apperr.Validation("invalid transition from " + j.Status + " to " + status)
	}
	from := j.Status
	j.Status = status
	j.UpdatedAt = time.Now().UTC()
	if status == dispatch.StatusFailed && failureReasonCode != "" {
		j.FailureReasonCode = failureReasonCode
	}
	_, err = s.Repo.Pool.Exec(ctx, `
		UPDATE jobs SET status=$3, updated_at=$4, failure_reason_code=CASE WHEN $3='failed' AND $5<>'' THEN $5 ELSE failure_reason_code END
		WHERE id=$1 AND tenant_id=$2`,
		jobID, tenantID, status, j.UpdatedAt, failureReasonCode)
	if err != nil {
		return j, err
	}
	if status == dispatch.StatusCompleted || status == dispatch.StatusCancelled || status == dispatch.StatusFailed {
		_ = s.ClearDetourOff(ctx, tenantID, jobID)
	}
	_ = s.appendEvent(ctx, tenantID, jobID, "", "job.status_changed", actorID, map[string]any{
		"from": from, "to": status, "reason": reason, "failureReasonCode": failureReasonCode,
	})
	pub := map[string]any{
		"jobId": jobID, "from": from, "to": status,
	}
	if status == dispatch.StatusCompleted {
		plannedM, actualM := s.plannedVsActual(ctx, tenantID, jobID, j.VehicleID)
		if plannedM > 0 || actualM > 0 {
			pub["plannedDistanceM"] = plannedM
			pub["actualDistanceM"] = actualM
			pub["distanceNote"] = "free-flow planned (stop chain); actual = GPS haversine (not traffic)"
			_ = s.appendEvent(ctx, tenantID, jobID, "", "job.route_report", actorID, map[string]any{
				"plannedDistanceM": plannedM, "actualDistanceM": actualM,
			})
		}
	}
	s.publish(ctx, eventbus.TypeJobStatusChanged, tenantID, "job.status:"+jobID+":"+status+":"+j.UpdatedAt.Format(time.RFC3339Nano), pub)
	return s.GetJob(ctx, tenantID, jobID)
}

func (s *Service) Timeline(ctx context.Context, tenantID, jobID string) ([]dispatch.Event, error) {
	if _, err := s.Repo.getJob(ctx, tenantID, jobID); err != nil {
		return nil, err
	}
	rows, err := s.Repo.Pool.Query(ctx, `
		SELECT id, tenant_id, job_id, stop_id, type, actor_id, payload, at
		FROM job_events WHERE tenant_id=$1 AND job_id=$2 ORDER BY at DESC LIMIT 200`, tenantID, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dispatch.Event
	for rows.Next() {
		var e dispatch.Event
		var raw []byte
		if err := rows.Scan(&e.ID, &e.TenantID, &e.JobID, &e.StopID, &e.Type, &e.ActorID, &raw, &e.At); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &e.Payload)
		out = append(out, e)
	}
	if out == nil {
		out = []dispatch.Event{}
	}
	return out, rows.Err()
}

func (s *Service) getStop(ctx context.Context, tenantID, jobID, stopID string) (dispatch.Stop, error) {
	var st dispatch.Stop
	err := s.Repo.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, job_id, seq, kind, site_id, address, lat, lng,
			window_start, window_end, status, eta_at, arrived_at, completed_at, geofence_id, late_notified
		FROM job_stops WHERE id=$1 AND job_id=$2 AND tenant_id=$3`, stopID, jobID, tenantID).
		Scan(&st.ID, &st.TenantID, &st.JobID, &st.Seq, &st.Kind, &st.SiteID, &st.Address, &st.Lat, &st.Lng,
			&st.WindowStart, &st.WindowEnd, &st.Status, &st.EtaAt, &st.ArrivedAt, &st.CompletedAt, &st.GeofenceID, &st.LateNotified)
	if err != nil {
		return st, apperr.NotFound("stop")
	}
	return st, nil
}

func (s *Service) AddStop(ctx context.Context, tenantID, jobID string, in dispatch.StopInput) (dispatch.Stop, error) {
	if _, err := s.Repo.getJob(ctx, tenantID, jobID); err != nil {
		return dispatch.Stop{}, err
	}
	var maxSeq *int
	_ = s.Repo.Pool.QueryRow(ctx, `SELECT max(seq) FROM job_stops WHERE job_id=$1 AND tenant_id=$2`, jobID, tenantID).Scan(&maxSeq)
	seq := 0
	if maxSeq != nil {
		seq = *maxSeq + 1
	}
	in.Seq = seq
	return s.insertStop(ctx, tenantID, jobID, in)
}

func (s *Service) UpdateStop(ctx context.Context, tenantID, jobID, stopID string, in dispatch.StopInput) (dispatch.Stop, error) {
	st, err := s.getStop(ctx, tenantID, jobID, stopID)
	if err != nil {
		return st, err
	}
	if in.Kind != "" {
		st.Kind = in.Kind
	}
	if in.Address != "" {
		st.Address = in.Address
	}
	if in.SiteID != "" {
		st.SiteID = in.SiteID
	}
	st.Lat = in.Lat
	st.Lng = in.Lng
	if in.WindowStart != nil {
		st.WindowStart = in.WindowStart
	}
	if in.WindowEnd != nil {
		st.WindowEnd = in.WindowEnd
	}
	if in.GeofenceID != "" {
		st.GeofenceID = in.GeofenceID
	}
	_, err = s.Repo.Pool.Exec(ctx, `
		UPDATE job_stops SET kind=$4, site_id=$5, address=$6, lat=$7, lng=$8,
			window_start=$9, window_end=$10, geofence_id=$11
		WHERE id=$1 AND job_id=$2 AND tenant_id=$3`,
		stopID, jobID, tenantID, st.Kind, st.SiteID, st.Address, st.Lat, st.Lng,
		st.WindowStart, st.WindowEnd, st.GeofenceID)
	if err != nil {
		return st, err
	}
	return s.getStop(ctx, tenantID, jobID, stopID)
}

func (s *Service) DeleteStop(ctx context.Context, tenantID, jobID, stopID string) error {
	tag, err := s.Repo.Pool.Exec(ctx, `DELETE FROM job_stops WHERE id=$1 AND job_id=$2 AND tenant_id=$3`, stopID, jobID, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("stop")
	}
	return nil
}

func (s *Service) ReorderStops(ctx context.Context, tenantID, jobID string, stopIDs []string) error {
	if _, err := s.Repo.getJob(ctx, tenantID, jobID); err != nil {
		return err
	}
	for i, id := range stopIDs {
		_, err := s.Repo.Pool.Exec(ctx, `UPDATE job_stops SET seq=$4 WHERE id=$1 AND job_id=$2 AND tenant_id=$3`, id, jobID, tenantID, i)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ArriveStop(ctx context.Context, tenantID, jobID, stopID, actorID string) (dispatch.Stop, error) {
	st, err := s.getStop(ctx, tenantID, jobID, stopID)
	if err != nil {
		return st, err
	}
	now := time.Now().UTC()
	st.Status = dispatch.StopArrived
	st.ArrivedAt = &now
	_, err = s.Repo.Pool.Exec(ctx, `
		UPDATE job_stops SET status=$4, arrived_at=$5 WHERE id=$1 AND job_id=$2 AND tenant_id=$3`,
		stopID, jobID, tenantID, st.Status, now)
	if err != nil {
		return st, err
	}
	j, _ := s.Repo.getJob(ctx, tenantID, jobID)
	if j.Status == dispatch.StatusAssigned {
		_, _ = s.SetJobStatus(ctx, tenantID, jobID, dispatch.StatusInProgress, "arrived at stop", actorID)
	}
	_ = s.appendEvent(ctx, tenantID, jobID, stopID, "stop.arrived", actorID, nil)
	s.publish(ctx, eventbus.TypeStopArrived, tenantID, "stop.arrived:"+stopID, map[string]any{
		"jobId": jobID, "stopId": stopID, "vehicleId": j.VehicleID,
	})
	return s.getStop(ctx, tenantID, jobID, stopID)
}

func (s *Service) CompleteStop(ctx context.Context, tenantID, jobID, stopID, actorID string) (dispatch.Stop, error) {
	st, err := s.getStop(ctx, tenantID, jobID, stopID)
	if err != nil {
		return st, err
	}
	if st.Kind == dispatch.StopDelivery {
		if _, err := s.Repo.getPODForStop(ctx, tenantID, stopID); err != nil {
			return st, apperr.Validation("proof of delivery required for delivery stops")
		}
	}
	now := time.Now().UTC()
	_, err = s.Repo.Pool.Exec(ctx, `
		UPDATE job_stops SET status=$4, completed_at=$5 WHERE id=$1 AND job_id=$2 AND tenant_id=$3`,
		stopID, jobID, tenantID, dispatch.StopCompleted, now)
	if err != nil {
		return st, err
	}
	_ = s.appendEvent(ctx, tenantID, jobID, stopID, "stop.completed", actorID, nil)
	s.publish(ctx, eventbus.TypeStopCompleted, tenantID, "stop.completed:"+stopID, map[string]any{
		"jobId": jobID, "stopId": stopID,
	})
	s.maybeCompleteJob(ctx, tenantID, jobID, actorID)
	return s.getStop(ctx, tenantID, jobID, stopID)
}

func (s *Service) SkipStop(ctx context.Context, tenantID, jobID, stopID, actorID string) (dispatch.Stop, error) {
	_, err := s.getStop(ctx, tenantID, jobID, stopID)
	if err != nil {
		return dispatch.Stop{}, err
	}
	_, err = s.Repo.Pool.Exec(ctx, `
		UPDATE job_stops SET status=$4 WHERE id=$1 AND job_id=$2 AND tenant_id=$3`,
		stopID, jobID, tenantID, dispatch.StopSkipped)
	if err != nil {
		return dispatch.Stop{}, err
	}
	_ = s.appendEvent(ctx, tenantID, jobID, stopID, "stop.skipped", actorID, nil)
	s.maybeCompleteJob(ctx, tenantID, jobID, actorID)
	return s.getStop(ctx, tenantID, jobID, stopID)
}

func (s *Service) maybeCompleteJob(ctx context.Context, tenantID, jobID, actorID string) {
	var open int
	_ = s.Repo.Pool.QueryRow(ctx, `
		SELECT count(*) FROM job_stops
		WHERE tenant_id=$1 AND job_id=$2 AND status NOT IN ('completed','skipped','failed')`,
		tenantID, jobID).Scan(&open)
	if open == 0 {
		j, err := s.Repo.getJob(ctx, tenantID, jobID)
		if err == nil && (j.Status == dispatch.StatusInProgress || j.Status == dispatch.StatusAssigned) {
			_, _ = s.SetJobStatus(ctx, tenantID, jobID, dispatch.StatusCompleted, "all stops done", actorID)
		}
	}
}

func (s *Service) SubmitPOD(ctx context.Context, tenantID string, pod dispatch.POD) (dispatch.POD, error) {
	if pod.ID == "" {
		pod.ID = ids.New("pod")
	}
	pod.TenantID = tenantID
	if pod.CapturedAt.IsZero() {
		pod.CapturedAt = time.Now().UTC()
	}
	_, err := s.Repo.Pool.Exec(ctx, `
		INSERT INTO job_pods (id, tenant_id, job_id, stop_id, signed_by, notes, photo_key, signature_key, lat, lng, captured_at, captured_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		pod.ID, tenantID, pod.JobID, pod.StopID, pod.SignedBy, pod.Notes, pod.PhotoKey, pod.SignatureKey,
		pod.Lat, pod.Lng, pod.CapturedAt, pod.CapturedBy)
	if err != nil {
		return pod, err
	}
	_ = s.appendEvent(ctx, tenantID, pod.JobID, pod.StopID, "pod.submitted", pod.CapturedBy, map[string]any{"podId": pod.ID})
	s.publish(ctx, eventbus.TypePODSubmitted, tenantID, "pod.submitted:"+pod.StopID, map[string]any{
		"jobId": pod.JobID, "stopId": pod.StopID, "podId": pod.ID,
	})
	if pod.PhotoKey != "" {
		pod.PhotoURL = "/api/v1/jobs/pods/" + pod.ID + "/photo"
	}
	if pod.SignatureKey != "" {
		pod.SignatureURL = "/api/v1/jobs/pods/" + pod.ID + "/signature"
	}
	return pod, nil
}

func (s *Service) GetPOD(ctx context.Context, tenantID, podID string) (dispatch.POD, error) {
	var p dispatch.POD
	err := s.Repo.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, job_id, stop_id, signed_by, notes, photo_key, signature_key, lat, lng, captured_at, captured_by
		FROM job_pods WHERE id=$1 AND tenant_id=$2`, podID, tenantID).
		Scan(&p.ID, &p.TenantID, &p.JobID, &p.StopID, &p.SignedBy, &p.Notes, &p.PhotoKey, &p.SignatureKey, &p.Lat, &p.Lng, &p.CapturedAt, &p.CapturedBy)
	if err != nil {
		return p, apperr.NotFound("pod")
	}
	if p.PhotoKey != "" {
		p.PhotoURL = "/api/v1/jobs/pods/" + p.ID + "/photo"
	}
	if p.SignatureKey != "" {
		p.SignatureURL = "/api/v1/jobs/pods/" + p.ID + "/signature"
	}
	return p, nil
}

func (s *Service) CanAssign(ctx context.Context, tenantID, vehicleID, driverID string) ([]dispatch.Blocker, error) {
	var blockers []dispatch.Blocker
	if vehicleID == "" {
		blockers = append(blockers, dispatch.Blocker{Code: "missing_assignment", Message: "vehicle required", Severity: "block"})
		return blockers, nil
	}
	var vStatus string
	err := s.Repo.Pool.QueryRow(ctx, `SELECT status FROM vehicles WHERE id=$1 AND tenant_id=$2`, vehicleID, tenantID).Scan(&vStatus)
	if err != nil {
		blockers = append(blockers, dispatch.Blocker{Code: "vehicle_not_found", Message: "vehicle not found", Severity: "block", VehicleID: vehicleID})
		return blockers, nil
	}
	if vStatus == "maintenance" || vStatus == "retired" || vStatus == "critical" {
		blockers = append(blockers, dispatch.Blocker{
			Code: "vehicle_status", Message: "vehicle status is " + vStatus, Severity: "block", VehicleID: vehicleID,
		})
	}
	// Also match by plate for legacy work_orders.vehicle text field.
	var plate string
	_ = s.Repo.Pool.QueryRow(ctx, `SELECT plate FROM vehicles WHERE id=$1 AND tenant_id=$2`, vehicleID, tenantID).Scan(&plate)
	var blockingWOID, blockingWOStatus, blockingWODue string
	_ = s.Repo.Pool.QueryRow(ctx, `
		SELECT id, COALESCE(status,''), COALESCE(due,'')
		FROM work_orders
		WHERE tenant_id=$1
		  AND blocks_dispatch=true
		  AND status NOT IN ('completed','cancelled')
		  AND deleted_at IS NULL
		  AND (COALESCE(vehicle_id,'')=$2 OR COALESCE(vehicle,'')=$2 OR COALESCE(vehicle,'')=$3)
		ORDER BY due, id
		LIMIT 1`, tenantID, vehicleID, plate).Scan(&blockingWOID, &blockingWOStatus, &blockingWODue)
	if blockingWOID != "" {
		blockers = append(blockers, dispatch.Blocker{
			Code:            "blocking_work_order",
			Message:         "open work order blocks dispatch",
			Severity:        "block",
			VehicleID:       vehicleID,
			WorkOrderID:     blockingWOID,
			WorkOrderStatus: blockingWOStatus,
			WorkOrderDue:    blockingWODue,
		})
	}
	// Soft: odometer past due on open work orders (checked at assign, not on every GPS ping).
	var odo float64
	_ = s.Repo.Pool.QueryRow(ctx, `
		SELECT COALESCE(
			(attributes->>'odometer')::float8,
			(attributes->>'odo')::float8,
			(attributes->>'totalDistance')::float8,
			0)
		FROM vehicle_current_state WHERE vehicle_id=$1 AND tenant_id=$2`,
		vehicleID, tenantID).Scan(&odo)
	if odo > 0 {
		var overdue int
		_ = s.Repo.Pool.QueryRow(ctx, `
			SELECT count(*) FROM work_orders
			WHERE tenant_id=$1 AND (vehicle=$2 OR vehicle=$3)
			  AND status NOT IN ('completed','cancelled')
			  AND odometer_due > 0 AND odometer_due <= $4`,
			tenantID, vehicleID, plate, odo).Scan(&overdue)
		if overdue > 0 {
			blockers = append(blockers, dispatch.Blocker{
				Code: "odometer_service_due", Message: "vehicle odometer past scheduled service due", Severity: "warn",
			})
		}
	}
	var engHours float64
	_ = s.Repo.Pool.QueryRow(ctx, `
		SELECT COALESCE(
			(SELECT current_hours FROM construction_assets WHERE tenant_id=$1 AND vehicle_id=$2),
			(SELECT engine_hours FROM vehicle_current_state WHERE tenant_id=$1 AND vehicle_id=$2),
			0)`, tenantID, vehicleID).Scan(&engHours)
	if engHours > 0 {
		var overdueH int
		_ = s.Repo.Pool.QueryRow(ctx, `
			SELECT count(*) FROM work_orders
			WHERE tenant_id=$1 AND (vehicle_id=$2 OR vehicle=$3 OR vehicle=$2)
			  AND status NOT IN ('completed','cancelled')
			  AND deleted_at IS NULL
			  AND engine_hours_due > 0 AND engine_hours_due <= $4`,
			tenantID, vehicleID, plate, engHours).Scan(&overdueH)
		if overdueH > 0 {
			blockers = append(blockers, dispatch.Blocker{
				Code: "engine_hours_service_due", Message: "vehicle engine hours past scheduled service due", Severity: "warn",
			})
		}
	}
	var dvirID string
	_ = s.Repo.Pool.QueryRow(ctx, `
		SELECT id FROM dvir_submissions
		WHERE tenant_id=$1 AND vehicle_id=$2 AND blocks_dispatch=true
		  AND submitted_at > now() - interval '24 hours'
		ORDER BY submitted_at DESC
		LIMIT 1`, tenantID, vehicleID).Scan(&dvirID)
	if dvirID != "" {
		blockers = append(blockers, dispatch.Blocker{
			Code: "dvir_oos", Message: "out-of-service DVIR in last 24h", Severity: "block", VehicleID: vehicleID, DVIRID: dvirID,
		})
	}
	var expired int
	if driverID != "" {
		_ = s.Repo.Pool.QueryRow(ctx, `
			SELECT count(*) FROM compliance_docs
			WHERE tenant_id=$1 AND status IN ('expired','missing')
			  AND (entity_id=$2 OR entity_id=$3 OR entity=$4 OR entity=$5)`,
			tenantID, vehicleID, driverID, plate, driverID).Scan(&expired)
	} else {
		_ = s.Repo.Pool.QueryRow(ctx, `
			SELECT count(*) FROM compliance_docs
			WHERE tenant_id=$1 AND status IN ('expired','missing')
			  AND (entity_id=$2 OR entity=$3)`,
			tenantID, vehicleID, plate).Scan(&expired)
	}
	// Also status=expired by expiry date string comparison is weak; use status field.
	if expired > 0 {
		blockers = append(blockers, dispatch.Blocker{
			Code: "compliance_expired", Message: "expired or missing compliance documents", Severity: "block", VehicleID: vehicleID, DriverID: driverID,
		})
	}
	// Soft: driver shift
	if driverID != "" {
		var onShift int
		_ = s.Repo.Pool.QueryRow(ctx, `
			SELECT count(*) FROM driver_shifts
			WHERE tenant_id=$1 AND driver_id=$2 AND status='available'
			  AND start_at <= now() AND end_at >= now()`, tenantID, driverID).Scan(&onShift)
		var shiftCount int
		_ = s.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM driver_shifts WHERE tenant_id=$1 AND driver_id=$2`, tenantID, driverID).Scan(&shiftCount)
		if shiftCount > 0 && onShift == 0 {
			blockers = append(blockers, dispatch.Blocker{
				Code: "outside_shift", Message: "driver is outside scheduled shift", Severity: "warn", DriverID: driverID,
			})
		}
	}
	if blockers == nil {
		blockers = []dispatch.Blocker{}
	}
	return blockers, nil
}

func (s *Service) ListExceptions(ctx context.Context, tenantID string, day time.Time) ([]dispatch.ExceptionItem, error) {
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	var items []dispatch.ExceptionItem

	rows, err := s.Repo.Pool.Query(ctx, `
		SELECT s.id, s.job_id, s.address, s.window_end, j.vehicle_id, j.driver_id, j.reference
		FROM job_stops s
		JOIN jobs j ON j.id=s.job_id AND j.tenant_id=s.tenant_id
		WHERE s.tenant_id=$1
		  AND s.status NOT IN ('completed','skipped','failed')
		  AND s.window_end IS NOT NULL AND s.window_end < now()
		  AND j.status IN ('assigned','in_progress')
		LIMIT 50`, tenantID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var stopID, jobID, addr, vehicleID, driverID, ref string
			var we *time.Time
			_ = rows.Scan(&stopID, &jobID, &addr, &we, &vehicleID, &driverID, &ref)
			occurred := ""
			if we != nil {
				occurred = we.UTC().Format(time.RFC3339)
			}
			items = append(items, dispatch.ExceptionItem{
				ID: "late:" + stopID, Kind: "late_stop", Severity: "critical",
				Title: "Late stop — " + ref, Detail: addr,
				JobID: jobID, StopID: stopID, VehicleID: vehicleID, DriverID: driverID,
				OccurredAt: occurred,
			})
		}
	}

	rows2, err := s.Repo.Pool.Query(ctx, `
		SELECT j.id, j.vehicle_id, j.driver_id, j.reference, v.status
		FROM jobs j
		JOIN vehicles v ON v.id=j.vehicle_id AND v.tenant_id=j.tenant_id
		WHERE j.tenant_id=$1 AND j.status IN ('assigned','in_progress') AND v.status='offline'
		LIMIT 50`, tenantID)
	if err == nil {
		defer rows2.Close()
		for rows2.Next() {
			var jobID, vehicleID, driverID, ref, st string
			_ = rows2.Scan(&jobID, &vehicleID, &driverID, &ref, &st)
			items = append(items, dispatch.ExceptionItem{
				ID: "offline:" + jobID, Kind: "offline_on_job", Severity: "warning",
				Title: "Offline vehicle on job " + ref, Detail: vehicleID,
				JobID: jobID, VehicleID: vehicleID, DriverID: driverID,
			})
		}
	}

	rows3, err := s.Repo.Pool.Query(ctx, `
		SELECT a.id, a.vehicle_id, a.type, a.severity, a.created_at
		FROM alerts a
		WHERE a.tenant_id=$1 AND a.status='active' AND a.severity IN ('critical','Critical')
		  AND a.created_at >= $2 AND a.created_at < $3
		LIMIT 50`, tenantID, start, end)
	if err == nil {
		defer rows3.Close()
		for rows3.Next() {
			var id, vehicleID, typ, sev string
			var at time.Time
			_ = rows3.Scan(&id, &vehicleID, &typ, &sev, &at)
			items = append(items, dispatch.ExceptionItem{
				ID: "alert:" + id, Kind: "critical_alert", Severity: "critical",
				Title: "Critical alert: " + typ, Detail: vehicleID,
				VehicleID: vehicleID, AlertID: id, OccurredAt: at.UTC().Format(time.RFC3339),
			})
		}
	}

	rows4, err := s.Repo.Pool.Query(ctx, `
		SELECT id, entity, entity_type, doc, status FROM compliance_docs
		WHERE tenant_id=$1 AND status IN ('expired','missing') LIMIT 50`, tenantID)
	if err == nil {
		defer rows4.Close()
		for rows4.Next() {
			var id, entity, et, doc, st string
			_ = rows4.Scan(&id, &entity, &et, &doc, &st)
			items = append(items, dispatch.ExceptionItem{
				ID: "comp:" + id, Kind: "compliance", Severity: "warning",
				Title: "Compliance " + st + ": " + doc, Detail: entity + " (" + et + ")",
			})
		}
	}

	rows5, err := s.Repo.Pool.Query(ctx, `
		SELECT id, vehicle, type, status FROM work_orders
		WHERE tenant_id=$1 AND blocks_dispatch=true AND status NOT IN ('completed','cancelled')
		LIMIT 50`, tenantID)
	if err == nil {
		defer rows5.Close()
		for rows5.Next() {
			var id, vehicle, typ, st string
			_ = rows5.Scan(&id, &vehicle, &typ, &st)
			items = append(items, dispatch.ExceptionItem{
				ID: "wo:" + id, Kind: "blocking_wo", Severity: "critical",
				Title: "Blocking work order: " + typ, Detail: vehicle,
				VehicleID: vehicle,
			})
		}
	}

	rows6, err := s.Repo.Pool.Query(ctx, `
		SELECT id, vehicle_id, driver_id, status FROM dvir_submissions
		WHERE tenant_id=$1 AND blocks_dispatch=true AND submitted_at > now() - interval '24 hours'
		LIMIT 50`, tenantID)
	if err == nil {
		defer rows6.Close()
		for rows6.Next() {
			var id, vehicleID, driverID, st string
			_ = rows6.Scan(&id, &vehicleID, &driverID, &st)
			items = append(items, dispatch.ExceptionItem{
				ID: "dvir:" + id, Kind: "dvir_oos", Severity: "critical",
				Title: "Out-of-service DVIR", Detail: st,
				VehicleID: vehicleID, DriverID: driverID,
			})
		}
	}

	// COMP-02 Slice C: fuel card transaction discrepancies (unmatched / volume_mismatch).
	rows7, err := s.Repo.Pool.Query(ctx, `
		SELECT id, vehicle_id, plate, liters, cost_mad, logged_at, reconciliation_status
		FROM fuel_card_transactions
		WHERE tenant_id=$1
		  AND logged_at >= $2 AND logged_at < $3
		  AND reconciliation_status IN ('unmatched','volume_mismatch')
		LIMIT 50`, tenantID, start, end)
	if err == nil {
		defer rows7.Close()
		for rows7.Next() {
			var id, vehicleID, plate, status string
			var liters, costMad float64
			var loggedAt time.Time
			_ = rows7.Scan(&id, &vehicleID, &plate, &liters, &costMad, &loggedAt, &status)
			kind := "fuel_tx_unmatched"
			title := "Fuel reconciliation \u2014 unmatched transaction"
			if status == "volume_mismatch" {
				kind = "fuel_tx_volume_mismatch"
				title = "Fuel reconciliation \u2014 volume mismatch"
			}
			items = append(items, dispatch.ExceptionItem{
				ID: "fuel_tx:" + id, Kind: kind, Severity: "warning",
				Title:     title,
				Detail:    fmt.Sprintf("%s \u00b7 %.1f L \u00b7 %.0f MAD", plate, liters, costMad),
				VehicleID: vehicleID,
				OccurredAt: loggedAt.UTC().Format(time.RFC3339),
			})
		}
	}

	// COMP-02 Slice C: unmatched fill events (detected refill with no linked transaction).
	rows8, err := s.Repo.Pool.Query(ctx, `
		SELECT id, vehicle_id, source, detected_at
		FROM fuel_fill_events
		WHERE tenant_id=$1
		  AND detected_at >= $2 AND detected_at < $3
		  AND transaction_id=''
		LIMIT 50`, tenantID, start, end)
	if err == nil {
		defer rows8.Close()
		for rows8.Next() {
			var id, vehicleID, source string
			var detectedAt time.Time
			_ = rows8.Scan(&id, &vehicleID, &source, &detectedAt)
			items = append(items, dispatch.ExceptionItem{
				ID: "fuel_fill:" + id, Kind: "fuel_fill_unmatched", Severity: "warning",
				Title:      "Fuel reconciliation \u2014 unmatched fill event",
				Detail:     "Source: " + source,
				VehicleID:  vehicleID,
				OccurredAt: detectedAt.UTC().Format(time.RFC3339),
			})
		}
	}

	// COMP-02 Slice C: active idle_timeout alerts as fuel-cost anomalies.
	rows9, err := s.Repo.Pool.Query(ctx, `
		SELECT id, vehicle_id, created_at
		FROM alerts
		WHERE tenant_id=$1 AND status='active' AND type='idle_timeout'
		  AND created_at >= $2 AND created_at < $3
		LIMIT 50`, tenantID, start, end)
	if err == nil {
		defer rows9.Close()
		for rows9.Next() {
			var id, vehicleID string
			var createdAt time.Time
			_ = rows9.Scan(&id, &vehicleID, &createdAt)
			items = append(items, dispatch.ExceptionItem{
				ID: "fuel_idle:" + id, Kind: "fuel_idle_timeout", Severity: "warning",
				Title:      "Idle timeout detected",
				Detail:     vehicleID,
				VehicleID:  vehicleID,
				AlertID:    id,
				OccurredAt: createdAt.UTC().Format(time.RFC3339),
			})
		}
	}

	// COMP-03 Slice C: hardware-health vehicles (stale/offline/no device/no power/no signal).
	presenceExpr := `
		CASE
			WHEN cs.vehicle_id IS NULL THEN 'offline'
			WHEN cs.presence = 'offline' THEN 'offline'
			WHEN cs.presence = 'stale' THEN 'stale'
			WHEN cs.presence = 'online'
			 AND cs.updated_at + cs.stale_after < now() THEN 'stale'
			WHEN cs.presence = 'online' THEN 'online'
			ELSE 'offline'
		END`
	rows10, err := s.Repo.Pool.Query(ctx, fmt.Sprintf(`
		SELECT v.id, v.plate, %s AS eff_presence,
			COALESCE(NULLIF(cs.device_id, ''), NULLIF(v.device_id, ''), '') AS device_id,
			cs.ext_power, cs.gsm_signal
		FROM vehicles v
		LEFT JOIN vehicle_current_state cs
		  ON cs.vehicle_id = v.id AND cs.tenant_id = v.tenant_id
		WHERE v.tenant_id = $1
		  AND (
			(%[1]s) IN ('stale', 'offline')
			OR COALESCE(NULLIF(cs.device_id, ''), NULLIF(v.device_id, ''), '') = ''
			OR (cs.ext_power IS NOT NULL AND cs.ext_power = false)
			OR (cs.gsm_signal IS NOT NULL AND cs.gsm_signal <= 0)
		  )
		ORDER BY
			CASE (%[1]s) WHEN 'offline' THEN 0 WHEN 'stale' THEN 1 ELSE 2 END,
			v.plate ASC
		LIMIT 50`, presenceExpr), tenantID)
	if err == nil {
		defer rows10.Close()
		for rows10.Next() {
			var vehicleID, plate, presence, deviceID string
			var extPower *bool
			var gsm *float64
			_ = rows10.Scan(&vehicleID, &plate, &presence, &deviceID, &extPower, &gsm)
			kind, title, severity := hardwareHealthException(plate, presence, deviceID, extPower, gsm)
			if kind == "" {
				continue
			}
			label := plate
			if label == "" {
				label = vehicleID
			}
			items = append(items, dispatch.ExceptionItem{
				ID: "hw:" + vehicleID, Kind: kind, Severity: severity,
				Title: title, Detail: label,
				VehicleID: vehicleID,
			})
		}
	}

	if items == nil {
		items = []dispatch.ExceptionItem{}
	}
	return items, nil
}

func hardwareHealthException(plate, presence, deviceID string, extPower *bool, gsm *float64) (kind, title, severity string) {
	label := strings.TrimSpace(plate)
	if label == "" {
		label = "Vehicle"
	}
	switch {
	case deviceID == "":
		kind = "hardware_stale_device"
		title = label + " — Check device connectivity"
		severity = "warning"
	case presence == "offline":
		kind = "hardware_stale_device"
		title = label + " — Device offline"
		severity = "critical"
	case presence == "stale":
		kind = "hardware_stale_device"
		title = label + " — Device stale"
		severity = "warning"
	case extPower != nil && !*extPower:
		kind = "hardware_check_power"
		title = label + " — Check external power"
		severity = "critical"
	case gsm != nil && *gsm <= 0:
		kind = "hardware_await_signal"
		title = label + " — Await GSM signal"
		severity = "warning"
	default:
		return "", "", ""
	}
	return kind, title, severity
}

func (s *Service) ListDVIRTemplates(ctx context.Context, tenantID string) ([]dispatch.DVIRTemplate, error) {
	rows, err := s.Repo.Pool.Query(ctx, `
		SELECT id, tenant_id, name, items, active FROM dvir_templates
		WHERE tenant_id=$1 AND active=true ORDER BY name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dispatch.DVIRTemplate
	for rows.Next() {
		var t dispatch.DVIRTemplate
		var raw []byte
		if err := rows.Scan(&t.ID, &t.TenantID, &t.Name, &raw, &t.Active); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &t.Items)
		out = append(out, t)
	}
	if out == nil {
		out = []dispatch.DVIRTemplate{}
	}
	return out, rows.Err()
}

func (s *Service) SubmitDVIR(ctx context.Context, tenantID string, sub dispatch.DVIRSubmission) (dispatch.DVIRSubmission, error) {
	if sub.ID == "" {
		sub.ID = ids.New("dvir")
	}
	sub.TenantID = tenantID
	if sub.SubmittedAt.IsZero() {
		sub.SubmittedAt = time.Now().UTC()
	}
	blocks := false
	status := "passed"
	for _, d := range sub.Defects {
		if d.Severity == "out_of_service" {
			blocks = true
			status = "failed"
		} else if d.Severity == "major" && status != "failed" {
			status = "defects"
		}
	}
	if sub.Status != "" {
		status = sub.Status
	}
	sub.Status = status
	sub.BlocksDispatch = blocks || sub.BlocksDispatch
	_, err := s.Repo.Pool.Exec(ctx, `
		INSERT INTO dvir_submissions (id, tenant_id, vehicle_id, driver_id, template_id, status, notes, blocks_dispatch, submitted_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		sub.ID, tenantID, sub.VehicleID, sub.DriverID, sub.TemplateID, sub.Status, sub.Notes, sub.BlocksDispatch, sub.SubmittedAt)
	if err != nil {
		return sub, err
	}
	for _, d := range sub.Defects {
		did := d.ID
		if did == "" {
			did = ids.New("ddef")
		}
		_, _ = s.Repo.Pool.Exec(ctx, `
			INSERT INTO dvir_defects (id, tenant_id, submission_id, item, severity, notes)
			VALUES ($1,$2,$3,$4,$5,$6)`, did, tenantID, sub.ID, d.Item, d.Severity, d.Notes)
	}
	if sub.BlocksDispatch {
		_, _ = s.Repo.Pool.Exec(ctx, `UPDATE vehicles SET status='maintenance', updated_at=now() WHERE id=$1 AND tenant_id=$2`,
			sub.VehicleID, tenantID)
		s.publish(ctx, eventbus.TypeDVIRFailed, tenantID, "dvir.failed:"+sub.ID, map[string]any{
			"submissionId": sub.ID, "vehicleId": sub.VehicleID,
		})
	}
	s.publish(ctx, eventbus.TypeDVIRSubmitted, tenantID, "dvir:"+sub.ID, map[string]any{
		"submissionId": sub.ID, "vehicleId": sub.VehicleID, "status": sub.Status,
	})
	return sub, nil
}

func (s *Service) ListDVIRForVehicle(ctx context.Context, tenantID, vehicleID string, limit int) ([]dispatch.DVIRSubmission, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.Repo.Pool.Query(ctx, `
		SELECT id, tenant_id, vehicle_id, driver_id, template_id, status, notes, blocks_dispatch, submitted_at
		FROM dvir_submissions WHERE tenant_id=$1 AND vehicle_id=$2
		ORDER BY submitted_at DESC LIMIT $3`, tenantID, vehicleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dispatch.DVIRSubmission
	for rows.Next() {
		var sub dispatch.DVIRSubmission
		if err := rows.Scan(&sub.ID, &sub.TenantID, &sub.VehicleID, &sub.DriverID, &sub.TemplateID,
			&sub.Status, &sub.Notes, &sub.BlocksDispatch, &sub.SubmittedAt); err != nil {
			return nil, err
		}
		out = append(out, sub)
	}
	if out == nil {
		out = []dispatch.DVIRSubmission{}
	}
	return out, rows.Err()
}

func (s *Service) CreateFuelLog(ctx context.Context, tenantID string, log dispatch.FuelLog) (dispatch.FuelLog, error) {
	if log.ID == "" {
		log.ID = ids.New("fuel")
	}
	log.TenantID = tenantID
	if log.LoggedAt.IsZero() {
		log.LoggedAt = time.Now().UTC()
	}
	// Soft tip: compare to fuel drop across the most recent completed trip (from positions).
	var tripID string
	var started, ended *time.Time
	_ = s.Repo.Pool.QueryRow(ctx, `
		SELECT id, started_at, ended_at FROM trips
		WHERE tenant_id=$1 AND vehicle_id=$2 AND status='completed' AND ended_at IS NOT NULL
		ORDER BY ended_at DESC LIMIT 1`, tenantID, log.VehicleID).Scan(&tripID, &started, &ended)
	if tripID != "" && started != nil && ended != nil {
		var fuelStart, fuelEnd float64
		_ = s.Repo.Pool.QueryRow(ctx, `
			SELECT COALESCE((attributes->>'fuel')::float8, (attributes->>'fuelLevel')::float8, 0)
			FROM positions WHERE tenant_id=$1 AND vehicle_id=$2
			  AND recorded_at >= $3 AND recorded_at <= $4
			ORDER BY recorded_at ASC LIMIT 1`, tenantID, log.VehicleID, *started, *ended).Scan(&fuelStart)
		_ = s.Repo.Pool.QueryRow(ctx, `
			SELECT COALESCE((attributes->>'fuel')::float8, (attributes->>'fuelLevel')::float8, 0)
			FROM positions WHERE tenant_id=$1 AND vehicle_id=$2
			  AND recorded_at >= $3 AND recorded_at <= $4
			ORDER BY recorded_at DESC LIMIT 1`, tenantID, log.VehicleID, *started, *ended).Scan(&fuelEnd)
		tripFuel := fuelStart - fuelEnd
		if tripFuel > 0 && log.Liters > 0 {
			v := log.Liters - tripFuel
			log.VarianceL = &v
			switch {
			case v > 5:
				log.VarianceTip = fmt.Sprintf("%.1f L above last trip fuel used (%.1f L)", v, tripFuel)
			case v < -5:
				log.VarianceTip = fmt.Sprintf("%.1f L below last trip fuel used (%.1f L)", -v, tripFuel)
			default:
				log.VarianceTip = fmt.Sprintf("Within %.0f L of last trip fuel used (%.1f L)", 5.0, tripFuel)
			}
		}
	}
	_, err := s.Repo.Pool.Exec(ctx, `
		INSERT INTO fuel_logs (id, tenant_id, vehicle_id, job_id, liters, cost_mad, odometer, receipt_key, notes, logged_by, logged_at, variance_l, variance_tip)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		log.ID, tenantID, log.VehicleID, log.JobID, log.Liters, log.CostMAD, log.Odometer, log.ReceiptKey, log.Notes, log.LoggedBy, log.LoggedAt,
		log.VarianceL, log.VarianceTip)
	if err != nil {
		return log, err
	}
	s.publish(ctx, eventbus.TypeFuelLogged, tenantID, "fuel:"+log.ID, map[string]any{
		"fuelLogId": log.ID, "vehicleId": log.VehicleID, "liters": log.Liters,
	})
	if log.ReceiptKey != "" {
		log.ReceiptURL = "/api/v1/fuel-logs/" + log.ID + "/receipt"
	}
	return log, nil
}

func (s *Service) ListFuelLogs(ctx context.Context, tenantID, vehicleID string, limit int) ([]dispatch.FuelLog, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.Repo.Pool.Query(ctx, `
		SELECT f.id, f.tenant_id, f.vehicle_id, f.job_id, f.liters, f.cost_mad, f.odometer, f.receipt_key, f.notes, f.logged_by, f.logged_at,
			f.variance_l, COALESCE(f.variance_tip, ''), COALESCE(v.plate, '')
		FROM fuel_logs f
		LEFT JOIN vehicles v ON v.id = f.vehicle_id AND v.tenant_id = f.tenant_id
		WHERE f.tenant_id=$1 AND ($2='' OR f.vehicle_id=$2)
		ORDER BY f.logged_at DESC LIMIT $3`, tenantID, vehicleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dispatch.FuelLog
	for rows.Next() {
		var log dispatch.FuelLog
		var plate string
		if err := rows.Scan(&log.ID, &log.TenantID, &log.VehicleID, &log.JobID, &log.Liters, &log.CostMAD,
			&log.Odometer, &log.ReceiptKey, &log.Notes, &log.LoggedBy, &log.LoggedAt,
			&log.VarianceL, &log.VarianceTip, &plate); err != nil {
			return nil, err
		}
		if log.ReceiptKey != "" {
			log.ReceiptURL = "/api/v1/fuel-logs/" + log.ID + "/receipt"
		}
		if plate != "" {
			log.VehiclePlate = plate
		}
		out = append(out, log)
	}
	if out == nil {
		out = []dispatch.FuelLog{}
	}
	return out, rows.Err()
}

func (s *Service) GetFuelLog(ctx context.Context, tenantID, id string) (dispatch.FuelLog, error) {
	var log dispatch.FuelLog
	err := s.Repo.Pool.QueryRow(ctx, `
		SELECT f.id, f.tenant_id, f.vehicle_id, f.job_id, f.liters, f.cost_mad, f.odometer, f.receipt_key,
			f.notes, f.logged_by, f.logged_at, f.variance_l, COALESCE(f.variance_tip, ''), COALESCE(v.plate, '')
		FROM fuel_logs f
		LEFT JOIN vehicles v ON v.id = f.vehicle_id AND v.tenant_id = f.tenant_id
		WHERE f.tenant_id=$1 AND f.id=$2`, tenantID, id).Scan(
		&log.ID, &log.TenantID, &log.VehicleID, &log.JobID, &log.Liters, &log.CostMAD, &log.Odometer,
		&log.ReceiptKey, &log.Notes, &log.LoggedBy, &log.LoggedAt, &log.VarianceL, &log.VarianceTip, &log.VehiclePlate,
	)
	if err == pgx.ErrNoRows {
		return dispatch.FuelLog{}, apperr.NotFound("fuel log")
	}
	if err != nil {
		return dispatch.FuelLog{}, err
	}
	if log.ReceiptKey != "" {
		log.ReceiptURL = "/api/v1/fuel-logs/" + log.ID + "/receipt"
	}
	return log, nil
}

func (s *Service) HitchAsset(ctx context.Context, tenantID, vehicleID, assetID string) error {
	if assetID == "" {
		return apperr.Validation("assetId is required")
	}
	var assetOK bool
	if err := s.Repo.Pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM assets WHERE id=$1 AND tenant_id=$2)`,
		assetID, tenantID).Scan(&assetOK); err != nil {
		return err
	}
	if !assetOK {
		return apperr.NotFound("asset")
	}
	var plate, prevHitch string
	err := s.Repo.Pool.QueryRow(ctx, `
		SELECT plate, COALESCE(hitch_asset_id,'') FROM vehicles WHERE id=$1 AND tenant_id=$2`,
		vehicleID, tenantID).Scan(&plate, &prevHitch)
	if err != nil {
		return apperr.NotFound("vehicle")
	}
	if prevHitch != "" && prevHitch != assetID {
		_, _ = s.Repo.Pool.Exec(ctx, `
			UPDATE assets SET assigned_vehicle='' WHERE id=$1 AND tenant_id=$2 AND assigned_vehicle=$3`,
			prevHitch, tenantID, plate)
	}
	_, _ = s.Repo.Pool.Exec(ctx, `
		UPDATE assets SET assigned_vehicle=''
		WHERE tenant_id=$1 AND assigned_vehicle=$2 AND id <> $3`,
		tenantID, plate, assetID)

	tag, err := s.Repo.Pool.Exec(ctx, `
		UPDATE vehicles SET hitch_asset_id=$3, updated_at=now() WHERE id=$1 AND tenant_id=$2`,
		vehicleID, tenantID, assetID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("vehicle")
	}
	_, _ = s.Repo.Pool.Exec(ctx, `
		UPDATE jobs SET asset_id=$3, updated_at=now()
		WHERE tenant_id=$1 AND vehicle_id=$2 AND status IN ('assigned','in_progress')`,
		tenantID, vehicleID, assetID)
	_, _ = s.Repo.Pool.Exec(ctx, `
		UPDATE assets SET assigned_vehicle=$3
		WHERE id=$1 AND tenant_id=$2`,
		assetID, tenantID, plate)
	return nil
}

func (s *Service) UnhitchAsset(ctx context.Context, tenantID, vehicleID string) error {
	var plate, prevAsset string
	err := s.Repo.Pool.QueryRow(ctx, `
		SELECT plate, COALESCE(hitch_asset_id,'') FROM vehicles WHERE id=$1 AND tenant_id=$2`,
		vehicleID, tenantID).Scan(&plate, &prevAsset)
	if err != nil {
		return apperr.NotFound("vehicle")
	}
	tag, err := s.Repo.Pool.Exec(ctx, `
		UPDATE vehicles SET hitch_asset_id='', updated_at=now() WHERE id=$1 AND tenant_id=$2`,
		vehicleID, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("vehicle")
	}
	_, _ = s.Repo.Pool.Exec(ctx, `
		UPDATE jobs SET asset_id='', updated_at=now()
		WHERE tenant_id=$1 AND vehicle_id=$2 AND status IN ('assigned','in_progress')`,
		tenantID, vehicleID)
	if prevAsset != "" {
		_, _ = s.Repo.Pool.Exec(ctx, `
			UPDATE assets SET assigned_vehicle=''
			WHERE id=$1 AND tenant_id=$2 AND assigned_vehicle=$3`,
			prevAsset, tenantID, plate)
	}
	return nil
}

func (s *Service) CreateShift(ctx context.Context, tenantID string, sh dispatch.DriverShift) (dispatch.DriverShift, error) {
	if sh.ID == "" {
		sh.ID = ids.New("shift")
	}
	sh.TenantID = tenantID
	if sh.Status == "" {
		sh.Status = "available"
	}
	_, err := s.Repo.Pool.Exec(ctx, `
		INSERT INTO driver_shifts (id, tenant_id, driver_id, start_at, end_at, status, notes)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		sh.ID, tenantID, sh.DriverID, sh.StartAt, sh.EndAt, sh.Status, sh.Notes)
	return sh, err
}

func (s *Service) ListShifts(ctx context.Context, tenantID, driverID string) ([]dispatch.DriverShift, error) {
	rows, err := s.Repo.Pool.Query(ctx, `
		SELECT id, tenant_id, driver_id, start_at, end_at, status, notes
		FROM driver_shifts WHERE tenant_id=$1 AND ($2='' OR driver_id=$2)
		ORDER BY start_at DESC LIMIT 100`, tenantID, driverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dispatch.DriverShift
	for rows.Next() {
		var sh dispatch.DriverShift
		if err := rows.Scan(&sh.ID, &sh.TenantID, &sh.DriverID, &sh.StartAt, &sh.EndAt, &sh.Status, &sh.Notes); err != nil {
			return nil, err
		}
		out = append(out, sh)
	}
	if out == nil {
		out = []dispatch.DriverShift{}
	}
	return out, rows.Err()
}

func (s *Service) ActiveJobsByVehicle(ctx context.Context, tenantID, vehicleID string) ([]dispatch.Job, error) {
	rows, err := s.Repo.Pool.Query(ctx, `
		SELECT `+jobCols+` FROM jobs
		WHERE tenant_id=$1 AND vehicle_id=$2 AND status='in_progress'`, tenantID, vehicleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dispatch.Job
	for rows.Next() {
		j, err := scanJob(rows.Scan)
		if err != nil {
			return nil, err
		}
		s.Repo.enrichJob(ctx, &j)
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Service) UpdateStopETA(ctx context.Context, tenantID, stopID string, eta time.Time) error {
	_, err := s.Repo.Pool.Exec(ctx, `
		UPDATE job_stops SET eta_at=$3 WHERE id=$1 AND tenant_id=$2`, stopID, tenantID, eta)
	return err
}

func (s *Service) MarkStopLate(ctx context.Context, tenantID, jobID, stopID string) error {
	tag, err := s.Repo.Pool.Exec(ctx, `
		UPDATE job_stops SET late_notified=true
		WHERE id=$1 AND tenant_id=$2 AND late_notified=false`, stopID, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	_ = s.appendEvent(ctx, tenantID, jobID, stopID, "job.late", "eta-worker", nil)
	s.publish(ctx, eventbus.TypeJobLate, tenantID, "job.late:"+stopID, map[string]any{
		"jobId": jobID, "stopId": stopID,
	})
	return nil
}

func (s *Service) SuggestArrive(ctx context.Context, tenantID, jobID, stopID string) error {
	tag, err := s.Repo.Pool.Exec(ctx, `
		UPDATE job_stops SET arrive_suggested=true
		WHERE id=$1 AND tenant_id=$2 AND arrive_suggested=false
		  AND status IN ('pending','en_route')`, stopID, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	_ = s.appendEvent(ctx, tenantID, jobID, stopID, "stop.arrive_suggested", "eta-worker", nil)
	s.publish(ctx, eventbus.TypeStopArriveSuggested, tenantID, "stop.arrive_suggested:"+stopID, map[string]any{
		"jobId": jobID, "stopId": stopID,
	})
	return nil
}

func (s *Service) DriverIDForUser(ctx context.Context, userID string) (string, error) {
	var driverID string
	err := s.Repo.Pool.QueryRow(ctx, `SELECT COALESCE(driver_id,'') FROM users WHERE id=$1`, userID).Scan(&driverID)
	if err != nil {
		return "", apperr.NotFound("user")
	}
	return driverID, nil
}

// HaversineKm returns great-circle distance in km.
func HaversineKm(lat1, lng1, lat2, lng2 float64) float64 {
	const r = 6371.0
	p1 := lat1 * math.Pi / 180
	p2 := lat2 * math.Pi / 180
	dlat := (lat2 - lat1) * math.Pi / 180
	dlng := (lng2 - lng1) * math.Pi / 180
	a := math.Sin(dlat/2)*math.Sin(dlat/2) + math.Cos(p1)*math.Cos(p2)*math.Sin(dlng/2)*math.Sin(dlng/2)
	return 2 * r * math.Asin(math.Sqrt(a))
}

// plannedVsActual returns stop-chain planned meters and GPS-track actual meters (haversine).
// Free-flow / crow-flies only — not traffic-aware.
func (s *Service) plannedVsActual(ctx context.Context, tenantID, jobID, vehicleID string) (plannedM, actualM float64) {
	j, err := s.GetJob(ctx, tenantID, jobID)
	if err != nil {
		return 0, 0
	}
	var prevLat, prevLng float64
	var havePrev bool
	for _, st := range j.Stops {
		if st.Status == dispatch.StopSkipped || st.Status == dispatch.StopFailed {
			continue
		}
		if st.Lat == 0 && st.Lng == 0 {
			continue
		}
		if havePrev {
			plannedM += geo.HaversineM(prevLat, prevLng, st.Lat, st.Lng)
		}
		prevLat, prevLng = st.Lat, st.Lng
		havePrev = true
	}
	if vehicleID == "" {
		return plannedM, 0
	}
	var from time.Time
	_ = s.Repo.Pool.QueryRow(ctx, `
		SELECT at FROM job_events
		WHERE tenant_id=$1 AND job_id=$2 AND type='job.status_changed'
		  AND payload->>'to'='in_progress'
		ORDER BY at ASC LIMIT 1`, tenantID, jobID).Scan(&from)
	if from.IsZero() {
		from = j.CreatedAt
	}
	to := time.Now().UTC()
	rows, err := s.Repo.Pool.Query(ctx, `
		SELECT lat, lng FROM positions
		WHERE tenant_id=$1 AND vehicle_id=$2 AND recorded_at >= $3 AND recorded_at <= $4
		ORDER BY recorded_at ASC LIMIT 5000`, tenantID, vehicleID, from, to)
	if err != nil {
		return plannedM, 0
	}
	defer rows.Close()
	havePrev = false
	for rows.Next() {
		var lat, lng float64
		if err := rows.Scan(&lat, &lng); err != nil {
			return plannedM, actualM
		}
		if havePrev {
			d := geo.HaversineM(prevLat, prevLng, lat, lng)
			if d > 0 && d < 50_000 {
				actualM += d
			}
		}
		prevLat, prevLng = lat, lng
		havePrev = true
	}
	return plannedM, actualM
}
