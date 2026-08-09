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
	DefaultVendorID string    `json:"defaultVendorId,omitempty"`
	Notes           string    `json:"notes,omitempty"`
	Active          bool      `json:"active"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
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
	DefaultVendorID *string  `json:"defaultVendorId"`
	Notes           *string  `json:"notes"`
	Active          *bool    `json:"active"`
}

type MaterializeInput struct {
	VehiclePlate string `json:"vehiclePlate"`
	VehicleID    string `json:"vehicleId"`
	Due          string `json:"due"`
	Assignee     string `json:"assignee"`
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

// MaterializedWO is returned when a template creates a catalog work order.
type MaterializedWO struct {
	ID              string  `json:"id"`
	TenantID        string  `json:"tenantId"`
	Vehicle         string  `json:"vehicle"`
	VehicleID       string  `json:"vehicleId,omitempty"`
	Type            string  `json:"type"`
	Priority        string  `json:"priority"`
	Due             string  `json:"due"`
	Assignee        string  `json:"assignee"`
	Status          string  `json:"status"`
	VendorID        string  `json:"vendorId,omitempty"`
	TemplateID      string  `json:"templateId,omitempty"`
	ApprovalStatus  string  `json:"approvalStatus,omitempty"`
	Cost            string  `json:"cost,omitempty"`
	OdometerDue     float64 `json:"odometerDue,omitempty"`
	MeterIntervalKm float64 `json:"meterIntervalKm,omitempty"`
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
}
