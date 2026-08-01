package gdpr

import (
	"context"
)

// Request is a data-subject access or erasure job.
type Request struct {
	ID            string
	TenantID      string
	Type          string // export | deletion
	Subject       string
	Status        string // queued | processing | completed | held
	Requested     string
	Due           string
	Error         string
	ResultSummary string
	ProcessedAt   string
}

// Store claims and completes GDPR requests.
type Store interface {
	ClaimQueued(ctx context.Context, limit int) ([]Request, error)
	MarkCompleted(ctx context.Context, id, summary string) error
	MarkHeld(ctx context.Context, id, errMsg string) error
}

// Processor performs export or erase side effects for a claimed request.
type Processor interface {
	Process(ctx context.Context, req Request) (summary string, err error)
}
