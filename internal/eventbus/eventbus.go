package eventbus

import (
	"context"
	"time"
)

// Type is a stable event name from the event catalog.
type Type string

const (
	TypePositionReceived    Type = "position.received"
	TypeDeviceOnline        Type = "device.online"
	TypeDeviceOffline       Type = "device.offline"
	TypeTripStarted         Type = "trip.started"
	TypeTripEnded           Type = "trip.ended"
	TypeOverspeed           Type = "overspeed.detected"
	TypeAlertCreated        Type = "alert.created"
	TypeAlertRulesChanged   Type = "alert.rules_changed"
	TypeGeofenceEntered     Type = "geofence.entered"
	TypeGeofenceExited      Type = "geofence.exited"
	TypeVehicleStateChanged Type = "vehicle.state.changed"

	TypeJobCreated          Type = "job.created"
	TypeJobAssigned         Type = "job.assigned"
	TypeJobStatusChanged    Type = "job.status_changed"
	TypeStopArrived         Type = "stop.arrived"
	TypeStopArriveSuggested Type = "stop.arrive_suggested"
	TypeStopCompleted       Type = "stop.completed"
	TypePODSubmitted        Type = "pod.submitted"
	TypeJobLate             Type = "job.late"
	TypeRouteDeviated       Type = "route.deviated"
	TypeDVIRSubmitted       Type = "dvir.submitted"
	TypeDVIRFailed          Type = "dvir.failed"
	TypeFuelLogged          Type = "fuel.logged"
	TypeFuelProbeDrop       Type = "fuel.probe.drop"

	TypeRentalAgreementActivated  Type = "rental.agreement_activated"
	TypeRentalCheckedOut          Type = "rental.checked_out"
	TypeRentalReturned            Type = "rental.returned"
	TypeRentalDamageReported      Type = "rental.damage_reported"
	TypeRentalOverdue             Type = "rental.overdue"
	TypeRentalMileageExceeded     Type = "rental.mileage_exceeded"
	TypeRentalGeofenceViolated    Type = "rental.geofence_violated"
	TypeRentalRegionViolated      Type = "rental.region_violated"
	TypeRentalStolenDeclared      Type = "rental.stolen_declared"
	TypeRentalRenterReviewed      Type = "rental.renter_reviewed"
	TypeRentalRenterReviewFlagged Type = "rental.renter_review_flagged"

	TypeSchoolRunStarted      Type = "school.run_started"
	TypeSchoolRunCompleted    Type = "school.run_completed"
	TypeSchoolStopArrived     Type = "school.stop_arrived"
	TypeSchoolStopDeparted    Type = "school.stop_departed"
	TypeSchoolStudentBoarded  Type = "school.student_boarded"
	TypeSchoolStudentAlighted Type = "school.student_alighted"
	TypeSchoolMissedPickup    Type = "school.missed_pickup"
	TypeSchoolArrivalImminent Type = "school.arrival_imminent"
	TypeSchoolRouteDeviated   Type = "school.route_deviated"
	TypeSchoolSOS             Type = "school.sos"

	TypeImmobilizeRequested        Type = "immobilize.requested"
	TypeImmobilizeApproved         Type = "immobilize.approved"
	TypeImmobilizeAcked            Type = "immobilize.acked"
	TypeImmobilizeFailed           Type = "immobilize.failed"
	TypeImmobilizeRestoreRequested Type = "immobilize.restore_requested"
	TypeImmobilizeRestored         Type = "immobilize.restored"

	TypeDriverScoreUpdated    Type = "driver.score.updated"
	TypeDriverCoachingCreated Type = "driver.coaching.created"

	TypeColdchainExcursionStarted   Type = "coldchain.excursion_started"
	TypeColdchainExcursionEnded     Type = "coldchain.excursion_ended"
	TypeColdchainSensorDisconnected Type = "coldchain.sensor_disconnected"
	TypeColdchainDoorOpen           Type = "coldchain.door_open"
	TypeColdchainCalibrationDue     Type = "coldchain.calibration_due"

	TypeConstructionHoursUpdated       Type = "construction.hours_updated"
	TypeConstructionAfterHoursMovement Type = "construction.after_hours_movement"
	TypeConstructionUnauthorizedExit   Type = "construction.unauthorized_exit"

	TypeFieldServiceJobCreated  Type = "fieldservice.job_created"
	TypeFieldServiceSLABreached Type = "fieldservice.sla_breached"
	TypeFieldServiceSLARescued  Type = "fieldservice.sla_rescued"

	TypeWasteRunStarted      Type = "waste.run_started"
	TypeWasteRunCompleted    Type = "waste.run_completed"
	TypeWasteStopServiced    Type = "waste.stop_serviced"
	TypeWasteStopMissed      Type = "waste.stop_missed"
	TypeWasteRouteIncomplete Type = "waste.route_incomplete"
)

// Envelope is the transport-independent event contract.
//
// Idempotency: producers SHOULD set IdempotencyKey (e.g. traccar position id + device).
// Consumers MUST treat duplicate keys as no-ops.
type Envelope struct {
	ID             string         `json:"id"`
	Type           Type           `json:"type"`
	TenantID       string         `json:"tenantId"`
	OccurredAt     time.Time      `json:"occurredAt"`
	IdempotencyKey string         `json:"idempotencyKey,omitempty"`
	Producer       string         `json:"producer"`
	Payload        map[string]any `json:"payload"`
	TraceID        string         `json:"traceId,omitempty"`
}

// Handler processes a single event.
type Handler func(ctx context.Context, evt Envelope) error

// Subscription identifies a consumer group for a topic.
type Subscription struct {
	Name    string
	Types   []Type
	Handler Handler
}

// Bus is the internal publish/subscribe abstraction.
// Implementations may be in-memory (dev) or broker-backed (prod).
type Bus interface {
	Publish(ctx context.Context, evt Envelope) error
	Subscribe(sub Subscription) error
	Close(ctx context.Context) error
}

// DeadLetterStore is a placeholder for failed events after retries.
type DeadLetterStore interface {
	Put(ctx context.Context, evt Envelope, reason error, attempts int) error
}

// RetryPolicy describes consumer retry behavior before DLQ.
type RetryPolicy struct {
	MaxAttempts int
	Backoff     time.Duration // initial delay after first failure
	MaxBackoff  time.Duration
}

// DefaultRetry is a conservative starting point (5 attempts, 1s→30s backoff).
func DefaultRetry() RetryPolicy {
	return RetryPolicy{
		MaxAttempts: 5,
		Backoff:     time.Second,
		MaxBackoff:  30 * time.Second,
	}
}
