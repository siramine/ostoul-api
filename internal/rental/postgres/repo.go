package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	alertspg "github.com/ostoul/ostoul-api/internal/alerts/postgres"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/rental"
	"github.com/ostoul/ostoul-api/internal/vehicles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type Service struct {
	Pool     *pgxpool.Pool
	Vehicles vehicles.Service
	Bus      eventbus.Bus
	Alerts   *alertspg.AlertRepo
}

var _ rental.Service = (*Service)(nil)

func (s *Service) CreateCustomer(ctx context.Context, tenantID string, in rental.CreateCustomerInput) (rental.Customer, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return rental.Customer{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
	}
	now := time.Now().UTC()
	c := rental.Customer{
		ID: ids.New("rcu"), TenantID: tenantID, Name: name,
		Email: strings.TrimSpace(in.Email), Phone: strings.TrimSpace(in.Phone),
		NationalID: strings.TrimSpace(in.NationalID), LicenseNo: strings.TrimSpace(in.LicenseNo),
		DocsNotes: strings.TrimSpace(in.DocsNotes), Blacklisted: in.Blacklisted,
		Notes: strings.TrimSpace(in.Notes), CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO rental_customers (
			id, tenant_id, name, email, phone, national_id, license_no, docs_notes, blacklisted, notes, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		c.ID, tenantID, c.Name, c.Email, c.Phone, c.NationalID, c.LicenseNo, c.DocsNotes, c.Blacklisted, c.Notes, now, now,
	)
	return c, err
}

func (s *Service) GetCustomer(ctx context.Context, tenantID, id string) (rental.Customer, error) {
	return s.loadCustomer(ctx, tenantID, id)
}

func (s *Service) ListCustomers(ctx context.Context, tenantID string, f rental.CustomerListFilter) ([]rental.Customer, error) {
	limit := clamp(f.Limit)
	q := `SELECT ` + customerSelect + `
		FROM rental_customers WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if qstr := strings.TrimSpace(f.Q); qstr != "" {
		q += fmt.Sprintf(` AND (name ILIKE $%d OR email ILIKE $%d OR phone ILIKE $%d)`, n, n, n)
		args = append(args, "%"+qstr+"%")
		n++
	}
	if f.Blacklisted != nil {
		q += fmt.Sprintf(` AND blacklisted=$%d`, n)
		args = append(args, *f.Blacklisted)
		n++
	}
	q += fmt.Sprintf(` ORDER BY name ASC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]rental.Customer, 0)
	for rows.Next() {
		c, err := scanCustomer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) PatchCustomer(ctx context.Context, tenantID, id string, in rental.PatchCustomerInput) (rental.Customer, error) {
	c, err := s.loadCustomer(ctx, tenantID, id)
	if err != nil {
		return rental.Customer{}, err
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return rental.Customer{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
		}
		c.Name = name
	}
	if in.Email != nil {
		c.Email = strings.TrimSpace(*in.Email)
	}
	if in.Phone != nil {
		c.Phone = strings.TrimSpace(*in.Phone)
	}
	if in.NationalID != nil {
		c.NationalID = strings.TrimSpace(*in.NationalID)
	}
	if in.LicenseNo != nil {
		c.LicenseNo = strings.TrimSpace(*in.LicenseNo)
	}
	if in.DocsNotes != nil {
		c.DocsNotes = strings.TrimSpace(*in.DocsNotes)
	}
	if in.Blacklisted != nil {
		c.Blacklisted = *in.Blacklisted
	}
	if in.Notes != nil {
		c.Notes = strings.TrimSpace(*in.Notes)
	}
	c.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE rental_customers SET name=$1, email=$2, phone=$3, national_id=$4, license_no=$5, docs_notes=$6,
			blacklisted=$7, notes=$8, updated_at=$9 WHERE id=$10 AND tenant_id=$11`,
		c.Name, c.Email, c.Phone, c.NationalID, c.LicenseNo, c.DocsNotes, c.Blacklisted, c.Notes, c.UpdatedAt, id, tenantID,
	)
	return c, err
}

func (s *Service) CreateRatePlan(ctx context.Context, tenantID string, in rental.CreateRatePlanInput) (rental.RatePlan, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return rental.RatePlan{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
	}
	currency := strings.TrimSpace(in.Currency)
	if currency == "" {
		currency = "MAD"
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	now := time.Now().UTC()
	p := rental.RatePlan{
		ID: ids.New("rrp"), TenantID: tenantID, Name: name, Currency: currency,
		DailyCents: in.DailyCents, HourlyCents: in.HourlyCents, PerKmCents: in.PerKmCents,
		OvertimeCents: in.OvertimeCents, ExcessKmCents: in.ExcessKmCents,
		IncludedKmPerDay: in.IncludedKmPerDay, Active: active, Notes: strings.TrimSpace(in.Notes),
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO rental_rate_plans (
			id, tenant_id, name, currency, daily_cents, hourly_cents, per_km_cents, overtime_cents, excess_km_cents,
			included_km_per_day, active, notes, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		p.ID, tenantID, p.Name, p.Currency, p.DailyCents, p.HourlyCents, p.PerKmCents, p.OvertimeCents, p.ExcessKmCents,
		p.IncludedKmPerDay, p.Active, p.Notes, now, now,
	)
	return p, err
}

func (s *Service) GetRatePlan(ctx context.Context, tenantID, id string) (rental.RatePlan, error) {
	return s.loadRatePlan(ctx, tenantID, id)
}

func (s *Service) ListRatePlans(ctx context.Context, tenantID string, f rental.RatePlanListFilter) ([]rental.RatePlan, error) {
	limit := clamp(f.Limit)
	q := `SELECT id, tenant_id, name, currency, daily_cents, hourly_cents, per_km_cents, overtime_cents, excess_km_cents,
		included_km_per_day, active, notes, created_at, updated_at FROM rental_rate_plans WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if f.Active != nil {
		q += fmt.Sprintf(` AND active=$%d`, n)
		args = append(args, *f.Active)
		n++
	}
	q += fmt.Sprintf(` ORDER BY name ASC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]rental.RatePlan, 0)
	for rows.Next() {
		p, err := scanRatePlan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) PatchRatePlan(ctx context.Context, tenantID, id string, in rental.PatchRatePlanInput) (rental.RatePlan, error) {
	p, err := s.loadRatePlan(ctx, tenantID, id)
	if err != nil {
		return rental.RatePlan{}, err
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return rental.RatePlan{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
		}
		p.Name = name
	}
	if in.Currency != nil {
		cur := strings.TrimSpace(*in.Currency)
		if cur == "" {
			cur = "MAD"
		}
		p.Currency = cur
	}
	if in.DailyCents != nil {
		p.DailyCents = *in.DailyCents
	}
	if in.HourlyCents != nil {
		p.HourlyCents = *in.HourlyCents
	}
	if in.PerKmCents != nil {
		p.PerKmCents = *in.PerKmCents
	}
	if in.OvertimeCents != nil {
		p.OvertimeCents = *in.OvertimeCents
	}
	if in.ExcessKmCents != nil {
		p.ExcessKmCents = *in.ExcessKmCents
	}
	if in.IncludedKmPerDay != nil {
		p.IncludedKmPerDay = *in.IncludedKmPerDay
	}
	if in.Active != nil {
		p.Active = *in.Active
	}
	if in.Notes != nil {
		p.Notes = strings.TrimSpace(*in.Notes)
	}
	p.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE rental_rate_plans SET name=$1, currency=$2, daily_cents=$3, hourly_cents=$4, per_km_cents=$5,
			overtime_cents=$6, excess_km_cents=$7, included_km_per_day=$8, active=$9, notes=$10, updated_at=$11
		WHERE id=$12 AND tenant_id=$13`,
		p.Name, p.Currency, p.DailyCents, p.HourlyCents, p.PerKmCents, p.OvertimeCents, p.ExcessKmCents,
		p.IncludedKmPerDay, p.Active, p.Notes, p.UpdatedAt, id, tenantID,
	)
	return p, err
}

func (s *Service) CreateAgreement(ctx context.Context, tenantID string, in rental.CreateAgreementInput) (rental.Agreement, error) {
	customerID := strings.TrimSpace(in.CustomerID)
	if customerID == "" {
		return rental.Agreement{}, apperr.Validation("customerId required", apperr.FieldIssue{Field: "customerId", Issue: "required"})
	}
	if _, err := s.loadCustomer(ctx, tenantID, customerID); err != nil {
		return rental.Agreement{}, err
	}
	vehicleID := strings.TrimSpace(in.VehicleID)
	if vehicleID != "" {
		if err := s.requireVehicle(ctx, tenantID, vehicleID); err != nil {
			return rental.Agreement{}, err
		}
	}
	ratePlanID := strings.TrimSpace(in.RatePlanID)
	if ratePlanID != "" {
		if _, err := s.loadRatePlan(ctx, tenantID, ratePlanID); err != nil {
			return rental.Agreement{}, err
		}
	}
	if in.StartAt != nil && in.EndAt != nil && !in.EndAt.After(*in.StartAt) {
		return rental.Agreement{}, apperr.Validation("endAt must be after startAt")
	}
	currency := strings.TrimSpace(in.Currency)
	if currency == "" {
		currency = "MAD"
	}
	now := time.Now().UTC()
	grace := rental.DefaultOverdueGraceMinutes
	if in.OverdueGraceMinutes != nil && *in.OverdueGraceMinutes >= 0 {
		grace = *in.OverdueGraceMinutes
	}
	a := rental.Agreement{
		ID: ids.New("rag"), TenantID: tenantID, CustomerID: customerID, VehicleID: vehicleID,
		RatePlanID: ratePlanID, BranchID: strings.TrimSpace(in.BranchID), Status: rental.StatusDraft,
		DepositCents: in.DepositCents, Currency: currency, FuelBaseline: strings.TrimSpace(in.FuelBaseline),
		OverdueGraceMinutes: grace, Notes: strings.TrimSpace(in.Notes), CreatedAt: now, UpdatedAt: now,
	}
	if in.StartAt != nil {
		t := in.StartAt.UTC()
		a.StartAt = &t
	}
	if in.EndAt != nil {
		t := in.EndAt.UTC()
		a.EndAt = &t
	}
	if in.OdoBaselineKm != nil {
		v := *in.OdoBaselineKm
		a.OdoBaselineKm = &v
	}
	if in.MileageLimitKm != nil && *in.MileageLimitKm > 0 {
		v := *in.MileageLimitKm
		a.MileageLimitKm = &v
	}
	geofenceIDs := normalizeIDList(in.GeofenceIDs)
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return rental.Agreement{}, err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `
		INSERT INTO rental_agreements (
			id, tenant_id, customer_id, vehicle_id, rate_plan_id, branch_id, status, start_at, end_at,
			deposit_cents, currency, odo_baseline_km, fuel_baseline, mileage_limit_km, overdue_grace_minutes,
			notes, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`,
		a.ID, tenantID, a.CustomerID, a.VehicleID, a.RatePlanID, a.BranchID, a.Status, a.StartAt, a.EndAt,
		a.DepositCents, a.Currency, a.OdoBaselineKm, a.FuelBaseline, a.MileageLimitKm, a.OverdueGraceMinutes,
		a.Notes, now, now,
	)
	if err != nil {
		return rental.Agreement{}, err
	}
	if err := replaceAgreementGeofencesTx(ctx, tx, tenantID, a.ID, geofenceIDs); err != nil {
		return rental.Agreement{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return rental.Agreement{}, err
	}
	a.GeofenceIDs = geofenceIDs
	return a, nil
}

func (s *Service) GetAgreement(ctx context.Context, tenantID, id string) (rental.Agreement, error) {
	return s.loadAgreement(ctx, tenantID, id)
}

func (s *Service) ListAgreements(ctx context.Context, tenantID string, f rental.AgreementListFilter) ([]rental.Agreement, error) {
	limit := clamp(f.Limit)
	q := `SELECT id, tenant_id, customer_id, vehicle_id, rate_plan_id, branch_id, status, start_at, end_at,
		deposit_cents, currency, odo_baseline_km, fuel_baseline, mileage_limit_km, overdue_grace_minutes,
		notes, created_at, updated_at
		FROM rental_agreements WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if f.Status != "" {
		q += fmt.Sprintf(` AND status=$%d`, n)
		args = append(args, f.Status)
		n++
	}
	if f.CustomerID != "" {
		q += fmt.Sprintf(` AND customer_id=$%d`, n)
		args = append(args, f.CustomerID)
		n++
	}
	if f.VehicleID != "" {
		q += fmt.Sprintf(` AND vehicle_id=$%d`, n)
		args = append(args, f.VehicleID)
		n++
	}
	if f.Overdue {
		q += ` AND status='active' AND end_at IS NOT NULL
			AND end_at + make_interval(mins => overdue_grace_minutes) < now()`
	}
	q += fmt.Sprintf(` ORDER BY created_at DESC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]rental.Agreement, 0)
	for rows.Next() {
		a, err := scanAgreement(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return s.attachGeofenceIDs(ctx, tenantID, out)
}

func (s *Service) PatchAgreement(ctx context.Context, tenantID, id string, in rental.PatchAgreementInput) (rental.Agreement, error) {
	a, err := s.loadAgreement(ctx, tenantID, id)
	if err != nil {
		return rental.Agreement{}, err
	}
	if a.Status != rental.StatusDraft && a.Status != rental.StatusReserved {
		return rental.Agreement{}, apperr.Conflict("agreement can only be patched in draft or reserved status")
	}
	if in.CustomerID != nil {
		cid := strings.TrimSpace(*in.CustomerID)
		if cid == "" {
			return rental.Agreement{}, apperr.Validation("customerId required", apperr.FieldIssue{Field: "customerId", Issue: "required"})
		}
		if _, err := s.loadCustomer(ctx, tenantID, cid); err != nil {
			return rental.Agreement{}, err
		}
		a.CustomerID = cid
	}
	if in.VehicleID != nil {
		vid := strings.TrimSpace(*in.VehicleID)
		if vid != "" {
			if err := s.requireVehicle(ctx, tenantID, vid); err != nil {
				return rental.Agreement{}, err
			}
		}
		a.VehicleID = vid
	}
	if in.RatePlanID != nil {
		rid := strings.TrimSpace(*in.RatePlanID)
		if rid != "" {
			if _, err := s.loadRatePlan(ctx, tenantID, rid); err != nil {
				return rental.Agreement{}, err
			}
		}
		a.RatePlanID = rid
	}
	if in.BranchID != nil {
		a.BranchID = strings.TrimSpace(*in.BranchID)
	}
	if in.StartAt != nil {
		t := in.StartAt.UTC()
		a.StartAt = &t
	}
	if in.EndAt != nil {
		t := in.EndAt.UTC()
		a.EndAt = &t
	}
	if a.StartAt != nil && a.EndAt != nil && !a.EndAt.After(*a.StartAt) {
		return rental.Agreement{}, apperr.Validation("endAt must be after startAt")
	}
	if in.DepositCents != nil {
		a.DepositCents = *in.DepositCents
	}
	if in.Currency != nil {
		cur := strings.TrimSpace(*in.Currency)
		if cur == "" {
			cur = "MAD"
		}
		a.Currency = cur
	}
	if in.OdoBaselineKm != nil {
		v := *in.OdoBaselineKm
		a.OdoBaselineKm = &v
	}
	if in.MileageLimitKm != nil {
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
	if in.FuelBaseline != nil {
		a.FuelBaseline = strings.TrimSpace(*in.FuelBaseline)
	}
	if in.Notes != nil {
		a.Notes = strings.TrimSpace(*in.Notes)
	}
	a.UpdatedAt = time.Now().UTC()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return rental.Agreement{}, err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `
		UPDATE rental_agreements SET customer_id=$1, vehicle_id=$2, rate_plan_id=$3, branch_id=$4, start_at=$5, end_at=$6,
			deposit_cents=$7, currency=$8, odo_baseline_km=$9, fuel_baseline=$10, mileage_limit_km=$11,
			overdue_grace_minutes=$12, notes=$13, updated_at=$14
		WHERE id=$15 AND tenant_id=$16`,
		a.CustomerID, a.VehicleID, a.RatePlanID, a.BranchID, a.StartAt, a.EndAt,
		a.DepositCents, a.Currency, a.OdoBaselineKm, a.FuelBaseline, a.MileageLimitKm,
		a.OverdueGraceMinutes, a.Notes, a.UpdatedAt, id, tenantID,
	)
	if err != nil {
		return rental.Agreement{}, err
	}
	if in.GeofenceIDs != nil || in.ClearGeofenceIDs {
		gids := normalizeIDList(in.GeofenceIDs)
		if err := replaceAgreementGeofencesTx(ctx, tx, tenantID, a.ID, gids); err != nil {
			return rental.Agreement{}, err
		}
		a.GeofenceIDs = gids
	}
	if a.Status == rental.StatusReserved {
		if err := s.upsertBlockTx(ctx, tx, tenantID, a, rental.BlockReserved); err != nil {
			return rental.Agreement{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return rental.Agreement{}, err
	}
	if a.GeofenceIDs == nil {
		a.GeofenceIDs, _ = s.ListAgreementGeofences(ctx, tenantID, a.ID)
	}
	return a, nil
}

func (s *Service) ReserveAgreement(ctx context.Context, tenantID, id string) (rental.Agreement, error) {
	a, err := s.loadAgreement(ctx, tenantID, id)
	if err != nil {
		return rental.Agreement{}, err
	}
	if !rental.CanTransition(a.Status, rental.StatusReserved) {
		return rental.Agreement{}, apperr.Conflict(fmt.Sprintf("cannot reserve from status %s", a.Status))
	}
	cust, err := s.loadCustomer(ctx, tenantID, a.CustomerID)
	if err != nil {
		return rental.Agreement{}, err
	}
	if cust.Blacklisted {
		return rental.Agreement{}, apperr.Conflict("customer is blacklisted")
	}
	if strings.TrimSpace(a.VehicleID) == "" {
		return rental.Agreement{}, apperr.Validation("vehicleId required to reserve", apperr.FieldIssue{Field: "vehicleId", Issue: "required"})
	}
	if a.StartAt == nil || a.EndAt == nil {
		return rental.Agreement{}, apperr.Validation("startAt and endAt required to reserve")
	}
	if err := s.requireVehicle(ctx, tenantID, a.VehicleID); err != nil {
		return rental.Agreement{}, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return rental.Agreement{}, err
	}
	defer tx.Rollback(ctx)
	if err := s.ensureNoConflictTx(ctx, tx, tenantID, a.VehicleID, *a.StartAt, *a.EndAt, a.ID, ""); err != nil {
		return rental.Agreement{}, err
	}
	a.Status = rental.StatusReserved
	a.UpdatedAt = time.Now().UTC()
	_, err = tx.Exec(ctx, `UPDATE rental_agreements SET status=$1, updated_at=$2 WHERE id=$3 AND tenant_id=$4`,
		a.Status, a.UpdatedAt, id, tenantID)
	if err != nil {
		return rental.Agreement{}, err
	}
	if err := s.upsertBlockTx(ctx, tx, tenantID, a, rental.BlockReserved); err != nil {
		return rental.Agreement{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return rental.Agreement{}, err
	}
	return a, nil
}

func (s *Service) ActivateAgreement(ctx context.Context, tenantID, id string) (rental.Agreement, error) {
	a, err := s.loadAgreement(ctx, tenantID, id)
	if err != nil {
		return rental.Agreement{}, err
	}
	if !rental.CanTransition(a.Status, rental.StatusActive) {
		return rental.Agreement{}, apperr.Conflict(fmt.Sprintf("cannot activate from status %s", a.Status))
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return rental.Agreement{}, err
	}
	defer tx.Rollback(ctx)
	a.Status = rental.StatusActive
	a.UpdatedAt = time.Now().UTC()
	_, err = tx.Exec(ctx, `UPDATE rental_agreements SET status=$1, updated_at=$2 WHERE id=$3 AND tenant_id=$4`,
		a.Status, a.UpdatedAt, id, tenantID)
	if err != nil {
		return rental.Agreement{}, err
	}
	if err := s.upsertBlockTx(ctx, tx, tenantID, a, rental.BlockOut); err != nil {
		return rental.Agreement{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return rental.Agreement{}, err
	}
	s.publish(ctx, eventbus.TypeRentalAgreementActivated, tenantID, "rental.activate:"+id, map[string]any{
		"agreementId": a.ID, "vehicleId": a.VehicleID, "customerId": a.CustomerID,
	})
	return a, nil
}

func (s *Service) CancelAgreement(ctx context.Context, tenantID, id string) (rental.Agreement, error) {
	a, err := s.loadAgreement(ctx, tenantID, id)
	if err != nil {
		return rental.Agreement{}, err
	}
	if !rental.CanTransition(a.Status, rental.StatusCancelled) {
		return rental.Agreement{}, apperr.Conflict(fmt.Sprintf("cannot cancel from status %s", a.Status))
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return rental.Agreement{}, err
	}
	defer tx.Rollback(ctx)
	a.Status = rental.StatusCancelled
	a.UpdatedAt = time.Now().UTC()
	_, err = tx.Exec(ctx, `UPDATE rental_agreements SET status=$1, updated_at=$2 WHERE id=$3 AND tenant_id=$4`,
		a.Status, a.UpdatedAt, id, tenantID)
	if err != nil {
		return rental.Agreement{}, err
	}
	_, err = tx.Exec(ctx, `DELETE FROM rental_vehicle_blocks WHERE tenant_id=$1 AND agreement_id=$2`, tenantID, id)
	if err != nil {
		return rental.Agreement{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return rental.Agreement{}, err
	}
	return a, nil
}

func (s *Service) CloseAgreement(ctx context.Context, tenantID, id string) (rental.Agreement, error) {
	a, err := s.loadAgreement(ctx, tenantID, id)
	if err != nil {
		return rental.Agreement{}, err
	}
	if !rental.CanTransition(a.Status, rental.StatusClosed) {
		return rental.Agreement{}, apperr.Conflict(fmt.Sprintf("cannot close from status %s", a.Status))
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return rental.Agreement{}, err
	}
	defer tx.Rollback(ctx)
	fromStatus := a.Status
	a.Status = rental.StatusClosed
	a.UpdatedAt = time.Now().UTC()
	_, err = tx.Exec(ctx, `UPDATE rental_agreements SET status=$1, updated_at=$2 WHERE id=$3 AND tenant_id=$4`,
		a.Status, a.UpdatedAt, id, tenantID)
	if err != nil {
		return rental.Agreement{}, err
	}
	if err := incrementCompletedCountTx(ctx, tx, tenantID, a.CustomerID, fromStatus, a.Status); err != nil {
		return rental.Agreement{}, err
	}
	_, err = tx.Exec(ctx, `DELETE FROM rental_vehicle_blocks WHERE tenant_id=$1 AND agreement_id=$2`, tenantID, id)
	if err != nil {
		return rental.Agreement{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return rental.Agreement{}, err
	}
	return a, nil
}

func (s *Service) ListAvailability(ctx context.Context, tenantID string, f rental.AvailabilityFilter) ([]rental.VehicleBlock, error) {
	if f.From.IsZero() || f.To.IsZero() {
		return nil, apperr.Validation("from and to required")
	}
	if !f.To.After(f.From) {
		return nil, apperr.Validation("to must be after from")
	}
	q := `SELECT b.id, b.tenant_id, b.vehicle_id, COALESCE(b.agreement_id,''), b.kind, b.start_at, b.end_at, b.notes, b.created_at,
			COALESCE(a.customer_id,''), COALESCE(c.name,''), COALESCE(a.status,'')
		FROM rental_vehicle_blocks b
		LEFT JOIN rental_agreements a ON a.id = b.agreement_id AND a.tenant_id = b.tenant_id
		LEFT JOIN rental_customers c ON c.id = a.customer_id AND c.tenant_id = b.tenant_id
		WHERE b.tenant_id=$1 AND b.start_at < $3 AND b.end_at > $2`
	args := []any{tenantID, f.From.UTC(), f.To.UTC()}
	n := 4
	if f.VehicleID != "" {
		q += fmt.Sprintf(` AND b.vehicle_id=$%d`, n)
		args = append(args, f.VehicleID)
		n++
	}
	if f.BranchID != "" {
		q += fmt.Sprintf(` AND COALESCE(a.branch_id,'')=$%d`, n)
		args = append(args, f.BranchID)
		n++
	}
	q += ` ORDER BY b.start_at ASC LIMIT 500`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]rental.VehicleBlock, 0)
	for rows.Next() {
		var b rental.VehicleBlock
		if err := rows.Scan(
			&b.ID, &b.TenantID, &b.VehicleID, &b.AgreementID, &b.Kind, &b.StartAt, &b.EndAt, &b.Notes, &b.CreatedAt,
			&b.CustomerID, &b.CustomerName, &b.AgreementStatus,
		); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Service) loadBlock(ctx context.Context, tenantID, id string) (rental.VehicleBlock, error) {
	var b rental.VehicleBlock
	err := s.Pool.QueryRow(ctx, `
		SELECT b.id, b.tenant_id, b.vehicle_id, COALESCE(b.agreement_id,''), b.kind, b.start_at, b.end_at, b.notes, b.created_at,
			COALESCE(a.customer_id,''), COALESCE(c.name,''), COALESCE(a.status,'')
		FROM rental_vehicle_blocks b
		LEFT JOIN rental_agreements a ON a.id = b.agreement_id AND a.tenant_id = b.tenant_id
		LEFT JOIN rental_customers c ON c.id = a.customer_id AND c.tenant_id = b.tenant_id
		WHERE b.id=$1 AND b.tenant_id=$2`, id, tenantID).
		Scan(
			&b.ID, &b.TenantID, &b.VehicleID, &b.AgreementID, &b.Kind, &b.StartAt, &b.EndAt, &b.Notes, &b.CreatedAt,
			&b.CustomerID, &b.CustomerName, &b.AgreementStatus,
		)
	if errors.Is(err, pgx.ErrNoRows) {
		return rental.VehicleBlock{}, apperr.NotFound("rental_vehicle_block")
	}
	return b, err
}

func (s *Service) GetBlock(ctx context.Context, tenantID, id string) (rental.VehicleBlock, error) {
	return s.loadBlock(ctx, tenantID, id)
}

func normalizeManualBlockKind(kind string) (string, error) {
	k := strings.TrimSpace(strings.ToLower(kind))
	switch k {
	case rental.BlockMaintenance, rental.BlockBlocked:
		return k, nil
	case "":
		return rental.BlockBlocked, nil
	default:
		return "", apperr.Validation("kind must be maintenance or blocked", apperr.FieldIssue{Field: "kind", Issue: "invalid"})
	}
}

func (s *Service) CreateBlock(ctx context.Context, tenantID string, in rental.CreateBlockInput) (rental.VehicleBlock, error) {
	vehicleID := strings.TrimSpace(in.VehicleID)
	if vehicleID == "" {
		return rental.VehicleBlock{}, apperr.Validation("vehicleId required", apperr.FieldIssue{Field: "vehicleId", Issue: "required"})
	}
	if in.StartAt == nil || in.EndAt == nil {
		return rental.VehicleBlock{}, apperr.Validation("startAt and endAt required")
	}
	if !in.EndAt.After(*in.StartAt) {
		return rental.VehicleBlock{}, apperr.Validation("endAt must be after startAt")
	}
	kind, err := normalizeManualBlockKind(in.Kind)
	if err != nil {
		return rental.VehicleBlock{}, err
	}
	if err := s.requireVehicle(ctx, tenantID, vehicleID); err != nil {
		return rental.VehicleBlock{}, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return rental.VehicleBlock{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.ensureNoConflictTx(ctx, tx, tenantID, vehicleID, *in.StartAt, *in.EndAt, "", ""); err != nil {
		return rental.VehicleBlock{}, err
	}
	now := time.Now().UTC()
	id := ids.New("rvb")
	_, err = tx.Exec(ctx, `
		INSERT INTO rental_vehicle_blocks (id, tenant_id, vehicle_id, agreement_id, kind, start_at, end_at, notes, created_at)
		VALUES ($1,$2,$3,NULL,$4,$5,$6,$7,$8)`,
		id, tenantID, vehicleID, kind, in.StartAt.UTC(), in.EndAt.UTC(), strings.TrimSpace(in.Notes), now,
	)
	if err != nil {
		return rental.VehicleBlock{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return rental.VehicleBlock{}, err
	}
	return s.loadBlock(ctx, tenantID, id)
}

func (s *Service) PatchBlock(ctx context.Context, tenantID, id string, in rental.PatchBlockInput) (rental.VehicleBlock, error) {
	existing, err := s.loadBlock(ctx, tenantID, id)
	if err != nil {
		return rental.VehicleBlock{}, err
	}
	if strings.TrimSpace(existing.AgreementID) != "" {
		return rental.VehicleBlock{}, apperr.Validation("agreement-linked blocks are edited via the agreement lifecycle")
	}
	vehicleID := existing.VehicleID
	if in.VehicleID != nil {
		vehicleID = strings.TrimSpace(*in.VehicleID)
		if vehicleID == "" {
			return rental.VehicleBlock{}, apperr.Validation("vehicleId required", apperr.FieldIssue{Field: "vehicleId", Issue: "required"})
		}
		if err := s.requireVehicle(ctx, tenantID, vehicleID); err != nil {
			return rental.VehicleBlock{}, err
		}
	}
	kind := existing.Kind
	if in.Kind != nil {
		kind, err = normalizeManualBlockKind(*in.Kind)
		if err != nil {
			return rental.VehicleBlock{}, err
		}
	}
	startAt := existing.StartAt
	endAt := existing.EndAt
	if in.StartAt != nil {
		startAt = in.StartAt.UTC()
	}
	if in.EndAt != nil {
		endAt = in.EndAt.UTC()
	}
	if !endAt.After(startAt) {
		return rental.VehicleBlock{}, apperr.Validation("endAt must be after startAt")
	}
	notes := existing.Notes
	if in.Notes != nil {
		notes = strings.TrimSpace(*in.Notes)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return rental.VehicleBlock{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.ensureNoConflictTx(ctx, tx, tenantID, vehicleID, startAt, endAt, "", id); err != nil {
		return rental.VehicleBlock{}, err
	}
	_, err = tx.Exec(ctx, `
		UPDATE rental_vehicle_blocks SET vehicle_id=$1, kind=$2, start_at=$3, end_at=$4, notes=$5
		WHERE id=$6 AND tenant_id=$7 AND agreement_id IS NULL`,
		vehicleID, kind, startAt, endAt, notes, id, tenantID,
	)
	if err != nil {
		return rental.VehicleBlock{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return rental.VehicleBlock{}, err
	}
	return s.loadBlock(ctx, tenantID, id)
}

func (s *Service) DeleteBlock(ctx context.Context, tenantID, id string) error {
	existing, err := s.loadBlock(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(existing.AgreementID) != "" {
		return apperr.Validation("agreement-linked blocks are removed via the agreement lifecycle")
	}
	tag, err := s.Pool.Exec(ctx, `
		DELETE FROM rental_vehicle_blocks WHERE id=$1 AND tenant_id=$2 AND agreement_id IS NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("rental_vehicle_block")
	}
	return nil
}

func (s *Service) ensureNoConflictTx(ctx context.Context, tx pgx.Tx, tenantID, vehicleID string, start, end time.Time, excludeAgreementID, excludeBlockID string) error {
	var conflictID string
	err := tx.QueryRow(ctx, `
		SELECT id FROM rental_vehicle_blocks
		WHERE tenant_id=$1 AND vehicle_id=$2 AND start_at < $4 AND end_at > $3
			AND ($5 = '' OR id <> $5)
			AND ($6 = '' OR COALESCE(agreement_id,'') <> $6)
		LIMIT 1`,
		tenantID, vehicleID, start.UTC(), end.UTC(), excludeBlockID, excludeAgreementID,
	).Scan(&conflictID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	ae := apperr.Conflict("vehicle unavailable for requested window")
	ae.Meta = map[string]string{"reason": "calendar_conflict", "blockId": conflictID}
	return ae
}

func (s *Service) upsertBlockTx(ctx context.Context, tx pgx.Tx, tenantID string, a rental.Agreement, kind string) error {
	if a.StartAt == nil || a.EndAt == nil || strings.TrimSpace(a.VehicleID) == "" {
		return apperr.Validation("vehicleId, startAt, and endAt required for vehicle block")
	}
	var existing string
	err := tx.QueryRow(ctx, `
		SELECT id FROM rental_vehicle_blocks WHERE tenant_id=$1 AND agreement_id=$2 LIMIT 1`,
		tenantID, a.ID,
	).Scan(&existing)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	now := time.Now().UTC()
	if existing != "" {
		_, err = tx.Exec(ctx, `
			UPDATE rental_vehicle_blocks SET vehicle_id=$1, kind=$2, start_at=$3, end_at=$4 WHERE id=$5 AND tenant_id=$6`,
			a.VehicleID, kind, a.StartAt.UTC(), a.EndAt.UTC(), existing, tenantID,
		)
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO rental_vehicle_blocks (id, tenant_id, vehicle_id, agreement_id, kind, start_at, end_at, notes, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,'',$8)`,
		ids.New("rvb"), tenantID, a.VehicleID, a.ID, kind, a.StartAt.UTC(), a.EndAt.UTC(), now,
	)
	return err
}

func (s *Service) requireVehicle(ctx context.Context, tenantID, id string) error {
	if s.Vehicles != nil {
		_, err := s.Vehicles.Get(ctx, tenantID, id)
		return err
	}
	var n int
	err := s.Pool.QueryRow(ctx, `
		SELECT 1 FROM vehicles WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("vehicle")
	}
	return err
}

func (s *Service) loadCustomer(ctx context.Context, tenantID, id string) (rental.Customer, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT ` + customerSelect + `
		FROM rental_customers WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	c, err := scanCustomer(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return rental.Customer{}, apperr.NotFound("rental_customer")
	}
	return c, err
}

func (s *Service) loadRatePlan(ctx context.Context, tenantID, id string) (rental.RatePlan, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, currency, daily_cents, hourly_cents, per_km_cents, overtime_cents, excess_km_cents,
			included_km_per_day, active, notes, created_at, updated_at
		FROM rental_rate_plans WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	p, err := scanRatePlan(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return rental.RatePlan{}, apperr.NotFound("rental_rate_plan")
	}
	return p, err
}

func (s *Service) loadAgreement(ctx context.Context, tenantID, id string) (rental.Agreement, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, customer_id, vehicle_id, rate_plan_id, branch_id, status, start_at, end_at,
			deposit_cents, currency, odo_baseline_km, fuel_baseline, mileage_limit_km, overdue_grace_minutes,
			notes, created_at, updated_at
		FROM rental_agreements WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	a, err := scanAgreement(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return rental.Agreement{}, apperr.NotFound("rental_agreement")
	}
	if err != nil {
		return rental.Agreement{}, err
	}
	a.GeofenceIDs, err = s.ListAgreementGeofences(ctx, tenantID, a.ID)
	if err != nil {
		return rental.Agreement{}, err
	}
	return a, nil
}

type scannable interface{ Scan(dest ...any) error }

func scanCustomer(row scannable) (rental.Customer, error) {
	var c rental.Customer
	err := row.Scan(&c.ID, &c.TenantID, &c.Name, &c.Email, &c.Phone, &c.NationalID, &c.LicenseNo, &c.DocsNotes,
		&c.Blacklisted, &c.Notes, &c.ReviewCount, &c.CompletedAgreementCount,
		&c.AvgPunctuality, &c.AvgCleanliness, &c.AvgCommunication, &c.AvgVehicleRespect, &c.AvgOverall,
		&c.RatingUpdatedAt, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func scanRatePlan(row scannable) (rental.RatePlan, error) {
	var p rental.RatePlan
	err := row.Scan(&p.ID, &p.TenantID, &p.Name, &p.Currency, &p.DailyCents, &p.HourlyCents, &p.PerKmCents,
		&p.OvertimeCents, &p.ExcessKmCents, &p.IncludedKmPerDay, &p.Active, &p.Notes, &p.CreatedAt, &p.UpdatedAt)
	return p, err
}

func scanAgreement(row scannable) (rental.Agreement, error) {
	var a rental.Agreement
	err := row.Scan(&a.ID, &a.TenantID, &a.CustomerID, &a.VehicleID, &a.RatePlanID, &a.BranchID, &a.Status,
		&a.StartAt, &a.EndAt, &a.DepositCents, &a.Currency, &a.OdoBaselineKm, &a.FuelBaseline,
		&a.MileageLimitKm, &a.OverdueGraceMinutes, &a.Notes, &a.CreatedAt, &a.UpdatedAt)
	return a, err
}

func (s *Service) CheckoutAgreement(ctx context.Context, tenantID, id, actorID string, in rental.CheckoutInput) (rental.Checkout, error) {
	a, err := s.loadAgreement(ctx, tenantID, id)
	if err != nil {
		return rental.Checkout{}, err
	}
	if a.Status != rental.StatusReserved && a.Status != rental.StatusActive {
		return rental.Checkout{}, apperr.Conflict(fmt.Sprintf("cannot checkout from status %s", a.Status))
	}
	if _, err := s.GetCheckout(ctx, tenantID, id); err == nil {
		return rental.Checkout{}, apperr.Conflict("checkout already exists")
	} else if !isNotFound(err) {
		return rental.Checkout{}, err
	}
	if strings.TrimSpace(a.VehicleID) == "" || a.StartAt == nil || a.EndAt == nil {
		return rental.Checkout{}, apperr.Validation("vehicleId, startAt, and endAt required for checkout")
	}
	now := time.Now().UTC()
	checkedOutAt := now
	if in.CheckedOutAt != nil {
		checkedOutAt = in.CheckedOutAt.UTC()
	}
	photos := normalizeKeys(in.PhotoKeys)
	checklist := in.Checklist
	if checklist == nil {
		checklist = map[string]any{}
	}
	photoJSON, _ := json.Marshal(photos)
	checkJSON, _ := json.Marshal(checklist)
	c := rental.Checkout{
		ID: ids.New("rco"), TenantID: tenantID, AgreementID: id, CheckedOutAt: checkedOutAt,
		OdoKm: in.OdoKm, FuelLevel: strings.TrimSpace(in.FuelLevel), PhotoKeys: photos,
		SignatureKey: strings.TrimSpace(in.SignatureKey), Checklist: checklist,
		Notes: strings.TrimSpace(in.Notes), CreatedBy: actorID, CreatedAt: now,
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return rental.Checkout{}, err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `
		INSERT INTO rental_checkouts (
			id, tenant_id, agreement_id, checked_out_at, odo_km, fuel_level, photo_keys, signature_key, checklist, notes, created_by, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9::jsonb,$10,$11,$12)`,
		c.ID, tenantID, id, c.CheckedOutAt, c.OdoKm, c.FuelLevel, string(photoJSON), c.SignatureKey, string(checkJSON), c.Notes, actorID, now,
	)
	if err != nil {
		return rental.Checkout{}, err
	}
	a.Status = rental.StatusActive
	a.FuelBaseline = c.FuelLevel
	if in.OdoKm != nil {
		v := *in.OdoKm
		a.OdoBaselineKm = &v
	}
	a.UpdatedAt = now
	_, err = tx.Exec(ctx, `
		UPDATE rental_agreements SET status=$1, odo_baseline_km=$2, fuel_baseline=$3, updated_at=$4
		WHERE id=$5 AND tenant_id=$6`,
		a.Status, a.OdoBaselineKm, a.FuelBaseline, a.UpdatedAt, id, tenantID,
	)
	if err != nil {
		return rental.Checkout{}, err
	}
	if err := s.upsertBlockTx(ctx, tx, tenantID, a, rental.BlockOut); err != nil {
		return rental.Checkout{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return rental.Checkout{}, err
	}
	s.publish(ctx, eventbus.TypeRentalAgreementActivated, tenantID, "rental.checkout.activate:"+id, map[string]any{
		"agreementId": a.ID, "vehicleId": a.VehicleID, "customerId": a.CustomerID,
	})
	s.publish(ctx, eventbus.TypeRentalCheckedOut, tenantID, "rental.checkout:"+c.ID, map[string]any{
		"agreementId": a.ID, "vehicleId": a.VehicleID, "checkoutId": c.ID, "checkoutAt": c.CheckedOutAt.Format(time.RFC3339),
	})
	return c, nil
}

func (s *Service) GetCheckout(ctx context.Context, tenantID, agreementID string) (rental.Checkout, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, agreement_id, checked_out_at, odo_km, fuel_level, photo_keys, signature_key, checklist, notes, created_by, created_at
		FROM rental_checkouts WHERE tenant_id=$1 AND agreement_id=$2`, tenantID, agreementID)
	c, err := scanCheckout(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return rental.Checkout{}, apperr.NotFound("rental_checkout")
	}
	return c, err
}

func (s *Service) ReturnAgreement(ctx context.Context, tenantID, id, actorID string, in rental.ReturnInput) (rental.Return, error) {
	a, err := s.loadAgreement(ctx, tenantID, id)
	if err != nil {
		return rental.Return{}, err
	}
	if !rental.CanTransition(a.Status, rental.StatusReturned) {
		return rental.Return{}, apperr.Conflict(fmt.Sprintf("cannot return from status %s", a.Status))
	}
	if _, err := s.GetReturn(ctx, tenantID, id); err == nil {
		return rental.Return{}, apperr.Conflict("return already exists")
	} else if !isNotFound(err) {
		return rental.Return{}, err
	}
	now := time.Now().UTC()
	returnedAt := now
	if in.ReturnedAt != nil {
		returnedAt = in.ReturnedAt.UTC()
	}
	photos := normalizeKeys(in.PhotoKeys)
	if len(photos) > rental.MaxReturnPhotos {
		return rental.Return{}, apperr.Validation("too many return photos", apperr.FieldIssue{Field: "photoKeys", Issue: "max 8"})
	}
	damageStatus := rental.NormalizeDamageStatus(in.DamageStatus)
	if damageStatus == "" {
		return rental.Return{}, apperr.Validation("damageStatus must be none, minor, or major", apperr.FieldIssue{Field: "damageStatus", Issue: "invalid"})
	}
	checklist := in.Checklist
	if checklist == nil {
		checklist = map[string]any{}
	}
	photoJSON, _ := json.Marshal(photos)
	checkJSON, _ := json.Marshal(checklist)
	ret := rental.Return{
		ID: ids.New("rrt"), TenantID: tenantID, AgreementID: id, ReturnedAt: returnedAt,
		OdoKm: in.OdoKm, FuelLevel: strings.TrimSpace(in.FuelLevel),
		DamageStatus: damageStatus, DamageNotes: strings.TrimSpace(in.DamageNotes),
		PhotoKeys: photos, SignatureKey: strings.TrimSpace(in.SignatureKey), Checklist: checklist,
		Notes: strings.TrimSpace(in.Notes), CreatedBy: actorID, CreatedAt: now,
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return rental.Return{}, err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `
		INSERT INTO rental_returns (
			id, tenant_id, agreement_id, returned_at, odo_km, fuel_level, damage_status, damage_notes,
			photo_keys, signature_key, checklist, notes, created_by, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10,$11::jsonb,$12,$13,$14)`,
		ret.ID, tenantID, id, ret.ReturnedAt, ret.OdoKm, ret.FuelLevel, ret.DamageStatus, ret.DamageNotes,
		string(photoJSON), ret.SignatureKey, string(checkJSON), ret.Notes, actorID, now,
	)
	if err != nil {
		return rental.Return{}, err
	}
	fromStatus := a.Status
	a.Status = rental.StatusReturned
	a.UpdatedAt = now
	_, err = tx.Exec(ctx, `UPDATE rental_agreements SET status=$1, updated_at=$2 WHERE id=$3 AND tenant_id=$4`,
		a.Status, a.UpdatedAt, id, tenantID)
	if err != nil {
		return rental.Return{}, err
	}
	if err := incrementCompletedCountTx(ctx, tx, tenantID, a.CustomerID, fromStatus, a.Status); err != nil {
		return rental.Return{}, err
	}
	_, err = tx.Exec(ctx, `DELETE FROM rental_vehicle_blocks WHERE tenant_id=$1 AND agreement_id=$2`, tenantID, id)
	if err != nil {
		return rental.Return{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return rental.Return{}, err
	}
	s.publish(ctx, eventbus.TypeRentalReturned, tenantID, "rental.return:"+ret.ID, map[string]any{
		"agreementId": a.ID, "vehicleId": a.VehicleID, "returnId": ret.ID, "returnAt": ret.ReturnedAt.Format(time.RFC3339),
	})
	// Best-effort usage recompute after return (R4 drafts; D8 — no Stripe).
	_, _ = s.RecomputeCharges(ctx, tenantID, id)
	return ret, nil
}

func (s *Service) GetReturn(ctx context.Context, tenantID, agreementID string) (rental.Return, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, agreement_id, returned_at, odo_km, fuel_level, damage_status, damage_notes, photo_keys, signature_key, checklist, notes, created_by, created_at
		FROM rental_returns WHERE tenant_id=$1 AND agreement_id=$2`, tenantID, agreementID)
	ret, err := scanReturn(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return rental.Return{}, apperr.NotFound("rental_return")
	}
	return ret, err
}

func (s *Service) ExtendAgreement(ctx context.Context, tenantID, id string, in rental.ExtendInput) (rental.Agreement, error) {
	a, err := s.loadAgreement(ctx, tenantID, id)
	if err != nil {
		return rental.Agreement{}, err
	}
	if a.Status != rental.StatusReserved && a.Status != rental.StatusActive {
		return rental.Agreement{}, apperr.Conflict(fmt.Sprintf("cannot extend from status %s", a.Status))
	}
	if a.StartAt == nil {
		return rental.Agreement{}, apperr.Validation("startAt required to extend")
	}
	end := in.EndAt.UTC()
	if !end.After(*a.StartAt) {
		return rental.Agreement{}, apperr.Validation("endAt must be after startAt")
	}
	if a.EndAt != nil && !end.After(*a.EndAt) {
		return rental.Agreement{}, apperr.Validation("endAt must be after current endAt")
	}
	if strings.TrimSpace(a.VehicleID) == "" {
		return rental.Agreement{}, apperr.Validation("vehicleId required to extend")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return rental.Agreement{}, err
	}
	defer tx.Rollback(ctx)
	if err := s.ensureNoConflictTx(ctx, tx, tenantID, a.VehicleID, *a.StartAt, end, a.ID, ""); err != nil {
		return rental.Agreement{}, err
	}
	a.EndAt = &end
	a.UpdatedAt = time.Now().UTC()
	_, err = tx.Exec(ctx, `UPDATE rental_agreements SET end_at=$1, updated_at=$2 WHERE id=$3 AND tenant_id=$4`,
		a.EndAt, a.UpdatedAt, id, tenantID)
	if err != nil {
		return rental.Agreement{}, err
	}
	kind := rental.BlockReserved
	if a.Status == rental.StatusActive {
		kind = rental.BlockOut
	}
	if err := s.upsertBlockTx(ctx, tx, tenantID, a, kind); err != nil {
		return rental.Agreement{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return rental.Agreement{}, err
	}
	return a, nil
}

func (s *Service) CreateDamageReport(ctx context.Context, tenantID, agreementID, actorID string, in rental.CreateDamageInput) (rental.DamageReport, error) {
	a, err := s.loadAgreement(ctx, tenantID, agreementID)
	if err != nil {
		return rental.DamageReport{}, err
	}
	switch a.Status {
	case rental.StatusDraft, rental.StatusCancelled:
		return rental.DamageReport{}, apperr.Conflict(fmt.Sprintf("cannot report damage on status %s", a.Status))
	}
	checklist := in.Checklist
	if checklist == nil {
		checklist = map[string]any{}
	}
	photos := normalizeKeys(in.PhotoKeys)
	lines := in.CostLines
	if lines == nil {
		lines = []rental.DamageCostLine{}
	}
	var total int64
	for _, line := range lines {
		total += line.AmountCents
	}
	currency := strings.TrimSpace(in.Currency)
	if currency == "" {
		currency = a.Currency
	}
	if currency == "" {
		currency = "MAD"
	}
	now := time.Now().UTC()
	reportedAt := now
	if in.ReportedAt != nil {
		reportedAt = in.ReportedAt.UTC()
	}
	checkJSON, _ := json.Marshal(checklist)
	photoJSON, _ := json.Marshal(photos)
	linesJSON, _ := json.Marshal(lines)
	d := rental.DamageReport{
		ID: ids.New("rdm"), TenantID: tenantID, AgreementID: agreementID,
		Checklist: checklist, PhotoKeys: photos, CostLines: lines, TotalCents: total,
		Currency: currency, Notes: strings.TrimSpace(in.Notes), ReportedAt: reportedAt,
		CreatedBy: actorID, CreatedAt: now,
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO rental_damage_reports (
			id, tenant_id, agreement_id, checklist, photo_keys, cost_lines, total_cents, currency, notes, reported_at, created_by, created_at
		) VALUES ($1,$2,$3,$4::jsonb,$5::jsonb,$6::jsonb,$7,$8,$9,$10,$11,$12)`,
		d.ID, tenantID, agreementID, string(checkJSON), string(photoJSON), string(linesJSON), d.TotalCents, d.Currency, d.Notes, d.ReportedAt, actorID, now,
	)
	if err != nil {
		return rental.DamageReport{}, err
	}
	s.publish(ctx, eventbus.TypeRentalDamageReported, tenantID, "rental.damage:"+d.ID, map[string]any{
		"agreementId": a.ID, "damageReportId": d.ID, "totalCents": d.TotalCents,
	})
	return d, nil
}

func (s *Service) ListDamageReports(ctx context.Context, tenantID, agreementID string) ([]rental.DamageReport, error) {
	if _, err := s.loadAgreement(ctx, tenantID, agreementID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, agreement_id, checklist, photo_keys, cost_lines, total_cents, currency, notes, reported_at, created_by, created_at
		FROM rental_damage_reports WHERE tenant_id=$1 AND agreement_id=$2 ORDER BY reported_at DESC LIMIT 100`,
		tenantID, agreementID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]rental.DamageReport, 0)
	for rows.Next() {
		d, err := scanDamage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) publish(ctx context.Context, typ eventbus.Type, tenantID, idem string, payload map[string]any) {
	if s.Bus == nil {
		return
	}
	_ = s.Bus.Publish(ctx, eventbus.Envelope{
		Type: typ, TenantID: tenantID, OccurredAt: time.Now().UTC(),
		IdempotencyKey: idem, Producer: "rental", Payload: payload,
	})
}

func scanCheckout(row scannable) (rental.Checkout, error) {
	var c rental.Checkout
	var photoRaw, checkRaw []byte
	err := row.Scan(&c.ID, &c.TenantID, &c.AgreementID, &c.CheckedOutAt, &c.OdoKm, &c.FuelLevel,
		&photoRaw, &c.SignatureKey, &checkRaw, &c.Notes, &c.CreatedBy, &c.CreatedAt)
	if err != nil {
		return c, err
	}
	c.PhotoKeys = decodeStringSlice(photoRaw)
	c.Checklist = decodeObject(checkRaw)
	return c, nil
}

func scanReturn(row scannable) (rental.Return, error) {
	var r rental.Return
	var photoRaw, checkRaw []byte
	err := row.Scan(&r.ID, &r.TenantID, &r.AgreementID, &r.ReturnedAt, &r.OdoKm, &r.FuelLevel,
		&r.DamageStatus, &r.DamageNotes, &photoRaw, &r.SignatureKey, &checkRaw, &r.Notes, &r.CreatedBy, &r.CreatedAt)
	if err != nil {
		return r, err
	}
	r.PhotoKeys = decodeStringSlice(photoRaw)
	r.Checklist = decodeObject(checkRaw)
	return r, nil
}

func scanDamage(row scannable) (rental.DamageReport, error) {
	var d rental.DamageReport
	var checkRaw, photoRaw, linesRaw []byte
	err := row.Scan(&d.ID, &d.TenantID, &d.AgreementID, &checkRaw, &photoRaw, &linesRaw,
		&d.TotalCents, &d.Currency, &d.Notes, &d.ReportedAt, &d.CreatedBy, &d.CreatedAt)
	if err != nil {
		return d, err
	}
	d.Checklist = decodeObject(checkRaw)
	d.PhotoKeys = decodeStringSlice(photoRaw)
	_ = json.Unmarshal(linesRaw, &d.CostLines)
	if d.CostLines == nil {
		d.CostLines = []rental.DamageCostLine{}
	}
	return d, nil
}

func normalizeKeys(keys []string) []string {
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k != "" {
			out = append(out, k)
		}
	}
	return out
}

func decodeStringSlice(raw []byte) []string {
	if len(raw) == 0 {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

func decodeObject(raw []byte) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func isNotFound(err error) bool {
	var ae *apperr.Error
	return errors.As(err, &ae) && ae.Code == apperr.CodeNotFound
}

func clamp(limit int) int {
	if limit <= 0 || limit > 200 {
		return 100
	}
	return limit
}
