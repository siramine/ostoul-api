package rental

import (
	"context"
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

// Customer is a rental renter record.
type Customer struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenantId"`
	Name       string    `json:"name"`
	Email      string    `json:"email,omitempty"`
	Phone      string    `json:"phone,omitempty"`
	NationalID string    `json:"nationalId,omitempty"`
	LicenseNo  string    `json:"licenseNo,omitempty"`
	DocsNotes  string    `json:"docsNotes,omitempty"`
	Blacklisted bool     `json:"blacklisted"`
	Notes      string    `json:"notes,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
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
	ID                   string     `json:"id"`
	TenantID             string     `json:"tenantId"`
	CustomerID           string     `json:"customerId"`
	VehicleID            string     `json:"vehicleId,omitempty"`
	RatePlanID           string     `json:"ratePlanId,omitempty"`
	BranchID             string     `json:"branchId,omitempty"`
	Status               string     `json:"status"`
	StartAt              *time.Time `json:"startAt,omitempty"`
	EndAt                *time.Time `json:"endAt,omitempty"`
	DepositCents         int64      `json:"depositCents"`
	Currency             string     `json:"currency"`
	OdoBaselineKm        *float64   `json:"odoBaselineKm,omitempty"`
	FuelBaseline         string     `json:"fuelBaseline,omitempty"`
	MileageLimitKm       *float64   `json:"mileageLimitKm,omitempty"`
	OverdueGraceMinutes  int        `json:"overdueGraceMinutes"`
	GeofenceIDs          []string   `json:"geofenceIds,omitempty"`
	Notes                string     `json:"notes,omitempty"`
	CreatedAt            time.Time  `json:"createdAt"`
	UpdatedAt            time.Time  `json:"updatedAt"`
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
	ID          string    `json:"id"`
	TenantID    string    `json:"tenantId"`
	VehicleID   string    `json:"vehicleId"`
	AgreementID string    `json:"agreementId,omitempty"`
	Kind        string    `json:"kind"`
	StartAt     time.Time `json:"startAt"`
	EndAt       time.Time `json:"endAt"`
	Notes       string    `json:"notes,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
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

type CheckoutInput struct {
	CheckedOutAt *time.Time      `json:"checkedOutAt"`
	OdoKm        *float64        `json:"odoKm"`
	FuelLevel    string          `json:"fuelLevel"`
	PhotoKeys    []string        `json:"photoKeys"`
	SignatureKey string          `json:"signatureKey"`
	Checklist    map[string]any  `json:"checklist"`
	Notes        string          `json:"notes"`
}

type ReturnInput struct {
	ReturnedAt   *time.Time     `json:"returnedAt"`
	OdoKm        *float64       `json:"odoKm"`
	FuelLevel    string         `json:"fuelLevel"`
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

// Service is the rental application boundary (R1 registry + R2 ops + R3 limits).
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

	CheckoutAgreement(ctx context.Context, tenantID, id, actorID string, in CheckoutInput) (Checkout, error)
	GetCheckout(ctx context.Context, tenantID, agreementID string) (Checkout, error)
	ReturnAgreement(ctx context.Context, tenantID, id, actorID string, in ReturnInput) (Return, error)
	GetReturn(ctx context.Context, tenantID, agreementID string) (Return, error)
	ExtendAgreement(ctx context.Context, tenantID, id string, in ExtendInput) (Agreement, error)
	CreateDamageReport(ctx context.Context, tenantID, agreementID, actorID string, in CreateDamageInput) (DamageReport, error)
	ListDamageReports(ctx context.Context, tenantID, agreementID string) ([]DamageReport, error)

	SetAgreementLimits(ctx context.Context, tenantID, id string, in SetLimitsInput) (Agreement, error)
	ListAgreementGeofences(ctx context.Context, tenantID, agreementID string) ([]string, error)
	ListBreaches(ctx context.Context, tenantID, agreementID string) ([]LimitBreach, error)
	ListOverdueAgreements(ctx context.Context, tenantID string, limit int) ([]OverdueAgreement, error)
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
		days = float64(int(days+0.999999))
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
