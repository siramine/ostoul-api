package postgres

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/rental"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func (s *Service) ListCharges(ctx context.Context, tenantID, agreementID string) ([]rental.UsageCharge, error) {
	if _, err := s.loadAgreement(ctx, tenantID, agreementID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, agreement_id, kind, label, quantity, unit_cents, amount_cents, currency, meta, created_at
		FROM rental_usage_charges
		WHERE tenant_id=$1 AND agreement_id=$2
		ORDER BY created_at ASC, id ASC`,
		tenantID, agreementID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]rental.UsageCharge, 0)
	for rows.Next() {
		c, err := scanUsageCharge(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) RecomputeCharges(ctx context.Context, tenantID, agreementID string) ([]rental.UsageCharge, error) {
	a, err := s.loadAgreement(ctx, tenantID, agreementID)
	if err != nil {
		return nil, err
	}
	switch a.Status {
	case rental.StatusDraft, rental.StatusCancelled:
		return nil, apperr.Conflict("charges require a reserved, active, returned, closed, or stolen agreement")
	}

	var plan rental.RatePlan
	if strings.TrimSpace(a.RatePlanID) != "" {
		plan, err = s.GetRatePlan(ctx, tenantID, a.RatePlanID)
		if err != nil && !isNotFound(err) {
			return nil, err
		}
		if isNotFound(err) {
			plan = rental.RatePlan{Currency: a.Currency}
		}
	} else {
		plan = rental.RatePlan{Currency: a.Currency}
	}

	var checkout *rental.Checkout
	co, err := s.GetCheckout(ctx, tenantID, agreementID)
	if err == nil {
		checkout = &co
	} else if !isNotFound(err) {
		return nil, err
	}

	var ret *rental.Return
	rr, err := s.GetReturn(ctx, tenantID, agreementID)
	if err == nil {
		ret = &rr
	} else if !isNotFound(err) {
		return nil, err
	}

	distanceKm := 0.0
	if checkout != nil {
		distanceKm, err = s.TripDistanceSinceCheckout(ctx, tenantID, agreementID)
		if err != nil {
			return nil, err
		}
	}

	damage, err := s.ListDamageReports(ctx, tenantID, agreementID)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	drafts := rental.BuildUsageCharges(a, plan, checkout, ret, distanceKm, damage, now)

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM rental_usage_charges WHERE tenant_id=$1 AND agreement_id=$2`,
		tenantID, agreementID); err != nil {
		return nil, err
	}

	out := make([]rental.UsageCharge, 0, len(drafts))
	for _, d := range drafts {
		meta := d.Meta
		if meta == nil {
			meta = map[string]any{}
		}
		metaJSON, _ := json.Marshal(meta)
		c := rental.UsageCharge{
			ID: ids.New("ruc"), TenantID: tenantID, AgreementID: agreementID,
			Kind: d.Kind, Label: d.Label, Quantity: d.Quantity, UnitCents: d.UnitCents,
			AmountCents: d.AmountCents, Currency: d.Currency, Meta: meta, CreatedAt: now,
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO rental_usage_charges (
				id, tenant_id, agreement_id, kind, label, quantity, unit_cents, amount_cents, currency, meta, created_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,$11)`,
			c.ID, c.TenantID, c.AgreementID, c.Kind, c.Label, c.Quantity, c.UnitCents, c.AmountCents, c.Currency, string(metaJSON), c.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) ListUtilization(ctx context.Context, tenantID string, f rental.UtilizationFilter) ([]rental.UtilizationRow, error) {
	if f.From.IsZero() || f.To.IsZero() {
		return nil, apperr.Validation("from and to are required")
	}
	if !f.To.After(f.From) {
		return nil, apperr.Validation("to must be after from")
	}
	limit := clamp(f.Limit)
	args := []any{tenantID, f.From.UTC(), f.To.UTC()}
	q := `
		SELECT a.id, a.customer_id, a.vehicle_id, a.branch_id, a.status, a.start_at, a.end_at, a.currency,
			c.checked_out_at, r.returned_at,
			COALESCE((
				SELECT SUM(ch.amount_cents) FROM rental_usage_charges ch
				WHERE ch.tenant_id=a.tenant_id AND ch.agreement_id=a.id
			), 0) AS draft_charge_cents,
			COALESCE((
				SELECT SUM(t.distance_km) FROM trips t
				WHERE t.tenant_id=a.tenant_id AND t.vehicle_id=a.vehicle_id AND t.status='completed'
					AND c.checked_out_at IS NOT NULL
					AND t.started_at >= c.checked_out_at
					AND (t.ended_at IS NULL OR r.returned_at IS NULL OR t.ended_at <= r.returned_at)
					AND t.started_at < $3
					AND (t.ended_at IS NULL OR t.ended_at >= $2)
			), 0) AS distance_km
		FROM rental_agreements a
		LEFT JOIN rental_checkouts c ON c.agreement_id=a.id AND c.tenant_id=a.tenant_id
		LEFT JOIN rental_returns r ON r.agreement_id=a.id AND r.tenant_id=a.tenant_id
		WHERE a.tenant_id=$1
			AND a.status NOT IN ('draft','cancelled')
			AND COALESCE(a.start_at, c.checked_out_at, a.created_at) < $3
			AND COALESCE(r.returned_at, a.end_at, $3) > $2`
	n := 3
	if bid := strings.TrimSpace(f.BranchID); bid != "" {
		n++
		args = append(args, bid)
		q += ` AND a.branch_id=$` + strconv.Itoa(n)
	}
	if vid := strings.TrimSpace(f.VehicleID); vid != "" {
		n++
		args = append(args, vid)
		q += ` AND a.vehicle_id=$` + strconv.Itoa(n)
	}
	n++
	args = append(args, limit)
	q += ` ORDER BY COALESCE(a.start_at, a.created_at) ASC LIMIT $` + strconv.Itoa(n)

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]rental.UtilizationRow, 0)
	for rows.Next() {
		var row rental.UtilizationRow
		var startAt, endAt, checkedOut, returnedAt *time.Time
		err := rows.Scan(
			&row.AgreementID, &row.CustomerID, &row.VehicleID, &row.BranchID, &row.Status,
			&startAt, &endAt, &row.Currency, &checkedOut, &returnedAt,
			&row.DraftChargeCents, &row.DistanceKm,
		)
		if err != nil {
			return nil, err
		}
		row.StartAt = startAt
		row.EndAt = endAt
		row.CheckedOutAt = checkedOut
		row.ReturnedAt = returnedAt

		segStart := f.From.UTC()
		if checkedOut != nil && checkedOut.After(segStart) {
			segStart = checkedOut.UTC()
		} else if startAt != nil && startAt.After(segStart) {
			segStart = startAt.UTC()
		}
		segEnd := f.To.UTC()
		if returnedAt != nil && returnedAt.Before(segEnd) {
			segEnd = returnedAt.UTC()
		} else if endAt != nil && endAt.Before(segEnd) && (row.Status == rental.StatusReturned || row.Status == rental.StatusClosed) {
			segEnd = endAt.UTC()
		}
		if segEnd.After(segStart) {
			row.DaysOut = segEnd.Sub(segStart).Hours() / 24
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func scanUsageCharge(row scannable) (rental.UsageCharge, error) {
	var c rental.UsageCharge
	var metaRaw []byte
	err := row.Scan(
		&c.ID, &c.TenantID, &c.AgreementID, &c.Kind, &c.Label, &c.Quantity,
		&c.UnitCents, &c.AmountCents, &c.Currency, &metaRaw, &c.CreatedAt,
	)
	if err != nil {
		return c, err
	}
	c.Meta = decodeObject(metaRaw)
	return c, nil
}
