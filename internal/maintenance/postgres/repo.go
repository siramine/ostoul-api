package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/maintenance"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type Service struct {
	Pool   *pgxpool.Pool
	Mailer maintenance.Mailer
	Log    *slog.Logger
}

func (s *Service) CreateVendor(ctx context.Context, tenantID string, in maintenance.CreateVendorInput) (maintenance.Vendor, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return maintenance.Vendor{}, apperr.Validation("name required")
	}
	now := time.Now().UTC()
	v := maintenance.Vendor{
		ID: ids.New("vnd"), TenantID: tenantID, Name: name,
		Contact: strings.TrimSpace(in.Contact), Phone: strings.TrimSpace(in.Phone),
		Email: strings.TrimSpace(in.Email), Address: strings.TrimSpace(in.Address),
		Notes: strings.TrimSpace(in.Notes), CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO maintenance_vendors (id, tenant_id, name, contact, phone, email, address, notes, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		v.ID, tenantID, v.Name, v.Contact, v.Phone, v.Email, v.Address, v.Notes, now, now)
	if err != nil {
		if unique(err) {
			return maintenance.Vendor{}, apperr.Conflict("vendor name already exists")
		}
		return maintenance.Vendor{}, err
	}
	return v, nil
}

func (s *Service) GetVendor(ctx context.Context, tenantID, id string) (maintenance.Vendor, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, contact, phone, email, address, notes, created_at, updated_at
		FROM maintenance_vendors WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	var v maintenance.Vendor
	err := row.Scan(&v.ID, &v.TenantID, &v.Name, &v.Contact, &v.Phone, &v.Email, &v.Address, &v.Notes, &v.CreatedAt, &v.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return maintenance.Vendor{}, apperr.NotFound("vendor")
	}
	return v, err
}

func (s *Service) ListVendors(ctx context.Context, tenantID string) ([]maintenance.Vendor, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, name, contact, phone, email, address, notes, created_at, updated_at
		FROM maintenance_vendors WHERE tenant_id=$1 ORDER BY name LIMIT 200`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]maintenance.Vendor, 0)
	for rows.Next() {
		var v maintenance.Vendor
		if err := rows.Scan(&v.ID, &v.TenantID, &v.Name, &v.Contact, &v.Phone, &v.Email, &v.Address, &v.Notes, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Service) PatchVendor(ctx context.Context, tenantID, id string, in maintenance.PatchVendorInput) (maintenance.Vendor, error) {
	v, err := s.GetVendor(ctx, tenantID, id)
	if err != nil {
		return maintenance.Vendor{}, err
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" {
			return maintenance.Vendor{}, apperr.Validation("name required")
		}
		v.Name = n
	}
	if in.Contact != nil {
		v.Contact = strings.TrimSpace(*in.Contact)
	}
	if in.Phone != nil {
		v.Phone = strings.TrimSpace(*in.Phone)
	}
	if in.Email != nil {
		v.Email = strings.TrimSpace(*in.Email)
	}
	if in.Address != nil {
		v.Address = strings.TrimSpace(*in.Address)
	}
	if in.Notes != nil {
		v.Notes = strings.TrimSpace(*in.Notes)
	}
	v.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE maintenance_vendors SET name=$3, contact=$4, phone=$5, email=$6, address=$7, notes=$8, updated_at=$9
		WHERE id=$1 AND tenant_id=$2`, id, tenantID, v.Name, v.Contact, v.Phone, v.Email, v.Address, v.Notes, v.UpdatedAt)
	if err != nil {
		if unique(err) {
			return maintenance.Vendor{}, apperr.Conflict("vendor name already exists")
		}
		return maintenance.Vendor{}, err
	}
	return v, nil
}

func (s *Service) DeleteVendor(ctx context.Context, tenantID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM maintenance_vendors WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("vendor")
	}
	return nil
}

func (s *Service) CreateTemplate(ctx context.Context, tenantID string, in maintenance.CreateTemplateInput) (maintenance.Template, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return maintenance.Template{}, apperr.Validation("name required")
	}
	st := strings.TrimSpace(in.ServiceType)
	if st == "" {
		st = "Service"
	}
	pr := strings.TrimSpace(in.Priority)
	if pr == "" {
		pr = "Medium"
	}
	days := in.IntervalDays
	if days <= 0 {
		days = 90
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	vendorID := strings.TrimSpace(in.DefaultVendorID)
	if vendorID != "" {
		if _, err := s.GetVendor(ctx, tenantID, vendorID); err != nil {
			return maintenance.Template{}, err
		}
	}
	now := time.Now().UTC()
	t := maintenance.Template{
		ID: ids.New("mtp"), TenantID: tenantID, Name: name, ServiceType: st, Priority: pr,
		IntervalDays: days, IntervalKm: in.IntervalKm, IntervalHours: in.IntervalHours, DefaultVendorID: vendorID,
		Notes: strings.TrimSpace(in.Notes), Active: active, CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO maintenance_templates (
			id, tenant_id, name, service_type, priority, interval_days, interval_km, interval_hours,
			default_vendor_id, notes, active, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		t.ID, tenantID, t.Name, t.ServiceType, t.Priority, t.IntervalDays, t.IntervalKm, t.IntervalHours,
		t.DefaultVendorID, t.Notes, t.Active, now, now)
	if err != nil {
		return maintenance.Template{}, err
	}
	return t, nil
}

func (s *Service) GetTemplate(ctx context.Context, tenantID, id string) (maintenance.Template, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, service_type, priority, interval_days, interval_km, COALESCE(interval_hours,0),
			default_vendor_id, notes, active, created_at, updated_at
		FROM maintenance_templates WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	var t maintenance.Template
	err := row.Scan(&t.ID, &t.TenantID, &t.Name, &t.ServiceType, &t.Priority, &t.IntervalDays, &t.IntervalKm, &t.IntervalHours,
		&t.DefaultVendorID, &t.Notes, &t.Active, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return maintenance.Template{}, apperr.NotFound("template")
	}
	return t, err
}

func (s *Service) ListTemplates(ctx context.Context, tenantID string) ([]maintenance.Template, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, name, service_type, priority, interval_days, interval_km, COALESCE(interval_hours,0),
			default_vendor_id, notes, active, created_at, updated_at
		FROM maintenance_templates WHERE tenant_id=$1 ORDER BY name LIMIT 200`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]maintenance.Template, 0)
	for rows.Next() {
		var t maintenance.Template
		if err := rows.Scan(&t.ID, &t.TenantID, &t.Name, &t.ServiceType, &t.Priority, &t.IntervalDays, &t.IntervalKm, &t.IntervalHours,
			&t.DefaultVendorID, &t.Notes, &t.Active, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) PatchTemplate(ctx context.Context, tenantID, id string, in maintenance.PatchTemplateInput) (maintenance.Template, error) {
	t, err := s.GetTemplate(ctx, tenantID, id)
	if err != nil {
		return maintenance.Template{}, err
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" {
			return maintenance.Template{}, apperr.Validation("name required")
		}
		t.Name = n
	}
	if in.ServiceType != nil {
		t.ServiceType = strings.TrimSpace(*in.ServiceType)
	}
	if in.Priority != nil {
		t.Priority = strings.TrimSpace(*in.Priority)
	}
	if in.IntervalDays != nil {
		t.IntervalDays = *in.IntervalDays
	}
	if in.IntervalKm != nil {
		t.IntervalKm = *in.IntervalKm
	}
	if in.IntervalHours != nil {
		t.IntervalHours = *in.IntervalHours
	}
	if in.DefaultVendorID != nil {
		vid := strings.TrimSpace(*in.DefaultVendorID)
		if vid != "" {
			if _, err := s.GetVendor(ctx, tenantID, vid); err != nil {
				return maintenance.Template{}, err
			}
		}
		t.DefaultVendorID = vid
	}
	if in.Notes != nil {
		t.Notes = strings.TrimSpace(*in.Notes)
	}
	if in.Active != nil {
		t.Active = *in.Active
	}
	t.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE maintenance_templates SET name=$3, service_type=$4, priority=$5, interval_days=$6, interval_km=$7, interval_hours=$8,
			default_vendor_id=$9, notes=$10, active=$11, updated_at=$12
		WHERE id=$1 AND tenant_id=$2`,
		id, tenantID, t.Name, t.ServiceType, t.Priority, t.IntervalDays, t.IntervalKm, t.IntervalHours,
		t.DefaultVendorID, t.Notes, t.Active, t.UpdatedAt)
	return t, err
}

func (s *Service) DeleteTemplate(ctx context.Context, tenantID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM maintenance_templates WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("template")
	}
	return nil
}

func (s *Service) MaterializeTemplate(ctx context.Context, tenantID, templateID string, in maintenance.MaterializeInput) (maintenance.MaterializedWO, error) {
	t, err := s.GetTemplate(ctx, tenantID, templateID)
	if err != nil {
		return maintenance.MaterializedWO{}, err
	}
	plate := strings.TrimSpace(in.VehiclePlate)
	if plate == "" {
		return maintenance.MaterializedWO{}, apperr.Validation("vehiclePlate required")
	}
	due := strings.TrimSpace(in.Due)
	if due == "" {
		due = time.Now().UTC().AddDate(0, 0, t.IntervalDays).Format("2006-01-02")
	}
	vehicleID := strings.TrimSpace(in.VehicleID)
	engineDue := 0.0
	meterHours := 0.0
	if t.IntervalHours > 0 {
		meterHours = t.IntervalHours
		if in.EngineHours != nil {
			engineDue = *in.EngineHours
		} else if vehicleID != "" {
			if h, ok, err := s.currentEngineHours(ctx, tenantID, vehicleID); err != nil {
				return maintenance.MaterializedWO{}, err
			} else if ok {
				engineDue = h
			}
		}
	}
	woID := ids.New("wo")
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO work_orders (
			id, tenant_id, vehicle, type, priority, due, assignee, status, cost,
			odometer_due, meter_interval_km, engine_hours_due, meter_interval_hours, blocks_dispatch,
			vendor_id, template_id, approval_status, vehicle_id
		) VALUES ($1,$2,$3,$4,$5,$6,$7,'scheduled','',$8,$9,$10,$11,false,$12,$13,$14,$15)`,
		woID, tenantID, plate, t.ServiceType, t.Priority, due, strings.TrimSpace(in.Assignee),
		0.0, t.IntervalKm, engineDue, meterHours, t.DefaultVendorID, t.ID, maintenance.ApprovalDraft, vehicleID)
	if err != nil {
		return maintenance.MaterializedWO{}, err
	}
	return maintenance.MaterializedWO{
		ID: woID, TenantID: tenantID, Vehicle: plate, VehicleID: vehicleID,
		Type: t.ServiceType, Priority: t.Priority, Due: due, Assignee: strings.TrimSpace(in.Assignee),
		Status: "scheduled", VendorID: t.DefaultVendorID, TemplateID: t.ID,
		ApprovalStatus: maintenance.ApprovalDraft, MeterIntervalKm: t.IntervalKm,
		EngineHoursDue: engineDue, MeterIntervalHours: meterHours,
	}, nil
}

func (s *Service) currentEngineHours(ctx context.Context, tenantID, vehicleID string) (float64, bool, error) {
	var h *float64
	err := s.Pool.QueryRow(ctx, `
		SELECT current_hours FROM construction_assets
		WHERE tenant_id=$1 AND vehicle_id=$2`, tenantID, vehicleID).Scan(&h)
	if errors.Is(err, pgx.ErrNoRows) {
		err = s.Pool.QueryRow(ctx, `
			SELECT engine_hours FROM vehicle_current_state
			WHERE tenant_id=$1 AND vehicle_id=$2`, tenantID, vehicleID).Scan(&h)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil
		}
	}
	if err != nil {
		return 0, false, err
	}
	if h == nil {
		return 0, false, nil
	}
	return *h, true, nil
}

func (s *Service) TenantHasMaintenanceDepth(ctx context.Context, tenantID string) (bool, error) {
	var plan string
	err := s.Pool.QueryRow(ctx, `SELECT plan FROM tenants WHERE id=$1`, tenantID).Scan(&plan)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return billing.HasEntitlement(plan, billing.EntitlementMaintenanceDepth), nil
}

func (s *Service) CreateHourSchedule(ctx context.Context, tenantID string, in maintenance.CreateHourScheduleInput) (maintenance.HourSchedule, error) {
	vehicleID := strings.TrimSpace(in.VehicleID)
	templateID := strings.TrimSpace(in.TemplateID)
	if vehicleID == "" {
		return maintenance.HourSchedule{}, apperr.Validation("vehicleId required")
	}
	if templateID == "" {
		return maintenance.HourSchedule{}, apperr.Validation("templateId required")
	}
	t, err := s.GetTemplate(ctx, tenantID, templateID)
	if err != nil {
		return maintenance.HourSchedule{}, err
	}
	if t.IntervalHours <= 0 {
		return maintenance.HourSchedule{}, apperr.Validation("template must have intervalHours > 0")
	}
	var plate string
	err = s.Pool.QueryRow(ctx, `
		SELECT plate FROM vehicles WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`,
		vehicleID, tenantID).Scan(&plate)
	if errors.Is(err, pgx.ErrNoRows) {
		return maintenance.HourSchedule{}, apperr.NotFound("vehicle")
	}
	if err != nil {
		return maintenance.HourSchedule{}, err
	}
	nextDue := 0.0
	if in.NextDueHours != nil {
		nextDue = *in.NextDueHours
	} else if h, ok, err := s.currentEngineHours(ctx, tenantID, vehicleID); err != nil {
		return maintenance.HourSchedule{}, err
	} else if ok {
		nextDue = h + t.IntervalHours
	} else {
		nextDue = t.IntervalHours
	}
	if nextDue < 0 {
		return maintenance.HourSchedule{}, apperr.Validation("nextDueHours must be >= 0")
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	now := time.Now().UTC()
	hs := maintenance.HourSchedule{
		ID: ids.New("mhs"), TenantID: tenantID, VehicleID: vehicleID, TemplateID: templateID,
		NextDueHours: nextDue, Active: active, CreatedAt: now, UpdatedAt: now,
		Plate: plate, TemplateName: t.Name, IntervalHours: t.IntervalHours,
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO maintenance_hour_schedules (
			id, tenant_id, vehicle_id, template_id, next_due_hours, last_service_hours,
			last_work_order_id, active, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,0,'',$6,$7,$7)`,
		hs.ID, tenantID, vehicleID, templateID, nextDue, active, now)
	if err != nil {
		if unique(err) {
			return maintenance.HourSchedule{}, apperr.Conflict("hour schedule already exists for vehicle+template")
		}
		return maintenance.HourSchedule{}, err
	}
	return hs, nil
}

func (s *Service) GetHourSchedule(ctx context.Context, tenantID, id string) (maintenance.HourSchedule, error) {
	row := s.Pool.QueryRow(ctx, hourScheduleSelect+` WHERE s.id=$1 AND s.tenant_id=$2`, id, tenantID)
	hs, err := scanHourSchedule(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return maintenance.HourSchedule{}, apperr.NotFound("hour schedule")
	}
	return hs, err
}

const hourScheduleSelect = `
	SELECT s.id, s.tenant_id, s.vehicle_id, s.template_id, s.next_due_hours, s.last_service_hours,
	       s.last_work_order_id, s.active, s.created_at, s.updated_at,
	       COALESCE(v.plate, ''), COALESCE(t.name, ''), COALESCE(t.interval_hours, 0)
	FROM maintenance_hour_schedules s
	LEFT JOIN vehicles v ON v.id = s.vehicle_id AND v.tenant_id = s.tenant_id
	LEFT JOIN maintenance_templates t ON t.id = s.template_id AND t.tenant_id = s.tenant_id`

func scanHourSchedule(row pgx.Row) (maintenance.HourSchedule, error) {
	var hs maintenance.HourSchedule
	err := row.Scan(
		&hs.ID, &hs.TenantID, &hs.VehicleID, &hs.TemplateID, &hs.NextDueHours, &hs.LastServiceHours,
		&hs.LastWorkOrderID, &hs.Active, &hs.CreatedAt, &hs.UpdatedAt,
		&hs.Plate, &hs.TemplateName, &hs.IntervalHours,
	)
	return hs, err
}

func (s *Service) ListHourSchedules(ctx context.Context, tenantID, vehicleID string) ([]maintenance.HourSchedule, error) {
	q := hourScheduleSelect + ` WHERE s.tenant_id=$1`
	args := []any{tenantID}
	if strings.TrimSpace(vehicleID) != "" {
		q += ` AND s.vehicle_id=$2`
		args = append(args, strings.TrimSpace(vehicleID))
	}
	q += ` ORDER BY s.next_due_hours, s.created_at LIMIT 500`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]maintenance.HourSchedule, 0)
	for rows.Next() {
		hs, err := scanHourSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, hs)
	}
	return out, rows.Err()
}

func (s *Service) PatchHourSchedule(ctx context.Context, tenantID, id string, in maintenance.PatchHourScheduleInput) (maintenance.HourSchedule, error) {
	hs, err := s.GetHourSchedule(ctx, tenantID, id)
	if err != nil {
		return maintenance.HourSchedule{}, err
	}
	if in.NextDueHours != nil {
		if *in.NextDueHours < 0 {
			return maintenance.HourSchedule{}, apperr.Validation("nextDueHours must be >= 0")
		}
		hs.NextDueHours = *in.NextDueHours
	}
	if in.Active != nil {
		hs.Active = *in.Active
	}
	hs.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE maintenance_hour_schedules
		SET next_due_hours=$3, active=$4, updated_at=$5
		WHERE id=$1 AND tenant_id=$2`,
		id, tenantID, hs.NextDueHours, hs.Active, hs.UpdatedAt)
	if err != nil {
		return maintenance.HourSchedule{}, err
	}
	return s.GetHourSchedule(ctx, tenantID, id)
}

func (s *Service) DeleteHourSchedule(ctx context.Context, tenantID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM maintenance_hour_schedules WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("hour schedule")
	}
	return nil
}

// EvaluateHourThresholds materializes one WO per due schedule (idempotent while open WO exists).
func (s *Service) EvaluateHourThresholds(ctx context.Context, tenantID, vehicleID string, hours float64) ([]maintenance.HourThresholdResult, error) {
	if hours < 0 || vehicleID == "" {
		return nil, nil
	}
	ok, err := s.TenantHasMaintenanceDepth(ctx, tenantID)
	if err != nil || !ok {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT s.id, s.template_id, s.next_due_hours, COALESCE(t.interval_hours, 0), COALESCE(v.plate, '')
		FROM maintenance_hour_schedules s
		JOIN maintenance_templates t ON t.id = s.template_id AND t.tenant_id = s.tenant_id AND t.active = true
		LEFT JOIN vehicles v ON v.id = s.vehicle_id AND v.tenant_id = s.tenant_id
		WHERE s.tenant_id=$1 AND s.vehicle_id=$2 AND s.active = true
		  AND t.interval_hours > 0 AND s.next_due_hours <= $3
		ORDER BY s.next_due_hours
		LIMIT 20`, tenantID, vehicleID, hours)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type dueRow struct {
		id, templateID, plate string
		nextDue, interval     float64
	}
	var dues []dueRow
	for rows.Next() {
		var d dueRow
		if err := rows.Scan(&d.id, &d.templateID, &d.nextDue, &d.interval, &d.plate); err != nil {
			return nil, err
		}
		dues = append(dues, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]maintenance.HourThresholdResult, 0)
	for _, d := range dues {
		if d.plate == "" {
			continue
		}
		var open int
		err := s.Pool.QueryRow(ctx, `
			SELECT count(*) FROM work_orders
			WHERE tenant_id=$1 AND template_id=$2 AND vehicle_id=$3
			  AND status NOT IN ('completed','cancelled')
			  AND deleted_at IS NULL`,
			tenantID, d.templateID, vehicleID).Scan(&open)
		if err != nil {
			return out, err
		}
		if open > 0 {
			continue
		}
		dueHours := d.nextDue
		if dueHours <= 0 {
			dueHours = hours
		}
		wo, err := s.MaterializeTemplate(ctx, tenantID, d.templateID, maintenance.MaterializeInput{
			VehiclePlate: d.plate,
			VehicleID:    vehicleID,
			Due:          time.Now().UTC().Format("2006-01-02"),
			EngineHours:  &dueHours,
		})
		if err != nil {
			return out, err
		}
		// Advance next due from threshold (not live hours) so one overdue cycle produces one WO.
		next := maintenance.AdvanceNextDueHours(dueHours, d.interval, hours)
		now := time.Now().UTC()
		_, err = s.Pool.Exec(ctx, `
			UPDATE maintenance_hour_schedules
			SET last_service_hours=$3, next_due_hours=$4, last_work_order_id=$5, updated_at=$6
			WHERE id=$1 AND tenant_id=$2`,
			d.id, tenantID, hours, next, wo.ID, now)
		if err != nil {
			return out, err
		}
		out = append(out, maintenance.HourThresholdResult{
			ScheduleID: d.id, WorkOrderID: wo.ID, TemplateID: d.templateID,
			VehicleID: vehicleID, DueHours: dueHours, Hours: hours, WorkOrder: wo,
		})
	}
	return out, nil
}

func (s *Service) requireWO(ctx context.Context, tenantID, id string) error {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT 1 FROM work_orders WHERE id=$1 AND tenant_id=$2`, id, tenantID).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("work order")
	}
	return err
}

func (s *Service) ListLines(ctx context.Context, tenantID, workOrderID string) ([]maintenance.Line, error) {
	if err := s.requireWO(ctx, tenantID, workOrderID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, work_order_id, kind, description, quantity, unit_cost, currency, created_at
		FROM work_order_lines WHERE tenant_id=$1 AND work_order_id=$2 ORDER BY created_at`, tenantID, workOrderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]maintenance.Line, 0)
	for rows.Next() {
		var l maintenance.Line
		if err := rows.Scan(&l.ID, &l.TenantID, &l.WorkOrderID, &l.Kind, &l.Description, &l.Quantity, &l.UnitCost, &l.Currency, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) AddLine(ctx context.Context, tenantID, workOrderID string, in maintenance.CreateLineInput) (maintenance.Line, error) {
	if err := s.requireWO(ctx, tenantID, workOrderID); err != nil {
		return maintenance.Line{}, err
	}
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		kind = maintenance.LineParts
	}
	if kind != maintenance.LineParts && kind != maintenance.LineLabour {
		return maintenance.Line{}, apperr.Validation("kind must be parts or labour")
	}
	qty := in.Quantity
	if qty <= 0 {
		qty = 1
	}
	cur := strings.TrimSpace(in.Currency)
	if cur == "" {
		cur = "MAD"
	}
	now := time.Now().UTC()
	l := maintenance.Line{
		ID: ids.New("wol"), TenantID: tenantID, WorkOrderID: workOrderID, Kind: kind,
		Description: strings.TrimSpace(in.Description), Quantity: qty, UnitCost: in.UnitCost,
		Currency: cur, CreatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO work_order_lines (id, tenant_id, work_order_id, kind, description, quantity, unit_cost, currency, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		l.ID, tenantID, workOrderID, l.Kind, l.Description, l.Quantity, l.UnitCost, l.Currency, now)
	if err != nil {
		return maintenance.Line{}, err
	}
	_ = s.rollupCost(ctx, tenantID, workOrderID)
	return l, nil
}

func (s *Service) DeleteLine(ctx context.Context, tenantID, workOrderID, lineID string) error {
	tag, err := s.Pool.Exec(ctx, `
		DELETE FROM work_order_lines WHERE id=$1 AND tenant_id=$2 AND work_order_id=$3`, lineID, tenantID, workOrderID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("line")
	}
	_ = s.rollupCost(ctx, tenantID, workOrderID)
	return nil
}

func (s *Service) rollupCost(ctx context.Context, tenantID, workOrderID string) error {
	var total float64
	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(quantity * unit_cost), 0) FROM work_order_lines
		WHERE tenant_id=$1 AND work_order_id=$2`, tenantID, workOrderID).Scan(&total)
	cost := fmt.Sprintf("%.2f", total)
	_, err := s.Pool.Exec(ctx, `UPDATE work_orders SET cost=$3 WHERE id=$1 AND tenant_id=$2`, workOrderID, tenantID, cost)
	return err
}

func (s *Service) GetWorkOrderDepth(ctx context.Context, tenantID, workOrderID string) (maintenance.WorkOrderDepth, error) {
	var d maintenance.WorkOrderDepth
	err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(vendor_id,''), COALESCE(template_id,''), COALESCE(approval_status,''),
			COALESCE(vehicle_id,''), COALESCE(invoice_storage_key,''), COALESCE(invoice_name,'')
		FROM work_orders WHERE id=$1 AND tenant_id=$2`, workOrderID, tenantID).
		Scan(&d.VendorID, &d.TemplateID, &d.ApprovalStatus, &d.VehicleID, &d.InvoiceStorageKey, &d.InvoiceName)
	if errors.Is(err, pgx.ErrNoRows) {
		return maintenance.WorkOrderDepth{}, apperr.NotFound("work order")
	}
	return d, err
}

func (s *Service) SetWorkOrderVendor(ctx context.Context, tenantID, workOrderID, vendorID string) error {
	if err := s.requireWO(ctx, tenantID, workOrderID); err != nil {
		return err
	}
	vendorID = strings.TrimSpace(vendorID)
	if vendorID != "" {
		if _, err := s.GetVendor(ctx, tenantID, vendorID); err != nil {
			return err
		}
	}
	_, err := s.Pool.Exec(ctx, `UPDATE work_orders SET vendor_id=$3 WHERE id=$1 AND tenant_id=$2`, workOrderID, tenantID, vendorID)
	return err
}

func (s *Service) SubmitApproval(ctx context.Context, tenantID, workOrderID string) (maintenance.WorkOrderDepth, error) {
	return s.setApproval(ctx, tenantID, workOrderID, maintenance.ApprovalPending)
}

func (s *Service) Approve(ctx context.Context, tenantID, workOrderID string) (maintenance.WorkOrderDepth, error) {
	return s.setApproval(ctx, tenantID, workOrderID, maintenance.ApprovalApproved)
}

func (s *Service) Reject(ctx context.Context, tenantID, workOrderID string) (maintenance.WorkOrderDepth, error) {
	return s.setApproval(ctx, tenantID, workOrderID, maintenance.ApprovalRejected)
}

func (s *Service) setApproval(ctx context.Context, tenantID, workOrderID, status string) (maintenance.WorkOrderDepth, error) {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE work_orders SET approval_status=$3 WHERE id=$1 AND tenant_id=$2`, workOrderID, tenantID, status)
	if err != nil {
		return maintenance.WorkOrderDepth{}, err
	}
	if tag.RowsAffected() == 0 {
		return maintenance.WorkOrderDepth{}, apperr.NotFound("work order")
	}
	return s.GetWorkOrderDepth(ctx, tenantID, workOrderID)
}

func (s *Service) ListAttachments(ctx context.Context, tenantID, workOrderID string) ([]maintenance.Attachment, error) {
	if err := s.requireWO(ctx, tenantID, workOrderID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, work_order_id, storage_key, original_name, mime_type, size_bytes, kind, created_at
		FROM work_order_attachments WHERE tenant_id=$1 AND work_order_id=$2 ORDER BY created_at`, tenantID, workOrderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]maintenance.Attachment, 0)
	for rows.Next() {
		var a maintenance.Attachment
		if err := rows.Scan(&a.ID, &a.TenantID, &a.WorkOrderID, &a.StorageKey, &a.OriginalName, &a.MimeType, &a.SizeBytes, &a.Kind, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.DownloadURL = "/api/v1/maintenance/work-orders/" + workOrderID + "/attachments/" + a.ID
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) AddAttachment(ctx context.Context, tenantID, workOrderID string, in maintenance.CreateAttachmentInput) (maintenance.Attachment, error) {
	if err := s.requireWO(ctx, tenantID, workOrderID); err != nil {
		return maintenance.Attachment{}, err
	}
	key := strings.TrimSpace(in.StorageKey)
	if key == "" {
		return maintenance.Attachment{}, apperr.Validation("storageKey required")
	}
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		kind = "invoice"
	}
	now := time.Now().UTC()
	a := maintenance.Attachment{
		ID: ids.New("woa"), TenantID: tenantID, WorkOrderID: workOrderID, StorageKey: key,
		OriginalName: strings.TrimSpace(in.OriginalName), MimeType: strings.TrimSpace(in.MimeType),
		SizeBytes: in.SizeBytes, Kind: kind, CreatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO work_order_attachments (
			id, tenant_id, work_order_id, storage_key, original_name, mime_type, size_bytes, kind, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		a.ID, tenantID, workOrderID, a.StorageKey, a.OriginalName, a.MimeType, a.SizeBytes, a.Kind, now)
	if err != nil {
		return maintenance.Attachment{}, err
	}
	if kind == "invoice" {
		_, _ = s.Pool.Exec(ctx, `
			UPDATE work_orders SET invoice_storage_key=$3, invoice_name=$4 WHERE id=$1 AND tenant_id=$2`,
			workOrderID, tenantID, key, a.OriginalName)
	}
	a.DownloadURL = "/api/v1/maintenance/work-orders/" + workOrderID + "/attachments/" + a.ID
	return a, nil
}

func (s *Service) CreateDocType(ctx context.Context, tenantID string, in maintenance.CreateDocTypeInput) (maintenance.DocType, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return maintenance.DocType{}, apperr.Validation("name required")
	}
	et := strings.TrimSpace(in.EntityType)
	if et == "" {
		et = "vehicle"
	}
	now := time.Now().UTC()
	d := maintenance.DocType{
		ID: ids.New("cdt"), TenantID: tenantID, Name: name, EntityType: et,
		Required: in.Required, Notes: strings.TrimSpace(in.Notes), CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO compliance_doc_types (id, tenant_id, name, entity_type, required, notes, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		d.ID, tenantID, d.Name, d.EntityType, d.Required, d.Notes, now, now)
	if err != nil {
		if unique(err) {
			return maintenance.DocType{}, apperr.Conflict("doc type name already exists")
		}
		return maintenance.DocType{}, err
	}
	return d, nil
}

func (s *Service) ListDocTypes(ctx context.Context, tenantID string) ([]maintenance.DocType, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, name, entity_type, required, notes, created_at, updated_at
		FROM compliance_doc_types WHERE tenant_id=$1 ORDER BY name LIMIT 200`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]maintenance.DocType, 0)
	for rows.Next() {
		var d maintenance.DocType
		if err := rows.Scan(&d.ID, &d.TenantID, &d.Name, &d.EntityType, &d.Required, &d.Notes, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) PatchDocType(ctx context.Context, tenantID, id string, in maintenance.PatchDocTypeInput) (maintenance.DocType, error) {
	var d maintenance.DocType
	err := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, entity_type, required, notes, created_at, updated_at
		FROM compliance_doc_types WHERE id=$1 AND tenant_id=$2`, id, tenantID).
		Scan(&d.ID, &d.TenantID, &d.Name, &d.EntityType, &d.Required, &d.Notes, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return maintenance.DocType{}, apperr.NotFound("doc type")
	}
	if err != nil {
		return maintenance.DocType{}, err
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" {
			return maintenance.DocType{}, apperr.Validation("name required")
		}
		d.Name = n
	}
	if in.EntityType != nil {
		d.EntityType = strings.TrimSpace(*in.EntityType)
	}
	if in.Required != nil {
		d.Required = *in.Required
	}
	if in.Notes != nil {
		d.Notes = strings.TrimSpace(*in.Notes)
	}
	d.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE compliance_doc_types SET name=$3, entity_type=$4, required=$5, notes=$6, updated_at=$7
		WHERE id=$1 AND tenant_id=$2`, id, tenantID, d.Name, d.EntityType, d.Required, d.Notes, d.UpdatedAt)
	return d, err
}

func (s *Service) DeleteDocType(ctx context.Context, tenantID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM compliance_doc_types WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("doc type")
	}
	return nil
}

func (s *Service) VerifyComplianceDoc(ctx context.Context, tenantID, docID, actorID, status string) error {
	status = strings.TrimSpace(status)
	if status != maintenance.VerifyVerified && status != maintenance.VerifyRejected && status != maintenance.VerifyUnverified {
		return apperr.Validation("verificationStatus must be verified, rejected, or unverified")
	}
	var verifiedAt *time.Time
	if status == maintenance.VerifyVerified || status == maintenance.VerifyRejected {
		t := time.Now().UTC()
		verifiedAt = &t
	}
	tag, err := s.Pool.Exec(ctx, `
		UPDATE compliance_docs SET verification_status=$3, verified_at=$4, verified_by=$5
		WHERE id=$1 AND tenant_id=$2`, docID, tenantID, status, verifiedAt, actorID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("compliance document")
	}
	return nil
}

func (s *Service) GetReminderSettings(ctx context.Context, tenantID string) (maintenance.ReminderSettings, error) {
	var r maintenance.ReminderSettings
	err := s.Pool.QueryRow(ctx, `
		SELECT tenant_id, days_before, recipients, active, last_run_at, updated_at
		FROM maintenance_reminder_settings WHERE tenant_id=$1`, tenantID).
		Scan(&r.TenantID, &r.DaysBefore, &r.Recipients, &r.Active, &r.LastRunAt, &r.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return maintenance.ReminderSettings{
			TenantID: tenantID, DaysBefore: 7, Recipients: []string{}, Active: true, UpdatedAt: time.Now().UTC(),
		}, nil
	}
	if r.Recipients == nil {
		r.Recipients = []string{}
	}
	return r, err
}

func (s *Service) PatchReminderSettings(ctx context.Context, tenantID string, in maintenance.PatchReminderInput) (maintenance.ReminderSettings, error) {
	cur, err := s.GetReminderSettings(ctx, tenantID)
	if err != nil {
		return maintenance.ReminderSettings{}, err
	}
	if in.DaysBefore != nil {
		if *in.DaysBefore < 0 || *in.DaysBefore > 365 {
			return maintenance.ReminderSettings{}, apperr.Validation("daysBefore must be 0-365")
		}
		cur.DaysBefore = *in.DaysBefore
	}
	if in.Recipients != nil {
		cur.Recipients = *in.Recipients
	}
	if in.Active != nil {
		cur.Active = *in.Active
	}
	cur.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO maintenance_reminder_settings (tenant_id, days_before, recipients, active, last_run_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (tenant_id) DO UPDATE SET
			days_before=EXCLUDED.days_before, recipients=EXCLUDED.recipients,
			active=EXCLUDED.active, updated_at=EXCLUDED.updated_at`,
		tenantID, cur.DaysBefore, cur.Recipients, cur.Active, cur.LastRunAt, cur.UpdatedAt)
	return cur, err
}

func (s *Service) RunDueReminders(ctx context.Context) (int, error) {
	if s.Mailer == nil {
		return 0, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT tenant_id, days_before, recipients FROM maintenance_reminder_settings
		WHERE active=TRUE AND cardinality(recipients) > 0`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	sent := 0
	for rows.Next() {
		var tid string
		var days int
		var recipients []string
		if err := rows.Scan(&tid, &days, &recipients); err != nil {
			return sent, err
		}
		deadline := time.Now().UTC().AddDate(0, 0, days).Format("2006-01-02")
		woRows, err := s.Pool.Query(ctx, `
			SELECT id, vehicle, type, due FROM work_orders
			WHERE tenant_id=$1 AND status NOT IN ('done','cancelled','closed')
			  AND due <> '' AND due <= $2
			ORDER BY due LIMIT 50`, tid, deadline)
		if err != nil {
			continue
		}
		var body strings.Builder
		body.WriteString("Maintenance due soon:\n")
		n := 0
		for woRows.Next() {
			var id, vehicle, typ, due string
			if err := woRows.Scan(&id, &vehicle, &typ, &due); err != nil {
				continue
			}
			fmt.Fprintf(&body, "- %s %s (%s) due %s\n", id, typ, vehicle, due)
			n++
		}
		woRows.Close()
		if n == 0 {
			continue
		}
		for _, to := range recipients {
			to = strings.TrimSpace(to)
			if to == "" {
				continue
			}
			if err := s.Mailer.SendEmail(ctx, to, "Ostoul maintenance reminders", body.String()); err != nil {
				if s.Log != nil {
					s.Log.Warn("maintenance reminder email failed", "to", to, "err", err)
				}
				continue
			}
			sent++
		}
		now := time.Now().UTC()
		_, _ = s.Pool.Exec(ctx, `UPDATE maintenance_reminder_settings SET last_run_at=$2 WHERE tenant_id=$1`, tid, now)
	}
	return sent, rows.Err()
}

func unique(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "duplicate"))
}
