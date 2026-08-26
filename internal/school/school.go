package school

import (
	"context"
	"strings"
	"time"
)

const (
	StudentActive   = "active"
	StudentInactive = "inactive"

	AssignmentActive   = "active"
	AssignmentInactive = "inactive"

	PositionSourceTracker = "tracker"
	PositionSourcePhone   = "phone"
	PositionSourceHybrid  = "hybrid"

	DefaultPrecisionM = 50

	RunScheduled  = "scheduled"
	RunInProgress = "in_progress"
	RunCompleted  = "completed"
	RunCancelled  = "cancelled"

	StopPending  = "pending"
	StopArrived  = "arrived"
	StopDeparted = "departed"

	AttendanceBoard  = "board"
	AttendanceAlight = "alight"
	AttendanceAbsent = "absent"
	AttendanceNoShow = "no_show"

	AttendanceSourceDriver = "driver_app"
	AttendanceSourceAdmin  = "admin"
	AttendanceSourceGeo    = "geo"

	ExceptionNoService = "no_service"
	ExceptionAltRoute  = "alt_route"
)

// Student is a school passenger registry record.
type Student struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenantId"`
	FirstName    string    `json:"firstName"`
	LastName     string    `json:"lastName"`
	ExternalRef  string    `json:"externalRef,omitempty"`
	Grade        string    `json:"grade,omitempty"`
	ClassName    string    `json:"className,omitempty"`
	Status       string    `json:"status"`
	MedicalNotes string    `json:"medicalNotes,omitempty"`
	Notes        string    `json:"notes,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// Guardian is a parent/contact for one or more students.
type Guardian struct {
	ID              string     `json:"id"`
	TenantID        string     `json:"tenantId"`
	Name            string     `json:"name"`
	Email           string     `json:"email,omitempty"`
	Phone           string     `json:"phone,omitempty"`
	NotifyEmail     bool       `json:"notifyEmail"`
	NotifySMS       bool       `json:"notifySms"`
	NotifyPush      bool       `json:"notifyPush"`
	NotifyBoarded   bool       `json:"notifyBoarded"`
	NotifyArrival   bool       `json:"notifyArrival"`
	NotifyMissed    bool       `json:"notifyMissed"`
	QuietHoursStart string     `json:"quietHoursStart,omitempty"`
	QuietHoursEnd   string     `json:"quietHoursEnd,omitempty"`
	Notes           string     `json:"notes,omitempty"`
	LastInvitedAt   *time.Time `json:"lastInvitedAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

// GuardianLink connects a student to a guardian.
type GuardianLink struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"tenantId"`
	StudentID       string    `json:"studentId"`
	GuardianID      string    `json:"guardianId"`
	Relationship    string    `json:"relationship"`
	PrimaryContact  bool      `json:"primaryContact"`
	CreatedAt       time.Time `json:"createdAt"`
}

// Route is a named school bus route.
type Route struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenantId"`
	Name      string    `json:"name"`
	Code      string    `json:"code,omitempty"`
	Direction string    `json:"direction"`
	Active    bool      `json:"active"`
	Notes     string    `json:"notes,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Stop is an ordered stop on a route.
type Stop struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenantId"`
	RouteID     string    `json:"routeId"`
	Seq         int       `json:"seq"`
	Name        string    `json:"name"`
	SiteID      string    `json:"siteId,omitempty"`
	Lat         *float64  `json:"lat,omitempty"`
	Lng         *float64  `json:"lng,omitempty"`
	WindowStart string    `json:"windowStart,omitempty"`
	WindowEnd   string    `json:"windowEnd,omitempty"`
	GeofenceID  string    `json:"geofenceId,omitempty"`
	RadiusM     int       `json:"radiusM"`
	Notes       string    `json:"notes,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// Assignment binds a vehicle + driver to a route for a date window.
type Assignment struct {
	ID            string     `json:"id"`
	TenantID      string     `json:"tenantId"`
	RouteID       string     `json:"routeId"`
	VehicleID     string     `json:"vehicleId,omitempty"`
	DriverID      string     `json:"driverId,omitempty"`
	Status        string     `json:"status"`
	EffectiveFrom *time.Time `json:"effectiveFrom,omitempty"`
	EffectiveTo   *time.Time `json:"effectiveTo,omitempty"`
	Notes         string     `json:"notes,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

// TenantSettings holds school transport policy for a tenant (D3/D4 + S4 safety).
type TenantSettings struct {
	TenantID                string    `json:"tenantId"`
	PositionSource          string    `json:"positionSource"`
	PrecisionM              int       `json:"precisionM"`
	ShareMedicalWithDriver  bool      `json:"shareMedicalWithDriver"`
	AutoBoard               bool      `json:"autoBoard"`
	CorridorRadiusM         int       `json:"corridorRadiusM"`
	ArrivalImminentM        int       `json:"arrivalImminentM"`
	NotifyParentOnDeviation bool      `json:"notifyParentOnDeviation"`
	UpdatedAt               time.Time `json:"updatedAt"`
}

// CalendarException is a holiday (no service) or alternate-route day.
type CalendarException struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenantId"`
	Date      string    `json:"date"` // YYYY-MM-DD
	Kind      string    `json:"kind"` // no_service | alt_route
	RouteID   string    `json:"routeId,omitempty"`
	AltRouteID string   `json:"altRouteId,omitempty"`
	Name      string    `json:"name,omitempty"`
	Notes     string    `json:"notes,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// AttendanceReportRow aggregates boarding outcomes for a student in a date window.
type AttendanceReportRow struct {
	StudentID     string `json:"studentId"`
	StudentName   string `json:"studentName"`
	Grade         string `json:"grade,omitempty"`
	ClassName     string `json:"className,omitempty"`
	RunDays       int    `json:"runDays"`
	BoardedCount  int    `json:"boardedCount"`
	AlightedCount int    `json:"alightedCount"`
	AbsentCount   int    `json:"absentCount"`
	NoShowCount   int    `json:"noShowCount"`
}

// OnTimeReportRow is one stop arrival vs scheduled window.
type OnTimeReportRow struct {
	Date         string     `json:"date"`
	RunID        string     `json:"runId"`
	RouteID      string     `json:"routeId"`
	RouteName    string     `json:"routeName"`
	StopID       string     `json:"stopId"`
	StopName     string     `json:"stopName"`
	WindowStart  string     `json:"windowStart,omitempty"`
	WindowEnd    string     `json:"windowEnd,omitempty"`
	ArrivedAt    *time.Time `json:"arrivedAt,omitempty"`
	DelayMinutes *int       `json:"delayMinutes,omitempty"`
	OnTime       *bool      `json:"onTime,omitempty"`
	Status       string     `json:"status"`
}

// Run is a materialized run-day instance of an assignment.
type Run struct {
	ID           string     `json:"id"`
	TenantID     string     `json:"tenantId"`
	AssignmentID string     `json:"assignmentId"`
	RouteID      string     `json:"routeId"`
	VehicleID    string     `json:"vehicleId,omitempty"`
	DriverID     string     `json:"driverId,omitempty"`
	RunDate      string     `json:"runDate"` // YYYY-MM-DD
	Status       string     `json:"status"`
	StartedAt    *time.Time `json:"startedAt,omitempty"`
	CompletedAt  *time.Time `json:"completedAt,omitempty"`
	Notes        string     `json:"notes,omitempty"`
	SOSAlertID   string     `json:"sosAlertId,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

// RunStop tracks arrive/depart status for a stop on a run.
type RunStop struct {
	RunID      string     `json:"runId"`
	StopID     string     `json:"stopId"`
	TenantID   string     `json:"tenantId"`
	Seq        int        `json:"seq"`
	Status     string     `json:"status"`
	ArrivedAt  *time.Time `json:"arrivedAt,omitempty"`
	DepartedAt *time.Time `json:"departedAt,omitempty"`
}

// Attendance is a boarding/alight/absent record for a student on a run.
type Attendance struct {
	ID             string    `json:"id"`
	TenantID       string    `json:"tenantId"`
	RunID          string    `json:"runId"`
	StudentID      string    `json:"studentId"`
	StopID         string    `json:"stopId"`
	Action         string    `json:"action"`
	Source         string    `json:"source"`
	Note           string    `json:"note,omitempty"`
	RecordedAt     time.Time `json:"recordedAt"`
	IdempotencyKey string    `json:"idempotencyKey,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
}

// DriverProfile is returned by GET /school/driver/me.
type DriverProfile struct {
	DriverID               string `json:"driverId"`
	VehicleID              string `json:"vehicleId,omitempty"`
	PositionSource         string `json:"positionSource"`
	PhoneTrackingEligible  bool   `json:"phoneTrackingEligible"`
	ShareMedicalWithDriver bool   `json:"shareMedicalWithDriver"`
}

// BoardStudent is a passenger row on the driver board.
type BoardStudent struct {
	ID           string      `json:"id"`
	DisplayName  string      `json:"displayName"`
	PhotoURL     *string     `json:"photoUrl"`
	MedicalNotes string      `json:"medicalNotes,omitempty"`
	Attendance   *Attendance `json:"attendance"`
}

// BoardStop is an ordered stop on the driver board.
type BoardStop struct {
	ID          string         `json:"id"`
	Seq         int            `json:"seq"`
	Name        string         `json:"name"`
	Lat         *float64       `json:"lat,omitempty"`
	Lng         *float64       `json:"lng,omitempty"`
	RadiusM     int            `json:"radiusM"`
	WindowStart string         `json:"windowStart,omitempty"`
	WindowEnd   string         `json:"windowEnd,omitempty"`
	Status      string         `json:"status"`
	ArrivedAt   *time.Time     `json:"arrivedAt,omitempty"`
	DepartedAt  *time.Time     `json:"departedAt,omitempty"`
	Students    []BoardStudent `json:"students"`
}

// RunBoard is the driver run board payload.
type RunBoard struct {
	RunID          string      `json:"runId"`
	Status         string      `json:"status"`
	RunDate        string      `json:"runDate"`
	Route          RouteBrief  `json:"route"`
	Vehicle        VehicleBrief `json:"vehicle"`
	PositionSource string      `json:"positionSource"`
	Stops          []BoardStop `json:"stops"`
}

// RouteBrief is a compact route label for boards.
type RouteBrief struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Code string `json:"code,omitempty"`
}

// VehicleBrief is a compact vehicle label for boards.
type VehicleBrief struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type CreateStudentInput struct {
	FirstName    string `json:"firstName"`
	LastName     string `json:"lastName"`
	ExternalRef  string `json:"externalRef"`
	Grade        string `json:"grade"`
	ClassName    string `json:"className"`
	Status       string `json:"status"`
	MedicalNotes string `json:"medicalNotes"`
	Notes        string `json:"notes"`
}

type PatchStudentInput struct {
	FirstName    *string `json:"firstName"`
	LastName     *string `json:"lastName"`
	ExternalRef  *string `json:"externalRef"`
	Grade        *string `json:"grade"`
	ClassName    *string `json:"className"`
	Status       *string `json:"status"`
	MedicalNotes *string `json:"medicalNotes"`
	Notes        *string `json:"notes"`
}

type CreateGuardianInput struct {
	Name        string `json:"name"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	NotifyEmail *bool  `json:"notifyEmail"`
	NotifySMS   *bool  `json:"notifySms"`
	NotifyPush  *bool  `json:"notifyPush"`
	Notes       string `json:"notes"`
}

type PatchGuardianInput struct {
	Name        *string `json:"name"`
	Email       *string `json:"email"`
	Phone       *string `json:"phone"`
	NotifyEmail *bool   `json:"notifyEmail"`
	NotifySMS   *bool   `json:"notifySms"`
	NotifyPush  *bool   `json:"notifyPush"`
	Notes       *string `json:"notes"`
}

type LinkGuardianInput struct {
	GuardianID     string `json:"guardianId"`
	Relationship   string `json:"relationship"`
	PrimaryContact bool   `json:"primaryContact"`
}

type CreateRouteInput struct {
	Name      string `json:"name"`
	Code      string `json:"code"`
	Direction string `json:"direction"`
	Active    *bool  `json:"active"`
	Notes     string `json:"notes"`
}

type PatchRouteInput struct {
	Name      *string `json:"name"`
	Code      *string `json:"code"`
	Direction *string `json:"direction"`
	Active    *bool   `json:"active"`
	Notes     *string `json:"notes"`
}

type CreateStopInput struct {
	Seq         *int     `json:"seq"`
	Name        string   `json:"name"`
	SiteID      string   `json:"siteId"`
	Lat         *float64 `json:"lat"`
	Lng         *float64 `json:"lng"`
	WindowStart string   `json:"windowStart"`
	WindowEnd   string   `json:"windowEnd"`
	GeofenceID  string   `json:"geofenceId"`
	RadiusM     *int     `json:"radiusM"`
	Notes       string   `json:"notes"`
}

type PatchStopInput struct {
	Name        *string  `json:"name"`
	SiteID      *string  `json:"siteId"`
	Lat         *float64 `json:"lat"`
	Lng         *float64 `json:"lng"`
	WindowStart *string  `json:"windowStart"`
	WindowEnd   *string  `json:"windowEnd"`
	GeofenceID  *string  `json:"geofenceId"`
	RadiusM     *int     `json:"radiusM"`
	Notes       *string  `json:"notes"`
	Seq         *int     `json:"seq"`
}

type ReorderStopsInput struct {
	StopIDs []string `json:"stopIds"`
}

type SetPassengersInput struct {
	StudentIDs []string `json:"studentIds"`
}

type CreateAssignmentInput struct {
	RouteID       string     `json:"routeId"`
	VehicleID     string     `json:"vehicleId"`
	DriverID      string     `json:"driverId"`
	Status        string     `json:"status"`
	EffectiveFrom *time.Time `json:"effectiveFrom"`
	EffectiveTo   *time.Time `json:"effectiveTo"`
	Notes         string     `json:"notes"`
}

type PatchAssignmentInput struct {
	RouteID       *string    `json:"routeId"`
	VehicleID     *string    `json:"vehicleId"`
	DriverID      *string    `json:"driverId"`
	Status        *string    `json:"status"`
	EffectiveFrom *time.Time `json:"effectiveFrom"`
	EffectiveTo   *time.Time `json:"effectiveTo"`
	ClearFrom     bool       `json:"-"`
	ClearTo       bool       `json:"-"`
	Notes         *string    `json:"notes"`
}

type PatchSettingsInput struct {
	PositionSource          *string `json:"positionSource"`
	PrecisionM              *int    `json:"precisionM"`
	ShareMedicalWithDriver  *bool   `json:"shareMedicalWithDriver"`
	AutoBoard               *bool   `json:"autoBoard"`
	CorridorRadiusM         *int    `json:"corridorRadiusM"`
	ArrivalImminentM        *int    `json:"arrivalImminentM"`
	NotifyParentOnDeviation *bool   `json:"notifyParentOnDeviation"`
}

type MaterializeRunsInput struct {
	Date         string `json:"date"` // YYYY-MM-DD; default today UTC
	RouteID      string `json:"routeId"`
	AssignmentID string `json:"assignmentId"`
}

type PatchRunInput struct {
	Status *string `json:"status"`
	Notes  *string `json:"notes"`
}

type AttendanceInput struct {
	StudentID      string     `json:"studentId"`
	StopID         string     `json:"stopId"`
	Action         string     `json:"action"`
	At             *time.Time `json:"at"`
	Note           string     `json:"note"`
	IdempotencyKey string     `json:"idempotencyKey"`
	Source         string     `json:"source"`
}

type AttendanceBatchInput struct {
	Items []AttendanceInput `json:"items"`
}

type SOSInput struct {
	Note string   `json:"note"`
	Lat  *float64 `json:"lat"`
	Lng  *float64 `json:"lng"`
}

const (
	// PushAppOstoulDriver is the Ostoul Driver store app (D10). Replaces legacy school_driver.
	PushAppOstoulDriver = "ostoul_driver"
	PushAppSchoolParent = "school_parent"
	PushAppFleetManager = "fleet_manager"
	PushAppOstoulInstall = "ostoul_install"
	// PushAppSchoolDriver is the pre-M0 id; rejected on write after migration 000112.
	PushAppSchoolDriver = "school_driver"
	PushSubjectUser     = "user"
	PushSubjectDriver   = "driver_user"
	PushSubjectGuardian = "guardian"
	PushPlatformIOS     = "ios"
	PushPlatformAndroid = "android"
)

// PushToken is an FCM/APNs registration for a native Ostoul app.
type PushToken struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenantId"`
	SubjectType string    `json:"subjectType"`
	SubjectID   string    `json:"subjectId"`
	Platform    string    `json:"platform"`
	Token       string    `json:"token"`
	AppID       string    `json:"appId"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type RegisterPushTokenInput struct {
	Platform string `json:"platform"`
	Token    string `json:"token"`
	// AppID is required for org /auth/me/push-tokens; ignored when the route pins app_id.
	AppID string `json:"appId,omitempty"`
}

type InviteGuardianInput struct {
	// Optional note for ops; not emailed in MVP.
	Note string `json:"note"`
}

// InviteResult is returned after admin invite (deep-link + web URL for QR / copy).
type InviteResult struct {
	Guardian  Guardian `json:"guardian"`
	InviteURL string   `json:"inviteUrl"`
	DeepLink  string   `json:"deepLink"`
	ExpiresIn int      `json:"expiresIn"` // seconds
}

type CreateCalendarExceptionInput struct {
	Date       string `json:"date"`
	Kind       string `json:"kind"`
	RouteID    string `json:"routeId"`
	AltRouteID string `json:"altRouteId"`
	Name       string `json:"name"`
	Notes      string `json:"notes"`
}

type PatchCalendarExceptionInput struct {
	Date       *string `json:"date"`
	Kind       *string `json:"kind"`
	RouteID    *string `json:"routeId"`
	AltRouteID *string `json:"altRouteId"`
	Name       *string `json:"name"`
	Notes      *string `json:"notes"`
}

type CalendarExceptionListFilter struct {
	From    string // YYYY-MM-DD
	To      string // YYYY-MM-DD
	RouteID string
	Kind    string
	Limit   int
}

type AttendanceReportFilter struct {
	From      string // YYYY-MM-DD
	To        string // YYYY-MM-DD
	RouteID   string
	StudentID string
	Limit     int
}

type OnTimeReportFilter struct {
	From    string // YYYY-MM-DD
	To      string // YYYY-MM-DD
	RouteID string
	Limit   int
}

type ParentMagicLinkRequest struct {
	Email string `json:"email"`
}

type ParentMagicLinkVerify struct {
	Token string `json:"token"`
}

// ParentAuthResult is returned after magic-link verify (access + refresh).
type ParentAuthResult struct {
	AccessToken      string `json:"accessToken"`
	TokenType        string `json:"tokenType"`
	ExpiresIn        int    `json:"expiresIn"`
	RefreshToken     string `json:"refreshToken,omitempty"`
	RefreshExpiresIn int    `json:"refreshExpiresIn,omitempty"`
	Guardian         Guardian `json:"guardian"`
}

// ParentStudent is a privacy-safe linked child for the Parent app.
type ParentStudent struct {
	ID             string `json:"id"`
	DisplayName    string `json:"displayName"`
	FirstName      string `json:"firstName"`
	LastName       string `json:"lastName"`
	Grade          string `json:"grade,omitempty"`
	ClassName      string `json:"className,omitempty"`
	Status         string `json:"status"`
	Relationship   string `json:"relationship,omitempty"`
	PrimaryContact bool   `json:"primaryContact"`
}

// ParentMe is GET /school/parent/me.
type ParentMe struct {
	Guardian    Guardian        `json:"guardian"`
	Students    []ParentStudent `json:"students"`
	Preferences ParentPreferences `json:"preferences"`
}

// ParentPreferences are guardian notification prefs (PATCH /me/preferences).
type ParentPreferences struct {
	NotifyEmail     bool   `json:"notifyEmail"`
	NotifySMS       bool   `json:"notifySms"`
	NotifyPush      bool   `json:"notifyPush"`
	NotifyBoarded   bool   `json:"notifyBoarded"`
	NotifyArrival   bool   `json:"notifyArrival"`
	NotifyMissed    bool   `json:"notifyMissed"`
	QuietHoursStart string `json:"quietHoursStart,omitempty"`
	QuietHoursEnd   string `json:"quietHoursEnd,omitempty"`
}

// PatchParentPreferencesInput updates guardian prefs from the Parent app.
type PatchParentPreferencesInput struct {
	NotifyEmail     *bool   `json:"notifyEmail"`
	NotifySMS       *bool   `json:"notifySms"`
	NotifyPush      *bool   `json:"notifyPush"`
	NotifyBoarded   *bool   `json:"notifyBoarded"`
	NotifyArrival   *bool   `json:"notifyArrival"`
	NotifyMissed    *bool   `json:"notifyMissed"`
	QuietHoursStart *string `json:"quietHoursStart"`
	QuietHoursEnd   *string `json:"quietHoursEnd"`
}

// ParentAttendanceSnap is a compact attendance status for parent today/live.
type ParentAttendanceSnap struct {
	Status    string     `json:"status"` // waiting | boarded | alighted | absent | no_show
	Action    string     `json:"action,omitempty"`
	BoardedAt *time.Time `json:"boardedAt"`
	RecordedAt *time.Time `json:"recordedAt,omitempty"`
}

// ParentStop is the child's pickup/drop stop (no other students).
type ParentStop struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Kind string   `json:"kind"` // stop
	Lat  *float64 `json:"lat,omitempty"`
	Lng  *float64 `json:"lng,omitempty"`
	Seq  int      `json:"seq,omitempty"`
}

// ParentToday is GET /school/parent/students/{id}/today.
type ParentToday struct {
	StudentID  string                `json:"studentId"`
	Date       string                `json:"date"`
	RunID      string                `json:"runId,omitempty"`
	RunStatus  string                `json:"runStatus,omitempty"`
	Route      *RouteBrief           `json:"route,omitempty"`
	Stop       *ParentStop           `json:"stop,omitempty"`
	Attendance *ParentAttendanceSnap `json:"attendance,omitempty"`
}

// ParentLiveVehicle is snapped vehicle location for parent live.
type ParentLiveVehicle struct {
	Lat        float64   `json:"lat"`
	Lng        float64   `json:"lng"`
	UpdatedAt  time.Time `json:"updatedAt"`
	PrecisionM int       `json:"precisionM"`
}

// ParentLive is GET /school/parent/students/{id}/live (poll primary — D9).
type ParentLive struct {
	StudentID  string                `json:"studentId"`
	RunID      string                `json:"runId,omitempty"`
	RunStatus  string                `json:"runStatus,omitempty"`
	Vehicle    *ParentLiveVehicle    `json:"vehicle,omitempty"`
	Target     *ParentStop           `json:"target,omitempty"`
	DistanceM  *float64              `json:"distanceM,omitempty"`
	EtaAt      *time.Time            `json:"etaAt,omitempty"`
	EtaSource  string                `json:"etaSource,omitempty"` // osrm | haversine (free-flow when osrm)
	Attendance *ParentAttendanceSnap `json:"attendance,omitempty"`
}

// ParentAttendanceFilter scopes attendance history.
type ParentAttendanceFilter struct {
	From  string // YYYY-MM-DD
	To    string // YYYY-MM-DD
	Limit int
}

type StudentListFilter struct {
	Q      string
	Status string
	Limit  int
}

type GuardianListFilter struct {
	Q     string
	Limit int
}

type RouteListFilter struct {
	Active *bool
	Limit  int
}

type AssignmentListFilter struct {
	Status    string
	RouteID   string
	VehicleID string
	DriverID  string
	Limit     int
}

type RunListFilter struct {
	Date      string // YYYY-MM-DD
	Status    string
	RouteID   string
	DriverID  string
	VehicleID string
	Limit     int
}

// Service is the school registry + run-day API (S1 + S2).
type Service interface {
	CreateStudent(ctx context.Context, tenantID string, in CreateStudentInput) (Student, error)
	GetStudent(ctx context.Context, tenantID, id string) (Student, error)
	ListStudents(ctx context.Context, tenantID string, f StudentListFilter) ([]Student, error)
	PatchStudent(ctx context.Context, tenantID, id string, in PatchStudentInput) (Student, error)

	CreateGuardian(ctx context.Context, tenantID string, in CreateGuardianInput) (Guardian, error)
	GetGuardian(ctx context.Context, tenantID, id string) (Guardian, error)
	ListGuardians(ctx context.Context, tenantID string, f GuardianListFilter) ([]Guardian, error)
	PatchGuardian(ctx context.Context, tenantID, id string, in PatchGuardianInput) (Guardian, error)

	LinkGuardian(ctx context.Context, tenantID, studentID string, in LinkGuardianInput) (GuardianLink, error)
	UnlinkGuardian(ctx context.Context, tenantID, studentID, guardianID string) error
	ListStudentGuardians(ctx context.Context, tenantID, studentID string) ([]GuardianLink, error)
	ListGuardianStudents(ctx context.Context, tenantID, guardianID string) ([]GuardianLink, error)

	CreateRoute(ctx context.Context, tenantID string, in CreateRouteInput) (Route, error)
	GetRoute(ctx context.Context, tenantID, id string) (Route, error)
	ListRoutes(ctx context.Context, tenantID string, f RouteListFilter) ([]Route, error)
	PatchRoute(ctx context.Context, tenantID, id string, in PatchRouteInput) (Route, error)

	CreateStop(ctx context.Context, tenantID, routeID string, in CreateStopInput) (Stop, error)
	GetStop(ctx context.Context, tenantID, stopID string) (Stop, error)
	PatchStop(ctx context.Context, tenantID, stopID string, in PatchStopInput) (Stop, error)
	DeleteStop(ctx context.Context, tenantID, stopID string) error
	ListStops(ctx context.Context, tenantID, routeID string) ([]Stop, error)
	ReorderStops(ctx context.Context, tenantID, routeID string, in ReorderStopsInput) ([]Stop, error)
	SetStopPassengers(ctx context.Context, tenantID, stopID string, in SetPassengersInput) ([]string, error)
	ListStopPassengers(ctx context.Context, tenantID, stopID string) ([]string, error)

	CreateAssignment(ctx context.Context, tenantID string, in CreateAssignmentInput) (Assignment, error)
	GetAssignment(ctx context.Context, tenantID, id string) (Assignment, error)
	ListAssignments(ctx context.Context, tenantID string, f AssignmentListFilter) ([]Assignment, error)
	PatchAssignment(ctx context.Context, tenantID, id string, in PatchAssignmentInput) (Assignment, error)

	GetSettings(ctx context.Context, tenantID string) (TenantSettings, error)
	PatchSettings(ctx context.Context, tenantID string, in PatchSettingsInput) (TenantSettings, error)
	ListSafetyAlerts(ctx context.Context, tenantID, status string, limit int) ([]SafetyAlert, error)

	CreateCalendarException(ctx context.Context, tenantID string, in CreateCalendarExceptionInput) (CalendarException, error)
	GetCalendarException(ctx context.Context, tenantID, id string) (CalendarException, error)
	ListCalendarExceptions(ctx context.Context, tenantID string, f CalendarExceptionListFilter) ([]CalendarException, error)
	PatchCalendarException(ctx context.Context, tenantID, id string, in PatchCalendarExceptionInput) (CalendarException, error)
	DeleteCalendarException(ctx context.Context, tenantID, id string) error

	ListAttendanceReport(ctx context.Context, tenantID string, f AttendanceReportFilter) ([]AttendanceReportRow, error)
	ListOnTimeReport(ctx context.Context, tenantID string, f OnTimeReportFilter) ([]OnTimeReportRow, error)

	MaterializeRuns(ctx context.Context, tenantID string, in MaterializeRunsInput) ([]Run, error)
	ListRuns(ctx context.Context, tenantID string, f RunListFilter) ([]Run, error)
	GetRun(ctx context.Context, tenantID, id string) (Run, error)
	PatchRun(ctx context.Context, tenantID, id string, in PatchRunInput) (Run, error)

	DriverMe(ctx context.Context, tenantID, driverID string) (DriverProfile, error)
	ListDriverRunsToday(ctx context.Context, tenantID, driverID, date string) ([]Run, error)
	GetRunBoard(ctx context.Context, tenantID, runID string) (RunBoard, error)
	StartRun(ctx context.Context, tenantID, runID, actorDriverID string) (Run, error)
	CompleteRun(ctx context.Context, tenantID, runID, actorDriverID string) (Run, error)
	ArriveStop(ctx context.Context, tenantID, runID, stopID, actorDriverID string) (RunStop, error)
	DepartStop(ctx context.Context, tenantID, runID, stopID, actorDriverID string) (RunStop, error)
	RecordAttendance(ctx context.Context, tenantID, runID, actorDriverID string, in AttendanceInput) (Attendance, error)
	RecordAttendanceBatch(ctx context.Context, tenantID, runID, actorDriverID string, in AttendanceBatchInput) ([]Attendance, error)
	RaiseSOS(ctx context.Context, tenantID, runID, actorDriverID string, in SOSInput) (Run, error)

	// S2b mobile platform
	InviteGuardian(ctx context.Context, tenantID, guardianID string, in InviteGuardianInput) (InviteResult, error)
	RequestParentMagicLink(ctx context.Context, email string) error
	VerifyParentMagicLink(ctx context.Context, rawToken string) (ParentAuthResult, error)
	RegisterPushToken(ctx context.Context, tenantID, subjectType, subjectID, appID string, in RegisterPushTokenInput) (PushToken, error)
	UnregisterPushToken(ctx context.Context, tenantID, subjectType, subjectID, tokenID string) error

	// S3 parent live + attendance
	ParentMe(ctx context.Context, tenantID, guardianID string) (ParentMe, error)
	ListParentStudents(ctx context.Context, tenantID, guardianID string) ([]ParentStudent, error)
	GetParentStudentToday(ctx context.Context, tenantID, guardianID, studentID, date string) (ParentToday, error)
	GetParentStudentLive(ctx context.Context, tenantID, guardianID, studentID string) (ParentLive, error)
	ListParentStudentAttendance(ctx context.Context, tenantID, guardianID, studentID string, f ParentAttendanceFilter) ([]Attendance, error)
	PatchParentPreferences(ctx context.Context, tenantID, guardianID string, in PatchParentPreferencesInput) (ParentPreferences, error)

	// Parent-without-app share links (not job tracking_links)
	CreateShareLink(ctx context.Context, tenantID, studentID, actorID string, in CreateShareLinkInput) (ShareLink, error)
	ListShareLinks(ctx context.Context, tenantID, studentID string) ([]ShareLink, error)
	RevokeShareLink(ctx context.Context, tenantID, linkID string) (ShareLink, error)
	PublicShareView(ctx context.Context, rawToken string) (SharePublicView, error)
}

// ShareLink is an admin-managed tokenized live link for a student (parent without app).
type ShareLink struct {
	ID          string     `json:"id"`
	TenantID    string     `json:"tenantId"`
	StudentID   string     `json:"studentId"`
	GuardianID  string     `json:"guardianId,omitempty"`
	Label       string     `json:"label,omitempty"`
	PrecisionM  int        `json:"precisionM"`
	ExpiresAt   time.Time  `json:"expiresAt"`
	RevokedAt   *time.Time `json:"revokedAt,omitempty"`
	LastViewedAt *time.Time `json:"lastViewedAt,omitempty"`
	CreatedBy   string     `json:"createdBy,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	Token       string     `json:"token,omitempty"`   // create only
	URLPath     string     `json:"urlPath,omitempty"` // create only
}

// CreateShareLinkInput configures a new school share link.
type CreateShareLinkInput struct {
	GuardianID         string
	Label              string
	PrecisionM         int
	VisibilityHours    int
	ExpiresAt          *time.Time
}

// SharePublicView is the unauthenticated share page payload (privacy-safe live).
type SharePublicView struct {
	StudentDisplayName string      `json:"studentDisplayName"`
	ExpiresAt          time.Time   `json:"expiresAt"`
	Live               ParentLive  `json:"live"`
}

const (
	ShareDefaultVisibilityHours = 24
	ShareMaxVisibilityHours     = 24 * 14
	ShareDefaultPrecisionM      = 200
)

// NormalizePositionSource returns a valid position_source or empty if invalid.
func NormalizePositionSource(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case PositionSourceTracker, PositionSourcePhone, PositionSourceHybrid:
		return strings.ToLower(strings.TrimSpace(v))
	default:
		return ""
	}
}

// EffectivePositionSource prefers a per-vehicle override when set; else tenant default (D3 hybrid).
func EffectivePositionSource(tenantDefault, vehicleOverride string) string {
	if src := NormalizePositionSource(vehicleOverride); src != "" {
		return src
	}
	if src := NormalizePositionSource(tenantDefault); src != "" {
		return src
	}
	return PositionSourceHybrid
}

// NormalizeExceptionKind returns a valid calendar exception kind or empty.
func NormalizeExceptionKind(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case ExceptionNoService, ExceptionAltRoute:
		return strings.ToLower(strings.TrimSpace(v))
	default:
		return ""
	}
}

// NormalizeAttendanceAction returns a valid attendance action or empty.
func NormalizeAttendanceAction(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case AttendanceBoard, AttendanceAlight, AttendanceAbsent, AttendanceNoShow:
		return strings.ToLower(strings.TrimSpace(v))
	default:
		return ""
	}
}

// NormalizeRunStatus returns a valid run status or empty.
func NormalizeRunStatus(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case RunScheduled, RunInProgress, RunCompleted, RunCancelled:
		return strings.ToLower(strings.TrimSpace(v))
	default:
		return ""
	}
}

const (
	DefaultCorridorRadiusM  = 200
	DefaultArrivalImminentM = 500
)

// DefaultSettings returns D3/D4 + S4 defaults for a tenant with no row yet.
func DefaultSettings(tenantID string) TenantSettings {
	return TenantSettings{
		TenantID:                tenantID,
		PositionSource:          PositionSourceHybrid,
		PrecisionM:              DefaultPrecisionM,
		AutoBoard:               false,
		CorridorRadiusM:         DefaultCorridorRadiusM,
		ArrivalImminentM:        DefaultArrivalImminentM,
		NotifyParentOnDeviation: false,
		UpdatedAt:               time.Now().UTC(),
	}
}

// PreferencesFromGuardian maps guardian notify fields to ParentPreferences.
func PreferencesFromGuardian(g Guardian) ParentPreferences {
	return ParentPreferences{
		NotifyEmail:     g.NotifyEmail,
		NotifySMS:       g.NotifySMS,
		NotifyPush:      g.NotifyPush,
		NotifyBoarded:   g.NotifyBoarded,
		NotifyArrival:   g.NotifyArrival,
		NotifyMissed:    g.NotifyMissed,
		QuietHoursStart: g.QuietHoursStart,
		QuietHoursEnd:   g.QuietHoursEnd,
	}
}

// DisplayName joins first + last for parent-safe student labels.
func DisplayName(first, last string) string {
	return strings.TrimSpace(strings.TrimSpace(first) + " " + strings.TrimSpace(last))
}
