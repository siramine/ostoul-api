package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/rental"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func (s *Service) SetAgreementLimits(ctx context.Context, tenantID, id string, in rental.SetLimitsInput) (rental.Agreement, error) {
	a, err := s.loadAgreement(ctx, tenantID, id)
	if err != nil {
		return rental.Agreement{}, err
	}
	switch a.Status {
	case rental.StatusDraft, rental.StatusReserved, rental.StatusActive:
	default:
		return rental.Agreement{}, apperr.Conflict("limits can only be set on draft, reserved, or active agreements")
	}
	if in.ClearMileageLimit {
		a.MileageLimitKm = nil
	} else if in.MileageLimitKm != nil {
		if *in.MileageLimitKm <= 0 {
			a.MileageLimitKm = nil
		} else {
			v := *in.MileageLimitKm
			a.MileageLimitKm = &v
		}
	}
	if in.OverdueGraceMinutes != nil {
		if *in.OverdueGraceMinutes < 0 {
			return rental.Agreement{}, apperr.Validation("overdueGraceMinutes must be >= 0")
		}
		a.OverdueGraceMinutes = *in.OverdueGraceMinutes
	}
	a.UpdatedAt = time.Now().UTC()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return rental.Agreement{}, err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `
		UPDATE rental_agreements SET mileage_limit_km=$1, overdue_grace_minutes=$2, updated_at=$3
		WHERE id=$4 AND tenant_id=$5`,
		a.MileageLimitKm, a.OverdueGraceMinutes, a.UpdatedAt, id, tenantID,
	)
	if err != nil {
		return rental.Agreement{}, err
	}
	if in.SetGeofenceIDs {
		gids := normalizeIDList(in.GeofenceIDs)
		if err := replaceAgreementGeofencesTx(ctx, tx, tenantID, a.ID, gids); err != nil {
			return rental.Agreement{}, err
		}
		a.GeofenceIDs = gids
	}
	if err := tx.Commit(ctx); err != nil {
		return rental.Agreement{}, err
	}
	if !in.SetGeofenceIDs {
		a.GeofenceIDs, _ = s.ListAgreementGeofences(ctx, tenantID, a.ID)
	}
	return a, nil
}

func (s *Service) ListAgreementGeofences(ctx context.Context, tenantID, agreementID string) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT geofence_id FROM rental_agreement_geofences
		WHERE tenant_id=$1 AND agreement_id=$2 ORDER BY geofence_id`,
		tenantID, agreementID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Service) ListBreaches(ctx context.Context, tenantID, agreementID string) ([]rental.LimitBreach, error) {
	if _, err := s.loadAgreement(ctx, tenantID, agreementID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, agreement_id, kind, geofence_id, distance_km, limit_km, detail, alert_id, dedupe_key, occurred_at, created_at
		FROM rental_limit_breaches
		WHERE tenant_id=$1 AND agreement_id=$2
		ORDER BY occurred_at DESC LIMIT 200`,
		tenantID, agreementID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]rental.LimitBreach, 0)
	for rows.Next() {
		b, err := scanBreach(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Service) ListOverdueAgreements(ctx context.Context, tenantID string, limit int) ([]rental.OverdueAgreement, error) {
	limit = clamp(limit)
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, customer_id, vehicle_id, rate_plan_id, branch_id, status, start_at, end_at,
			deposit_cents, currency, odo_baseline_km, fuel_baseline, mileage_limit_km, overdue_grace_minutes,
			notes, created_at, updated_at,
			end_at AS overdue_since,
			end_at + make_interval(mins => overdue_grace_minutes) AS grace_ends_at
		FROM rental_agreements
		WHERE tenant_id=$1 AND status='active' AND end_at IS NOT NULL
			AND end_at + make_interval(mins => overdue_grace_minutes) < now()
		ORDER BY end_at ASC LIMIT $2`,
		tenantID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]rental.OverdueAgreement, 0)
	for rows.Next() {
		var o rental.OverdueAgreement
		err := rows.Scan(
			&o.ID, &o.TenantID, &o.CustomerID, &o.VehicleID, &o.RatePlanID, &o.BranchID, &o.Status,
			&o.StartAt, &o.EndAt, &o.DepositCents, &o.Currency, &o.OdoBaselineKm, &o.FuelBaseline,
			&o.MileageLimitKm, &o.OverdueGraceMinutes, &o.Notes, &o.CreatedAt, &o.UpdatedAt,
			&o.OverdueSince, &o.GraceEndsAt,
		)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	agreements := make([]rental.Agreement, len(out))
	for i := range out {
		agreements[i] = out[i].Agreement
	}
	agreements, err = s.attachGeofenceIDs(ctx, tenantID, agreements)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Agreement = agreements[i]
	}
	return out, nil
}

// RecordBreach inserts a breach if dedupe_key is new. Returns created=false on conflict.
func (s *Service) RecordBreach(ctx context.Context, tenantID string, in rental.RecordBreachInput) (rental.LimitBreach, bool, error) {
	dedupe := strings.TrimSpace(in.DedupeKey)
	if dedupe == "" {
		return rental.LimitBreach{}, false, apperr.Validation("dedupeKey required")
	}
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		return rental.LimitBreach{}, false, apperr.Validation("kind required")
	}
	occurred := in.OccurredAt.UTC()
	if occurred.IsZero() {
		occurred = time.Now().UTC()
	}
	detail := in.Detail
	if detail == nil {
		detail = map[string]any{}
	}
	raw, _ := json.Marshal(detail)
	now := time.Now().UTC()
	b := rental.LimitBreach{
		ID: ids.New("rlb"), TenantID: tenantID, AgreementID: in.AgreementID, Kind: kind,
		GeofenceID: strings.TrimSpace(in.GeofenceID), DistanceKm: in.DistanceKm, LimitKm: in.LimitKm,
		Detail: detail, AlertID: strings.TrimSpace(in.AlertID), DedupeKey: dedupe,
		OccurredAt: occurred, CreatedAt: now,
	}
	tag, err := s.Pool.Exec(ctx, `
		INSERT INTO rental_limit_breaches (
			id, tenant_id, agreement_id, kind, geofence_id, distance_km, limit_km, detail, alert_id, dedupe_key, occurred_at, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9,$10,$11,$12)
		ON CONFLICT (tenant_id, dedupe_key) DO NOTHING`,
		b.ID, tenantID, b.AgreementID, b.Kind, b.GeofenceID, b.DistanceKm, b.LimitKm, string(raw),
		b.AlertID, b.DedupeKey, b.OccurredAt, b.CreatedAt,
	)
	if err != nil {
		return rental.LimitBreach{}, false, err
	}
	if tag.RowsAffected() == 0 {
		return rental.LimitBreach{}, false, nil
	}
	return b, true, nil
}

// FindAttributionByVehicle returns rental agreement + customer for a vehicle at asOf
// within [checkout_at, return_at) (open-ended if not returned). Historical statuses included.
func (s *Service) FindAttributionByVehicle(ctx context.Context, tenantID, vehicleID string, asOf time.Time) (rental.Attribution, bool, error) {
	vehicleID = strings.TrimSpace(vehicleID)
	if vehicleID == "" {
		return rental.Attribution{}, false, nil
	}
	if asOf.IsZero() {
		asOf = time.Now().UTC()
	}
	var agreementID, customerID string
	err := s.Pool.QueryRow(ctx, `
		SELECT a.id, a.customer_id
		FROM rental_agreements a
		INNER JOIN rental_checkouts c ON c.agreement_id = a.id AND c.tenant_id = a.tenant_id
		LEFT JOIN rental_returns r ON r.agreement_id = a.id AND r.tenant_id = a.tenant_id
		WHERE a.tenant_id=$1 AND a.vehicle_id=$2
			AND a.status IN ('active', 'returned', 'stolen')
			AND c.checked_out_at <= $3
			AND (r.returned_at IS NULL OR r.returned_at > $3)
		ORDER BY c.checked_out_at DESC
		LIMIT 1`,
		tenantID, vehicleID, asOf.UTC(),
	).Scan(&agreementID, &customerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return rental.Attribution{}, false, nil
	}
	if err != nil {
		return rental.Attribution{}, false, err
	}
	return rental.Attribution{AgreementID: agreementID, CustomerID: customerID}, true, nil
}

// FindAttributionByVehicles batch-resolves attribution keys (map keyed by AttributionMapKey).
func (s *Service) FindAttributionByVehicles(ctx context.Context, tenantID string, keys []rental.AttributionKey) (map[string]rental.Attribution, error) {
	out := make(map[string]rental.Attribution, len(keys))
	if len(keys) == 0 {
		return out, nil
	}
	vehicleSet := map[string]struct{}{}
	var vehicleIDs []string
	for _, k := range keys {
		vid := strings.TrimSpace(k.VehicleID)
		if vid == "" {
			continue
		}
		if _, ok := vehicleSet[vid]; ok {
			continue
		}
		vehicleSet[vid] = struct{}{}
		vehicleIDs = append(vehicleIDs, vid)
	}
	if len(vehicleIDs) == 0 {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT a.id, a.customer_id, a.vehicle_id, c.checked_out_at, r.returned_at
		FROM rental_agreements a
		INNER JOIN rental_checkouts c ON c.agreement_id = a.id AND c.tenant_id = a.tenant_id
		LEFT JOIN rental_returns r ON r.agreement_id = a.id AND r.tenant_id = a.tenant_id
		WHERE a.tenant_id=$1 AND a.vehicle_id = ANY($2)
			AND a.status IN ('active', 'returned', 'stolen')
		ORDER BY c.checked_out_at DESC`,
		tenantID, vehicleIDs,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type window struct {
		agreementID, customerID, vehicleID string
		checkoutAt                         time.Time
		returnedAt                         *time.Time
	}
	var windows []window
	for rows.Next() {
		var w window
		if err := rows.Scan(&w.agreementID, &w.customerID, &w.vehicleID, &w.checkoutAt, &w.returnedAt); err != nil {
			return nil, err
		}
		windows = append(windows, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, k := range keys {
		vid := strings.TrimSpace(k.VehicleID)
		if vid == "" {
			continue
		}
		asOf := k.AsOf
		if asOf.IsZero() {
			asOf = time.Now().UTC()
		} else {
			asOf = asOf.UTC()
		}
		for _, w := range windows {
			if w.vehicleID != vid {
				continue
			}
			if w.checkoutAt.After(asOf) {
				continue
			}
			if w.returnedAt != nil && !w.returnedAt.After(asOf) {
				continue
			}
			out[rental.AttributionMapKey(vid, k.AsOf)] = rental.Attribution{
				AgreementID: w.agreementID,
				CustomerID:  w.customerID,
			}
			break
		}
	}
	return out, nil
}

// FindActiveByVehicle returns the active agreement for a vehicle at asOf (limits worker).
func (s *Service) FindActiveByVehicle(ctx context.Context, tenantID, vehicleID string, asOf time.Time) (rental.Agreement, bool, error) {
	vehicleID = strings.TrimSpace(vehicleID)
	if vehicleID == "" {
		return rental.Agreement{}, false, nil
	}
	if asOf.IsZero() {
		asOf = time.Now().UTC()
	}
	row := s.Pool.QueryRow(ctx, `
		SELECT a.id, a.tenant_id, a.customer_id, a.vehicle_id, a.rate_plan_id, a.branch_id, a.status, a.start_at, a.end_at,
			a.deposit_cents, a.currency, a.odo_baseline_km, a.fuel_baseline, a.mileage_limit_km, a.overdue_grace_minutes,
			a.notes, a.created_at, a.updated_at
		FROM rental_agreements a
		INNER JOIN rental_checkouts c ON c.agreement_id = a.id AND c.tenant_id = a.tenant_id
		WHERE a.tenant_id=$1 AND a.vehicle_id=$2 AND a.status=$3
			AND c.checked_out_at <= $4
			AND NOT EXISTS (
				SELECT 1 FROM rental_returns r
				WHERE r.agreement_id = a.id AND r.tenant_id = a.tenant_id AND r.returned_at <= $4
			)
		ORDER BY c.checked_out_at DESC
		LIMIT 1`,
		tenantID, vehicleID, rental.StatusActive, asOf.UTC(),
	)
	a, err := scanAgreement(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return rental.Agreement{}, false, nil
	}
	if err != nil {
		return rental.Agreement{}, false, err
	}
	a.GeofenceIDs, err = s.ListAgreementGeofences(ctx, tenantID, a.ID)
	if err != nil {
		return rental.Agreement{}, false, err
	}
	return a, true, nil
}

// TripDistanceSinceCheckout sums ended trip distance for the agreement vehicle since checkout.
func (s *Service) TripDistanceSinceCheckout(ctx context.Context, tenantID, agreementID string) (float64, error) {
	var distance float64
	err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(t.distance_km), 0)
		FROM trips t
		INNER JOIN rental_agreements a ON a.id=$2 AND a.tenant_id=$1 AND a.vehicle_id=t.vehicle_id
		INNER JOIN rental_checkouts c ON c.agreement_id=a.id AND c.tenant_id=a.tenant_id
		WHERE t.tenant_id=$1 AND t.status='completed' AND t.started_at >= c.checked_out_at
			AND (t.ended_at IS NULL OR NOT EXISTS (
				SELECT 1 FROM rental_returns r WHERE r.agreement_id=a.id AND r.tenant_id=a.tenant_id AND t.ended_at > r.returned_at
			))`,
		tenantID, agreementID,
	).Scan(&distance)
	return distance, err
}

// ListDueOverdue scans all tenants for overdue active agreements (worker poll).
func (s *Service) ListDueOverdue(ctx context.Context, limit int) ([]rental.OverdueAgreement, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, customer_id, vehicle_id, rate_plan_id, branch_id, status, start_at, end_at,
			deposit_cents, currency, odo_baseline_km, fuel_baseline, mileage_limit_km, overdue_grace_minutes,
			notes, created_at, updated_at,
			end_at AS overdue_since,
			end_at + make_interval(mins => overdue_grace_minutes) AS grace_ends_at
		FROM rental_agreements
		WHERE status='active' AND end_at IS NOT NULL
			AND end_at + make_interval(mins => overdue_grace_minutes) < now()
		ORDER BY end_at ASC LIMIT $1`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]rental.OverdueAgreement, 0)
	for rows.Next() {
		var o rental.OverdueAgreement
		err := rows.Scan(
			&o.ID, &o.TenantID, &o.CustomerID, &o.VehicleID, &o.RatePlanID, &o.BranchID, &o.Status,
			&o.StartAt, &o.EndAt, &o.DepositCents, &o.Currency, &o.OdoBaselineKm, &o.FuelBaseline,
			&o.MileageLimitKm, &o.OverdueGraceMinutes, &o.Notes, &o.CreatedAt, &o.UpdatedAt,
			&o.OverdueSince, &o.GraceEndsAt,
		)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Service) attachGeofenceIDs(ctx context.Context, tenantID string, items []rental.Agreement) ([]rental.Agreement, error) {
	if len(items) == 0 {
		return items, nil
	}
	ids := make([]string, len(items))
	for i, a := range items {
		ids[i] = a.ID
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT agreement_id, geofence_id FROM rental_agreement_geofences
		WHERE tenant_id=$1 AND agreement_id = ANY($2)
		ORDER BY agreement_id, geofence_id`,
		tenantID, ids,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	by := map[string][]string{}
	for rows.Next() {
		var aid, gid string
		if err := rows.Scan(&aid, &gid); err != nil {
			return nil, err
		}
		by[aid] = append(by[aid], gid)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range items {
		items[i].GeofenceIDs = by[items[i].ID]
		if items[i].GeofenceIDs == nil {
			items[i].GeofenceIDs = []string{}
		}
	}
	return items, nil
}

func replaceAgreementGeofencesTx(ctx context.Context, tx pgx.Tx, tenantID, agreementID string, geofenceIDs []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM rental_agreement_geofences WHERE tenant_id=$1 AND agreement_id=$2`,
		tenantID, agreementID); err != nil {
		return err
	}
	for _, gid := range geofenceIDs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO rental_agreement_geofences (agreement_id, tenant_id, geofence_id)
			VALUES ($1,$2,$3)`, agreementID, tenantID, gid); err != nil {
			return err
		}
	}
	return nil
}

func normalizeIDList(ids []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func scanBreach(row scannable) (rental.LimitBreach, error) {
	var b rental.LimitBreach
	var detailRaw []byte
	err := row.Scan(&b.ID, &b.TenantID, &b.AgreementID, &b.Kind, &b.GeofenceID, &b.DistanceKm, &b.LimitKm,
		&detailRaw, &b.AlertID, &b.DedupeKey, &b.OccurredAt, &b.CreatedAt)
	if err != nil {
		return b, err
	}
	b.Detail = decodeObject(detailRaw)
	return b, nil
}
