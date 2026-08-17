package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/alerts"
	alertspg "github.com/ostoul/ostoul-api/internal/alerts/postgres"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/rental"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// Alerts is optional; when set, DeclareStolen creates rental_stolen alerts.
func (s *Service) withAlerts() *alertspg.AlertRepo {
	return s.Alerts
}

func (s *Service) DeclareStolen(ctx context.Context, tenantID, agreementID, actorID string, in rental.DeclareStolenInput) (rental.StolenCase, error) {
	a, err := s.loadAgreement(ctx, tenantID, agreementID)
	if err != nil {
		return rental.StolenCase{}, err
	}
	if !rental.CanTransition(a.Status, rental.StatusStolen) {
		return rental.StolenCase{}, apperr.Conflict(fmt.Sprintf("cannot declare stolen from status %s", a.Status))
	}
	if strings.TrimSpace(a.VehicleID) == "" {
		return rental.StolenCase{}, apperr.Validation("vehicleId required to declare stolen")
	}

	now := time.Now().UTC()
	c := rental.StolenCase{
		ID: ids.New("rsc"), TenantID: tenantID, AgreementID: agreementID,
		VehicleID: a.VehicleID, CustomerID: a.CustomerID, Status: rental.StolenStatusOpen,
		Notes: strings.TrimSpace(in.Notes), PoliceRef: strings.TrimSpace(in.PoliceRef),
		DeclaredBy: actorID, DeclaredAt: now, CreatedAt: now, UpdatedAt: now,
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return rental.StolenCase{}, err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		INSERT INTO rental_stolen_cases (
			id, tenant_id, agreement_id, vehicle_id, customer_id, status, notes, police_ref,
			declared_by, declared_at, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		c.ID, tenantID, agreementID, c.VehicleID, c.CustomerID, c.Status, c.Notes, c.PoliceRef,
		c.DeclaredBy, c.DeclaredAt, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return rental.StolenCase{}, apperr.Conflict("open stolen case already exists for agreement")
		}
		return rental.StolenCase{}, err
	}
	_, err = tx.Exec(ctx, `
		UPDATE rental_agreements SET status=$1, updated_at=$2 WHERE id=$3 AND tenant_id=$4 AND status=$5`,
		rental.StatusStolen, now, agreementID, tenantID, a.Status)
	if err != nil {
		return rental.StolenCase{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return rental.StolenCase{}, err
	}

	if alertsRepo := s.withAlerts(); alertsRepo != nil {
		al, aerr := alertsRepo.Create(ctx, alerts.Alert{
			TenantID:  tenantID,
			Severity:  alerts.SeverityCritical,
			Type:      "rental_stolen",
			VehicleID: c.VehicleID,
			Status:    alerts.StatusActive,
			CreatedAt: now,
		})
		if aerr == nil {
			c.AlertID = al.ID
			_, _ = s.Pool.Exec(ctx, `
				UPDATE rental_stolen_cases SET alert_id=$1, updated_at=$2 WHERE id=$3 AND tenant_id=$4`,
				al.ID, now, c.ID, tenantID)
			s.publish(ctx, eventbus.TypeAlertCreated, tenantID, "rental_stolen:"+c.ID+":"+al.ID, map[string]any{
				"alertId": al.ID, "type": "rental_stolen", "vehicleId": c.VehicleID,
				"agreementId": agreementID, "caseId": c.ID, "customerId": c.CustomerID,
			})
		}
	}

	s.publish(ctx, eventbus.TypeRentalStolenDeclared, tenantID, "rental.stolen:"+c.ID, map[string]any{
		"caseId": c.ID, "agreementId": agreementID, "vehicleId": c.VehicleID, "customerId": c.CustomerID,
		"requestImmobilize": in.RequestImmobilize,
	})
	return c, nil
}

func (s *Service) ResolveStolen(ctx context.Context, tenantID, caseID, actorID string, in rental.ResolveStolenInput) (rental.StolenCase, error) {
	c, err := s.GetStolenCase(ctx, tenantID, caseID)
	if err != nil {
		return rental.StolenCase{}, err
	}
	if c.Status != rental.StolenStatusOpen {
		return rental.StolenCase{}, apperr.Conflict("stolen case is already resolved")
	}
	resolution := strings.TrimSpace(in.Resolution)
	if resolution == "" {
		resolution = rental.StolenResolutionOther
	}
	switch resolution {
	case rental.StolenResolutionRecovered, rental.StolenResolutionWrittenOff, rental.StolenResolutionOther:
	default:
		return rental.StolenCase{}, apperr.Validation("invalid resolution", apperr.FieldIssue{Field: "resolution", Issue: "invalid"})
	}
	nextStatus := strings.TrimSpace(in.AgreementStatus)
	if nextStatus == "" {
		nextStatus = rental.StatusClosed
	}
	if nextStatus != rental.StatusClosed && nextStatus != rental.StatusActive {
		return rental.StolenCase{}, apperr.Validation("agreementStatus must be closed or active")
	}
	if !rental.CanTransition(rental.StatusStolen, nextStatus) {
		return rental.StolenCase{}, apperr.Conflict(fmt.Sprintf("cannot transition agreement to %s", nextStatus))
	}

	now := time.Now().UTC()
	notes := strings.TrimSpace(in.Notes)
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return rental.StolenCase{}, err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
		UPDATE rental_stolen_cases SET
			status=$3, resolved_by=$4, resolution=$5,
			notes=CASE WHEN $6<>'' THEN $6 ELSE notes END,
			resolved_at=$7, updated_at=$7
		WHERE id=$1 AND tenant_id=$2 AND status=$8`,
		caseID, tenantID, rental.StolenStatusResolved, actorID, resolution, notes, now, rental.StolenStatusOpen)
	if err != nil {
		return rental.StolenCase{}, err
	}
	if tag.RowsAffected() == 0 {
		return rental.StolenCase{}, apperr.Conflict("stolen case is already resolved")
	}
	_, err = tx.Exec(ctx, `
		UPDATE rental_agreements SET status=$1, updated_at=$2
		WHERE id=$3 AND tenant_id=$4 AND status=$5`,
		nextStatus, now, c.AgreementID, tenantID, rental.StatusStolen)
	if err != nil {
		return rental.StolenCase{}, err
	}
	if err := incrementCompletedCountTx(ctx, tx, tenantID, c.CustomerID, rental.StatusStolen, nextStatus); err != nil {
		return rental.StolenCase{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return rental.StolenCase{}, err
	}
	return s.GetStolenCase(ctx, tenantID, caseID)
}

func (s *Service) GetStolenCase(ctx context.Context, tenantID, caseID string) (rental.StolenCase, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, agreement_id, vehicle_id, customer_id, status, notes, police_ref,
			immobilize_request_id, alert_id, declared_by, resolved_by, resolution,
			declared_at, resolved_at, created_at, updated_at
		FROM rental_stolen_cases WHERE id=$1 AND tenant_id=$2`, caseID, tenantID)
	c, err := scanStolen(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return rental.StolenCase{}, apperr.NotFound("rental_stolen_case")
	}
	return c, err
}

func (s *Service) ListStolenCases(ctx context.Context, tenantID string, f rental.StolenListFilter) ([]rental.StolenCase, error) {
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	q := `
		SELECT id, tenant_id, agreement_id, vehicle_id, customer_id, status, notes, police_ref,
			immobilize_request_id, alert_id, declared_by, resolved_by, resolution,
			declared_at, resolved_at, created_at, updated_at
		FROM rental_stolen_cases WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if v := strings.TrimSpace(f.Status); v != "" {
		q += fmt.Sprintf(" AND status=$%d", n)
		args = append(args, v)
		n++
	}
	if v := strings.TrimSpace(f.AgreementID); v != "" {
		q += fmt.Sprintf(" AND agreement_id=$%d", n)
		args = append(args, v)
		n++
	}
	q += fmt.Sprintf(" ORDER BY declared_at DESC LIMIT $%d", n)
	args = append(args, limit)

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]rental.StolenCase, 0)
	for rows.Next() {
		c, err := scanStolen(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) LinkStolenImmobilizeRequest(ctx context.Context, tenantID, caseID, immobilizeRequestID string) (rental.StolenCase, error) {
	immobilizeRequestID = strings.TrimSpace(immobilizeRequestID)
	if immobilizeRequestID == "" {
		return rental.StolenCase{}, apperr.Validation("immobilizeRequestId required")
	}
	now := time.Now().UTC()
	tag, err := s.Pool.Exec(ctx, `
		UPDATE rental_stolen_cases SET immobilize_request_id=$3, updated_at=$4
		WHERE id=$1 AND tenant_id=$2 AND status=$5`,
		caseID, tenantID, immobilizeRequestID, now, rental.StolenStatusOpen)
	if err != nil {
		return rental.StolenCase{}, err
	}
	if tag.RowsAffected() == 0 {
		return rental.StolenCase{}, apperr.NotFound("rental_stolen_case")
	}
	return s.GetStolenCase(ctx, tenantID, caseID)
}

func scanStolen(row scannable) (rental.StolenCase, error) {
	var c rental.StolenCase
	err := row.Scan(
		&c.ID, &c.TenantID, &c.AgreementID, &c.VehicleID, &c.CustomerID, &c.Status,
		&c.Notes, &c.PoliceRef, &c.ImmobilizeRequestID, &c.AlertID,
		&c.DeclaredBy, &c.ResolvedBy, &c.Resolution,
		&c.DeclaredAt, &c.ResolvedAt, &c.CreatedAt, &c.UpdatedAt,
	)
	return c, err
}

func isUniqueViolation(err error) bool {
	type coder interface{ SQLState() string }
	var c coder
	if errors.As(err, &c) {
		return c.SQLState() == "23505"
	}
	msg := err.Error()
	return strings.Contains(msg, "23505") || strings.Contains(msg, "duplicate key")
}
