package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/onboarding"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// Service stores onboarding checklist progress and evaluates blocked steps.
type Service struct{ Pool *pgxpool.Pool }

func (s *Service) Get(ctx context.Context, tenantID string) (onboarding.State, error) {
	st, err := s.loadOrInit(ctx, tenantID)
	if err != nil {
		return onboarding.State{}, err
	}
	return s.enrich(ctx, st)
}

func (s *Service) Complete(ctx context.Context, tenantID, stepID string) (onboarding.State, error) {
	if !knownStep(stepID) {
		return onboarding.State{}, apperr.Validation("unknown step", apperr.FieldIssue{Field: "stepId", Issue: "unknown"})
	}
	st, err := s.loadOrInit(ctx, tenantID)
	if err != nil {
		return onboarding.State{}, err
	}
	now := time.Now().UTC()
	cur := st.Steps[stepID]
	cur.Status = onboarding.StepComplete
	cur.CompletedAt = &now
	cur.DismissedAt = nil
	cur.BlockedReason = ""
	st.Steps[stepID] = cur
	if err := s.save(ctx, st); err != nil {
		return onboarding.State{}, err
	}
	return s.enrich(ctx, st)
}

func (s *Service) Dismiss(ctx context.Context, tenantID, stepID string) (onboarding.State, error) {
	def := stepDef(stepID)
	if def == nil {
		return onboarding.State{}, apperr.Validation("unknown step", apperr.FieldIssue{Field: "stepId", Issue: "unknown"})
	}
	if !def.Optional {
		return onboarding.State{}, apperr.Validation("step is required", apperr.FieldIssue{Field: "stepId", Issue: "not optional"})
	}
	st, err := s.loadOrInit(ctx, tenantID)
	if err != nil {
		return onboarding.State{}, err
	}
	now := time.Now().UTC()
	cur := st.Steps[stepID]
	cur.Status = onboarding.StepDismissed
	cur.DismissedAt = &now
	st.Steps[stepID] = cur
	if err := s.save(ctx, st); err != nil {
		return onboarding.State{}, err
	}
	return s.enrich(ctx, st)
}

func (s *Service) loadOrInit(ctx context.Context, tenantID string) (onboarding.State, error) {
	var raw []byte
	var version int
	var updated time.Time
	err := s.Pool.QueryRow(ctx, `
		SELECT version, steps, updated_at FROM onboarding_states WHERE tenant_id=$1`, tenantID).
		Scan(&version, &raw, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		st := onboarding.State{
			TenantID:  tenantID,
			Version:   onboarding.ChecklistVersion,
			Steps:     map[string]onboarding.StepState{},
			UpdatedAt: time.Now().UTC(),
		}
		for _, d := range onboarding.DefaultSteps() {
			st.Steps[d.ID] = onboarding.StepState{Status: onboarding.StepPending}
		}
		if err := s.save(ctx, st); err != nil {
			return onboarding.State{}, err
		}
		return st, nil
	}
	if err != nil {
		return onboarding.State{}, err
	}
	steps := map[string]onboarding.StepState{}
	_ = json.Unmarshal(raw, &steps)
	if steps == nil {
		steps = map[string]onboarding.StepState{}
	}
	for _, d := range onboarding.DefaultSteps() {
		if _, ok := steps[d.ID]; !ok {
			steps[d.ID] = onboarding.StepState{Status: onboarding.StepPending}
		}
	}
	return onboarding.State{TenantID: tenantID, Version: version, Steps: steps, UpdatedAt: updated}, nil
}

func (s *Service) save(ctx context.Context, st onboarding.State) error {
	raw, err := json.Marshal(st.Steps)
	if err != nil {
		return err
	}
	st.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO onboarding_states (tenant_id, version, steps, updated_at)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (tenant_id) DO UPDATE SET version=EXCLUDED.version, steps=EXCLUDED.steps, updated_at=EXCLUDED.updated_at`,
		st.TenantID, st.Version, raw, st.UpdatedAt)
	return err
}

func (s *Service) enrich(ctx context.Context, st onboarding.State) (onboarding.State, error) {
	defs := onboarding.DefaultSteps()
	st.Definitions = defs
	st.TotalCount = len(defs)

	var vehicleCount, driverCount, deviceCount, assignedCount, liveCount, ruleCount, siteCount, fenceCount, userCount, reportCount int
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM vehicles WHERE tenant_id=$1`, st.TenantID).Scan(&vehicleCount)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM drivers WHERE tenant_id=$1`, st.TenantID).Scan(&driverCount)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM devices WHERE tenant_id=$1`, st.TenantID).Scan(&deviceCount)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM devices WHERE tenant_id=$1 AND COALESCE(vehicle_id,'')<>''`, st.TenantID).Scan(&assignedCount)
	_ = s.Pool.QueryRow(ctx, `
		SELECT count(*) FROM vehicle_current_state
		WHERE tenant_id=$1 AND last_position_at > now() - interval '15 minutes'`, st.TenantID).Scan(&liveCount)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM alert_rules WHERE tenant_id=$1`, st.TenantID).Scan(&ruleCount)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM sites WHERE tenant_id=$1`, st.TenantID).Scan(&siteCount)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM geofences WHERE tenant_id=$1`, st.TenantID).Scan(&fenceCount)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM tenant_memberships WHERE tenant_id=$1`, st.TenantID).Scan(&userCount)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM report_schedules WHERE tenant_id=$1 AND active`, st.TenantID).Scan(&reportCount)

	auto := map[string]bool{
		"org_profile":       true, // tenant exists
		"add_vehicles":      vehicleCount > 0,
		"add_drivers":       driverCount > 0,
		"register_devices":  deviceCount > 0,
		"assign_devices":    assignedCount > 0,
		"verify_positions":  liveCount > 0,
		"alert_rules":       ruleCount > 0,
		"sites_geofences":   siteCount > 0 || fenceCount > 0,
		"invite_users":      userCount > 1,
		"configure_reports": reportCount > 0,
	}

	completed := 0
	for _, d := range defs {
		cur := st.Steps[d.ID]
		if cur.Status == onboarding.StepComplete || cur.Status == onboarding.StepDismissed {
			completed++
			continue
		}
		if auto[d.ID] {
			now := time.Now().UTC()
			cur.Status = onboarding.StepComplete
			cur.CompletedAt = &now
			cur.BlockedReason = ""
			st.Steps[d.ID] = cur
			completed++
			continue
		}
		switch d.ID {
		case "verify_positions":
			if assignedCount == 0 {
				cur.Status = onboarding.StepBlocked
				cur.BlockedReason = "Assign at least one device to a vehicle first"
			} else {
				cur.Status = onboarding.StepPending
				cur.BlockedReason = "Waiting for a GPS fix in the last 15 minutes"
			}
			st.Steps[d.ID] = cur
		case "go_live":
			requiredOK := vehicleCount > 0 && deviceCount > 0 && assignedCount > 0 && liveCount > 0
			if requiredOK {
				cur.Status = onboarding.StepPending
				cur.BlockedReason = ""
			} else {
				cur.Status = onboarding.StepBlocked
				cur.BlockedReason = "Complete vehicles, devices, assignment, and live positions first"
			}
			st.Steps[d.ID] = cur
		default:
			if cur.Status == "" {
				cur.Status = onboarding.StepPending
			}
			st.Steps[d.ID] = cur
		}
	}
	// Recompute completed including go_live manual
	completed = 0
	for _, d := range defs {
		cur := st.Steps[d.ID]
		if cur.Status == onboarding.StepComplete || cur.Status == onboarding.StepDismissed {
			completed++
		}
	}
	st.CompletedCount = completed
	st.Ready = completed >= st.TotalCount
	_ = s.save(ctx, st)
	return st, nil
}

func knownStep(id string) bool { return stepDef(id) != nil }

func stepDef(id string) *onboarding.StepDef {
	for _, d := range onboarding.DefaultSteps() {
		if d.ID == id {
			return &d
		}
	}
	return nil
}
