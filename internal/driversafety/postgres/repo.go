package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/driversafety"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

// Service persists driver safety scores and coaching items.
type Service struct {
	Pool *pgxpool.Pool
	Bus  eventbus.Bus
}

func (s *Service) GetSafety(ctx context.Context, tenantID, driverID string) (driversafety.DailyScore, error) {
	if err := s.requireDriver(ctx, tenantID, driverID); err != nil {
		return driversafety.DailyScore{}, err
	}
	today := time.Now().UTC().Format("2006-01-02")
	out := driversafety.DailyScore{
		DriverID:   driverID,
		Date:       today,
		Components: driversafety.Components{},
	}
	var score int
	var components []byte
	var updatedAt time.Time
	err := s.Pool.QueryRow(ctx, `
		SELECT score, components, updated_at
		FROM driver_score_daily
		WHERE tenant_id=$1 AND driver_id=$2 AND score_date=$3::date`,
		tenantID, driverID, today).Scan(&score, &components, &updatedAt)
	if err == nil {
		out.Score = &score
		out.Components = decodeComponents(components)
		out.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
		exp := driversafety.ExplainScore(out.Components.Overspeed, out.Components.HarshBraking, out.Components.IdleTimeout)
		out.Explanation = &exp
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return driversafety.DailyScore{}, err
	} else {
		exp := driversafety.FormulaExplanation()
		out.Explanation = &exp
	}
	_ = s.Pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM driver_coaching_items
		WHERE tenant_id=$1 AND driver_id=$2 AND status IN ('open','acknowledged')`,
		tenantID, driverID).Scan(&out.OpenCoachingCount)
	return out, nil
}

func (s *Service) History(ctx context.Context, tenantID, driverID string, from, to time.Time) ([]driversafety.HistoryItem, error) {
	if err := s.requireDriver(ctx, tenantID, driverID); err != nil {
		return nil, err
	}
	fromS := from.UTC().Format("2006-01-02")
	toS := to.UTC().Format("2006-01-02")
	rows, err := s.Pool.Query(ctx, `
		SELECT score_date::text, score, components
		FROM driver_score_daily
		WHERE tenant_id=$1 AND driver_id=$2
		  AND score_date >= $3::date AND score_date <= $4::date
		ORDER BY score_date ASC`, tenantID, driverID, fromS, toS)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]driversafety.HistoryItem, 0)
	for rows.Next() {
		var item driversafety.HistoryItem
		var raw []byte
		if err := rows.Scan(&item.Date, &item.Score, &raw); err != nil {
			return nil, err
		}
		item.Components = decodeComponents(raw)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Service) ListCoaching(ctx context.Context, tenantID string, f driversafety.CoachingFilter) (paging.Result[driversafety.CoachingItem], error) {
	p := f.Params.Normalize()
	args := []any{tenantID}
	where := `WHERE tenant_id=$1`
	n := 2
	if f.DriverID != "" {
		where += ` AND driver_id=$` + itoa(n)
		args = append(args, f.DriverID)
		n++
	}
	if f.Status != "" {
		where += ` AND status=$` + itoa(n)
		args = append(args, f.Status)
		n++
	}
	// SLA filter is applied in-process (clocks are computed, not stored).
	wantSLA := strings.TrimSpace(f.SLA)
	fetchSize := p.PageSize
	fetchOffset := p.Offset()
	if wantSLA != "" {
		fetchSize = 500
		fetchOffset = 0
	}
	q := `
		SELECT id, driver_id, COALESCE(alert_id,''), status, COALESCE(score_date::text,''), notes, created_at, updated_at
		FROM driver_coaching_items ` + where + `
		ORDER BY updated_at DESC
		LIMIT $` + itoa(n) + ` OFFSET $` + itoa(n+1)
	args = append(args, fetchSize, fetchOffset)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return paging.Result[driversafety.CoachingItem]{}, err
	}
	defer rows.Close()
	now := time.Now().UTC()
	items := make([]driversafety.CoachingItem, 0)
	for rows.Next() {
		item, err := scanCoaching(rows)
		if err != nil {
			return paging.Result[driversafety.CoachingItem]{}, err
		}
		driversafety.AttachSLA(&item, now)
		if wantSLA != "" && item.SLA.State != wantSLA {
			continue
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return paging.Result[driversafety.CoachingItem]{}, err
	}
	if wantSLA != "" {
		total := len(items)
		start := p.Offset()
		if start > total {
			start = total
		}
		end := start + p.PageSize
		if end > total {
			end = total
		}
		return paging.NewResult(items[start:end], total, p), nil
	}
	var total int
	countArgs := args[:len(args)-2]
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM driver_coaching_items `+where, countArgs...).Scan(&total); err != nil {
		return paging.Result[driversafety.CoachingItem]{}, err
	}
	return paging.NewResult(items, total, p), nil
}

func (s *Service) CreateCoaching(ctx context.Context, tenantID string, in driversafety.CreateCoachingInput) (driversafety.CoachingItem, error) {
	in, err := driversafety.NormalizeCreateCoaching(in)
	if err != nil {
		return driversafety.CoachingItem{}, err
	}
	if in.AlertID != "" {
		driverID, alertType, err := s.resolveDriverFromAlert(ctx, tenantID, in.AlertID)
		if err != nil {
			return driversafety.CoachingItem{}, err
		}
		if in.DriverID == "" {
			in.DriverID = driverID
		} else if driverID != "" && in.DriverID != driverID {
			// Prefer explicit driverId; still require the alert to exist (already validated).
		}
		if in.Notes == "" && alertType != "" {
			in.Notes = "From alert: " + alertType
		}
	}
	if in.DriverID == "" {
		return driversafety.CoachingItem{}, apperr.Validation("could not resolve driver from alert", apperr.FieldIssue{Field: "driverId", Issue: "required"})
	}
	if err := s.requireDriver(ctx, tenantID, in.DriverID); err != nil {
		return driversafety.CoachingItem{}, err
	}
	now := time.Now().UTC()
	item := driversafety.CoachingItem{
		ID:        ids.New("dci"),
		DriverID:  in.DriverID,
		AlertID:   in.AlertID,
		Status:    driversafety.StatusOpen,
		Notes:     in.Notes,
		CreatedAt: now.Format(time.RFC3339),
		UpdatedAt: now.Format(time.RFC3339),
	}
	driversafety.AttachSLA(&item, now)
	var alertArg any
	if in.AlertID != "" {
		alertArg = in.AlertID
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO driver_coaching_items (
			id, tenant_id, driver_id, alert_id, score_date, status, notes, created_at, updated_at
		) VALUES ($1,$2,$3,$4,NULL,$5,$6,$7,$7)`,
		item.ID, tenantID, item.DriverID, alertArg, item.Status, item.Notes, now)
	if err != nil {
		return driversafety.CoachingItem{}, err
	}
	_ = s.publish(ctx, eventbus.TypeDriverCoachingCreated, tenantID, item.ID, map[string]any{
		"coachingId": item.ID,
		"driverId":   item.DriverID,
		"alertId":    item.AlertID,
	})
	return item, nil
}

func (s *Service) PatchCoaching(ctx context.Context, tenantID, id string, in driversafety.PatchCoachingInput) (driversafety.CoachingItem, error) {
	in, err := driversafety.NormalizePatchCoaching(in)
	if err != nil {
		return driversafety.CoachingItem{}, err
	}
	item, err := s.getCoaching(ctx, tenantID, id)
	if err != nil {
		return driversafety.CoachingItem{}, err
	}
	if in.Status != nil {
		item.Status = *in.Status
	}
	if in.Notes != nil {
		item.Notes = *in.Notes
	}
	now := time.Now().UTC()
	tag, err := s.Pool.Exec(ctx, `
		UPDATE driver_coaching_items SET status=$3, notes=$4, updated_at=$5
		WHERE id=$1 AND tenant_id=$2`,
		id, tenantID, item.Status, item.Notes, now)
	if err != nil {
		return driversafety.CoachingItem{}, err
	}
	if tag.RowsAffected() == 0 {
		return driversafety.CoachingItem{}, apperr.NotFound("coaching item")
	}
	item.UpdatedAt = now.Format(time.RFC3339)
	driversafety.AttachSLA(&item, now)
	return item, nil
}

func (s *Service) FleetSummary(ctx context.Context, tenantID string) (driversafety.FleetSummary, error) {
	today := time.Now().UTC().Format("2006-01-02")
	out := driversafety.FleetSummary{
		Date:          today,
		Explanation:   driversafety.FormulaExplanation(),
		LowestScores:  []driversafety.DriverScoreBrief{},
		Coaching: driversafety.FleetCoachingSummary{
			AcknowledgeSLAHours: driversafety.AcknowledgeSLAHours,
			CompleteSLAHours:    driversafety.CompleteSLAHours,
		},
	}
	_ = s.Pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM drivers
		WHERE tenant_id=$1 AND deleted_at IS NULL`, tenantID).Scan(&out.DriversActive)

	rows, err := s.Pool.Query(ctx, `
		SELECT dsd.driver_id, COALESCE(d.name,''), dsd.score, dsd.components, dsd.updated_at
		FROM driver_score_daily dsd
		LEFT JOIN drivers d ON d.id = dsd.driver_id AND d.tenant_id = dsd.tenant_id
		WHERE dsd.tenant_id=$1 AND dsd.score_date=$2::date
		ORDER BY dsd.score ASC, dsd.driver_id ASC`, tenantID, today)
	if err != nil {
		return driversafety.FleetSummary{}, err
	}
	defer rows.Close()

	scores := make([]int, 0)
	var sum int
	var latest time.Time
	for rows.Next() {
		var driverID, name string
		var score int
		var raw []byte
		var updatedAt time.Time
		if err := rows.Scan(&driverID, &name, &score, &raw, &updatedAt); err != nil {
			return driversafety.FleetSummary{}, err
		}
		comps := decodeComponents(raw)
		out.Components.Overspeed += comps.Overspeed
		out.Components.HarshBraking += comps.HarshBraking
		out.Components.IdleTimeout += comps.IdleTimeout
		out.Components.Deduction += comps.Deduction
		scores = append(scores, score)
		sum += score
		if updatedAt.After(latest) {
			latest = updatedAt
		}
		if score < driversafety.CoachingScoreThreshold {
			out.BelowThreshold++
		}
		switch {
		case score >= 90:
			out.Bands.Excellent++
		case score >= 70:
			out.Bands.Good++
		case score >= 50:
			out.Bands.Fair++
		default:
			out.Bands.Poor++
		}
		if len(out.LowestScores) < 8 {
			out.LowestScores = append(out.LowestScores, driversafety.DriverScoreBrief{
				DriverID: driverID,
				Name:     name,
				Score:    score,
				Date:     today,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return driversafety.FleetSummary{}, err
	}
	out.DriversScored = len(scores)
	if len(scores) > 0 {
		avg := float64(sum) / float64(len(scores))
		avg = math.Round(avg*10) / 10
		out.AverageScore = &avg
		med := medianInt(scores)
		out.MedianScore = &med
	}
	if !latest.IsZero() {
		out.UpdatedAt = latest.UTC().Format(time.RFC3339)
	}

	statusRows, err := s.Pool.Query(ctx, `
		SELECT status, COUNT(*)::int FROM driver_coaching_items
		WHERE tenant_id=$1 GROUP BY status`, tenantID)
	if err != nil {
		return driversafety.FleetSummary{}, err
	}
	defer statusRows.Close()
	for statusRows.Next() {
		var st string
		var n int
		if err := statusRows.Scan(&st, &n); err != nil {
			return driversafety.FleetSummary{}, err
		}
		switch st {
		case driversafety.StatusOpen:
			out.Coaching.Open = n
		case driversafety.StatusAcknowledged:
			out.Coaching.Acknowledged = n
		case driversafety.StatusDone:
			out.Coaching.Done = n
		case driversafety.StatusDismissed:
			out.Coaching.Dismissed = n
		}
	}
	if err := statusRows.Err(); err != nil {
		return driversafety.FleetSummary{}, err
	}

	openRows, err := s.Pool.Query(ctx, `
		SELECT status, created_at FROM driver_coaching_items
		WHERE tenant_id=$1 AND status IN ('open','acknowledged')`, tenantID)
	if err != nil {
		return driversafety.FleetSummary{}, err
	}
	defer openRows.Close()
	now := time.Now().UTC()
	for openRows.Next() {
		var st string
		var createdAt time.Time
		if err := openRows.Scan(&st, &createdAt); err != nil {
			return driversafety.FleetSummary{}, err
		}
		sla := driversafety.ComputeCoachingSLA(st, createdAt.UTC().Format(time.RFC3339), now)
		switch sla.State {
		case driversafety.SLAStateBreached:
			out.Coaching.SlaBreached++
		case driversafety.SLAStateDueSoon:
			out.Coaching.SlaDueSoon++
		}
	}
	return out, openRows.Err()
}

func (s *Service) resolveDriverFromAlert(ctx context.Context, tenantID, alertID string) (driverID, alertType string, err error) {
	var vehicleID string
	var createdAt time.Time
	err = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(vehicle_id,''), type, created_at
		FROM alerts WHERE id=$1 AND tenant_id=$2`, alertID, tenantID).Scan(&vehicleID, &alertType, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", apperr.NotFound("alert")
	}
	if err != nil {
		return "", "", err
	}
	driverID, err = s.ResolveDriverForVehicle(ctx, tenantID, vehicleID, createdAt)
	if err != nil {
		return "", "", err
	}
	return driverID, alertType, nil
}

func (s *Service) getCoaching(ctx context.Context, tenantID, id string) (driversafety.CoachingItem, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, driver_id, COALESCE(alert_id,''), status, COALESCE(score_date::text,''), notes, created_at, updated_at
		FROM driver_coaching_items WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	item, err := scanCoaching(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return driversafety.CoachingItem{}, apperr.NotFound("coaching item")
	}
	if err != nil {
		return driversafety.CoachingItem{}, err
	}
	driversafety.AttachSLA(&item, time.Now().UTC())
	return item, nil
}

func medianInt(scores []int) int {
	n := len(scores)
	if n == 0 {
		return 0
	}
	// scores already sorted ascending from query
	if n%2 == 1 {
		return scores[n/2]
	}
	return (scores[n/2-1] + scores[n/2]) / 2
}

func (s *Service) requireDriver(ctx context.Context, tenantID, driverID string) error {
	var ok bool
	err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM drivers WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL)`,
		driverID, tenantID).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return apperr.NotFound("driver")
	}
	return nil
}

func (s *Service) publish(ctx context.Context, typ eventbus.Type, tenantID, key string, payload map[string]any) error {
	if s.Bus == nil {
		return nil
	}
	return s.Bus.Publish(ctx, eventbus.Envelope{
		ID:             ids.New("evt"),
		Type:           typ,
		TenantID:       tenantID,
		OccurredAt:     time.Now().UTC(),
		IdempotencyKey: string(typ) + ":" + key,
		Producer:       "driver-safety",
		Payload:        payload,
	})
}

// UpsertDailyScore writes a daily score, mirrors drivers.safety, and may auto-open coaching.
// Used by the scoring worker (recount path).
func (s *Service) UpsertDailyScore(ctx context.Context, tenantID, driverID string, day time.Time, overspeed, harsh, idle int, alertID string) (driversafety.DailyScore, error) {
	score, comps := driversafety.ComputeScore(overspeed, harsh, idle)
	dayS := day.UTC().Format("2006-01-02")
	raw, _ := json.Marshal(comps)
	now := time.Now().UTC()

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return driversafety.DailyScore{}, err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		INSERT INTO driver_score_daily (tenant_id, driver_id, score_date, score, components, updated_at)
		VALUES ($1,$2,$3::date,$4,$5::jsonb,$6)
		ON CONFLICT (tenant_id, driver_id, score_date) DO UPDATE
		SET score=EXCLUDED.score, components=EXCLUDED.components, updated_at=EXCLUDED.updated_at`,
		tenantID, driverID, dayS, score, string(raw), now)
	if err != nil {
		return driversafety.DailyScore{}, err
	}
	_, _ = tx.Exec(ctx, `
		UPDATE drivers SET safety=$3 WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`,
		driverID, tenantID, score)

	var coachingID string
	if score < driversafety.CoachingScoreThreshold {
		candidate := ids.New("dci")
		err = tx.QueryRow(ctx, `
			INSERT INTO driver_coaching_items (
				id, tenant_id, driver_id, alert_id, score_date, status, notes, created_at, updated_at
			) VALUES ($1,$2,$3,$4,$5::date,'open','',$6,$6)
			ON CONFLICT DO NOTHING
			RETURNING id`,
			candidate, tenantID, driverID, nullIfEmpty(alertID), dayS, now).Scan(&coachingID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return driversafety.DailyScore{}, err
		}
		if errors.Is(err, pgx.ErrNoRows) {
			coachingID = ""
			err = nil
		}
	}

	evtScore := eventbus.Envelope{
		ID:             ids.New("evt"),
		Type:           eventbus.TypeDriverScoreUpdated,
		TenantID:       tenantID,
		OccurredAt:     now,
		IdempotencyKey: "driver.score.updated:" + tenantID + ":" + driverID + ":" + dayS + ":" + itoa(score),
		Producer:       "driver-safety",
		Payload: map[string]any{
			"driverId":   driverID,
			"date":       dayS,
			"score":      score,
			"components": comps,
		},
	}
	if err := (outbox.Writer{}).Insert(ctx, tx, evtScore); err != nil {
		return driversafety.DailyScore{}, err
	}
	if coachingID != "" {
		evtCoach := eventbus.Envelope{
			ID:             ids.New("evt"),
			Type:           eventbus.TypeDriverCoachingCreated,
			TenantID:       tenantID,
			OccurredAt:     now,
			IdempotencyKey: "driver.coaching.created:" + coachingID,
			Producer:       "driver-safety",
			Payload: map[string]any{
				"coachingId": coachingID,
				"driverId":   driverID,
				"alertId":    alertID,
				"scoreDate":  dayS,
			},
		}
		if err := (outbox.Writer{}).Insert(ctx, tx, evtCoach); err != nil {
			return driversafety.DailyScore{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return driversafety.DailyScore{}, err
	}

	sc := score
	return driversafety.DailyScore{
		DriverID:   driverID,
		Date:       dayS,
		Score:      &sc,
		Components: comps,
		UpdatedAt:  now.Format(time.RFC3339),
	}, nil
}

// CountScoredAlertsForDriver recounts scored alerts attributed to driver on UTC day.
func (s *Service) CountScoredAlertsForDriver(ctx context.Context, tenantID, driverID string, day time.Time) (overspeed, harsh, idle int, err error) {
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	rows, err := s.Pool.Query(ctx, `
		SELECT a.type, COUNT(*)::int
		FROM alerts a
		JOIN vehicles v ON v.id = a.vehicle_id AND v.tenant_id = a.tenant_id
		LEFT JOIN LATERAL (
			SELECT NULLIF(t.driver_id,'') AS driver_id
			FROM trips t
			WHERE t.tenant_id = a.tenant_id AND t.vehicle_id = a.vehicle_id
			  AND t.started_at <= a.created_at
			  AND (t.ended_at IS NULL OR t.ended_at >= a.created_at)
			ORDER BY t.started_at DESC
			LIMIT 1
		) trip ON true
		WHERE a.tenant_id=$1
		  AND a.created_at >= $2 AND a.created_at < $3
		  AND a.type IN ('overspeed','harsh_braking','idle_timeout')
		  AND COALESCE(trip.driver_id, NULLIF(v.driver_id,'')) = $4
		GROUP BY a.type`, tenantID, start, end, driverID)
	if err != nil {
		return 0, 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var typ string
		var n int
		if err := rows.Scan(&typ, &n); err != nil {
			return 0, 0, 0, err
		}
		switch typ {
		case driversafety.AlertOverspeed:
			overspeed = n
		case driversafety.AlertHarshBraking:
			harsh = n
		case driversafety.AlertIdleTimeout:
			idle = n
		}
	}
	return overspeed, harsh, idle, rows.Err()
}

// ResolveDriverForVehicle returns trip driver at at, else vehicle assigned driver.
func (s *Service) ResolveDriverForVehicle(ctx context.Context, tenantID, vehicleID string, at time.Time) (string, error) {
	if vehicleID == "" {
		return "", nil
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	var driverID string
	err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(
			(SELECT NULLIF(t.driver_id,'') FROM trips t
			 WHERE t.tenant_id=$1 AND t.vehicle_id=$2
			   AND t.started_at <= $3
			   AND (t.ended_at IS NULL OR t.ended_at >= $3)
			 ORDER BY t.started_at DESC LIMIT 1),
			(SELECT NULLIF(v.driver_id,'') FROM vehicles v
			 WHERE v.tenant_id=$1 AND v.id=$2)
		)`, tenantID, vehicleID, at).Scan(&driverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return driverID, err
}

// ListDriverDaysWithScoredAlerts returns (tenant, driver, day) tuples for a UTC day window.
func (s *Service) ListDriverDaysWithScoredAlerts(ctx context.Context, day time.Time) ([][3]string, error) {
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	dayS := start.Format("2006-01-02")
	rows, err := s.Pool.Query(ctx, `
		SELECT DISTINCT a.tenant_id,
		       COALESCE(trip.driver_id, NULLIF(v.driver_id,'')) AS driver_id
		FROM alerts a
		JOIN vehicles v ON v.id = a.vehicle_id AND v.tenant_id = a.tenant_id
		LEFT JOIN LATERAL (
			SELECT NULLIF(t.driver_id,'') AS driver_id
			FROM trips t
			WHERE t.tenant_id = a.tenant_id AND t.vehicle_id = a.vehicle_id
			  AND t.started_at <= a.created_at
			  AND (t.ended_at IS NULL OR t.ended_at >= a.created_at)
			ORDER BY t.started_at DESC
			LIMIT 1
		) trip ON true
		WHERE a.created_at >= $1 AND a.created_at < $2
		  AND a.type IN ('overspeed','harsh_braking','idle_timeout')
		  AND COALESCE(trip.driver_id, NULLIF(v.driver_id,'')) IS NOT NULL
		  AND COALESCE(trip.driver_id, NULLIF(v.driver_id,'')) <> ''`, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([][3]string, 0)
	for rows.Next() {
		var tenantID, driverID string
		if err := rows.Scan(&tenantID, &driverID); err != nil {
			return nil, err
		}
		out = append(out, [3]string{tenantID, driverID, dayS})
	}
	return out, rows.Err()
}

func scanCoaching(row interface {
	Scan(dest ...any) error
}) (driversafety.CoachingItem, error) {
	var item driversafety.CoachingItem
	var createdAt, updatedAt time.Time
	err := row.Scan(&item.ID, &item.DriverID, &item.AlertID, &item.Status, &item.ScoreDate, &item.Notes, &createdAt, &updatedAt)
	if err != nil {
		return driversafety.CoachingItem{}, err
	}
	item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	item.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return item, nil
}

func decodeComponents(raw []byte) driversafety.Components {
	var c driversafety.Components
	if len(raw) == 0 {
		return c
	}
	_ = json.Unmarshal(raw, &c)
	return c
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
