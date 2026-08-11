package immobilize

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/pkg/apperr"
)

const (
	StatusPendingApproval = "pending_approval"
	StatusApproved        = "approved"
	StatusRejected        = "rejected"
	StatusAcked           = "acked"
	StatusFailed          = "failed"
	StatusRestorePending  = "restore_pending"
	StatusRestored        = "restored"
)

// Traccar command types for live immobilize / restore (R5).
const (
	CommandEngineStop   = "engineStop"
	CommandEngineResume = "engineResume"
)

const ReasonUnsafeToImmobilize = "unsafe_to_immobilize"
const ReasonDeviceNotCapable = "device_not_capable"
const ReasonTwoPersonRequired = "two_person_required"

// Request is a safety-gated immobilize workflow record.
type Request struct {
	ID                string     `json:"id"`
	TenantID          string     `json:"tenantId"`
	VehicleID         string     `json:"vehicleId"`
	AgreementID       string     `json:"agreementId,omitempty"`
	Reason            string     `json:"reason"`
	Status            string     `json:"status"`
	RequesterUserID   string     `json:"requesterUserId,omitempty"`
	ApproverUserID    string     `json:"approverUserId,omitempty"`
	RejectorUserID    string     `json:"rejectorUserId,omitempty"`
	RestorerUserID    string     `json:"restorerUserId,omitempty"`
	SpeedKmhAtRequest *float64   `json:"speedKmhAtRequest,omitempty"`
	SpeedKmhAtApprove *float64   `json:"speedKmhAtApprove,omitempty"`
	CommandID         string     `json:"commandId,omitempty"`
	CommandStubbed    bool       `json:"commandStubbed"`
	FailureReason     string     `json:"failureReason,omitempty"`
	RejectedReason    string     `json:"rejectedReason,omitempty"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
	ApprovedAt        *time.Time `json:"approvedAt,omitempty"`
	RejectedAt        *time.Time `json:"rejectedAt,omitempty"`
	AckedAt           *time.Time `json:"ackedAt,omitempty"`
	RestoredAt        *time.Time `json:"restoredAt,omitempty"`
}

// TenantPolicy controls optional two-person approval and school hook.
type TenantPolicy struct {
	TenantID          string    `json:"tenantId"`
	TwoPersonRequired bool      `json:"twoPersonRequired"`
	SchoolAllowed     bool      `json:"schoolAllowed"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

// CreateRequestInput creates a pending immobilize request.
type CreateRequestInput struct {
	VehicleID   string `json:"vehicleId"`
	Reason      string `json:"reason"`
	AgreementID string `json:"agreementId,omitempty"`
}

// RejectInput cancels a pending request.
type RejectInput struct {
	Reason string `json:"reason,omitempty"`
}

// ListFilter filters immobilize requests.
type ListFilter struct {
	VehicleID   string
	AgreementID string
	Status      string
	Limit       int
}

// SafetySnapshot is the live telemetry + capability check used by policy.
type SafetySnapshot struct {
	SpeedKmh      float64
	HasState      bool
	Ignition      *bool
	DeviceCapable bool
	DeviceID      string
	DeviceModel   string
}

// Service is the immobilize domain API.
type Service interface {
	CreateRequest(ctx context.Context, tenantID, actorUserID string, in CreateRequestInput) (Request, error)
	GetRequest(ctx context.Context, tenantID, id string) (Request, error)
	ListRequests(ctx context.Context, tenantID string, f ListFilter) ([]Request, error)
	Approve(ctx context.Context, tenantID, id, actorUserID string) (Request, error)
	Reject(ctx context.Context, tenantID, id, actorUserID string, in RejectInput) (Request, error)
	Restore(ctx context.Context, tenantID, id, actorUserID string) (Request, error)
	GetPolicy(ctx context.Context, tenantID string) (TenantPolicy, error)
	PatchPolicy(ctx context.Context, tenantID string, twoPerson *bool, schoolAllowed *bool) (TenantPolicy, error)
}

// CheckSpeedGate rejects when the vehicle is moving (speedKmh > 0).
// Critical safety rule — treat violations as defects.
func CheckSpeedGate(speedKmh float64) error {
	if speedKmh > 0 {
		ae := apperr.Conflict("vehicle is moving; cannot immobilize")
		ae.Meta = map[string]string{
			"reason":   ReasonUnsafeToImmobilize,
			"speedKmh": fmt.Sprintf("%g", speedKmh),
		}
		return ae
	}
	return nil
}

// CheckDeviceCapability rejects when hardware lacks engine-stop capability (D5).
func CheckDeviceCapability(capable bool) error {
	if capable {
		return nil
	}
	ae := apperr.Conflict("device does not support immobilization")
	ae.Meta = map[string]string{"reason": ReasonDeviceNotCapable}
	return ae
}

// CanApprove reports whether status allows approval.
func CanApprove(status string) bool {
	return status == StatusPendingApproval
}

// CanReject reports whether status allows rejection.
func CanReject(status string) bool {
	return status == StatusPendingApproval
}

// CanRestore reports whether status allows restore-mobility.
func CanRestore(status string) bool {
	switch status {
	case StatusApproved, StatusAcked, StatusFailed:
		return true
	default:
		return false
	}
}

// CanAck reports whether status allows command ack after engineStop.
func CanAck(status string) bool {
	return status == StatusApproved
}

// CanFail reports whether status allows marking a live command failure.
func CanFail(status string) bool {
	switch status {
	case StatusApproved, StatusRestorePending:
		return true
	default:
		return false
	}
}

// CanCompleteRestore reports whether status allows completing a restore command.
func CanCompleteRestore(status string) bool {
	return status == StatusRestorePending
}

// NormalizeReason trims and bounds reason text.
func NormalizeReason(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 2000 {
		return s[:2000]
	}
	return s
}
