package exports

import (
	"context"
	"encoding/json"
)

// Job is an async export of a catalog/ops resource.
type Job struct {
	ID          string          `json:"id"`
	TenantID    string          `json:"tenantId"`
	Resource    string          `json:"resource"`
	Format      string          `json:"format"`
	Filters     json.RawMessage `json:"filters,omitempty"`
	Status      string          `json:"status"` // queued | running | ready | failed
	DownloadURL string          `json:"downloadUrl,omitempty"`
	FileName    string          `json:"fileName,omitempty"`
	Error       string          `json:"error,omitempty"`
	CreatedAt   string          `json:"createdAt"`
	ReadyAt     string          `json:"readyAt,omitempty"`
}

// Store persists and claims export jobs.
type Store interface {
	Create(ctx context.Context, j Job) (Job, error)
	Get(ctx context.Context, tenantID, id string) (Job, error)
	GetContent(ctx context.Context, tenantID, id string) (fileName string, content []byte, err error)
	ClaimQueued(ctx context.Context, limit int) ([]Job, error)
	MarkRunning(ctx context.Context, id string) error
	MarkReady(ctx context.Context, id, fileName string, content []byte) error
	MarkFailed(ctx context.Context, id, errMsg string) error
}

// Renderer builds file bytes for a resource/format pair.
type Renderer interface {
	Render(ctx context.Context, tenantID, resource, format string, filters json.RawMessage) (fileName string, content []byte, err error)
}
