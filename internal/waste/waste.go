// Package waste is O13 waste / municipal collection (WM1–WM4).
package waste

import (
	"context"
	"strings"
	"time"
)

const (
	ReportingWeekly    = "weekly"
	ReportingMonthly   = "monthly"
	ReportingQuarterly = "quarterly"

	// WeekdayMon … WeekdaySun are bitmask bits for Route.WeekdayMask (Mon=bit0).
	WeekdayMon      = 1 << 0
	WeekdayTue      = 1 << 1
	WeekdayWed      = 1 << 2
	WeekdayThu      = 1 << 3
	WeekdayFri      = 1 << 4
	WeekdaySat      = 1 << 5
	WeekdaySun      = 1 << 6
	WeekdayWeekdays = WeekdayMon | WeekdayTue | WeekdayWed | WeekdayThu | WeekdayFri

	RunScheduled  = "scheduled"
	RunInProgress = "in_progress"
	RunCompleted  = "completed"
	RunCancelled  = "cancelled"

	StopPending  = "pending"
	StopServiced = "serviced"
	StopSkipped  = "skipped"

	// DefaultDwellSec is D9 geofence/radius dwell before auto-service (seconds).
	DefaultDwellSec = 45

	VerifyDriverConfirm = "driver_confirm"
	VerifyDwell         = "dwell"

	EventArrived  = "arrived"
	EventServiced = "serviced"
	EventSkipped  = "skipped"

	MissReasonPendingAtComplete = "pending_at_complete"
	MissReasonEndOfWindow       = "end_of_window"

	AlertStopMissed      = "waste_stop_missed"
	AlertRouteIncomplete = "waste_route_incomplete"
)

// Contract is a municipal collection contract.
type Contract struct {
	ID              string     `json:"id"`
	TenantID        string     `json:"tenantId"`
	Name            string     `json:"name"`
	Municipality    string     `json:"municipality,omitempty"`
	Code            string     `json:"code,omitempty"`
	ReportingPeriod string     `json:"reportingPeriod"`
	SLANotes        string     `json:"slaNotes,omitempty"`
	StartsOn        *time.Time `json:"startsOn,omitempty"`
	EndsOn          *time.Time `json:"endsOn,omitempty"`
	Active          bool       `json:"active"`
	Notes           string     `json:"notes,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

// Route is a named collection route with weekday mask and defaults.
type Route struct {
	ID               string    `json:"id"`
	TenantID         string    `json:"tenantId"`
	ContractID       string    `json:"contractId,omitempty"`
	Name             string    `json:"name"`
	Code             string    `json:"code,omitempty"`
	DefaultVehicleID string    `json:"defaultVehicleId,omitempty"`
	DefaultDriverID  string    `json:"defaultDriverId,omitempty"`
	WeekdayMask      int       `json:"weekdayMask"`
	Active           bool      `json:"active"`
	Notes            string    `json:"notes,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

// Stop is an ordered collection stop (geofence and/or map pin + service radius).
type Stop struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenantId"`
	RouteID    string    `json:"routeId"`
	Seq        int       `json:"seq"`
	Name       string    `json:"name"`
	GeofenceID string    `json:"geofenceId,omitempty"`
	Lat        *float64  `json:"lat,omitempty"`
	Lng        *float64  `json:"lng,omitempty"`
	RadiusM    int       `json:"radiusM"`
	Notes      string    `json:"notes,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// Run is a run-day instance of a collection route.
type Run struct {
	ID          string     `json:"id"`
	TenantID    string     `json:"tenantId"`
	RouteID     string     `json:"routeId"`
	RouteName   string     `json:"routeName,omitempty"`
	VehicleID   string     `json:"vehicleId,omitempty"`
	DriverID    string     `json:"driverId,omitempty"`
	RunDate     string     `json:"runDate"`
	Status      string     `json:"status"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
	Notes       string     `json:"notes,omitempty"`
	StopCount   int        `json:"stopCount,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// RunStop is a snapshot of a route stop on a run.
type RunStop struct {
	RunID         string     `json:"runId"`
	StopID        string     `json:"stopId"`
	TenantID      string     `json:"tenantId"`
	Seq           int        `json:"seq"`
	Name          string     `json:"name"`
	GeofenceID    string     `json:"geofenceId,omitempty"`
	Lat           *float64   `json:"lat,omitempty"`
	Lng           *float64   `json:"lng,omitempty"`
	RadiusM       int        `json:"radiusM"`
	Status        string     `json:"status"`
	ServicedAt    *time.Time `json:"servicedAt,omitempty"`
	SkippedAt     *time.Time `json:"skippedAt,omitempty"`
	VerifyMethod      string     `json:"verifyMethod,omitempty"`
	EnteredAt         *time.Time `json:"enteredAt,omitempty"`
	EvidenceObjectKey string     `json:"evidenceObjectKey,omitempty"`
}

// Miss is a pending stop flagged after run complete or end-of-window.
type Miss struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenantId"`
	RunID      string    `json:"runId"`
	StopID     string    `json:"stopId"`
	RouteID    string    `json:"routeId,omitempty"`
	RouteName  string    `json:"routeName,omitempty"`
	ContractID string    `json:"contractId,omitempty"`
	RunDate    string    `json:"runDate"`
	StopName   string    `json:"stopName,omitempty"`
	Seq        int       `json:"seq"`
	Reason     string    `json:"reason"`
	VehicleID  string    `json:"vehicleId,omitempty"`
	AlertID    string    `json:"alertId,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

// RunProgress is the live progress board for one run.
type RunProgress struct {
	Run      Run       `json:"run"`
	Stops    []RunStop `json:"stops"`
	Total    int       `json:"total"`
	Pending  int       `json:"pending"`
	Serviced int       `json:"serviced"`
	Skipped  int       `json:"skipped"`
}

type CreateContractInput struct {
	Name            string `json:"name"`
	Municipality    string `json:"municipality"`
	Code            string `json:"code"`
	ReportingPeriod string `json:"reportingPeriod"`
	SLANotes        string `json:"slaNotes"`
	StartsOn        string `json:"startsOn"` // YYYY-MM-DD
	EndsOn          string `json:"endsOn"`
	Active          *bool  `json:"active"`
	Notes           string `json:"notes"`
}

type PatchContractInput struct {
	Name            *string `json:"name"`
	Municipality    *string `json:"municipality"`
	Code            *string `json:"code"`
	ReportingPeriod *string `json:"reportingPeriod"`
	SLANotes        *string `json:"slaNotes"`
	StartsOn        *string `json:"startsOn"`
	EndsOn          *string `json:"endsOn"`
	Active          *bool   `json:"active"`
	Notes           *string `json:"notes"`
}

type CreateRouteInput struct {
	ContractID       string `json:"contractId"`
	Name             string `json:"name"`
	Code             string `json:"code"`
	DefaultVehicleID string `json:"defaultVehicleId"`
	DefaultDriverID  string `json:"defaultDriverId"`
	WeekdayMask      *int   `json:"weekdayMask"`
	Active           *bool  `json:"active"`
	Notes            string `json:"notes"`
}

type PatchRouteInput struct {
	ContractID       *string `json:"contractId"`
	Name             *string `json:"name"`
	Code             *string `json:"code"`
	DefaultVehicleID *string `json:"defaultVehicleId"`
	DefaultDriverID  *string `json:"defaultDriverId"`
	WeekdayMask      *int    `json:"weekdayMask"`
	Active           *bool   `json:"active"`
	Notes            *string `json:"notes"`
}

type CreateStopInput struct {
	Seq        *int     `json:"seq"`
	Name       string   `json:"name"`
	GeofenceID string   `json:"geofenceId"`
	Lat        *float64 `json:"lat"`
	Lng        *float64 `json:"lng"`
	RadiusM    *int     `json:"radiusM"`
	Notes      string   `json:"notes"`
}

type PatchStopInput struct {
	Name       *string  `json:"name"`
	GeofenceID *string  `json:"geofenceId"`
	Lat        *float64 `json:"lat"`
	Lng        *float64 `json:"lng"`
	RadiusM    *int     `json:"radiusM"`
	Notes      *string  `json:"notes"`
	Seq        *int     `json:"seq"`
}

type ReorderStopsInput struct {
	StopIDs []string `json:"stopIds"`
}

type RouteListFilter struct {
	ContractID string
	Active     *bool
	Limit      int
}

type GenerateRunsInput struct {
	Date     string   `json:"date"` // YYYY-MM-DD; default today UTC
	RouteIDs []string `json:"routeIds"`
}

type RunListFilter struct {
	Date     string
	Status   string
	RouteID  string
	DriverID string
	Limit    int
}

type PatchRunInput struct {
	VehicleID *string `json:"vehicleId"`
	DriverID  *string `json:"driverId"`
	Notes     *string `json:"notes"`
	Status    *string `json:"status"` // cancel / admin transitions
}

type ServiceStopInput struct {
	// Method is driver_confirm (default) or dwell (worker).
	Method string   `json:"method"`
	Lat    *float64 `json:"lat"`
	Lng    *float64 `json:"lng"`
	Notes  string   `json:"notes"`
	// EvidenceObjectKey is set by HTTP after optional photo upload (WM4).
	EvidenceObjectKey string `json:"evidenceObjectKey,omitempty"`
}

// CompletionReportOpts filters contract completion by run_date window.
type CompletionReportOpts struct {
	ContractID string
	From       string // YYYY-MM-DD inclusive
	To         string // YYYY-MM-DD inclusive
}

// CompletionReportRow is one stop outcome in a contract completion window.
type CompletionReportRow struct {
	RunID             string `json:"runId"`
	RunDate           string `json:"runDate"`
	RouteID           string `json:"routeId"`
	RouteName         string `json:"routeName,omitempty"`
	StopID            string `json:"stopId"`
	StopName          string `json:"stopName,omitempty"`
	Seq               int    `json:"seq"`
	Status            string `json:"status"`
	VerifyMethod      string `json:"verifyMethod,omitempty"`
	EvidenceObjectKey string `json:"evidenceObjectKey,omitempty"`
	MissReason        string `json:"missReason,omitempty"`
}

// CompletionReport aggregates serviced / skipped / missed stops for a contract.
type CompletionReport struct {
	ContractID   string                `json:"contractId"`
	ContractName string                `json:"contractName,omitempty"`
	Municipality string                `json:"municipality,omitempty"`
	From         string                `json:"from"`
	To           string                `json:"to"`
	Runs         int                   `json:"runs"`
	StopsTotal   int                   `json:"stopsTotal"`
	Serviced     int                   `json:"serviced"`
	Skipped      int                   `json:"skipped"`
	Missed       int                   `json:"missed"`
	Pending      int                   `json:"pending"`
	WithEvidence int                   `json:"withEvidence"`
	Items        []CompletionReportRow `json:"items"`
}

type SkipStopInput struct {
	Notes string `json:"notes"`
}

type MissListFilter struct {
	Date     string
	RouteID  string
	RunID    string
	Contract string
	Limit    int
}

// NormalizeReportingPeriod returns a valid period or monthly default.
func NormalizeReportingPeriod(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case ReportingWeekly:
		return ReportingWeekly
	case ReportingQuarterly:
		return ReportingQuarterly
	default:
		return ReportingMonthly
	}
}

// NormalizeWeekdayMask clamps to 0–127; empty/nil callers should pass WeekdayWeekdays.
func NormalizeWeekdayMask(mask int) int {
	if mask < 0 {
		return 0
	}
	if mask > 127 {
		return 127
	}
	return mask
}

// RouteRunsOn reports whether mask includes day (UTC calendar date).
func RouteRunsOn(mask int, day time.Time) bool {
	var bit int
	switch day.Weekday() {
	case time.Monday:
		bit = WeekdayMon
	case time.Tuesday:
		bit = WeekdayTue
	case time.Wednesday:
		bit = WeekdayWed
	case time.Thursday:
		bit = WeekdayThu
	case time.Friday:
		bit = WeekdayFri
	case time.Saturday:
		bit = WeekdaySat
	case time.Sunday:
		bit = WeekdaySun
	}
	return (NormalizeWeekdayMask(mask) & bit) != 0
}

// NormalizeRunStatus returns a known run status or empty.
func NormalizeRunStatus(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case RunScheduled:
		return RunScheduled
	case RunInProgress, "in-progress":
		return RunInProgress
	case RunCompleted:
		return RunCompleted
	case RunCancelled, "canceled":
		return RunCancelled
	default:
		return ""
	}
}

// NormalizeVerifyMethod returns driver_confirm | dwell or empty for invalid.
func NormalizeVerifyMethod(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", VerifyDriverConfirm, "confirm", "driver":
		return VerifyDriverConfirm
	case VerifyDwell, "geofence_dwell":
		return VerifyDwell
	default:
		return ""
	}
}

// Service is the waste registry + run-day + verify/misses + reports surface (WM1–WM4).
type Service interface {
	ListContracts(ctx context.Context, tenantID string) ([]Contract, error)
	GetContract(ctx context.Context, tenantID, id string) (Contract, error)
	CreateContract(ctx context.Context, tenantID string, in CreateContractInput) (Contract, error)
	PatchContract(ctx context.Context, tenantID, id string, in PatchContractInput) (Contract, error)

	ListRoutes(ctx context.Context, tenantID string, f RouteListFilter) ([]Route, error)
	GetRoute(ctx context.Context, tenantID, id string) (Route, error)
	CreateRoute(ctx context.Context, tenantID string, in CreateRouteInput) (Route, error)
	PatchRoute(ctx context.Context, tenantID, id string, in PatchRouteInput) (Route, error)

	ListStops(ctx context.Context, tenantID, routeID string) ([]Stop, error)
	GetStop(ctx context.Context, tenantID, stopID string) (Stop, error)
	CreateStop(ctx context.Context, tenantID, routeID string, in CreateStopInput) (Stop, error)
	PatchStop(ctx context.Context, tenantID, stopID string, in PatchStopInput) (Stop, error)
	DeleteStop(ctx context.Context, tenantID, stopID string) error
	ReorderStops(ctx context.Context, tenantID, routeID string, in ReorderStopsInput) ([]Stop, error)

	GenerateRuns(ctx context.Context, tenantID string, in GenerateRunsInput) ([]Run, error)
	ListRuns(ctx context.Context, tenantID string, f RunListFilter) ([]Run, error)
	GetRun(ctx context.Context, tenantID, id string) (Run, error)
	PatchRun(ctx context.Context, tenantID, id string, in PatchRunInput) (Run, error)
	StartRun(ctx context.Context, tenantID, id string) (Run, error)
	CompleteRun(ctx context.Context, tenantID, id string) (Run, error)
	GetRunProgress(ctx context.Context, tenantID, id string) (RunProgress, error)

	ServiceStop(ctx context.Context, tenantID, runID, stopID string, in ServiceStopInput) (RunStop, error)
	SkipStop(ctx context.Context, tenantID, runID, stopID string, in SkipStopInput) (RunStop, error)
	ListMisses(ctx context.Context, tenantID string, f MissListFilter) ([]Miss, error)
	StopEvidenceObjectKey(ctx context.Context, tenantID, runID, stopID string) (string, error)
	CompletionReport(ctx context.Context, tenantID string, opts CompletionReportOpts) (CompletionReport, error)

	// Worker / progress helpers
	TenantHasWaste(ctx context.Context, tenantID string) (bool, error)
	ListActiveRunStopsByVehicle(ctx context.Context, tenantID, vehicleID string) ([]RunStop, error)
	MarkStopEntered(ctx context.Context, tenantID, runID, stopID string, at time.Time, vehicleID string, lat, lng *float64) error
	ClearStopEntered(ctx context.Context, tenantID, runID, stopID string) error
	ListRunsNeedingMissSweep(ctx context.Context, beforeDate string, limit int) ([]Run, error)
	SweepRunMisses(ctx context.Context, tenantID, runID, reason string) (int, error)
}
