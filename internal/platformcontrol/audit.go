package platformcontrol

import (
	"context"
	"time"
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

// Auditor appends platform_audit_entries rows.
type Auditor interface {
	Record(ctx context.Context, in AuditRecordInput) (AuditEntry, error)
}
