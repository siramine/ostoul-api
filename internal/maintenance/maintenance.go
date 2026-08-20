package maintenance

import (
	"context"
	"time"
)

const (
	LineParts  = "parts"
	LineLabour = "labour"
)

const (
	ApprovalNone     = ""
	ApprovalDraft    = "draft"
	ApprovalPending  = "pending_approval"
	ApprovalApproved = "approved"
	ApprovalRejected = "rejected"
)

const (
	VerifyUnverified = "unverified"
	VerifyVerified   = "verified"
	VerifyRejected   = "rejected"
)

type Vendor struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenantId"`
	Name      string    `json:"name"`
	Contact   string    `json:"contact,omitempty"`
	Phone     string    `json:"phone,omitempty"`
	Email     string    `json:"email,omitempty"`
	Address   string    `json:"address,omitempty"`
	Notes     string    `json:"notes,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Template struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"tenantId"`
	Name            string    `json:"name"`
	ServiceType     string    `json:"serviceType"`
	Priority        string    `json:"priority"`
	IntervalDays    int       `json:"intervalDays"`
	IntervalKm      float64   `json:"intervalKm"`
	IntervalHours   float64   `json:"intervalHours"`
	DefaultVendorID string    `json:"defaultVendorId,omitempty"`
	Notes           string    `json:"notes,omitempty"`
	Active          bool      `json:"active"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// HourSchedule binds a vehicle to a template interval_hours threshold (O13 CX3).
type HourSchedule struct {
	ID                string    `json:"id"`
	TenantID          string    `json:"tenantId"`
	VehicleID         string    `json:"vehicleId"`
	TemplateID        string    `json:"templateId"`
	NextDueHours      float64   `json:"nextDueHours"`
	LastServiceHours  float64   `json:"lastServiceHours"`
	LastWorkOrderID   string    `json:"lastWorkOrderId,omitempty"`
	Active            bool      `json:"active"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
	Plate             string    `json:"plate,omitempty"`
	TemplateName      string    `json:"templateName,omitempty"`
	IntervalHours     float64   `json:"intervalHours,omitempty"`
}

// CreateHourScheduleInput enrolls a vehicle on an hour-interval template.
type CreateHourScheduleInput struct {
	VehicleID    string   `json:"vehicleId"`
	TemplateID   string   `json:"templateId"`
	NextDueHours *float64 `json:"nextDueHours"` // default: current engine hours + interval
	Active       *bool    `json:"active"`
}

// PatchHourScheduleInput updates next-due / active.
type PatchHourScheduleInput struct {
	NextDueHours *float64 `json:"nextDueHours"`
	Active       *bool    `json:"active"`
}

// HourThresholdResult is one auto-materialized WO from an hour schedule.
type HourThresholdResult struct {
	ScheduleID  string         `json:"scheduleId"`
	WorkOrderID string         `json:"workOrderId"`
	TemplateID  string         `json:"templateId"`
	VehicleID   string         `json:"vehicleId"`
	DueHours    float64        `json:"dueHours"`
	Hours       float64        `json:"hours"`
	WorkOrder   MaterializedWO `json:"workOrder"`
}

type Line struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenantId"`
	WorkOrderID string    `json:"workOrderId"`
	Kind        string    `json:"kind"`
	Description string    `json:"description"`
	Quantity    float64   `json:"quantity"`
	UnitCost    float64   `json:"unitCost"`
	Currency    string    `json:"currency"`
	CreatedAt   time.Time `json:"createdAt"`
}

type Attachment struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenantId"`
	WorkOrderID  string    `json:"workOrderId"`
	StorageKey   string    `json:"-"`
	OriginalName string    `json:"originalName"`
	MimeType     string    `json:"mimeType,omitempty"`
	SizeBytes    int64     `json:"sizeBytes"`
	Kind         string    `json:"kind"`
	CreatedAt    time.Time `json:"createdAt"`
	DownloadURL  string    `json:"downloadUrl,omitempty"`
}

type DocType struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenantId"`
	Name       string    `json:"name"`
	EntityType string    `json:"entityType"`
	Required   bool      `json:"required"`
	Notes      string    `json:"notes,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type ReminderSettings struct {
	TenantID   string     `json:"tenantId"`
	DaysBefore int        `json:"daysBefore"`
	Recipients []string   `json:"recipients"`
	Active     bool       `json:"active"`
	LastRunAt  *time.Time `json:"lastRunAt,omitempty"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

type CreateVendorInput struct {
	Name    string `json:"name"`
	Contact string `json:"contact"`
	Phone   string `json:"phone"`
	Email   string `json:"email"`
	Address string `json:"address"`
	Notes   string `json:"notes"`
}

type PatchVendorInput struct {
	Name    *string `json:"name"`
	Contact *string `json:"contact"`
	Phone   *string `json:"phone"`
	Email   *string `json:"email"`
	Address *string `json:"address"`
	Notes   *string `json:"notes"`
}

type CreateTemplateInput struct {
	Name            string  `json:"name"`
	ServiceType     string  `json:"serviceType"`
	Priority        string  `json:"priority"`
	IntervalDays    int     `json:"intervalDays"`
	IntervalKm      float64 `json:"intervalKm"`
	IntervalHours   float64 `json:"intervalHours"`
	DefaultVendorID string  `json:"defaultVendorId"`
	Notes           string  `json:"notes"`
	Active          *bool   `json:"active"`
}

type PatchTemplateInput struct {
	Name            *string  `json:"name"`
	ServiceType     *string  `json:"serviceType"`
	Priority        *string  `json:"priority"`
	IntervalDays    *int     `json:"intervalDays"`
	IntervalKm      *float64 `json:"intervalKm"`
	IntervalHours   *float64 `json:"intervalHours"`
	DefaultVendorID *string  `json:"defaultVendorId"`
	Notes           *string  `json:"notes"`
	Active          *bool    `json:"active"`
}

type MaterializeInput struct {
	VehiclePlate string   `json:"vehiclePlate"`
	VehicleID    string   `json:"vehicleId"`
	Due          string   `json:"due"`
	Assignee     string   `json:"assignee"`
	EngineHours  *float64 `json:"engineHours"` // optional; sets engine_hours_due when template has intervalHours
}

type CreateLineInput struct {
	Kind        string  `json:"kind"`
	Description string  `json:"description"`
	Quantity    float64 `json:"quantity"`
	UnitCost    float64 `json:"unitCost"`
	Currency    string  `json:"currency"`
}

type CreateDocTypeInput struct {
	Name       string `json:"name"`
	EntityType string `json:"entityType"`
	Required   bool   `json:"required"`
	Notes      string `json:"notes"`
}

type PatchDocTypeInput struct {
	Name       *string `json:"name"`
	EntityType *string `json:"entityType"`
	Required   *bool   `json:"required"`
	Notes      *string `json:"notes"`
}

type PatchReminderInput struct {
	DaysBefore *int      `json:"daysBefore"`
	Recipients *[]string `json:"recipients"`
	Active     *bool     `json:"active"`
}

type CreateAttachmentInput struct {
	StorageKey   string `json:"storageKey"`
	OriginalName string `json:"originalName"`
	MimeType     string `json:"mimeType"`
	SizeBytes    int64  `json:"sizeBytes"`
	Kind         string `json:"kind"`
}

type WorkOrderDepth struct {
	VendorID          string `json:"vendorId,omitempty"`
	TemplateID        string `json:"templateId,omitempty"`
	ApprovalStatus    string `json:"approvalStatus,omitempty"`
	VehicleID         string `json:"vehicleId,omitempty"`
	InvoiceStorageKey string `json:"-"`
	InvoiceName       string `json:"invoiceName,omitempty"`
}

type VehicleServiceHistoryItem struct {
	WorkOrderID       string  `json:"workOrderId"`
	VehicleID         string  `json:"vehicleId"`
	Vehicle           string  `json:"vehicle"`
	ServiceType       string  `json:"serviceType"`
	Priority          string  `json:"priority"`
	Status            string  `json:"status"`
	Assignee          string  `json:"assignee,omitempty"`
	Due               string  `json:"due,omitempty"`
	TemplateID        string  `json:"templateId,omitempty"`
	ApprovalStatus    string  `json:"approvalStatus,omitempty"`
	BlocksDispatch    bool    `json:"blocksDispatch"`
	BlockingStatus    string  `json:"blockingStatus,omitempty"`
	TotalCost         string  `json:"totalCost,omitempty"`
	Currency          string  `json:"currency,omitempty"`
	OdometerDue       float64 `json:"odometerDue,omitempty"`
	CostPerKm         string  `json:"costPerKm,omitempty"`
	CostPerKmDeltaKm  float64 `json:"costPerKmDeltaKm,omitempty"`
	DowntimeStartHint string  `json:"downtimeStartHint,omitempty"`
	DowntimeEndHint   string  `json:"downtimeEndHint,omitempty"`
}

type VehicleServiceHistorySummary struct {
	CompletedCount     int    `json:"completedCount"`
	InProgressCount    int    `json:"inProgressCount"`
	BlockingOpenCount  int    `json:"blockingOpenCount"`
	BlockingStatus     string `json:"blockingStatus"`
	TotalCost          string `json:"totalCost,omitempty"`
	Currency           string `json:"currency,omitempty"`
	LastCompletedDue   string `json:"lastCompletedDue,omitempty"`
	LastCompletedWOID  string `json:"lastCompletedWorkOrderId,omitempty"`
}

type VehicleServiceHistory struct {
	VehicleID string                       `json:"vehicleId"`
	Vehicle   string                       `json:"vehicle"`
	Summary   VehicleServiceHistorySummary `json:"summary"`
	Items     []VehicleServiceHistoryItem  `json:"items"`
}

type CostMonth struct {
	Month          string  `json:"month"`
	PartsMAD       float64 `json:"partsMad"`
	LabourMAD      float64 `json:"labourMad"`
	TotalMAD       float64 `json:"totalMad"`
	WorkOrderCount int     `json:"workOrderCount"`
}

type CostMonthlyRollup struct {
	Currency string      `json:"currency"`
	Items    []CostMonth `json:"items"`
}

// MaterializedWO is returned when a template creates a catalog work order.
type MaterializedWO struct {
	ID                   string  `json:"id"`
	TenantID             string  `json:"tenantId"`
	Vehicle              string  `json:"vehicle"`
	VehicleID            string  `json:"vehicleId,omitempty"`
	Type                 string  `json:"type"`
	Priority             string  `json:"priority"`
	Due                  string  `json:"due"`
	Assignee             string  `json:"assignee"`
	Status               string  `json:"status"`
	VendorID             string  `json:"vendorId,omitempty"`
	TemplateID           string  `json:"templateId,omitempty"`
	ApprovalStatus       string  `json:"approvalStatus,omitempty"`
	Cost                 string  `json:"cost,omitempty"`
	OdometerDue          float64 `json:"odometerDue,omitempty"`
	MeterIntervalKm      float64 `json:"meterIntervalKm,omitempty"`
	EngineHoursDue       float64 `json:"engineHoursDue,omitempty"`
	MeterIntervalHours   float64 `json:"meterIntervalHours,omitempty"`
}

// AdvanceNextDueHours computes the next schedule threshold after materializing a due WO.
// Uses the due threshold (not live hours) when still ahead of the meter; otherwise
// anchors from current hours so a single overdue cycle does not spam WOs.
func AdvanceNextDueHours(dueHours, intervalHours, currentHours float64) float64 {
	if intervalHours <= 0 {
		return dueHours
	}
	base := dueHours
	if base <= 0 {
		base = currentHours
	}
	next := base + intervalHours
	if next <= currentHours {
		next = currentHours + intervalHours
	}
	return next
}

// Mailer is optional SMTP (not Kafka).
type Mailer interface {
	SendEmail(ctx context.Context, to, subject, body string) error
}

// Service is maintenance depth (vendors, templates, lines, approvals, docs, reminders).
type Service interface {
	CreateVendor(ctx context.Context, tenantID string, in CreateVendorInput) (Vendor, error)
	GetVendor(ctx context.Context, tenantID, id string) (Vendor, error)
	ListVendors(ctx context.Context, tenantID string) ([]Vendor, error)
	PatchVendor(ctx context.Context, tenantID, id string, in PatchVendorInput) (Vendor, error)
	DeleteVendor(ctx context.Context, tenantID, id string) error

	CreateTemplate(ctx context.Context, tenantID string, in CreateTemplateInput) (Template, error)
	GetTemplate(ctx context.Context, tenantID, id string) (Template, error)
	ListTemplates(ctx context.Context, tenantID string) ([]Template, error)
	PatchTemplate(ctx context.Context, tenantID, id string, in PatchTemplateInput) (Template, error)
	DeleteTemplate(ctx context.Context, tenantID, id string) error
	MaterializeTemplate(ctx context.Context, tenantID, templateID string, in MaterializeInput) (MaterializedWO, error)

	CreateHourSchedule(ctx context.Context, tenantID string, in CreateHourScheduleInput) (HourSchedule, error)
	GetHourSchedule(ctx context.Context, tenantID, id string) (HourSchedule, error)
	ListHourSchedules(ctx context.Context, tenantID, vehicleID string) ([]HourSchedule, error)
	PatchHourSchedule(ctx context.Context, tenantID, id string, in PatchHourScheduleInput) (HourSchedule, error)
	DeleteHourSchedule(ctx context.Context, tenantID, id string) error
	// EvaluateHourThresholds materializes WOs for due hour schedules (worker; CX3).
	EvaluateHourThresholds(ctx context.Context, tenantID, vehicleID string, hours float64) ([]HourThresholdResult, error)
	TenantHasMaintenanceDepth(ctx context.Context, tenantID string) (bool, error)

	ListLines(ctx context.Context, tenantID, workOrderID string) ([]Line, error)
	AddLine(ctx context.Context, tenantID, workOrderID string, in CreateLineInput) (Line, error)
	DeleteLine(ctx context.Context, tenantID, workOrderID, lineID string) error

	SubmitApproval(ctx context.Context, tenantID, workOrderID string) (WorkOrderDepth, error)
	Approve(ctx context.Context, tenantID, workOrderID string) (WorkOrderDepth, error)
	Reject(ctx context.Context, tenantID, workOrderID string) (WorkOrderDepth, error)

	ListAttachments(ctx context.Context, tenantID, workOrderID string) ([]Attachment, error)
	AddAttachment(ctx context.Context, tenantID, workOrderID string, in CreateAttachmentInput) (Attachment, error)

	CreateDocType(ctx context.Context, tenantID string, in CreateDocTypeInput) (DocType, error)
	ListDocTypes(ctx context.Context, tenantID string) ([]DocType, error)
	PatchDocType(ctx context.Context, tenantID, id string, in PatchDocTypeInput) (DocType, error)
	DeleteDocType(ctx context.Context, tenantID, id string) error
	VerifyComplianceDoc(ctx context.Context, tenantID, docID, actorID, status string) error

	GetReminderSettings(ctx context.Context, tenantID string) (ReminderSettings, error)
	PatchReminderSettings(ctx context.Context, tenantID string, in PatchReminderInput) (ReminderSettings, error)
	// RunDueReminders sends emails for work orders due within each tenant's window.
	RunDueReminders(ctx context.Context) (int, error)

	GetWorkOrderDepth(ctx context.Context, tenantID, workOrderID string) (WorkOrderDepth, error)
	SetWorkOrderVendor(ctx context.Context, tenantID, workOrderID, vendorID string) error

	// ListPMDue returns overdue/due-soon work orders and hour-schedule PM gaps (COMP-01).
	ListPMDue(ctx context.Context, tenantID string) (PMDueResult, error)
	// ListVehicleServiceHistory returns completed and in-progress work orders for one vehicle.
	ListVehicleServiceHistory(ctx context.Context, tenantID, vehicleID string) (VehicleServiceHistory, error)
	// MonthlyCostRollup returns maintenance cost totals bucketed by month.
	MonthlyCostRollup(ctx context.Context, tenantID string, from, to time.Time) (CostMonthlyRollup, error)

	// ListFaultTriage returns active diagnostic fault codes with risk + recommended WO (COMP-08).
	ListFaultTriage(ctx context.Context, tenantID string, f FaultTriageFilter) (FaultTriageResult, error)
	// CreateFaultWorkOrder creates or returns an open WO linked to a fault code (COMP-08).
	CreateFaultWorkOrder(ctx context.Context, tenantID string, in CreateFaultWorkOrderInput) (FaultWorkOrderResult, error)
}
