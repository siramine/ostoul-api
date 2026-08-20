package fuelanalytics

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/internal/dispatch"
)

// Summary is fleet fuel efficiency for a period.
type Summary struct {
	PeriodStart    time.Time    `json:"periodStart"`
	PeriodEnd      time.Time    `json:"periodEnd"`
	Liters         float64      `json:"liters"`
	CostMAD        float64      `json:"costMad"`
	DistanceKm     float64      `json:"distanceKm"`
	LitersPer100Km float64      `json:"litersPer100Km"`
	CostPerKm      float64      `json:"costPerKm"`
	VehicleCount   int          `json:"vehicleCount"`
	DataQuality    string       `json:"dataQuality,omitempty"`
	Daily          []DailyPoint `json:"daily"`
}

// DailyPoint is one UTC calendar day in the requested fuel analytics range.
type DailyPoint struct {
	Day        time.Time `json:"day"`
	Liters     float64   `json:"liters"`
	DistanceKm float64   `json:"distanceKm"`
	CostMAD    float64   `json:"costMad"`
	LPer100    float64   `json:"lPer100"`
}

// VehicleRow is per-vehicle efficiency.
type VehicleRow struct {
	VehicleID      string  `json:"vehicleId"`
	Plate          string  `json:"plate"`
	Liters         float64 `json:"liters"`
	CostMAD        float64 `json:"costMad"`
	DistanceKm     float64 `json:"distanceKm"`
	LitersPer100Km float64 `json:"litersPer100Km"`
	CostPerKm      float64 `json:"costPerKm"`
	IdleLiters     float64 `json:"idleLiters,omitempty"`
	IdleCostMad    float64 `json:"idleCostMad,omitempty"`
	IdleHours      float64 `json:"idleHours,omitempty"`
}

// Canonical CSV field names for fuel-card column maps.
const (
	FieldDate       = "date"
	FieldPlate      = "plate"
	FieldLiters     = "liters"
	FieldCostMad    = "costMad"
	FieldOdometer   = "odometer"
	FieldStation    = "station"
	FieldCardNumber = "cardNumber"
	FieldNotes      = "notes"
)

// Import statuses.
const (
	ImportStatusPreview   = "preview"
	ImportStatusCompleted = "completed"
	ImportStatusFailed    = "failed"
)

// Reconciliation statuses for imported fuel-card transactions.
const (
	TransactionStatusUnmatched     = "unmatched"
	TransactionStatusMatched       = "matched"
	TransactionStatusVolumeMismatch = "volume_mismatch"
	TransactionStatusDismissed     = "dismissed"
)

// Fill-event sources.
const (
	FillSourceProbeJump = "probe_jump"
)

// DefaultVolumeMismatchPct is the initial threshold for flagging a volume mismatch
// between a card transaction and a detected probe-based fill (percentage points of liters).
const DefaultVolumeMismatchPct = 30.0

// DefaultIdleBurnLPH is the fallback idle fuel consumption rate (liters per hour)
// used when no vehicle-specific or tenant-level config exists.
const DefaultIdleBurnLPH = 1.5

// SupplierMapping maps CSV headers to canonical fuel fields.
type SupplierMapping struct {
	ID           string            `json:"id"`
	TenantID     string            `json:"tenantId"`
	SupplierName string            `json:"supplierName"`
	ColumnMap    map[string]string `json:"columnMap"`
	CreatedAt    time.Time         `json:"createdAt"`
	UpdatedAt    time.Time         `json:"updatedAt"`
}

// CreateMappingInput creates a supplier column mapping.
type CreateMappingInput struct {
	SupplierName string            `json:"supplierName"`
	ColumnMap    map[string]string `json:"columnMap"`
}

// UpdateMappingInput patches a supplier mapping.
type UpdateMappingInput struct {
	SupplierName *string            `json:"supplierName,omitempty"`
	ColumnMap    *map[string]string `json:"columnMap,omitempty"`
}

// ImportStats summarizes an import run.
type ImportStats struct {
	Created  int `json:"created"`
	Skipped  int `json:"skipped"`
	Warnings int `json:"warnings"`
	Rows     int `json:"rows"`
}

// ImportRowError is a per-row validation or apply failure.
type ImportRowError struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// PreviewRow is a validated row shown during dry-run.
type PreviewRow struct {
	Line      int     `json:"line"`
	Plate     string  `json:"plate"`
	VehicleID string  `json:"vehicleId,omitempty"`
	Liters    float64 `json:"liters"`
	CostMad   float64 `json:"costMad"`
	Odometer  float64 `json:"odometer,omitempty"`
	LoggedAt  string  `json:"loggedAt,omitempty"`
	Notes     string  `json:"notes,omitempty"`
	OK        bool    `json:"ok"`
	Message   string  `json:"message,omitempty"`
}

// Import is a persisted fuel-card import record.
type Import struct {
	ID        string           `json:"id"`
	TenantID  string           `json:"tenantId"`
	MappingID string           `json:"mappingId,omitempty"`
	Status    string           `json:"status"`
	FileKey   string           `json:"fileKey,omitempty"`
	Stats     ImportStats      `json:"stats"`
	Errors    []ImportRowError `json:"errors,omitempty"`
	DryRun    bool             `json:"dryRun"`
	CreatedBy string           `json:"createdBy,omitempty"`
	CreatedAt time.Time        `json:"createdAt"`
}

// ImportOpts configures a CSV import.
type ImportOpts struct {
	DryRun    bool
	MappingID string
	ColumnMap map[string]string // inline override; used when MappingID empty
	Filename  string
	ActorID   string
}

// ImportResult is the API response for POST /fuel/imports.
type ImportResult struct {
	Import
	Preview []PreviewRow `json:"preview,omitempty"`
}

// Transaction is one applied fuel-card row tracked for reconciliation.
type Transaction struct {
	ID                   string    `json:"id"`
	TenantID             string    `json:"tenantId"`
	ImportID             string    `json:"importId"`
	FuelLogID            string    `json:"fuelLogId,omitempty"`
	VehicleID            string    `json:"vehicleId"`
	Plate                string    `json:"plate"`
	LoggedAt             time.Time `json:"loggedAt"`
	Liters               float64   `json:"liters"`
	CostMad              float64   `json:"costMad"`
	Odometer             float64   `json:"odometer,omitempty"`
	Station              string    `json:"station,omitempty"`
	CardNumber           string    `json:"cardNumber,omitempty"`
	Notes                string    `json:"notes,omitempty"`
	ReconciliationStatus string     `json:"reconciliationStatus"`
	MatchedFillEventID   string     `json:"matchedFillEventId,omitempty"`
	DismissNote          string     `json:"dismissNote,omitempty"`
	FraudStatus          string     `json:"fraudStatus,omitempty"`
	FraudResolveNote     string     `json:"fraudResolveNote,omitempty"`
	FraudResolvedAt      *time.Time `json:"fraudResolvedAt,omitempty"`
	FraudResolvedBy      string     `json:"fraudResolvedBy,omitempty"`
	CreatedAt            time.Time  `json:"createdAt"`
}

// ListTransactionsOpts filters the reconciliation queue.
type ListTransactionsOpts struct {
	VehicleID string
	Status    string
	From      time.Time
	To        time.Time
	Limit     int
}

// FillEvent is a GPS-detected refill candidate for one vehicle.
type FillEvent struct {
	ID            string    `json:"id"`
	TenantID      string    `json:"tenantId"`
	VehicleID     string    `json:"vehicleId"`
	Source        string    `json:"source"`
	DetectedAt    time.Time `json:"detectedAt"`
	FromPct       float64   `json:"fromPct"`
	ToPct         float64   `json:"toPct"`
	DeltaPct      float64   `json:"deltaPct"`
	EstLiters     float64   `json:"estLiters,omitempty"`
	Lat           float64   `json:"lat,omitempty"`
	Lng           float64   `json:"lng,omitempty"`
	TransactionID string    `json:"transactionId,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
}

// ReconciliationSummary is the dashboard-level overview of the fuel reconciliation queue.
type ReconciliationSummary struct {
	TotalTransactions  int     `json:"totalTransactions"`
	Unmatched          int     `json:"unmatched"`
	Matched            int     `json:"matched"`
	VolumeMismatch     int     `json:"volumeMismatch"`
	Dismissed          int     `json:"dismissed"`
	TotalFillEvents    int     `json:"totalFillEvents"`
	UnmatchedFills     int     `json:"unmatchedFills"`
	TotalCostMad       float64 `json:"totalCostMad"`
	UnmatchedCostMad   float64 `json:"unmatchedCostMad"`
	IdleLiters         float64 `json:"idleLiters"`
	IdleCostMad        float64 `json:"idleCostMad"`
	IdleHours          float64 `json:"idleHours"`
	IdleDataQuality    string  `json:"idleDataQuality,omitempty"`
}

// ProbeSeriesOpts configures GET /fuel/probe/series.
type ProbeSeriesOpts struct {
	VehicleID string
	From      time.Time
	To        time.Time
	Bucket    string // 5m | 15m | 1h
}

// ProbeSeriesPoint is one time bucket of probe samples.
type ProbeSeriesPoint struct {
	T       time.Time `json:"t"`
	AvgPct  float64   `json:"avgPct"`
	MinPct  float64   `json:"minPct"`
	MaxPct  float64   `json:"maxPct"`
	Samples int       `json:"samples"`
}

// ProbeSeries is tank-level history for one vehicle (IPC W7).
type ProbeSeries struct {
	VehicleID        string             `json:"vehicleId"`
	From             time.Time          `json:"from"`
	To               time.Time          `json:"to"`
	Bucket           string             `json:"bucket"`
	CurrentPct       *float64           `json:"currentPct,omitempty"`
	CurrentUpdatedAt *time.Time         `json:"currentUpdatedAt,omitempty"`
	CapFuelProbe     bool               `json:"capFuelProbe"`
	Points           []ProbeSeriesPoint `json:"points"`
}

// FuelLogCreator creates fuel logs (typically dispatch.Service).
type FuelLogCreator interface {
	CreateFuelLog(ctx context.Context, tenantID string, log dispatch.FuelLog) (dispatch.FuelLog, error)
}

// Service computes fuel efficiency and manages fuel-card imports.
type Service interface {
	Summary(ctx context.Context, tenantID string, from, to time.Time) (Summary, error)
	ByVehicle(ctx context.Context, tenantID string, from, to time.Time) ([]VehicleRow, error)
	ProbeSeries(ctx context.Context, tenantID string, opts ProbeSeriesOpts) (ProbeSeries, error)

	ListMappings(ctx context.Context, tenantID string) ([]SupplierMapping, error)
	GetMapping(ctx context.Context, tenantID, id string) (SupplierMapping, error)
	CreateMapping(ctx context.Context, tenantID string, in CreateMappingInput) (SupplierMapping, error)
	UpdateMapping(ctx context.Context, tenantID, id string, in UpdateMappingInput) (SupplierMapping, error)
	DeleteMapping(ctx context.Context, tenantID, id string) error

	ImportCSV(ctx context.Context, tenantID string, body []byte, opts ImportOpts) (ImportResult, error)
	ListImports(ctx context.Context, tenantID string, limit int) ([]Import, error)
	GetImport(ctx context.Context, tenantID, id string) (Import, error)
	ListTransactions(ctx context.Context, tenantID string, opts ListTransactionsOpts) ([]Transaction, error)
	ReconciliationSummary(ctx context.Context, tenantID string) (ReconciliationSummary, error)
	DetectFillEvents(ctx context.Context, tenantID string, from, to time.Time) (int, error)
	MatchTransaction(ctx context.Context, tenantID, transactionID, fillEventID string) error
	DismissTransaction(ctx context.Context, tenantID, transactionID, note string) error

	// COMP-09 fuel fraud / spend heuristics
	ListFraudExceptions(ctx context.Context, tenantID string, opts ListFraudOpts) (FraudExceptionsResult, error)
	FraudSummary(ctx context.Context, tenantID string) (FraudSummary, error)
	ResolveFraudException(ctx context.Context, tenantID, transactionID, note, actorID string) error
	GetSpendPolicy(ctx context.Context, tenantID string) (SpendPolicy, error)
	UpsertSpendPolicy(ctx context.Context, tenantID string, policy SpendPolicy) (SpendPolicy, error)
}
