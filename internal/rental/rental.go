package rental

import (
	"context"
	"math"
	"strings"
	"time"
)

const (
	StatusDraft     = "draft"
	StatusReserved  = "reserved"
	StatusActive    = "active"
	StatusReturned  = "returned"
	StatusClosed    = "closed"
	StatusCancelled = "cancelled"
	StatusStolen    = "stolen"
)

const (
	BlockReserved    = "reserved"
	BlockOut         = "out"
	BlockMaintenance = "maintenance"
	BlockBlocked     = "blocked"
)

const (
	BreachMileage  = "mileage"
	BreachGeofence = "geofence"
	BreachRegion   = "region"
	BreachOverdue  = "overdue"
)

const DefaultOverdueGraceMinutes = 60

const (
	ChargeBase     = "base"
	ChargeExcessKm = "excess_km"
	ChargeOvertime = "overtime"
	ChargeDamage   = "damage"
)

const (
	DamageNone  = "none"
	DamageMinor = "minor"
	DamageMajor = "major"
)

const (
	ReviewVisible = "visible"
	ReviewHidden  = "hidden"
)

const (
	FlagOpen      = "open"
	FlagResolved  = "resolved"
	FlagDismissed = "dismissed"
)

const (
	MaxReturnPhotos  = 8
	MaxReviewComment = 2000
	MaxFlagReason    = 200
	MaxFlagNotes     = 2000
)

// Customer is a rental renter record.
type Customer struct {
	ID                      string     `json:"id"`
	TenantID                string     `json:"tenantId"`
	Name                    string     `json:"name"`
	Email                   string     `json:"email,omitempty"`
	Phone                   string     `json:"phone,omitempty"`
	NationalID              string     `json:"nationalId,omitempty"`
	LicenseNo               string     `json:"licenseNo,omitempty"`
	DocsNotes               string     `json:"docsNotes,omitempty"`
	Blacklisted             bool       `json:"blacklisted"`
	Notes                   string     `json:"notes,omitempty"`
	ReviewCount             int        `json:"reviewCount"`
	CompletedAgreementCount int        `json:"completedAgreementCount"`
	AvgPunctuality          *float64   `json:"avgPunctuality,omitempty"`
	AvgCleanliness          *float64   `json:"avgCleanliness,omitempty"`
	AvgCommunication        *float64   `json:"avgCommunication,omitempty"`
	AvgVehicleRespect       *float64   `json:"avgVehicleRespect,omitempty"`
	AvgOverall              *float64   `json:"avgOverall,omitempty"`
	RatingUpdatedAt         *time.Time `json:"ratingUpdatedAt,omitempty"`
	CreatedAt               time.Time  `json:"createdAt"`
	UpdatedAt               time.Time  `json:"updatedAt"`
}

// RatePlan prices a rental agreement.
type RatePlan struct {
	ID               string    `json:"id"`
	TenantID         string    `json:"tenantId"`
	Name             string    `json:"name"`
	Currency         string    `json:"currency"`
	DailyCents       int64     `json:"dailyCents"`
	HourlyCents      int64     `json:"hourlyCents"`
	PerKmCents       int64     `json:"perKmCents"`
	OvertimeCents    int64     `json:"overtimeCents"`
	ExcessKmCents    int64     `json:"excessKmCents"`
	IncludedKmPerDay int       `json:"includedKmPerDay"`
	Active           bool      `json:"active"`
	Notes            string    `json:"notes,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

// Agreement is a rental contract status machine.
type Agreement struct {
	ID                  string     `json:"id"`
	TenantID            string     `json:"tenantId"`
	CustomerID          string     `json:"customerId"`
	VehicleID           string     `json:"vehicleId,omitempty"`
	RatePlanID          string     `json:"ratePlanId,omitempty"`
	BranchID            string     `json:"branchId,omitempty"`
	Status              string     `json:"status"`
	StartAt             *time.Time `json:"startAt,omitempty"`
	EndAt               *time.Time `json:"endAt,omitempty"`
	DepositCents        int64      `json:"depositCents"`
	Currency            string     `json:"currency"`
	OdoBaselineKm       *float64   `json:"odoBaselineKm,omitempty"`
	FuelBaseline        string     `json:"fuelBaseline,omitempty"`
	MileageLimitKm      *float64   `json:"mileageLimitKm,omitempty"`
	OverdueGraceMinutes int        `json:"overdueGraceMinutes"`
	GeofenceIDs         []string   `json:"geofenceIds,omitempty"`
	Notes               string     `json:"notes,omitempty"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
}

// LimitBreach records a mileage / geofence / region / overdue violation.
type LimitBreach struct {
	ID          string         `json:"id"`
	TenantID    string         `json:"tenantId"`
	AgreementID string         `json:"agreementId"`
	Kind        string         `json:"kind"`
	GeofenceID  string         `json:"geofenceId,omitempty"`
	DistanceKm  *float64       `json:"distanceKm,omitempty"`
	LimitKm     *float64       `json:"limitKm,omitempty"`
	Detail      map[string]any `json:"detail,omitempty"`
	AlertID     string         `json:"alertId,omitempty"`
	DedupeKey   string         `json:"dedupeKey,omitempty"`
	OccurredAt  time.Time      `json:"occurredAt"`
	CreatedAt   time.Time      `json:"createdAt"`
}

// OverdueAgreement is an active agreement past end_at + grace.
type OverdueAgreement struct {
	Agreement
	OverdueSince time.Time `json:"overdueSince"`
	GraceEndsAt  time.Time `json:"graceEndsAt"`
}

// VehicleBlock reserves a vehicle window for availability.
type VehicleBlock struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"tenantId"`
	VehicleID       string    `json:"vehicleId"`
	AgreementID     string    `json:"agreementId,omitempty"`
	Kind            string    `json:"kind"`
	StartAt         time.Time `json:"startAt"`
	EndAt           time.Time `json:"endAt"`
	Notes           string    `json:"notes,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	CustomerID      string    `json:"customerId,omitempty"`
	CustomerName    string    `json:"customerName,omitempty"`
	AgreementStatus string    `json:"agreementStatus,omitempty"`
}

type CreateBlockInput struct {
	VehicleID string     `json:"vehicleId"`
	Kind      string     `json:"kind"`
	StartAt   *time.Time `json:"startAt"`
	EndAt     *time.Time `json:"endAt"`
	Notes     string     `json:"notes"`
}

type PatchBlockInput struct {
	VehicleID *string    `json:"vehicleId"`
	Kind      *string    `json:"kind"`
	StartAt   *time.Time `json:"startAt"`
	EndAt     *time.Time `json:"endAt"`
	Notes     *string    `json:"notes"`
}

type CreateCustomerInput struct {
	Name        string `json:"name"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	NationalID  string `json:"nationalId"`
	LicenseNo   string `json:"licenseNo"`
	DocsNotes   string `json:"docsNotes"`
	Blacklisted bool   `json:"blacklisted"`
	Notes       string `json:"notes"`
}

type PatchCustomerInput struct {
	Name        *string `json:"name"`
	Email       *string `json:"email"`
	Phone       *string `json:"phone"`
	NationalID  *string `json:"nationalId"`
	LicenseNo   *string `json:"licenseNo"`
	DocsNotes   *string `json:"docsNotes"`
	Blacklisted *bool   `json:"blacklisted"`
	Notes       *string `json:"notes"`
}

type CreateRatePlanInput struct {
	Name             string `json:"name"`
	Currency         string `json:"currency"`
	DailyCents       int64  `json:"dailyCents"`
	HourlyCents      int64  `json:"hourlyCents"`
	PerKmCents       int64  `json:"perKmCents"`
	OvertimeCents    int64  `json:"overtimeCents"`
	ExcessKmCents    int64  `json:"excessKmCents"`
	IncludedKmPerDay int    `json:"includedKmPerDay"`
	Active           *bool  `json:"active"`
	Notes            string `json:"notes"`
}

type PatchRatePlanInput struct {
	Name             *string `json:"name"`
	Currency         *string `json:"currency"`
	DailyCents       *int64  `json:"dailyCents"`
	HourlyCents      *int64  `json:"hourlyCents"`
	PerKmCents       *int64  `json:"perKmCents"`
	OvertimeCents    *int64  `json:"overtimeCents"`
	ExcessKmCents    *int64  `json:"excessKmCents"`
	IncludedKmPerDay *int    `json:"includedKmPerDay"`
	Active           *bool   `json:"active"`
	Notes            *string `json:"notes"`
}

type CreateAgreementInput struct {
	CustomerID          string     `json:"customerId"`
	VehicleID           string     `json:"vehicleId"`
	RatePlanID          string     `json:"ratePlanId"`
	BranchID            string     `json:"branchId"`
	StartAt             *time.Time `json:"startAt"`
	EndAt               *time.Time `json:"endAt"`
	DepositCents        int64      `json:"depositCents"`
	Currency            string     `json:"currency"`
	OdoBaselineKm       *float64   `json:"odoBaselineKm"`
	FuelBaseline        string     `json:"fuelBaseline"`
	MileageLimitKm      *float64   `json:"mileageLimitKm"`
	OverdueGraceMinutes *int       `json:"overdueGraceMinutes"`
	GeofenceIDs         []string   `json:"geofenceIds"`
	Notes               string     `json:"notes"`
}

type PatchAgreementInput struct {
	CustomerID          *string    `json:"customerId"`
	VehicleID           *string    `json:"vehicleId"`
	RatePlanID          *string    `json:"ratePlanId"`
	BranchID            *string    `json:"branchId"`
	StartAt             *time.Time `json:"startAt"`
	EndAt               *time.Time `json:"endAt"`
	DepositCents        *int64     `json:"depositCents"`
	Currency            *string    `json:"currency"`
	OdoBaselineKm       *float64   `json:"odoBaselineKm"`
	FuelBaseline        *string    `json:"fuelBaseline"`
	MileageLimitKm      *float64   `json:"mileageLimitKm"`
	OverdueGraceMinutes *int       `json:"overdueGraceMinutes"`
	GeofenceIDs         []string   `json:"geofenceIds"`
	ClearGeofenceIDs    bool       `json:"-"`
	Notes               *string    `json:"notes"`
}

type SetLimitsInput struct {
	MileageLimitKm      *float64 `json:"mileageLimitKm"`
	ClearMileageLimit   bool     `json:"clearMileageLimit"`
	OverdueGraceMinutes *int     `json:"overdueGraceMinutes"`
	GeofenceIDs         []string `json:"geofenceIds"`
	SetGeofenceIDs      bool     `json:"setGeofenceIds"`
}

type CustomerListFilter struct {
	Q           string
	Blacklisted *bool
	Limit       int
}

type RatePlanListFilter struct {
	Active *bool
	Limit  int
}

type AgreementListFilter struct {
	Status     string
	CustomerID string
	VehicleID  string
	Overdue    bool
	Limit      int
}

type RecordBreachInput struct {
	AgreementID string
	Kind        string
	GeofenceID  string
	DistanceKm  *float64
	LimitKm     *float64
	Detail      map[string]any
	AlertID     string
	DedupeKey   string
	OccurredAt  time.Time
}

type AvailabilityFilter struct {
	From      time.Time
	To        time.Time
	BranchID  string
	VehicleID string
}

// Checkout records vehicle condition at handoff.
type Checkout struct {
	ID           string         `json:"id"`
	TenantID     string         `json:"tenantId"`
	AgreementID  string         `json:"agreementId"`
	CheckedOutAt time.Time      `json:"checkedOutAt"`
	OdoKm        *float64       `json:"odoKm,omitempty"`
	FuelLevel    string         `json:"fuelLevel,omitempty"`
	PhotoKeys    []string       `json:"photoKeys,omitempty"`
	SignatureKey string         `json:"signatureKey,omitempty"`
	Checklist    map[string]any `json:"checklist,omitempty"`
	Notes        string         `json:"notes,omitempty"`
	CreatedBy    string         `json:"createdBy,omitempty"`
	CreatedAt    time.Time      `json:"createdAt"`
}

// Return records vehicle condition at return.
type Return struct {
	ID           string         `json:"id"`
	TenantID     string         `json:"tenantId"`
	AgreementID  string         `json:"agreementId"`
	ReturnedAt   time.Time      `json:"returnedAt"`
	OdoKm        *float64       `json:"odoKm,omitempty"`
	FuelLevel    string         `json:"fuelLevel,omitempty"`
	DamageStatus string         `json:"damageStatus,omitempty"`
	DamageNotes  string         `json:"damageNotes,omitempty"`
	PhotoKeys    []string       `json:"photoKeys,omitempty"`
	SignatureKey string         `json:"signatureKey,omitempty"`
	Checklist    map[string]any `json:"checklist,omitempty"`
	Notes        string         `json:"notes,omitempty"`
	CreatedBy    string         `json:"createdBy,omitempty"`
	CreatedAt    time.Time      `json:"createdAt"`
}

// DamageCostLine is a chargeable damage line.
type DamageCostLine struct {
	Label       string `json:"label"`
	AmountCents int64  `json:"amountCents"`
}

// DamageReport is a damage checklist with optional cost lines.
type DamageReport struct {
	ID          string           `json:"id"`
	TenantID    string           `json:"tenantId"`
	AgreementID string           `json:"agreementId"`
	Checklist   map[string]any   `json:"checklist,omitempty"`
	PhotoKeys   []string         `json:"photoKeys,omitempty"`
	CostLines   []DamageCostLine `json:"costLines,omitempty"`
	TotalCents  int64            `json:"totalCents"`
	Currency    string           `json:"currency"`
	Notes       string           `json:"notes,omitempty"`
	ReportedAt  time.Time        `json:"reportedAt"`
	CreatedBy   string           `json:"createdBy,omitempty"`
	CreatedAt   time.Time        `json:"createdAt"`
}

const (
	StolenStatusOpen     = "open"
	StolenStatusResolved = "resolved"
)

const (
	StolenResolutionRecovered  = "recovered"
	StolenResolutionWrittenOff = "written_off"
	StolenResolutionOther      = "other"
)

// StolenCase is a rental theft / loss case linked to an agreement.
type StolenCase struct {
	ID                  string     `json:"id"`
	TenantID            string     `json:"tenantId"`
	AgreementID         string     `json:"agreementId"`
	VehicleID           string     `json:"vehicleId,omitempty"`
	CustomerID          string     `json:"customerId,omitempty"`
	Status              string     `json:"status"`
	Notes               string     `json:"notes,omitempty"`
	PoliceRef           string     `json:"policeRef,omitempty"`
	ImmobilizeRequestID string     `json:"immobilizeRequestId,omitempty"`
	AlertID             string     `json:"alertId,omitempty"`
	DeclaredBy          string     `json:"declaredBy,omitempty"`
	ResolvedBy          string     `json:"resolvedBy,omitempty"`
	Resolution          string     `json:"resolution,omitempty"`
	DeclaredAt          time.Time  `json:"declaredAt"`
	ResolvedAt          *time.Time `json:"resolvedAt,omitempty"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
	// ImmobilizeSkippedReason is set when requestImmobilize was asked but create failed (not persisted).
	ImmobilizeSkippedReason string `json:"immobilizeSkippedReason,omitempty"`
}

type DeclareStolenInput struct {
	Notes             string `json:"notes"`
	PoliceRef         string `json:"policeRef"`
	RequestImmobilize bool   `json:"requestImmobilize"`
}

type ResolveStolenInput struct {
	Resolution      string `json:"resolution"` // recovered | written_off | other
	Notes           string `json:"notes"`
	AgreementStatus string `json:"agreementStatus"` // closed (default) | active
}

type StolenListFilter struct {
	Status      string
	AgreementID string
	Limit       int
}

type CheckoutInput struct {
	CheckedOutAt *time.Time     `json:"checkedOutAt"`
	OdoKm        *float64       `json:"odoKm"`
	FuelLevel    string         `json:"fuelLevel"`
	PhotoKeys    []string       `json:"photoKeys"`
	SignatureKey string         `json:"signatureKey"`
	Checklist    map[string]any `json:"checklist"`
	Notes        string         `json:"notes"`
}

type ReturnInput struct {
	ReturnedAt   *time.Time     `json:"returnedAt"`
	OdoKm        *float64       `json:"odoKm"`
	FuelLevel    string         `json:"fuelLevel"`
	DamageStatus string         `json:"damageStatus"`
	DamageNotes  string         `json:"damageNotes"`
	PhotoKeys    []string       `json:"photoKeys"`
	SignatureKey string         `json:"signatureKey"`
	Checklist    map[string]any `json:"checklist"`
	Notes        string         `json:"notes"`
}

type ExtendInput struct {
	EndAt time.Time `json:"endAt"`
}

type CreateDamageInput struct {
	Checklist  map[string]any   `json:"checklist"`
	PhotoKeys  []string         `json:"photoKeys"`
	CostLines  []DamageCostLine `json:"costLines"`
	Currency   string           `json:"currency"`
	Notes      string           `json:"notes"`
	ReportedAt *time.Time       `json:"reportedAt"`
}

// RenterReview is an operator rating of a renter after a completed agreement.
type RenterReview struct {
	ID             string    `json:"id"`
	TenantID       string    `json:"tenantId"`
	AgreementID    string    `json:"agreementId"`
	CustomerID     string    `json:"customerId"`
	VehicleID      string    `json:"vehicleId,omitempty"`
	Punctuality    int       `json:"punctuality"`
	Cleanliness    int       `json:"cleanliness"`
	Communication  int       `json:"communication"`
	VehicleRespect int       `json:"vehicleRespect"`
	Comment        string    `json:"comment,omitempty"`
	OverallScore   float64   `json:"overallScore"`
	CreatedBy      string    `json:"createdBy,omitempty"`
	Visibility     string    `json:"visibility"`
	CreatedAt      time.Time `json:"createdAt"`
}

type CreateRenterReviewInput struct {
	Punctuality    int    `json:"punctuality"`
	Cleanliness    int    `json:"cleanliness"`
	Communication  int    `json:"communication"`
	VehicleRespect int    `json:"vehicleRespect"`
	Comment        string `json:"comment"`
}

type CustomerStats struct {
	ReviewCount             int      `json:"reviewCount"`
	CompletedAgreementCount int      `json:"completedAgreementCount"`
	AvgPunctuality          *float64 `json:"avgPunctuality,omitempty"`
	AvgCleanliness          *float64 `json:"avgCleanliness,omitempty"`
	AvgCommunication        *float64 `json:"avgCommunication,omitempty"`
	AvgVehicleRespect       *float64 `json:"avgVehicleRespect,omitempty"`
	AvgOverall              *float64 `json:"avgOverall,omitempty"`
}

type HistoryAgreement struct {
	ID        string     `json:"id"`
	Status    string     `json:"status"`
	VehicleID string     `json:"vehicleId,omitempty"`
	StartAt   *time.Time `json:"startAt,omitempty"`
	EndAt     *time.Time `json:"endAt,omitempty"`
	HasReturn bool       `json:"hasReturn"`
	HasReview bool       `json:"hasReview"`
}

type CustomerHistory struct {
	Customer         Customer           `json:"customer"`
	Stats            CustomerStats      `json:"stats"`
	RecentAgreements []HistoryAgreement `json:"recentAgreements"`
	RecentReviews    []RenterReview     `json:"recentReviews"`
}

type ReviewFlag struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenantId"`
	ReviewID   string     `json:"reviewId"`
	Reason     string     `json:"reason"`
	Notes      string     `json:"notes,omitempty"`
	Status     string     `json:"status"`
	CreatedBy  string     `json:"createdBy,omitempty"`
	ResolvedBy string     `json:"resolvedBy,omitempty"`
	ResolvedAt *time.Time `json:"resolvedAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type FlagRenterReviewInput struct {
	Reason string `json:"reason"`
	Notes  string `json:"notes"`
}

type ResolveReviewFlagInput struct {
	Status string `json:"status"` // resolved | dismissed
	Notes  string `json:"notes"`
}

type ReviewFlagListFilter struct {
	Status string
	Limit  int
}

// UsageCharge is a draft billing line (CSV/export only — D8, no Stripe).
type UsageCharge struct {
	ID          string         `json:"id"`
	TenantID    string         `json:"tenantId"`
	AgreementID string         `json:"agreementId"`
	Kind        string         `json:"kind"`
	Label       string         `json:"label"`
	Quantity    float64        `json:"quantity"`
	UnitCents   int64          `json:"unitCents"`
	AmountCents int64          `json:"amountCents"`
	Currency    string         `json:"currency"`
	Meta        map[string]any `json:"meta,omitempty"`
	CreatedAt   time.Time      `json:"createdAt"`
}

// UsageChargeDraft is an unsaved charge line from metering math.
type UsageChargeDraft struct {
	Kind        string
	Label       string
	Quantity    float64
	UnitCents   int64
	AmountCents int64
	Currency    string
	Meta        map[string]any
}

// UtilizationFilter scopes the utilization report.
type UtilizationFilter struct {
	From      time.Time
	To        time.Time
	BranchID  string
	VehicleID string
	Limit     int
}

// UtilizationRow is one agreement's utilization / draft-charge summary in a window.
type UtilizationRow struct {
	AgreementID      string     `json:"agreementId"`
	CustomerID       string     `json:"customerId"`
	VehicleID        string     `json:"vehicleId,omitempty"`
	BranchID         string     `json:"branchId,omitempty"`
	Status           string     `json:"status"`
	StartAt          *time.Time `json:"startAt,omitempty"`
	EndAt            *time.Time `json:"endAt,omitempty"`
	CheckedOutAt     *time.Time `json:"checkedOutAt,omitempty"`
	ReturnedAt       *time.Time `json:"returnedAt,omitempty"`
	DaysOut          float64    `json:"daysOut"`
	DistanceKm       float64    `json:"distanceKm"`
	DraftChargeCents int64      `json:"draftChargeCents"`
	Currency         string     `json:"currency"`
}

// Service is the rental application boundary (R1–R4).
type Service interface {
	CreateCustomer(ctx context.Context, tenantID string, in CreateCustomerInput) (Customer, error)
	GetCustomer(ctx context.Context, tenantID, id string) (Customer, error)
	ListCustomers(ctx context.Context, tenantID string, f CustomerListFilter) ([]Customer, error)
	PatchCustomer(ctx context.Context, tenantID, id string, in PatchCustomerInput) (Customer, error)

	CreateRatePlan(ctx context.Context, tenantID string, in CreateRatePlanInput) (RatePlan, error)
	GetRatePlan(ctx context.Context, tenantID, id string) (RatePlan, error)
	ListRatePlans(ctx context.Context, tenantID string, f RatePlanListFilter) ([]RatePlan, error)
	PatchRatePlan(ctx context.Context, tenantID, id string, in PatchRatePlanInput) (RatePlan, error)

	CreateAgreement(ctx context.Context, tenantID string, in CreateAgreementInput) (Agreement, error)
	GetAgreement(ctx context.Context, tenantID, id string) (Agreement, error)
	ListAgreements(ctx context.Context, tenantID string, f AgreementListFilter) ([]Agreement, error)
	PatchAgreement(ctx context.Context, tenantID, id string, in PatchAgreementInput) (Agreement, error)
	ReserveAgreement(ctx context.Context, tenantID, id string) (Agreement, error)
	ActivateAgreement(ctx context.Context, tenantID, id string) (Agreement, error)
	CancelAgreement(ctx context.Context, tenantID, id string) (Agreement, error)
	CloseAgreement(ctx context.Context, tenantID, id string) (Agreement, error)

	ListAvailability(ctx context.Context, tenantID string, f AvailabilityFilter) ([]VehicleBlock, error)
	CreateBlock(ctx context.Context, tenantID string, in CreateBlockInput) (VehicleBlock, error)
	GetBlock(ctx context.Context, tenantID, id string) (VehicleBlock, error)
	PatchBlock(ctx context.Context, tenantID, id string, in PatchBlockInput) (VehicleBlock, error)
	DeleteBlock(ctx context.Context, tenantID, id string) error

	CheckoutAgreement(ctx context.Context, tenantID, id, actorID string, in CheckoutInput) (Checkout, error)
	GetCheckout(ctx context.Context, tenantID, agreementID string) (Checkout, error)
	ReturnAgreement(ctx context.Context, tenantID, id, actorID string, in ReturnInput) (Return, error)
	GetReturn(ctx context.Context, tenantID, agreementID string) (Return, error)
	AppendReturnPhoto(ctx context.Context, tenantID, agreementID, key string) (Return, error)
	ExtendAgreement(ctx context.Context, tenantID, id string, in ExtendInput) (Agreement, error)
	CreateDamageReport(ctx context.Context, tenantID, agreementID, actorID string, in CreateDamageInput) (DamageReport, error)
	ListDamageReports(ctx context.Context, tenantID, agreementID string) ([]DamageReport, error)

	SetAgreementLimits(ctx context.Context, tenantID, id string, in SetLimitsInput) (Agreement, error)
	ListAgreementGeofences(ctx context.Context, tenantID, agreementID string) ([]string, error)
	ListBreaches(ctx context.Context, tenantID, agreementID string) ([]LimitBreach, error)
	ListOverdueAgreements(ctx context.Context, tenantID string, limit int) ([]OverdueAgreement, error)

	ListCharges(ctx context.Context, tenantID, agreementID string) ([]UsageCharge, error)
	RecomputeCharges(ctx context.Context, tenantID, agreementID string) ([]UsageCharge, error)
	ListUtilization(ctx context.Context, tenantID string, f UtilizationFilter) ([]UtilizationRow, error)

	DeclareStolen(ctx context.Context, tenantID, agreementID, actorID string, in DeclareStolenInput) (StolenCase, error)
	ResolveStolen(ctx context.Context, tenantID, caseID, actorID string, in ResolveStolenInput) (StolenCase, error)
	GetStolenCase(ctx context.Context, tenantID, caseID string) (StolenCase, error)
	ListStolenCases(ctx context.Context, tenantID string, f StolenListFilter) ([]StolenCase, error)
	LinkStolenImmobilizeRequest(ctx context.Context, tenantID, caseID, immobilizeRequestID string) (StolenCase, error)

	CreateRenterReview(ctx context.Context, tenantID, agreementID, actorID string, in CreateRenterReviewInput) (RenterReview, error)
	GetRenterReview(ctx context.Context, tenantID, agreementID string) (RenterReview, error)
	GetCustomerHistory(ctx context.Context, tenantID, customerID string, includeHidden bool) (CustomerHistory, error)
	ListCustomerReviews(ctx context.Context, tenantID, customerID string, includeHidden bool, limit int) ([]RenterReview, error)
	FlagRenterReview(ctx context.Context, tenantID, reviewID, actorID string, in FlagRenterReviewInput) (ReviewFlag, error)
	ListReviewFlags(ctx context.Context, tenantID string, f ReviewFlagListFilter) ([]ReviewFlag, error)
	ResolveReviewFlag(ctx context.Context, tenantID, flagID, actorID string, in ResolveReviewFlagInput) (ReviewFlag, error)
	SetReviewVisibility(ctx context.Context, tenantID, reviewID, actorID, visibility string) (RenterReview, error)

	// Attribution joins (read-time; do not rewrite telemetry).
	FindAttributionByVehicle(ctx context.Context, tenantID, vehicleID string, asOf time.Time) (Attribution, bool, error)
	FindAttributionByVehicles(ctx context.Context, tenantID string, keys []AttributionKey) (map[string]Attribution, error)
}

// Attribution is the rental agreement/customer for a vehicle at a point in time.
type Attribution struct {
	AgreementID string `json:"agreementId"`
	CustomerID  string `json:"customerId"`
}

// AttributionKey identifies a vehicle + time for batch attribution lookups.
type AttributionKey struct {
	VehicleID string
	AsOf      time.Time
}

// AttributionMapKey builds a stable map key for FindAttributionByVehicles results.
func AttributionMapKey(vehicleID string, asOf time.Time) string {
	return vehicleID + "@" + asOf.UTC().Format(time.RFC3339Nano)
}

// EffectiveMileageLimitKm returns the hard mileage cap for an agreement.
// Explicit agreement.mileageLimitKm wins; otherwise includedKmPerDay × rental days.
func EffectiveMileageLimitKm(a Agreement, includedKmPerDay int, at time.Time) (float64, bool) {
	if a.MileageLimitKm != nil && *a.MileageLimitKm > 0 {
		return *a.MileageLimitKm, true
	}
	if includedKmPerDay <= 0 {
		return 0, false
	}
	start := a.StartAt
	if start == nil {
		return 0, false
	}
	end := at.UTC()
	if a.EndAt != nil && a.EndAt.Before(end) {
		end = a.EndAt.UTC()
	}
	days := end.Sub(start.UTC()).Hours() / 24
	if days < 1 {
		days = 1
	} else {
		// Bill full days (ceil).
		days = float64(int(days + 0.999999))
	}
	return float64(includedKmPerDay) * days, true
}

// GraceEndsAt returns end_at + grace for overdue evaluation.
func GraceEndsAt(a Agreement) (time.Time, bool) {
	if a.EndAt == nil {
		return time.Time{}, false
	}
	mins := a.OverdueGraceMinutes
	if mins < 0 {
		mins = 0
	}
	return a.EndAt.UTC().Add(time.Duration(mins) * time.Minute), true
}

// CanTransition reports whether from→to is allowed in the agreement status machine.
func CanTransition(from, to string) bool {
	switch from {
	case StatusDraft:
		return to == StatusReserved || to == StatusCancelled
	case StatusReserved:
		return to == StatusActive || to == StatusCancelled
	case StatusActive:
		return to == StatusReturned || to == StatusClosed || to == StatusStolen
	case StatusReturned:
		return to == StatusClosed
	case StatusStolen:
		return to == StatusClosed || to == StatusActive
	default:
		return false
	}
}

// IsCompletedStatus reports whether the agreement has finished (returned or closed).
func IsCompletedStatus(status string) bool {
	return status == StatusReturned || status == StatusClosed
}

// ShouldIncrementCompleted is true when first entering a completed state.
func ShouldIncrementCompleted(from, to string) bool {
	return !IsCompletedStatus(from) && IsCompletedStatus(to)
}

// ValidRating reports whether n is in 1..5.
func ValidRating(n int) bool {
	return n >= 1 && n <= 5
}

// OverallScore is the arithmetic mean of the four category ratings, 2 decimal places.
func OverallScore(punctuality, cleanliness, communication, vehicleRespect int) float64 {
	avg := float64(punctuality+cleanliness+communication+vehicleRespect) / 4
	return math.Round(avg*100) / 100
}

// NormalizeDamageStatus returns none/minor/major, or empty if invalid.
func NormalizeDamageStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", DamageNone:
		return DamageNone
	case DamageMinor, DamageMajor:
		return strings.ToLower(strings.TrimSpace(s))
	default:
		return ""
	}
}

// StatsFromCustomer copies denormalized rating fields onto CustomerStats.
func StatsFromCustomer(c Customer) CustomerStats {
	return CustomerStats{
		ReviewCount:             c.ReviewCount,
		CompletedAgreementCount: c.CompletedAgreementCount,
		AvgPunctuality:          c.AvgPunctuality,
		AvgCleanliness:          c.AvgCleanliness,
		AvgCommunication:        c.AvgCommunication,
		AvgVehicleRespect:       c.AvgVehicleRespect,
		AvgOverall:              c.AvgOverall,
	}
}

// BillingWindow returns the metering interval from checkout/start through return/now.
func BillingWindow(a Agreement, checkout *Checkout, ret *Return, now time.Time) (start, end time.Time, ok bool) {
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	if checkout != nil {
		start = checkout.CheckedOutAt.UTC()
	} else if a.StartAt != nil {
		start = a.StartAt.UTC()
	} else {
		return time.Time{}, time.Time{}, false
	}
	if ret != nil {
		end = ret.ReturnedAt.UTC()
	} else {
		end = now
	}
	if end.Before(start) {
		end = start
	}
	return start, end, true
}

// CeilDays returns whole billable days for a duration (minimum 1 when duration > 0).
func CeilDays(d time.Duration) int {
	if d <= 0 {
		return 0
	}
	days := int(math.Ceil(d.Hours() / 24))
	if days < 1 {
		days = 1
	}
	return days
}

// CeilHours returns whole billable hours for a duration (minimum 1 when duration > 0).
func CeilHours(d time.Duration) int {
	if d <= 0 {
		return 0
	}
	h := int(math.Ceil(d.Hours()))
	if h < 1 {
		h = 1
	}
	return h
}

// BuildUsageCharges computes draft lines: base + excess km + overtime + damage (D8 drafts).
func BuildUsageCharges(
	a Agreement,
	plan RatePlan,
	checkout *Checkout,
	ret *Return,
	distanceKm float64,
	damage []DamageReport,
	now time.Time,
) []UsageChargeDraft {
	currency := strings.TrimSpace(plan.Currency)
	if currency == "" {
		currency = strings.TrimSpace(a.Currency)
	}
	if currency == "" {
		currency = "MAD"
	}
	out := make([]UsageChargeDraft, 0, 4+len(damage))

	start, end, ok := BillingWindow(a, checkout, ret, now)
	if ok {
		dur := end.Sub(start)
		if plan.DailyCents > 0 {
			days := CeilDays(dur)
			if days > 0 {
				out = append(out, UsageChargeDraft{
					Kind: ChargeBase, Label: "Base rental",
					Quantity: float64(days), UnitCents: plan.DailyCents,
					AmountCents: int64(days) * plan.DailyCents, Currency: currency,
					Meta: map[string]any{"unit": "day", "from": start.Format(time.RFC3339), "to": end.Format(time.RFC3339)},
				})
			}
		} else if plan.HourlyCents > 0 {
			hours := CeilHours(dur)
			if hours > 0 {
				out = append(out, UsageChargeDraft{
					Kind: ChargeBase, Label: "Base rental (hourly)",
					Quantity: float64(hours), UnitCents: plan.HourlyCents,
					AmountCents: int64(hours) * plan.HourlyCents, Currency: currency,
					Meta: map[string]any{"unit": "hour", "from": start.Format(time.RFC3339), "to": end.Format(time.RFC3339)},
				})
			}
		}

		included, hasLimit := EffectiveMileageLimitKm(a, plan.IncludedKmPerDay, end)
		if distanceKm < 0 {
			distanceKm = 0
		}
		if plan.ExcessKmCents > 0 && hasLimit {
			excess := distanceKm - included
			if excess > 0 {
				qty := math.Ceil(excess*100) / 100
				out = append(out, UsageChargeDraft{
					Kind: ChargeExcessKm, Label: "Excess mileage",
					Quantity: qty, UnitCents: plan.ExcessKmCents,
					AmountCents: int64(math.Ceil(excess)) * plan.ExcessKmCents, Currency: currency,
					Meta: map[string]any{
						"distanceKm": distanceKm, "includedKm": included, "excessKm": excess,
					},
				})
			}
		}

		if a.EndAt != nil && plan.OvertimeCents > 0 && end.After(a.EndAt.UTC()) {
			ot := end.Sub(a.EndAt.UTC())
			hours := CeilHours(ot)
			if hours > 0 {
				out = append(out, UsageChargeDraft{
					Kind: ChargeOvertime, Label: "Overtime",
					Quantity: float64(hours), UnitCents: plan.OvertimeCents,
					AmountCents: int64(hours) * plan.OvertimeCents, Currency: currency,
					Meta: map[string]any{
						"endAt":   a.EndAt.UTC().Format(time.RFC3339),
						"billEnd": end.Format(time.RFC3339),
					},
				})
			}
		}
	}

	for _, d := range damage {
		cur := strings.TrimSpace(d.Currency)
		if cur == "" {
			cur = currency
		}
		if len(d.CostLines) == 0 && d.TotalCents > 0 {
			out = append(out, UsageChargeDraft{
				Kind: ChargeDamage, Label: "Damage",
				Quantity: 1, UnitCents: d.TotalCents, AmountCents: d.TotalCents, Currency: cur,
				Meta: map[string]any{"damageReportId": d.ID},
			})
			continue
		}
		for i, line := range d.CostLines {
			if line.AmountCents == 0 {
				continue
			}
			label := strings.TrimSpace(line.Label)
			if label == "" {
				label = "Damage"
			}
			out = append(out, UsageChargeDraft{
				Kind: ChargeDamage, Label: label,
				Quantity: 1, UnitCents: line.AmountCents, AmountCents: line.AmountCents, Currency: cur,
				Meta: map[string]any{"damageReportId": d.ID, "lineIndex": i},
			})
		}
	}
	return out
}
