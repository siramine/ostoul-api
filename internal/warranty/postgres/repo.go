package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/internal/warranty"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type Service struct {
	Pool    *pgxpool.Pool
	Devices devices.Service
}

func (s *Service) CreateWarranty(ctx context.Context, tenantID string, in warranty.CreateWarrantyInput) (warranty.Warranty, error) {
	deviceID := strings.TrimSpace(in.DeviceID)
	if deviceID == "" {
		return warranty.Warranty{}, apperr.Validation("deviceId required", apperr.FieldIssue{Field: "deviceId", Issue: "required"})
	}
	if in.StartsAt.IsZero() || in.EndsAt.IsZero() {
		return warranty.Warranty{}, apperr.Validation("startsAt and endsAt required")
	}
	if !in.EndsAt.After(in.StartsAt) {
		return warranty.Warranty{}, apperr.Validation("endsAt must be after startsAt")
	}
	if err := s.requireDevice(ctx, tenantID, deviceID); err != nil {
		return warranty.Warranty{}, err
	}
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = warranty.StatusActive
	}
	now := time.Now().UTC()
	w := warranty.Warranty{
		ID: ids.New("war"), TenantID: tenantID, DeviceID: deviceID,
		StartsAt: in.StartsAt.UTC(), EndsAt: in.EndsAt.UTC(),
		Provider: strings.TrimSpace(in.Provider), Terms: strings.TrimSpace(in.Terms),
		Status: status, CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO device_warranties (id, tenant_id, device_id, starts_at, ends_at, provider, terms, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		w.ID, tenantID, deviceID, w.StartsAt, w.EndsAt, w.Provider, w.Terms, w.Status, now, now,
	)
	return w, err
}

func (s *Service) GetWarranty(ctx context.Context, tenantID, id string) (warranty.Warranty, error) {
	return s.loadWarranty(ctx, tenantID, id)
}

func (s *Service) ListWarranties(ctx context.Context, tenantID string, f warranty.ListFilter) ([]warranty.Warranty, error) {
	limit := clamp(f.Limit)
	q := `SELECT id, tenant_id, device_id, starts_at, ends_at, provider, terms, status, created_at, updated_at
		FROM device_warranties WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if f.DeviceID != "" {
		q += fmt.Sprintf(` AND device_id=$%d`, n)
		args = append(args, f.DeviceID)
		n++
	}
	if f.Status != "" {
		q += fmt.Sprintf(` AND status=$%d`, n)
		args = append(args, f.Status)
		n++
	}
	q += fmt.Sprintf(` ORDER BY ends_at DESC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]warranty.Warranty, 0)
	for rows.Next() {
		var w warranty.Warranty
		if err := rows.Scan(&w.ID, &w.TenantID, &w.DeviceID, &w.StartsAt, &w.EndsAt, &w.Provider, &w.Terms, &w.Status, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Service) PatchWarranty(ctx context.Context, tenantID, id string, in warranty.PatchWarrantyInput) (warranty.Warranty, error) {
	w, err := s.loadWarranty(ctx, tenantID, id)
	if err != nil {
		return warranty.Warranty{}, err
	}
	if in.StartsAt != nil {
		w.StartsAt = in.StartsAt.UTC()
	}
	if in.EndsAt != nil {
		w.EndsAt = in.EndsAt.UTC()
	}
	if in.Provider != nil {
		w.Provider = strings.TrimSpace(*in.Provider)
	}
	if in.Terms != nil {
		w.Terms = strings.TrimSpace(*in.Terms)
	}
	if in.Status != nil {
		w.Status = strings.TrimSpace(*in.Status)
	}
	w.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE device_warranties SET starts_at=$1, ends_at=$2, provider=$3, terms=$4, status=$5, updated_at=$6
		WHERE id=$7 AND tenant_id=$8`,
		w.StartsAt, w.EndsAt, w.Provider, w.Terms, w.Status, w.UpdatedAt, id, tenantID,
	)
	return w, err
}

func (s *Service) CreateRMA(ctx context.Context, tenantID, actorID string, in warranty.CreateRMAInput) (warranty.Case, error) {
	deviceID := strings.TrimSpace(in.DeviceID)
	if deviceID == "" {
		return warranty.Case{}, apperr.Validation("deviceId required", apperr.FieldIssue{Field: "deviceId", Issue: "required"})
	}
	if err := s.requireDevice(ctx, tenantID, deviceID); err != nil {
		return warranty.Case{}, err
	}
	warrantyID := strings.TrimSpace(in.WarrantyID)
	if warrantyID != "" {
		if _, err := s.loadWarranty(ctx, tenantID, warrantyID); err != nil {
			return warranty.Case{}, err
		}
	}
	currency := strings.TrimSpace(in.Currency)
	if currency == "" {
		currency = "MAD"
	}
	now := time.Now().UTC()
	c := warranty.Case{
		ID: ids.New("rma"), TenantID: tenantID, WarrantyID: warrantyID, DeviceID: deviceID,
		Status: warranty.RMAOpen, Reason: strings.TrimSpace(in.Reason), CostCents: in.CostCents,
		Currency: currency, Notes: strings.TrimSpace(in.Notes), OpenedBy: actorID,
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO rma_cases (
			id, tenant_id, warranty_id, device_id, status, reason, cost_cents, currency, notes, opened_by, created_at, updated_at
		) VALUES ($1,$2,NULLIF($3,''),$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		c.ID, tenantID, warrantyID, deviceID, c.Status, c.Reason, c.CostCents, c.Currency, c.Notes, actorID, now, now,
	)
	return c, err
}

func (s *Service) GetRMA(ctx context.Context, tenantID, id string) (warranty.Case, error) {
	return s.loadRMA(ctx, tenantID, id)
}

func (s *Service) ListRMA(ctx context.Context, tenantID string, f warranty.ListFilter) ([]warranty.Case, error) {
	limit := clamp(f.Limit)
	q := `SELECT id, tenant_id, COALESCE(warranty_id,''), device_id, status, reason, cost_cents, currency,
		COALESCE(replacement_device_id,''), notes, opened_by, created_at, updated_at
		FROM rma_cases WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if f.DeviceID != "" {
		q += fmt.Sprintf(` AND device_id=$%d`, n)
		args = append(args, f.DeviceID)
		n++
	}
	if f.Status != "" {
		q += fmt.Sprintf(` AND status=$%d`, n)
		args = append(args, f.Status)
		n++
	}
	q += fmt.Sprintf(` ORDER BY created_at DESC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]warranty.Case, 0)
	for rows.Next() {
		c, err := scanRMA(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) PatchRMA(ctx context.Context, tenantID, id string, in warranty.PatchRMAInput) (warranty.Case, error) {
	c, err := s.loadRMA(ctx, tenantID, id)
	if err != nil {
		return warranty.Case{}, err
	}
	if c.Status == warranty.RMAClosed || c.Status == warranty.RMARejected {
		return warranty.Case{}, apperr.Validation("closed/rejected RMA cannot be patched")
	}
	if in.Reason != nil {
		c.Reason = strings.TrimSpace(*in.Reason)
	}
	if in.CostCents != nil {
		c.CostCents = *in.CostCents
	}
	if in.Currency != nil {
		c.Currency = strings.TrimSpace(*in.Currency)
	}
	if in.Notes != nil {
		c.Notes = strings.TrimSpace(*in.Notes)
	}
	if in.Status != nil {
		c.Status = strings.TrimSpace(*in.Status)
	}
	c.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE rma_cases SET reason=$1, cost_cents=$2, currency=$3, notes=$4, status=$5, updated_at=$6
		WHERE id=$7 AND tenant_id=$8`,
		c.Reason, c.CostCents, c.Currency, c.Notes, c.Status, c.UpdatedAt, id, tenantID,
	)
	return c, err
}

func (s *Service) ApproveRMA(ctx context.Context, tenantID, id string) (warranty.Case, error) {
	return s.setRMAStatus(ctx, tenantID, id, warranty.RMAApproved, []string{warranty.RMAOpen, warranty.RMAReceived})
}

func (s *Service) RejectRMA(ctx context.Context, tenantID, id string) (warranty.Case, error) {
	return s.setRMAStatus(ctx, tenantID, id, warranty.RMARejected, []string{warranty.RMAOpen, warranty.RMAApproved})
}

func (s *Service) CloseRMA(ctx context.Context, tenantID, id string) (warranty.Case, error) {
	return s.setRMAStatus(ctx, tenantID, id, warranty.RMAClosed, []string{
		warranty.RMAOpen, warranty.RMAApproved, warranty.RMAShipped, warranty.RMAReceived, warranty.RMAReplaced,
	})
}

func (s *Service) ReplaceRMA(ctx context.Context, tenantID, id, actorID string, in warranty.ReplaceInput) (warranty.Case, error) {
	c, err := s.loadRMA(ctx, tenantID, id)
	if err != nil {
		return warranty.Case{}, err
	}
	if c.Status == warranty.RMAClosed || c.Status == warranty.RMARejected || c.Status == warranty.RMAReplaced {
		return warranty.Case{}, apperr.Validation(fmt.Sprintf("cannot replace from status %s", c.Status))
	}
	repl := strings.TrimSpace(in.ReplacementDeviceID)
	if repl == "" {
		return warranty.Case{}, apperr.Validation("replacementDeviceId required", apperr.FieldIssue{Field: "replacementDeviceId", Issue: "required"})
	}
	if repl == c.DeviceID {
		return warranty.Case{}, apperr.Validation("replacementDeviceId must differ from failed device")
	}
	if err := s.requireDevice(ctx, tenantID, repl); err != nil {
		return warranty.Case{}, err
	}
	var vehicleID string
	if s.Devices != nil {
		failed, err := s.Devices.Get(ctx, tenantID, c.DeviceID)
		if err != nil {
			return warranty.Case{}, err
		}
		vehicleID = failed.VehicleID
		if vehicleID != "" {
			if _, err := s.Devices.Unassign(ctx, tenantID, c.DeviceID, actorID, "rma.replace"); err != nil {
				return warranty.Case{}, err
			}
			if _, err := s.Devices.Assign(ctx, tenantID, repl, vehicleID, actorID, "rma.replace"); err != nil {
				return warranty.Case{}, err
			}
		}
	}
	c.Status = warranty.RMAReplaced
	c.ReplacementDeviceID = repl
	c.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE rma_cases SET status=$1, replacement_device_id=$2, updated_at=$3
		WHERE id=$4 AND tenant_id=$5`,
		c.Status, repl, c.UpdatedAt, id, tenantID,
	)
	_ = vehicleID
	return c, err
}

func (s *Service) setRMAStatus(ctx context.Context, tenantID, id, next string, from []string) (warranty.Case, error) {
	c, err := s.loadRMA(ctx, tenantID, id)
	if err != nil {
		return warranty.Case{}, err
	}
	ok := false
	for _, f := range from {
		if c.Status == f {
			ok = true
			break
		}
	}
	if !ok {
		return warranty.Case{}, apperr.Validation(fmt.Sprintf("cannot transition from %s to %s", c.Status, next))
	}
	c.Status = next
	c.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `UPDATE rma_cases SET status=$1, updated_at=$2 WHERE id=$3 AND tenant_id=$4`, c.Status, c.UpdatedAt, id, tenantID)
	return c, err
}

func (s *Service) loadWarranty(ctx context.Context, tenantID, id string) (warranty.Warranty, error) {
	var w warranty.Warranty
	err := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, device_id, starts_at, ends_at, provider, terms, status, created_at, updated_at
		FROM device_warranties WHERE id=$1 AND tenant_id=$2`, id, tenantID,
	).Scan(&w.ID, &w.TenantID, &w.DeviceID, &w.StartsAt, &w.EndsAt, &w.Provider, &w.Terms, &w.Status, &w.CreatedAt, &w.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return warranty.Warranty{}, apperr.NotFound("warranty")
	}
	return w, err
}

func (s *Service) loadRMA(ctx context.Context, tenantID, id string) (warranty.Case, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, COALESCE(warranty_id,''), device_id, status, reason, cost_cents, currency,
		COALESCE(replacement_device_id,''), notes, opened_by, created_at, updated_at
		FROM rma_cases WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	c, err := scanRMA(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return warranty.Case{}, apperr.NotFound("rma")
	}
	return c, err
}

type scannable interface{ Scan(dest ...any) error }

func scanRMA(row scannable) (warranty.Case, error) {
	var c warranty.Case
	err := row.Scan(&c.ID, &c.TenantID, &c.WarrantyID, &c.DeviceID, &c.Status, &c.Reason, &c.CostCents, &c.Currency,
		&c.ReplacementDeviceID, &c.Notes, &c.OpenedBy, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func (s *Service) requireDevice(ctx context.Context, tenantID, id string) error {
	if s.Devices != nil {
		_, err := s.Devices.Get(ctx, tenantID, id)
		return err
	}
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT 1 FROM devices WHERE id=$1 AND tenant_id=$2`, id, tenantID).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("device")
	}
	return err
}

func clamp(limit int) int {
	if limit <= 0 || limit > 200 {
		return 100
	}
	return limit
}
