package telemetry

import (
	"context"
	"time"
)

// Position is Ostoul-normalized telemetry (never a raw Traccar DTO).
type Position struct {
	ID         string         `json:"id"`
	TenantID   string         `json:"tenantId"`
	DeviceID   string         `json:"deviceId"`
	VehicleID  string         `json:"vehicleId,omitempty"`
	Lat        float64        `json:"lat"`
	Lng        float64        `json:"lng"`
	SpeedKmh   float64        `json:"speedKmh"`
	Heading    float64        `json:"heading"`
	AltitudeM  float64        `json:"altitudeM,omitempty"`
	Ignition   *bool          `json:"ignition,omitempty"`
	RecordedAt time.Time      `json:"recordedAt"`
	ReceivedAt time.Time      `json:"receivedAt"`
	Attributes map[string]any `json:"attributes,omitempty"`

	// SkipHistory (TSO S5 liveOnly): update VCS only — no positions row, no outbox.
	// Set by ingestion history gate when OSTOUL_HISTORY_SIGNIFICANT_CHANGE is on.
	SkipHistory bool `json:"-"`

	// Rental attribution (join by checkout/return window; omit when none).
	RentalAgreementID string `json:"rentalAgreementId,omitempty"`
	CustomerID        string `json:"customerId,omitempty"`
}

// Store persists and queries positions.
type Store interface {
	Insert(ctx context.Context, p Position) error
	LatestByVehicle(ctx context.Context, tenantID, vehicleID string) (Position, error)
	History(ctx context.Context, tenantID, vehicleID string, from, to time.Time) ([]Position, error)
}

// Ingester accepts already-normalized positions from the ingestion pipeline.
type Ingester interface {
	Ingest(ctx context.Context, p Position) error
}
