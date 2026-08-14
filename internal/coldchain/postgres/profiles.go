package postgres

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/coldchain"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func scanShipmentProfile(row pgx.Row) (coldchain.ShipmentProfile, error) {
	var p coldchain.ShipmentProfile
	err := row.Scan(
		&p.ID, &p.TenantID, &p.Name, &p.Description,
		&p.MinTempC, &p.MaxTempC, &p.MinHumidityPct, &p.MaxHumidityPct,
		&p.DurationSec, &p.JobID, &p.CreatedAt, &p.UpdatedAt,
	)
	return p, err
}

func validateSetpoints(minT, maxT, minH, maxH *float64) error {
	if minT == nil && maxT == nil && minH == nil && maxH == nil {
		return apperr.Validation("at least one setpoint required", apperr.FieldIssue{
			Field: "minTempC", Issue: "required",
		})
	}
	if minT != nil && maxT != nil && *minT > *maxT {
		return apperr.Validation("minTempC must be <= maxTempC", apperr.FieldIssue{
			Field: "minTempC", Issue: "invalid",
		})
	}
	if minH != nil && maxH != nil && *minH > *maxH {
		return apperr.Validation("minHumidityPct must be <= maxHumidityPct", apperr.FieldIssue{
			Field: "minHumidityPct", Issue: "invalid",
		})
	}
	if minH != nil && (*minH < 0 || *minH > 100) {
		return apperr.Validation("minHumidityPct out of range", apperr.FieldIssue{
			Field: "minHumidityPct", Issue: "invalid",
		})
	}
	if maxH != nil && (*maxH < 0 || *maxH > 100) {
		return apperr.Validation("maxHumidityPct out of range", apperr.FieldIssue{
			Field: "maxHumidityPct", Issue: "invalid",
		})
	}
	return nil
}

type jobMeta struct {
	VehicleID      string
	Status         string
	CreatedAt      time.Time
	ScheduledStart *time.Time
	ScheduledEnd   *time.Time
	UpdatedAt      time.Time
}

func (s *Service) loadJob(ctx context.Context, tenantID, jobID string) (jobMeta, error) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return jobMeta{}, apperr.Validation("jobId required", apperr.FieldIssue{Field: "jobId", Issue: "required"})
	}
	var j jobMeta
	err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(vehicle_id,''), status, created_at, scheduled_start, scheduled_end, updated_at
		FROM jobs WHERE tenant_id=$1 AND id=$2`, tenantID, jobID).Scan(
		&j.VehicleID, &j.Status, &j.CreatedAt, &j.ScheduledStart, &j.ScheduledEnd, &j.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return jobMeta{}, apperr.NotFound("job")
		}
		return jobMeta{}, err
	}
	return j, nil
}

func jobWindow(j jobMeta) (from, to time.Time) {
	now := time.Now().UTC()
	from = j.CreatedAt.UTC()
	if j.ScheduledStart != nil && !j.ScheduledStart.IsZero() {
		from = j.ScheduledStart.UTC()
	}
	to = now
	terminal := j.Status == "completed" || j.Status == "cancelled" || j.Status == "failed"
	if j.ScheduledEnd != nil && !j.ScheduledEnd.IsZero() {
		end := j.ScheduledEnd.UTC()
		if terminal || !end.After(now) {
			to = end
		}
	} else if terminal {
		to = j.UpdatedAt.UTC()
	}
	if to.Before(from) {
		to = from.Add(time.Hour)
	}
	return from, to
}

func (s *Service) getProfileByID(ctx context.Context, tenantID, id string) (coldchain.ShipmentProfile, error) {
	p, err := scanShipmentProfile(s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, description, min_temp_c, max_temp_c,
			min_humidity_pct, max_humidity_pct, duration_sec, job_id, created_at, updated_at
		FROM coldchain_shipment_profiles WHERE tenant_id=$1 AND id=$2`, tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return coldchain.ShipmentProfile{}, apperr.NotFound("shipment profile")
		}
		return coldchain.ShipmentProfile{}, err
	}
	return p, nil
}

func (s *Service) getProfileByJob(ctx context.Context, tenantID, jobID string) (coldchain.ShipmentProfile, bool, error) {
	p, err := scanShipmentProfile(s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, description, min_temp_c, max_temp_c,
			min_humidity_pct, max_humidity_pct, duration_sec, job_id, created_at, updated_at
		FROM coldchain_shipment_profiles WHERE tenant_id=$1 AND job_id=$2`, tenantID, jobID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return coldchain.ShipmentProfile{}, false, nil
		}
		return coldchain.ShipmentProfile{}, false, err
	}
	return p, true, nil
}

func (s *Service) ListShipmentProfiles(ctx context.Context, tenantID string, opts coldchain.ListShipmentProfilesOpts) ([]coldchain.ShipmentProfile, error) {
	limit := opts.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `
		SELECT id, tenant_id, name, description, min_temp_c, max_temp_c,
			min_humidity_pct, max_humidity_pct, duration_sec, job_id, created_at, updated_at
		FROM coldchain_shipment_profiles
		WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if opts.JobID != "" {
		q += ` AND job_id=$` + strconv.Itoa(n)
		args = append(args, strings.TrimSpace(opts.JobID))
		n++
	} else if opts.Templates {
		q += ` AND job_id=''`
	}
	q += ` ORDER BY updated_at DESC LIMIT $` + strconv.Itoa(n)
	args = append(args, limit)

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []coldchain.ShipmentProfile
	for rows.Next() {
		p, err := scanShipmentProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if out == nil {
		out = []coldchain.ShipmentProfile{}
	}
	return out, rows.Err()
}

func (s *Service) insertProfile(ctx context.Context, tenantID string, in coldchain.CreateShipmentProfileInput) (coldchain.ShipmentProfile, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return coldchain.ShipmentProfile{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
	}
	if err := validateSetpoints(in.MinTempC, in.MaxTempC, in.MinHumidityPct, in.MaxHumidityPct); err != nil {
		return coldchain.ShipmentProfile{}, err
	}
	dur := in.DurationSec
	if dur <= 0 {
		dur = coldchain.DefaultDurationSec
	}
	jobID := strings.TrimSpace(in.JobID)
	if jobID != "" {
		if _, err := s.loadJob(ctx, tenantID, jobID); err != nil {
			return coldchain.ShipmentProfile{}, err
		}
		// Replace any existing link for this job.
		_, _ = s.Pool.Exec(ctx, `
			UPDATE coldchain_shipment_profiles SET job_id='', updated_at=now()
			WHERE tenant_id=$1 AND job_id=$2`, tenantID, jobID)
	}
	id := ids.New("csp")
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO coldchain_shipment_profiles (
			id, tenant_id, name, description, min_temp_c, max_temp_c,
			min_humidity_pct, max_humidity_pct, duration_sec, job_id
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		id, tenantID, name, strings.TrimSpace(in.Description),
		in.MinTempC, in.MaxTempC, in.MinHumidityPct, in.MaxHumidityPct, dur, jobID)
	if err != nil {
		return coldchain.ShipmentProfile{}, err
	}
	return s.getProfileByID(ctx, tenantID, id)
}

func (s *Service) CreateShipmentProfile(ctx context.Context, tenantID string, in coldchain.CreateShipmentProfileInput) (coldchain.ShipmentProfile, error) {
	return s.insertProfile(ctx, tenantID, in)
}

func (s *Service) LinkJobProfile(ctx context.Context, tenantID, jobID string, in coldchain.LinkJobProfileInput) (coldchain.ShipmentProfile, error) {
	if _, err := s.loadJob(ctx, tenantID, jobID); err != nil {
		return coldchain.ShipmentProfile{}, err
	}
	jobID = strings.TrimSpace(jobID)

	profileID := strings.TrimSpace(in.ProfileID)
	if profileID != "" {
		src, err := s.getProfileByID(ctx, tenantID, profileID)
		if err != nil {
			return coldchain.ShipmentProfile{}, err
		}
		// Already linked to this job — idempotent.
		if src.JobID == jobID {
			return src, nil
		}
		// Template (or profile on another job): copy setpoints into a job-owned row
		// so reusable templates stay available. If src was already job-linked elsewhere,
		// clear that link after copy so unique job index stays clean when reassigning
		// a job-specific profile by id.
		if src.JobID != "" && src.JobID != jobID {
			_, _ = s.Pool.Exec(ctx, `
				UPDATE coldchain_shipment_profiles SET job_id='', updated_at=now()
				WHERE tenant_id=$1 AND id=$2`, tenantID, src.ID)
		}
		return s.insertProfile(ctx, tenantID, coldchain.CreateShipmentProfileInput{
			Name:           src.Name,
			Description:    src.Description,
			MinTempC:       src.MinTempC,
			MaxTempC:       src.MaxTempC,
			MinHumidityPct: src.MinHumidityPct,
			MaxHumidityPct: src.MaxHumidityPct,
			DurationSec:    src.DurationSec,
			JobID:          jobID,
		})
	}

	name := strings.TrimSpace(in.Name)
	if name == "" {
		return coldchain.ShipmentProfile{}, apperr.Validation("profileId or name required", apperr.FieldIssue{
			Field: "profileId", Issue: "required",
		})
	}
	return s.insertProfile(ctx, tenantID, coldchain.CreateShipmentProfileInput{
		Name:           name,
		Description:    in.Description,
		MinTempC:       in.MinTempC,
		MaxTempC:       in.MaxTempC,
		MinHumidityPct: in.MinHumidityPct,
		MaxHumidityPct: in.MaxHumidityPct,
		DurationSec:    in.DurationSec,
		JobID:          jobID,
	})
}

func (s *Service) JobColdChain(ctx context.Context, tenantID, jobID string) (coldchain.JobColdChain, error) {
	j, err := s.loadJob(ctx, tenantID, jobID)
	if err != nil {
		return coldchain.JobColdChain{}, err
	}
	from, to := jobWindow(j)
	out := coldchain.JobColdChain{
		JobID:      jobID,
		VehicleID:  j.VehicleID,
		From:       from,
		To:         to,
		Excursions: []coldchain.Excursion{},
	}
	if p, ok, err := s.getProfileByJob(ctx, tenantID, jobID); err != nil {
		return coldchain.JobColdChain{}, err
	} else if ok {
		out.Profile = &p
	}
	if j.VehicleID != "" {
		ex, err := s.ListExcursions(ctx, tenantID, coldchain.ListExcursionsOpts{
			VehicleID: j.VehicleID,
			From:      from,
			To:        to,
			Limit:     100,
		})
		if err != nil {
			return coldchain.JobColdChain{}, err
		}
		out.Excursions = ex
	}
	return out, nil
}
