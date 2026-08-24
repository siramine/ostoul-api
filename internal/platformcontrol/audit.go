package platformcontrol

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/pkg/paging"
)

// AuditRecordInput is a privileged platform mutation audit row.
type AuditRecordInput struct {
	OperatorID     string
	OperatorEmail  string
	Action         string
	TargetTenantID string
	TargetResource string
	Reason         string
	BeforeData     map[string]any
	AfterData      map[string]any
	IP             string
	UserAgent      string
	RequestID      string
	OccurredAt     time.Time
}

// PlatformAuditListFilter filters GET /platform/audit.
type PlatformAuditListFilter struct {
	Action         string
	OperatorID     string
	TargetTenantID string
	From           *time.Time
	To             *time.Time
	paging.Params
}

// Auditor appends platform_audit_entries rows.
type Auditor interface {
	Record(ctx context.Context, in AuditRecordInput) (AuditEntry, error)
}

// AuditLog reads platform_audit_entries (Phase 6).
type AuditLog interface {
	List(ctx context.Context, f PlatformAuditListFilter) (paging.Result[AuditEntry], error)
	Get(ctx context.Context, id string) (AuditEntry, error)
}
