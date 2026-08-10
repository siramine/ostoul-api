package drivercompliance

import (
	"context"
	"time"
)

const (
	EmploymentActive      = "active"
	EmploymentOnLeave     = "on_leave"
	EmploymentTerminated  = "terminated"
	EmploymentContractor  = "contractor"
)

const (
	IncidentOpen   = "open"
	IncidentClosed = "closed"
)

// Document is a driver profile attachment (licence scan, medical, etc.).
type Document struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenantId"`
	DriverID     string    `json:"driverId"`
	Kind         string    `json:"kind"`
	Label        string    `json:"label"`
	Expiry       string    `json:"expiry,omitempty"`
	StorageKey   string    `json:"-"`
	OriginalName string    `json:"originalName,omitempty"`
	MimeType     string    `json:"mimeType,omitempty"`
	SizeBytes    int64     `json:"sizeBytes,omitempty"`
	Notes        string    `json:"notes,omitempty"`
	DownloadURL  string    `json:"downloadUrl,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

// Training is a manual training / certification record.
type Training struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenantId"`
	DriverID    string    `json:"driverId"`
	CourseName  string    `json:"courseName"`
	Provider    string    `json:"provider,omitempty"`
	CompletedAt string    `json:"completedAt,omitempty"`
	ExpiresAt   string    `json:"expiresAt,omitempty"`
	Notes       string    `json:"notes,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// Incident is a manual incident registry entry (not event-derived).
type Incident struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenantId"`
	DriverID    string    `json:"driverId"`
	OccurredAt  string    `json:"occurredAt,omitempty"`
	Severity    string    `json:"severity"`
	Category    string    `json:"category"`
	Description string    `json:"description,omitempty"`
	Status      string    `json:"status"`
	Notes       string    `json:"notes,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type ReminderSettings struct {
	TenantID   string     `json:"tenantId"`
	DaysBefore int        `json:"daysBefore"`
	Recipients []string   `json:"recipients"`
	Active     bool       `json:"active"`
	LastRunAt  *time.Time `json:"lastRunAt,omitempty"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

type CreateDocumentInput struct {
	Kind         string `json:"kind"`
	Label        string `json:"label"`
	Expiry       string `json:"expiry"`
	StorageKey   string `json:"storageKey"`
	OriginalName string `json:"originalName"`
	MimeType     string `json:"mimeType"`
	SizeBytes    int64  `json:"sizeBytes"`
	Notes        string `json:"notes"`
}

type CreateTrainingInput struct {
	CourseName  string `json:"courseName"`
	Provider    string `json:"provider"`
	CompletedAt string `json:"completedAt"`
	ExpiresAt   string `json:"expiresAt"`
	Notes       string `json:"notes"`
}

type PatchTrainingInput struct {
	CourseName  *string `json:"courseName"`
	Provider    *string `json:"provider"`
	CompletedAt *string `json:"completedAt"`
	ExpiresAt   *string `json:"expiresAt"`
	Notes       *string `json:"notes"`
}

type CreateIncidentInput struct {
	OccurredAt  string `json:"occurredAt"`
	Severity    string `json:"severity"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Notes       string `json:"notes"`
}

type PatchIncidentInput struct {
	OccurredAt  *string `json:"occurredAt"`
	Severity    *string `json:"severity"`
	Category    *string `json:"category"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
	Notes       *string `json:"notes"`
}

type PatchReminderInput struct {
	DaysBefore *int      `json:"daysBefore"`
	Recipients *[]string `json:"recipients"`
	Active     *bool     `json:"active"`
}

// Mailer is optional SMTP (not Kafka).
type Mailer interface {
	SendEmail(ctx context.Context, to, subject, body string) error
}

// Service is driver profile compliance depth.
type Service interface {
	ListDocuments(ctx context.Context, tenantID, driverID string) ([]Document, error)
	GetDocument(ctx context.Context, tenantID, driverID, id string) (Document, error)
	CreateDocument(ctx context.Context, tenantID, driverID string, in CreateDocumentInput) (Document, error)
	DeleteDocument(ctx context.Context, tenantID, driverID, id string) error

	ListTraining(ctx context.Context, tenantID, driverID string) ([]Training, error)
	CreateTraining(ctx context.Context, tenantID, driverID string, in CreateTrainingInput) (Training, error)
	PatchTraining(ctx context.Context, tenantID, driverID, id string, in PatchTrainingInput) (Training, error)
	DeleteTraining(ctx context.Context, tenantID, driverID, id string) error

	ListIncidents(ctx context.Context, tenantID, driverID string) ([]Incident, error)
	CreateIncident(ctx context.Context, tenantID, driverID string, in CreateIncidentInput) (Incident, error)
	PatchIncident(ctx context.Context, tenantID, driverID, id string, in PatchIncidentInput) (Incident, error)
	DeleteIncident(ctx context.Context, tenantID, driverID, id string) error

	GetReminderSettings(ctx context.Context, tenantID string) (ReminderSettings, error)
	PatchReminderSettings(ctx context.Context, tenantID string, in PatchReminderInput) (ReminderSettings, error)
	// RunDueReminders emails licence + document expiries within each tenant window.
	RunDueReminders(ctx context.Context) (int, error)
}
