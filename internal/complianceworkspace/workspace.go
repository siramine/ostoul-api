// Package complianceworkspace is COMP-11 compliance workspace lite read models.
package complianceworkspace

import (
	"context"
	"time"
)

const (
	BranchUnassigned = "unassigned"

	SourceComplianceDoc  = "compliance_doc"
	SourceDriverDocument = "driver_document"
	SourceLicence        = "licence"
	SourceTraining       = "training"

	StatusExpired      = "expired"
	StatusExpiringSoon = "expiring_soon"

	ReadyStatusReady    = "ready"
	ReadyStatusNotReady = "not_ready"
	ReadyStatusUnknown  = "unknown"

	CheckRequiredDocs  = "required_docs"
	CheckDocsVerified  = "docs_verified"
	CheckNoOOSDVIR     = "no_oos_dvir"
	CheckDriverLicence = "driver_licence"

	DefaultExpiringDays = 30
)

// DocumentBucket counts for audit dashboard.
type DocumentBucket struct {
	Expired      int `json:"expired"`
	ExpiringSoon int `json:"expiringSoon"`
	Unverified   int `json:"unverified"`
}

// LicenceBucket counts driver licence expiries.
type LicenceBucket struct {
	Expired      int `json:"expired"`
	ExpiringSoon int `json:"expiringSoon"`
}

// TrainingBucket counts training expiries.
type TrainingBucket struct {
	Expired      int `json:"expired"`
	ExpiringSoon int `json:"expiringSoon"`
}

// FilingsBucket counts filings by workflow status.
type FilingsBucket struct {
	Draft     int `json:"draft"`
	Packaged  int `json:"packaged"`
	Submitted int `json:"submitted"`
	Archived  int `json:"archived"`
}

// DriversBucket qualification gaps.
type DriversBucket struct {
	MissingQualification int `json:"missingQualification"`
}

// ReadinessBucket vehicle readiness rollup.
type ReadinessBucket struct {
	Ready    int `json:"ready"`
	NotReady int `json:"notReady"`
	Unknown  int `json:"unknown"`
}

// Issue is a short top-issue row for the audit dashboard.
type Issue struct {
	Kind       string `json:"kind"`
	Severity   string `json:"severity"` // critical|high|medium|low
	EntityType string `json:"entityType,omitempty"`
	EntityID   string `json:"entityId,omitempty"`
	Label      string `json:"label"`
	Detail     string `json:"detail,omitempty"`
}

// Summary is GET /compliance/workspace/summary.
type Summary struct {
	AsOf       time.Time      `json:"asOf"`
	WindowDays int            `json:"windowDays"`
	Documents  DocumentBucket `json:"documents"`
	Licences   LicenceBucket  `json:"licences"`
	Training   TrainingBucket `json:"training"`
	DVIR       struct {
		OpenOos int `json:"openOos"`
	} `json:"dvir"`
	Filings   FilingsBucket   `json:"filings"`
	Drivers   DriversBucket   `json:"drivers"`
	Readiness ReadinessBucket `json:"readiness"`
	TopIssues []Issue         `json:"topIssues"`
}

// ExpiringItem is one row in the branch rollup.
type ExpiringItem struct {
	Source      string `json:"source"`
	ID          string `json:"id"`
	EntityType  string `json:"entityType"`
	EntityID    string `json:"entityId"`
	EntityLabel string `json:"entityLabel"`
	Label       string `json:"label"`
	Expiry      string `json:"expiry"`
	Status      string `json:"status"`
	BranchID    string `json:"branchId,omitempty"`
}

// BranchExpiring is one branch bucket.
type BranchExpiring struct {
	BranchID     string         `json:"branchId"`
	BranchName   string         `json:"branchName"`
	Expired      int            `json:"expired"`
	ExpiringSoon int            `json:"expiringSoon"`
	Items        []ExpiringItem `json:"items"`
}

// ExpiringRollup is GET /compliance/workspace/expiring.
type ExpiringRollup struct {
	Days     int              `json:"days"`
	AsOf     time.Time        `json:"asOf"`
	Branches []BranchExpiring `json:"branches"`
}

// ExpiringOpts filters the rollup.
type ExpiringOpts struct {
	Days     int
	BranchID string
}

// QualificationCompleteness scores a DQF.
type QualificationCompleteness struct {
	HasLicenceExpiry bool `json:"hasLicenceExpiry"`
	DocumentCount    int  `json:"documentCount"`
	TrainingCount    int  `json:"trainingCount"`
	OpenIncidents    int  `json:"openIncidents"`
	Score            int  `json:"score"`
}

// LicenceInfo is the licence slice of a DQF.
type LicenceInfo struct {
	Class  string `json:"class,omitempty"`
	Number string `json:"number,omitempty"`
	Expiry string `json:"expiry,omitempty"`
	Status string `json:"status,omitempty"` // valid|expiring_soon|expired|missing
}

// QualificationFile is GET /compliance/workspace/drivers/{id}/qualification-file.
type QualificationFile struct {
	DriverID         string                    `json:"driverId"`
	TenantID         string                    `json:"tenantId"`
	Name             string                    `json:"name"`
	Status           string                    `json:"status"`
	EmploymentStatus string                    `json:"employmentStatus,omitempty"`
	EmployeeID       string                    `json:"employeeId,omitempty"`
	Email            string                    `json:"email,omitempty"`
	Phone            string                    `json:"phone,omitempty"`
	BranchID         string                    `json:"branchId,omitempty"`
	BranchName       string                    `json:"branchName,omitempty"`
	Licence          LicenceInfo               `json:"licence"`
	Documents        []QualificationDocument   `json:"documents"`
	Training         []QualificationTraining   `json:"training"`
	Incidents        []QualificationIncident   `json:"incidents"`
	Completeness     QualificationCompleteness `json:"completeness"`
	AsOf             time.Time                 `json:"asOf"`
}

// QualificationDocument is a DQF document row.
type QualificationDocument struct {
	ID           string    `json:"id"`
	Kind         string    `json:"kind"`
	Label        string    `json:"label"`
	Expiry       string    `json:"expiry,omitempty"`
	Status       string    `json:"status,omitempty"`
	OriginalName string    `json:"originalName,omitempty"`
	DownloadURL  string    `json:"downloadUrl,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

// QualificationTraining is a DQF training row.
type QualificationTraining struct {
	ID          string `json:"id"`
	CourseName  string `json:"courseName"`
	Provider    string `json:"provider,omitempty"`
	CompletedAt string `json:"completedAt,omitempty"`
	ExpiresAt   string `json:"expiresAt,omitempty"`
	Status      string `json:"status,omitempty"`
	Notes       string `json:"notes,omitempty"`
}

// QualificationIncident is a DQF incident row.
type QualificationIncident struct {
	ID          string `json:"id"`
	OccurredAt  string `json:"occurredAt,omitempty"`
	Severity    string `json:"severity"`
	Category    string `json:"category"`
	Description string `json:"description,omitempty"`
	Status      string `json:"status"`
}

// ChecklistItem is one fixed inspection readiness check.
type ChecklistItem struct {
	ID      string `json:"id"`
	Pass    bool   `json:"pass"`
	Unknown bool   `json:"unknown,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// VehicleReadiness is one vehicle's checklist.
type VehicleReadiness struct {
	VehicleID string          `json:"vehicleId"`
	Plate     string          `json:"plate"`
	BranchID  string          `json:"branchId,omitempty"`
	Status    string          `json:"status"`
	Items     []ChecklistItem `json:"items"`
}

// InspectionReadiness is GET /compliance/workspace/inspection-readiness.
type InspectionReadiness struct {
	AsOf     time.Time          `json:"asOf"`
	Summary  ReadinessBucket    `json:"summary"`
	Vehicles []VehicleReadiness `json:"vehicles"`
}

// InspectionOpts filters readiness.
type InspectionOpts struct {
	VehicleID string
}

// Service is the compliance workspace application boundary.
type Service interface {
	Summary(ctx context.Context, tenantID string) (Summary, error)
	Expiring(ctx context.Context, tenantID string, opts ExpiringOpts) (ExpiringRollup, error)
	QualificationFile(ctx context.Context, tenantID, driverID string) (QualificationFile, error)
	InspectionReadiness(ctx context.Context, tenantID string, opts InspectionOpts) (InspectionReadiness, error)
}

// ExpiryStatus classifies an ISO-ish date string against today and the soon window.
func ExpiryStatus(expiry, today, soonDeadline string) string {
	if expiry == "" {
		return ""
	}
	if expiry < today {
		return StatusExpired
	}
	if expiry <= soonDeadline {
		return StatusExpiringSoon
	}
	return "valid"
}

// CompletenessScore builds DQF score 0–100.
func CompletenessScore(hasLicence bool, licenceExpired bool, docs, training, openIncidents int) QualificationCompleteness {
	c := QualificationCompleteness{
		HasLicenceExpiry: hasLicence,
		DocumentCount:    docs,
		TrainingCount:    training,
		OpenIncidents:    openIncidents,
	}
	if hasLicence && !licenceExpired {
		c.Score += 50
	} else if hasLicence {
		c.Score += 20
	}
	if docs > 0 {
		c.Score += 30
	}
	if training > 0 {
		c.Score += 20
	}
	if c.Score > 100 {
		c.Score = 100
	}
	return c
}
