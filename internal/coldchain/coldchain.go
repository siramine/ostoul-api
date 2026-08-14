package coldchain

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/internal/telemetry"
)

const (
	StatusForming = "forming"
	StatusOpen    = "open"
	StatusClosed  = "closed"
	StatusAcked   = "acked"

	DefaultDurationSec = 300
)

// Channel is a configured sensor channel on a vehicle.
type Channel struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenantId"`
	VehicleID  string    `json:"vehicleId"`
	ChannelKey string    `json:"channelKey"`
	Label      string    `json:"label"`
	Unit       string    `json:"unit"`
	Enabled    bool      `json:"enabled"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// CreateChannelInput creates or upserts a channel.
type CreateChannelInput struct {
	VehicleID  string `json:"vehicleId"`
	ChannelKey string `json:"channelKey"`
	Label      string `json:"label"`
	Unit       string `json:"unit"`
	Enabled    *bool  `json:"enabled"`
}

// PatchChannelInput updates channel metadata.
type PatchChannelInput struct {
	Label   *string `json:"label"`
	Unit    *string `json:"unit"`
	Enabled *bool   `json:"enabled"`
}

// Threshold is min/max + duration for a channel.
type Threshold struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenantId"`
	ChannelID   string    `json:"channelId"`
	MinValue    *float64  `json:"minValue,omitempty"`
	MaxValue    *float64  `json:"maxValue,omitempty"`
	DurationSec int       `json:"durationSec"`
	Severity    string    `json:"severity"`
	Active      bool      `json:"active"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// PutThresholdInput sets threshold for a channel (upsert).
type PutThresholdInput struct {
	ChannelID   string   `json:"channelId"`
	MinValue    *float64 `json:"minValue"`
	MaxValue    *float64 `json:"maxValue"`
	DurationSec int      `json:"durationSec"`
	Severity    string   `json:"severity"`
	Active      *bool    `json:"active"`
}

// Excursion is a forming/open/closed out-of-range window.
type Excursion struct {
	ID           string     `json:"id"`
	TenantID     string     `json:"tenantId"`
	VehicleID    string     `json:"vehicleId"`
	ChannelID    string     `json:"channelId"`
	ChannelKey   string     `json:"channelKey"`
	Status       string     `json:"status"`
	MinObserved  *float64   `json:"minObserved,omitempty"`
	MaxObserved  *float64   `json:"maxObserved,omitempty"`
	ThresholdMin *float64   `json:"thresholdMin,omitempty"`
	ThresholdMax *float64   `json:"thresholdMax,omitempty"`
	StartedAt    time.Time  `json:"startedAt"`
	OpenedAt     *time.Time `json:"openedAt,omitempty"`
	EndedAt      *time.Time `json:"endedAt,omitempty"`
	AckedAt      *time.Time `json:"ackedAt,omitempty"`
	AckedBy      string     `json:"ackedBy,omitempty"`
	AlertID      string     `json:"alertId,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

// ListExcursionsOpts filters excursions.
type ListExcursionsOpts struct {
	VehicleID string
	From      time.Time
	To        time.Time
	Status    string
	Limit     int
}

// EvalChannel is worker-facing channel+threshold join.
type EvalChannel struct {
	Channel
	Threshold Threshold
}

// SeriesOpts selects a vehicle channel series (CC0).
type SeriesOpts struct {
	VehicleID string
	Channel   string
	From      time.Time
	To        time.Time
	Bucket    string
}

// Series is bucketed channel readings from positions (+ live VCS snapshot).
// CC2 adds doorIntervals for chart correlation and overlapping excursion windows.
type Series struct {
	VehicleID        string                    `json:"vehicleId"`
	Channel          string                    `json:"channel"`
	From             time.Time                 `json:"from"`
	To               time.Time                 `json:"to"`
	Bucket           string                    `json:"bucket"`
	Current          *float64                  `json:"current,omitempty"`
	CurrentUpdatedAt *time.Time                `json:"currentUpdatedAt,omitempty"`
	CapTemp          bool                      `json:"capTemp"`
	Silent           bool                      `json:"silent"`
	ThresholdMin     *float64                  `json:"thresholdMin,omitempty"`
	ThresholdMax     *float64                  `json:"thresholdMax,omitempty"`
	Points           []telemetry.SeriesPoint   `json:"points"`
	DoorIntervals    []telemetry.DoorInterval  `json:"doorIntervals"`
	Excursions       []SeriesExcursion         `json:"excursions"`
}

// SeriesExcursion is a slim excursion window for chart overlays (CC2).
type SeriesExcursion struct {
	ID         string     `json:"id"`
	ChannelKey string     `json:"channelKey"`
	Status     string     `json:"status"`
	StartedAt  time.Time  `json:"startedAt"`
	OpenedAt   *time.Time `json:"openedAt,omitempty"`
	EndedAt    *time.Time `json:"endedAt,omitempty"`
	DoorOpen   bool       `json:"doorOpenDuring"` // true when a door interval overlaps
}

// LiveChannel is one VCS sensor channel snapshot.
type LiveChannel struct {
	Channel   string     `json:"channel"`
	Value     *float64   `json:"value,omitempty"`
	BoolValue *bool      `json:"boolValue,omitempty"`
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
	Silent    bool       `json:"silent"`
}

// Live is current sensor channels for a vehicle (CC0).
type Live struct {
	VehicleID string        `json:"vehicleId"`
	CapTemp   bool          `json:"capTemp"`
	Channels  []LiveChannel `json:"channels"`
}

// ShipmentProfile is a setpoint profile (template or job-linked) — CC3.
type ShipmentProfile struct {
	ID             string    `json:"id"`
	TenantID       string    `json:"tenantId"`
	Name           string    `json:"name"`
	Description    string    `json:"description,omitempty"`
	MinTempC       *float64  `json:"minTempC,omitempty"`
	MaxTempC       *float64  `json:"maxTempC,omitempty"`
	MinHumidityPct *float64  `json:"minHumidityPct,omitempty"`
	MaxHumidityPct *float64  `json:"maxHumidityPct,omitempty"`
	DurationSec    int       `json:"durationSec"`
	JobID          string    `json:"jobId,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// CreateShipmentProfileInput creates a template or optionally job-linked profile.
type CreateShipmentProfileInput struct {
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	MinTempC       *float64 `json:"minTempC"`
	MaxTempC       *float64 `json:"maxTempC"`
	MinHumidityPct *float64 `json:"minHumidityPct"`
	MaxHumidityPct *float64 `json:"maxHumidityPct"`
	DurationSec    int      `json:"durationSec"`
	JobID          string   `json:"jobId"`
}

// ListShipmentProfilesOpts filters shipment profiles.
type ListShipmentProfilesOpts struct {
	JobID     string
	Templates bool // when true, only unlinked (job_id='') profiles
	Limit     int
}

// LinkJobProfileInput attaches a profile to a job (CC3).
// Prefer ProfileID to copy/link an existing template; otherwise create from fields.
type LinkJobProfileInput struct {
	ProfileID      string   `json:"profileId"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	MinTempC       *float64 `json:"minTempC"`
	MaxTempC       *float64 `json:"maxTempC"`
	MinHumidityPct *float64 `json:"minHumidityPct"`
	MaxHumidityPct *float64 `json:"maxHumidityPct"`
	DurationSec    int      `json:"durationSec"`
}

// JobColdChain is the job detail temperature / POD strip payload (CC3).
type JobColdChain struct {
	JobID      string           `json:"jobId"`
	VehicleID  string           `json:"vehicleId,omitempty"`
	From       time.Time        `json:"from"`
	To         time.Time        `json:"to"`
	Profile    *ShipmentProfile `json:"profile,omitempty"`
	Excursions []Excursion       `json:"excursions"`
}

// Calibration is a probe calibration register entry (CC4).
type Calibration struct {
	ID                    string     `json:"id"`
	TenantID              string     `json:"tenantId"`
	VehicleID             string     `json:"vehicleId"`
	ProbeID               string     `json:"probeId,omitempty"`
	ChannelKey            string     `json:"channelKey"`
	CalibratedAt          time.Time  `json:"calibratedAt"`
	DueAt                 *time.Time `json:"dueAt,omitempty"`
	CertificateObjectKey  string     `json:"certificateObjectKey,omitempty"`
	CertificateName       string     `json:"certificateName,omitempty"`
	HasCertificate        bool       `json:"hasCertificate"`
	Notes                 string     `json:"notes,omitempty"`
	DueNotifiedAt         *time.Time `json:"dueNotifiedAt,omitempty"`
	CreatedAt             time.Time  `json:"createdAt"`
	UpdatedAt             time.Time  `json:"updatedAt"`
}

// CreateCalibrationInput registers a calibration.
type CreateCalibrationInput struct {
	VehicleID            string     `json:"vehicleId"`
	ProbeID              string     `json:"probeId"`
	ChannelKey           string     `json:"channelKey"`
	CalibratedAt         time.Time  `json:"calibratedAt"`
	DueAt                *time.Time `json:"dueAt"`
	CertificateObjectKey string     `json:"certificateObjectKey"`
	CertificateName      string     `json:"certificateName"`
	Notes                string     `json:"notes"`
}

// PatchCalibrationInput updates calibration metadata.
type PatchCalibrationInput struct {
	ProbeID              *string    `json:"probeId"`
	ChannelKey           *string    `json:"channelKey"`
	CalibratedAt         *time.Time `json:"calibratedAt"`
	DueAt                *time.Time `json:"dueAt"`
	ClearDueAt           bool       `json:"clearDueAt"`
	CertificateObjectKey *string    `json:"certificateObjectKey"`
	CertificateName      *string    `json:"certificateName"`
	Notes                *string    `json:"notes"`
}

// ListCalibrationsOpts filters calibrations.
type ListCalibrationsOpts struct {
	VehicleID string
	DueOnly   bool
	Limit     int
}

// ComplianceReportOpts selects the compliance export window (CC4).
type ComplianceReportOpts struct {
	VehicleID string
	From      time.Time
	To        time.Time
	CreatedBy string
	Format    string // json|csv
	Persist   bool
}

// ComplianceReportSummary aggregates report counts.
type ComplianceReportSummary struct {
	ExcursionCount      int `json:"excursionCount"`
	OpenExcursionCount  int `json:"openExcursionCount"`
	VehicleCount        int `json:"vehicleCount"`
	CalibrationCount    int `json:"calibrationCount"`
	CalibrationDueCount int `json:"calibrationDueCount"`
}

// ComplianceReport is the cold-chain compliance export payload.
type ComplianceReport struct {
	From         time.Time               `json:"from"`
	To           time.Time               `json:"to"`
	VehicleID    string                  `json:"vehicleId,omitempty"`
	GeneratedAt  time.Time               `json:"generatedAt"`
	ExportID     string                  `json:"exportId,omitempty"`
	Summary      ComplianceReportSummary `json:"summary"`
	Excursions   []Excursion              `json:"excursions"`
	Calibrations []Calibration           `json:"calibrations"`
}

// Service is the cold-chain application boundary.
type Service interface {
	Series(ctx context.Context, tenantID string, opts SeriesOpts) (Series, error)
	Live(ctx context.Context, tenantID, vehicleID string) (Live, error)

	ListChannels(ctx context.Context, tenantID, vehicleID string) ([]Channel, error)
	CreateChannel(ctx context.Context, tenantID string, in CreateChannelInput) (Channel, error)
	PatchChannel(ctx context.Context, tenantID, id string, in PatchChannelInput) (Channel, error)

	GetThreshold(ctx context.Context, tenantID, channelID string) (Threshold, error)
	PutThreshold(ctx context.Context, tenantID string, in PutThresholdInput) (Threshold, error)

	ListExcursions(ctx context.Context, tenantID string, opts ListExcursionsOpts) ([]Excursion, error)
	AckExcursion(ctx context.Context, tenantID, id, userID string) (Excursion, error)

	ListShipmentProfiles(ctx context.Context, tenantID string, opts ListShipmentProfilesOpts) ([]ShipmentProfile, error)
	CreateShipmentProfile(ctx context.Context, tenantID string, in CreateShipmentProfileInput) (ShipmentProfile, error)
	LinkJobProfile(ctx context.Context, tenantID, jobID string, in LinkJobProfileInput) (ShipmentProfile, error)
	JobColdChain(ctx context.Context, tenantID, jobID string) (JobColdChain, error)

	ListCalibrations(ctx context.Context, tenantID string, opts ListCalibrationsOpts) ([]Calibration, error)
	CreateCalibration(ctx context.Context, tenantID string, in CreateCalibrationInput) (Calibration, error)
	PatchCalibration(ctx context.Context, tenantID, id string, in PatchCalibrationInput) (Calibration, error)
	GetCalibration(ctx context.Context, tenantID, id string) (Calibration, error)
	ComplianceReport(ctx context.Context, tenantID string, opts ComplianceReportOpts) (ComplianceReport, error)
	RunDueCalibrations(ctx context.Context) (int, error)

	ListEvalChannels(ctx context.Context, tenantID, vehicleID string) ([]EvalChannel, error)
	GetOpenOrForming(ctx context.Context, tenantID, vehicleID, channelKey string) (Excursion, bool, error)
	UpsertForming(ctx context.Context, tenantID string, e Excursion) (Excursion, error)
	PromoteOpen(ctx context.Context, tenantID, id string, alertID string, at time.Time, minObs, maxObs *float64) (Excursion, error)
	CloseExcursion(ctx context.Context, tenantID, id string, at time.Time, minObs, maxObs *float64) (Excursion, error)
	CancelForming(ctx context.Context, tenantID, id string) error
	UpdateObserved(ctx context.Context, tenantID, id string, minObs, maxObs *float64) error
}
