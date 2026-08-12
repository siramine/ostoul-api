package compliancefiling

import (
	"context"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// Status values for a filing workflow (no electronic authority submit).
const (
	StatusDraft     = "draft"
	StatusPackaged  = "packaged"
	StatusSubmitted = "submitted"
	StatusArchived  = "archived"
)

// Filing is a quarter (or custom period) jurisdiction mileage package record.
type Filing struct {
	ID               string `json:"id"`
	TenantID         string `json:"tenantId"`
	PeriodStart      string `json:"periodStart"` // YYYY-MM-DD
	PeriodEnd        string `json:"periodEnd"`
	Status           string `json:"status"`
	ExportArtifactID string `json:"exportArtifactId,omitempty"`
	SubmittedAt      string `json:"submittedAt,omitempty"`
	ExternalRef      string `json:"externalRef,omitempty"`
	Notes            string `json:"notes,omitempty"`
	CreatedAt        string `json:"createdAt"`
	UpdatedAt        string `json:"updatedAt"`
	DownloadURL      string `json:"downloadUrl,omitempty"`
}

// CreateInput creates a draft filing for an inclusive date period.
type CreateInput struct {
	PeriodStart string `json:"periodStart"`
	PeriodEnd   string `json:"periodEnd"`
	Notes       string `json:"notes"`
}

// SubmitInput marks a packaged filing as manually submitted to an authority.
type SubmitInput struct {
	ExternalRef string `json:"externalRef"`
	Notes       string `json:"notes"`
}

// Service is the compliance filing application boundary.
type Service interface {
	Create(ctx context.Context, tenantID string, in CreateInput) (Filing, error)
	List(ctx context.Context, tenantID string) ([]Filing, error)
	Get(ctx context.Context, tenantID, id string) (Filing, error)
	Package(ctx context.Context, tenantID, id string) (Filing, error)
	Submit(ctx context.Context, tenantID, id string, in SubmitInput) (Filing, error)
	Archive(ctx context.Context, tenantID, id string) (Filing, error)
	Download(ctx context.Context, tenantID, id string) (fileName string, content []byte, err error)
}

// NormalizeCreate validates period dates.
func NormalizeCreate(in CreateInput) (CreateInput, error) {
	start, err := parseDate(in.PeriodStart)
	if err != nil {
		return CreateInput{}, apperr.Validation("periodStart must be YYYY-MM-DD", apperr.FieldIssue{Field: "periodStart", Issue: "invalid"})
	}
	end, err := parseDate(in.PeriodEnd)
	if err != nil {
		return CreateInput{}, apperr.Validation("periodEnd must be YYYY-MM-DD", apperr.FieldIssue{Field: "periodEnd", Issue: "invalid"})
	}
	if end.Before(start) {
		return CreateInput{}, apperr.Validation("periodEnd must be on or after periodStart", apperr.FieldIssue{Field: "periodEnd", Issue: "ordering"})
	}
	in.PeriodStart = start.Format("2006-01-02")
	in.PeriodEnd = end.Format("2006-01-02")
	in.Notes = strings.TrimSpace(in.Notes)
	return in, nil
}

func parseDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	return time.ParseInLocation("2006-01-02", s, time.UTC)
}

// CanPackage reports whether status allows packaging.
func CanPackage(status string) bool {
	return status == StatusDraft || status == StatusPackaged
}

// CanSubmit reports whether status allows mark-submitted.
func CanSubmit(status string) bool {
	return status == StatusPackaged
}

// CanArchive reports whether status allows archive.
func CanArchive(status string) bool {
	return status == StatusPackaged || status == StatusSubmitted
}
