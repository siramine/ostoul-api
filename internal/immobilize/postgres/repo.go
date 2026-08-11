package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/immobilize"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// Service persists immobilize requests and applies safety policy.
type Service struct {
	Pool *pgxpool.Pool
	Bus  eventbus.Bus
}

func (s *Service) CreateRequest(ctx context.Context, tenantID, actorUserID string, in immobilize.CreateRequestInput) (immobilize.Request, error) {
	vehicleID := strings.TrimSpace(in.VehicleID)
	if vehicleID == "" {
		return immobilize.Request{}, apperr.Validation("vehicleId required", apperr.FieldIssue{Field: "vehicleId", Issue: "required"})
	}
	reason := immobilize.NormalizeReason(in.Reason)
	if reason == "" {
		return immobilize.Request{}, apperr.Validation("reason required", apperr.FieldIssue{Field: "reason", Issue: "required"})
	}
	if err := s.ensureVehicle(ctx, tenantID, vehicleID); err != nil {
		return immobilize.Request{}, err
	}
	snap, err := s.safetySnapshot(ctx, tenantID, vehicleID)
	if err != nil {
		return immobilize.Request{}, err
	}
	if err := immobilize.CheckDeviceCapability(snap.DeviceCapable); err != nil {
		return immobilize.Request{}, err
	}
	if err := immobilize.CheckSpeedGate(snap.SpeedKmh); err != nil {
		return immobilize.Request{}, err
	}

	now := time.Now().UTC()
	speed := snap.SpeedKmh
	req := immobilize.Request{
		ID:                ids.New("imr"),
		TenantID:          tenantID,
		VehicleID:         vehicleID,
		AgreementID:       strings.TrimSpace(in.AgreementID),
		Reason:            reason,
		Status:            immobilize.StatusPendingApproval,
		RequesterUserID:   actorUserID,
		SpeedKmhAtRequest: &speed,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO immobilize_requests (
			id, tenant_id, vehicle_id, agreement_id, reason, status, requester_user_id,
			speed_kmh_at_request, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		req.ID, req.TenantID, req.VehicleID, req.AgreementID, req.Reason, req.Status, req.RequesterUserID,
		req.SpeedKmhAtRequest, req.CreatedAt, req.UpdatedAt)
	if err != nil {
		return immobilize.Request{}, err
	}
	s.publish(ctx, eventbus.TypeImmobilizeRequested, tenantID, "immobilize.requested:"+req.ID, map[string]any{
		"requestId": req.ID, "vehicleId": req.VehicleID, "agreementId": req.AgreementID, "reason": req.Reason,
		"requesterUserId": actorUserID,
	})
	return req, nil
}

func (s *Service) GetRequest(ctx context.Context, tenantID, id string) (immobilize.Request, error) {
	return s.get(ctx, tenantID, id)
}

func (s *Service) ListRequests(ctx context.Context, tenantID string, f immobilize.ListFilter) ([]immobilize.Request, error) {
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	q := `
		SELECT id, tenant_id, vehicle_id, agreement_id, reason, status,
			requester_user_id, approver_user_id, rejector_user_id, restorer_user_id,
			speed_kmh_at_request, speed_kmh_at_approve, command_id, command_stubbed,
			failure_reason, rejected_reason, created_at, updated_at,
			approved_at, rejected_at, acked_at, restored_at
		FROM immobilize_requests WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if v := strings.TrimSpace(f.VehicleID); v != "" {
		q += fmt.Sprintf(" AND vehicle_id=$%d", n)
		args = append(args, v)
		n++
	}
	if v := strings.TrimSpace(f.AgreementID); v != "" {
		q += fmt.Sprintf(" AND agreement_id=$%d", n)
		args = append(args, v)
		n++
	}
	if v := strings.TrimSpace(f.Status); v != "" {
		q += fmt.Sprintf(" AND status=$%d", n)
		args = append(args, v)
		n++
	}
	q += fmt.Sprintf(" ORDER BY created_at DESC LIMIT $%d", n)
	args = append(args, limit)

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []immobilize.Request
	for rows.Next() {
		item, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Service) Approve(ctx context.Context, tenantID, id, actorUserID string) (immobilize.Request, error) {
	req, err := s.get(ctx, tenantID, id)
	if err != nil {
		return immobilize.Request{}, err
	}
	if !immobilize.CanApprove(req.Status) {
		return immobilize.Request{}, apperr.Conflict(fmt.Sprintf("cannot approve from status %s", req.Status))
	}
	policy, err := s.GetPolicy(ctx, tenantID)
	if err != nil {
		return immobilize.Request{}, err
	}
	if policy.TwoPersonRequired && actorUserID != "" && actorUserID == req.RequesterUserID {
		ae := apperr.Conflict("approver must differ from requester")
		ae.Meta = map[string]string{"reason": immobilize.ReasonTwoPersonRequired}
		return immobilize.Request{}, ae
	}
	snap, err := s.safetySnapshot(ctx, tenantID, req.VehicleID)
	if err != nil {
		return immobilize.Request{}, err
	}
	if err := immobilize.CheckDeviceCapability(snap.DeviceCapable); err != nil {
		return immobilize.Request{}, err
	}
	if err := immobilize.CheckSpeedGate(snap.SpeedKmh); err != nil {
		return immobilize.Request{}, err
	}

	now := time.Now().UTC()
	speed := snap.SpeedKmh
	tag, err := s.Pool.Exec(ctx, `
		UPDATE immobilize_requests SET
			status=$3, approver_user_id=$4, speed_kmh_at_approve=$5,
			approved_at=$6, updated_at=$6
		WHERE id=$1 AND tenant_id=$2 AND status=$7`,
		id, tenantID, immobilize.StatusApproved, actorUserID, speed, now, immobilize.StatusPendingApproval)
	if err != nil {
		return immobilize.Request{}, err
	}
	if tag.RowsAffected() == 0 {
		return immobilize.Request{}, apperr.Conflict("request is no longer pending approval")
	}
	s.publish(ctx, eventbus.TypeImmobilizeApproved, tenantID, "immobilize.approved:"+id, map[string]any{
		"requestId": id, "vehicleId": req.VehicleID, "approverUserId": actorUserID,
	})
	return s.get(ctx, tenantID, id)
}

func (s *Service) Reject(ctx context.Context, tenantID, id, actorUserID string, in immobilize.RejectInput) (immobilize.Request, error) {
	req, err := s.get(ctx, tenantID, id)
	if err != nil {
		return immobilize.Request{}, err
	}
	if !immobilize.CanReject(req.Status) {
		return immobilize.Request{}, apperr.Conflict(fmt.Sprintf("cannot reject from status %s", req.Status))
	}
	now := time.Now().UTC()
	reason := immobilize.NormalizeReason(in.Reason)
	tag, err := s.Pool.Exec(ctx, `
		UPDATE immobilize_requests SET
			status=$3, rejector_user_id=$4, rejected_reason=$5,
			rejected_at=$6, updated_at=$6
		WHERE id=$1 AND tenant_id=$2 AND status=$7`,
		id, tenantID, immobilize.StatusRejected, actorUserID, reason, now, immobilize.StatusPendingApproval)
	if err != nil {
		return immobilize.Request{}, err
	}
	if tag.RowsAffected() == 0 {
		return immobilize.Request{}, apperr.Conflict("request is no longer pending approval")
	}
	_ = req
	return s.get(ctx, tenantID, id)
}

func (s *Service) Restore(ctx context.Context, tenantID, id, actorUserID string) (immobilize.Request, error) {
	req, err := s.get(ctx, tenantID, id)
	if err != nil {
		return immobilize.Request{}, err
	}
	if !immobilize.CanRestore(req.Status) {
		return immobilize.Request{}, apperr.Conflict(fmt.Sprintf("cannot restore from status %s", req.Status))
	}
	now := time.Now().UTC()
	tag, err := s.Pool.Exec(ctx, `
		UPDATE immobilize_requests SET
			status=$3, restorer_user_id=$4, failure_reason='', updated_at=$5
		WHERE id=$1 AND tenant_id=$2 AND status=ANY($6::text[])`,
		id, tenantID, immobilize.StatusRestorePending, actorUserID, now,
		[]string{immobilize.StatusApproved, immobilize.StatusAcked, immobilize.StatusFailed})
	if err != nil {
		return immobilize.Request{}, err
	}
	if tag.RowsAffected() == 0 {
		return immobilize.Request{}, apperr.Conflict("request cannot be restored")
	}
	s.publish(ctx, eventbus.TypeImmobilizeRestoreRequested, tenantID, "immobilize.restore_requested:"+id, map[string]any{
		"requestId": id, "vehicleId": req.VehicleID, "restorerUserId": actorUserID,
	})
	return s.get(ctx, tenantID, id)
}

func (s *Service) GetPolicy(ctx context.Context, tenantID string) (immobilize.TenantPolicy, error) {
	var p immobilize.TenantPolicy
	err := s.Pool.QueryRow(ctx, `
		SELECT tenant_id, two_person_required, school_allowed, updated_at
		FROM immobilize_tenant_policy WHERE tenant_id=$1`, tenantID).Scan(
		&p.TenantID, &p.TwoPersonRequired, &p.SchoolAllowed, &p.UpdatedAt)
	if err == pgx.ErrNoRows {
		return immobilize.TenantPolicy{
			TenantID: tenantID, TwoPersonRequired: false, SchoolAllowed: false, UpdatedAt: time.Now().UTC(),
		}, nil
	}
	if err != nil {
		return immobilize.TenantPolicy{}, err
	}
	return p, nil
}

func (s *Service) PatchPolicy(ctx context.Context, tenantID string, twoPerson *bool, schoolAllowed *bool) (immobilize.TenantPolicy, error) {
	cur, err := s.GetPolicy(ctx, tenantID)
	if err != nil {
		return immobilize.TenantPolicy{}, err
	}
	if twoPerson != nil {
		cur.TwoPersonRequired = *twoPerson
	}
	if schoolAllowed != nil {
		cur.SchoolAllowed = *schoolAllowed
	}
	now := time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO immobilize_tenant_policy (tenant_id, two_person_required, school_allowed, updated_at)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (tenant_id) DO UPDATE SET
			two_person_required=EXCLUDED.two_person_required,
			school_allowed=EXCLUDED.school_allowed,
			updated_at=EXCLUDED.updated_at`,
		tenantID, cur.TwoPersonRequired, cur.SchoolAllowed, now)
	if err != nil {
		return immobilize.TenantPolicy{}, err
	}
	cur.TenantID = tenantID
	cur.UpdatedAt = now
	return cur, nil
}

// DeviceIDForVehicle returns the preferred Ostoul device id for command dispatch.
func (s *Service) DeviceIDForVehicle(ctx context.Context, tenantID, vehicleID string) (string, error) {
	snap, err := s.safetySnapshot(ctx, tenantID, vehicleID)
	if err != nil {
		return "", err
	}
	if snap.DeviceID == "" {
		return "", apperr.Conflict("no device assigned to vehicle")
	}
	return snap.DeviceID, nil
}

// MarkAcked records a successful live engineStop command (R5).
func (s *Service) MarkAcked(ctx context.Context, tenantID, id, commandID string) (immobilize.Request, error) {
	now := time.Now().UTC()
	if commandID == "" {
		commandID = ids.New("imcmd")
	}
	tag, err := s.Pool.Exec(ctx, `
		UPDATE immobilize_requests SET
			status=$3, command_id=$4, command_stubbed=FALSE, failure_reason='',
			acked_at=$5, updated_at=$5
		WHERE id=$1 AND tenant_id=$2 AND status=$6`,
		id, tenantID, immobilize.StatusAcked, commandID, now, immobilize.StatusApproved)
	if err != nil {
		return immobilize.Request{}, err
	}
	if tag.RowsAffected() == 0 {
		return immobilize.Request{}, nil // already processed or missing
	}
	req, err := s.get(ctx, tenantID, id)
	if err != nil {
		return immobilize.Request{}, err
	}
	s.publish(ctx, eventbus.TypeImmobilizeAcked, tenantID, "immobilize.acked:"+id, map[string]any{
		"requestId": id, "vehicleId": req.VehicleID, "commandId": commandID, "stubbed": false,
	})
	return req, nil
}

// MarkFailed records a live command timeout / Traccar failure (R5).
func (s *Service) MarkFailed(ctx context.Context, tenantID, id, failureReason, commandID string) (immobilize.Request, error) {
	now := time.Now().UTC()
	reason := immobilize.NormalizeReason(failureReason)
	if reason == "" {
		reason = "command_failed"
	}
	tag, err := s.Pool.Exec(ctx, `
		UPDATE immobilize_requests SET
			status=$3, command_id=CASE WHEN $4<>'' THEN $4 ELSE command_id END,
			command_stubbed=FALSE, failure_reason=$5, updated_at=$6
		WHERE id=$1 AND tenant_id=$2 AND status=ANY($7::text[])`,
		id, tenantID, immobilize.StatusFailed, commandID, reason, now,
		[]string{immobilize.StatusApproved, immobilize.StatusRestorePending})
	if err != nil {
		return immobilize.Request{}, err
	}
	if tag.RowsAffected() == 0 {
		return immobilize.Request{}, nil
	}
	req, err := s.get(ctx, tenantID, id)
	if err != nil {
		return immobilize.Request{}, err
	}
	s.publish(ctx, eventbus.TypeImmobilizeFailed, tenantID, "immobilize.failed:"+id+":"+now.Format(time.RFC3339Nano), map[string]any{
		"requestId": id, "vehicleId": req.VehicleID, "error": reason, "commandId": commandID,
	})
	return req, nil
}

// MarkRestored records a successful live engineResume command (R5).
func (s *Service) MarkRestored(ctx context.Context, tenantID, id, commandID string) (immobilize.Request, error) {
	now := time.Now().UTC()
	if commandID == "" {
		commandID = ids.New("imcmd")
	}
	tag, err := s.Pool.Exec(ctx, `
		UPDATE immobilize_requests SET
			status=$3, command_id=$4, command_stubbed=FALSE, failure_reason='',
			restored_at=$5, updated_at=$5
		WHERE id=$1 AND tenant_id=$2 AND status=$6`,
		id, tenantID, immobilize.StatusRestored, commandID, now, immobilize.StatusRestorePending)
	if err != nil {
		return immobilize.Request{}, err
	}
	if tag.RowsAffected() == 0 {
		return immobilize.Request{}, nil
	}
	req, err := s.get(ctx, tenantID, id)
	if err != nil {
		return immobilize.Request{}, err
	}
	s.publish(ctx, eventbus.TypeImmobilizeRestored, tenantID, "immobilize.restored:"+id, map[string]any{
		"requestId": id, "vehicleId": req.VehicleID, "commandId": commandID, "restorerUserId": req.RestorerUserID,
	})
	return req, nil
}

// MarkAckedStub is retained for tests; prefer MarkAcked for live R5 path.
func (s *Service) MarkAckedStub(ctx context.Context, tenantID, id, commandID string) (immobilize.Request, error) {
	return s.MarkAcked(ctx, tenantID, id, commandID)
}

func (s *Service) ensureVehicle(ctx context.Context, tenantID, vehicleID string) error {
	var id string
	err := s.Pool.QueryRow(ctx, `SELECT id FROM vehicles WHERE id=$1 AND tenant_id=$2`, vehicleID, tenantID).Scan(&id)
	if err == pgx.ErrNoRows {
		return apperr.NotFound("vehicle")
	}
	return err
}

func (s *Service) safetySnapshot(ctx context.Context, tenantID, vehicleID string) (immobilize.SafetySnapshot, error) {
	var snap immobilize.SafetySnapshot
	var speed float64
	var ignition *bool
	err := s.Pool.QueryRow(ctx, `
		SELECT speed_kmh, ignition FROM vehicle_current_state
		WHERE tenant_id=$1 AND vehicle_id=$2`, tenantID, vehicleID).Scan(&speed, &ignition)
	if err == nil {
		snap.HasState = true
		snap.SpeedKmh = speed
		snap.Ignition = ignition
	} else if err != pgx.ErrNoRows {
		return snap, err
	}

	var deviceID, model string
	err = s.Pool.QueryRow(ctx, `
		SELECT id, COALESCE(model,'') FROM devices
		WHERE tenant_id=$1 AND vehicle_id=$2 AND deleted_at IS NULL
		ORDER BY last_message_at DESC NULLS LAST, id DESC
		LIMIT 1`, tenantID, vehicleID).Scan(&deviceID, &model)
	if err == pgx.ErrNoRows {
		return snap, nil
	}
	if err != nil {
		return snap, err
	}
	snap.DeviceID = deviceID
	snap.DeviceModel = model
	if model == "" {
		return snap, nil
	}
	var capable bool
	err = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(cap_immobilize,false) FROM device_models
		WHERE tenant_id=$1 AND name=$2
		LIMIT 1`, tenantID, model).Scan(&capable)
	if err == pgx.ErrNoRows {
		return snap, nil
	}
	if err != nil {
		return snap, err
	}
	snap.DeviceCapable = capable
	return snap, nil
}

func (s *Service) get(ctx context.Context, tenantID, id string) (immobilize.Request, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, vehicle_id, agreement_id, reason, status,
			requester_user_id, approver_user_id, rejector_user_id, restorer_user_id,
			speed_kmh_at_request, speed_kmh_at_approve, command_id, command_stubbed,
			failure_reason, rejected_reason, created_at, updated_at,
			approved_at, rejected_at, acked_at, restored_at
		FROM immobilize_requests WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	req, err := scanRequest(row)
	if err == pgx.ErrNoRows {
		return immobilize.Request{}, apperr.NotFound("immobilize_request")
	}
	return req, err
}

func (s *Service) publish(ctx context.Context, typ eventbus.Type, tenantID, idem string, payload map[string]any) {
	if s.Bus == nil {
		return
	}
	_ = s.Bus.Publish(ctx, eventbus.Envelope{
		Type: typ, TenantID: tenantID, OccurredAt: time.Now().UTC(),
		IdempotencyKey: idem, Producer: "immobilize", Payload: payload,
	})
}

type scannable interface {
	Scan(dest ...any) error
}

func scanRequest(row scannable) (immobilize.Request, error) {
	var r immobilize.Request
	err := row.Scan(
		&r.ID, &r.TenantID, &r.VehicleID, &r.AgreementID, &r.Reason, &r.Status,
		&r.RequesterUserID, &r.ApproverUserID, &r.RejectorUserID, &r.RestorerUserID,
		&r.SpeedKmhAtRequest, &r.SpeedKmhAtApprove, &r.CommandID, &r.CommandStubbed,
		&r.FailureReason, &r.RejectedReason, &r.CreatedAt, &r.UpdatedAt,
		&r.ApprovedAt, &r.RejectedAt, &r.AckedAt, &r.RestoredAt,
	)
	return r, err
}
