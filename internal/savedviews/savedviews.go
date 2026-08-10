package savedviews

import (
	"context"
	"encoding/json"
	"time"
)

// View is a user-owned list filter preset.
type View struct {
	ID            string            `json:"id"`
	TenantID      string            `json:"tenantId"`
	UserID        string            `json:"userId"`
	View          string            `json:"view"`
	Name          string            `json:"name"`
	Query         string            `json:"query"`
	Filters       map[string]string `json:"filters"`
	HiddenColumns []string          `json:"hiddenColumns"`
	CreatedAt     time.Time         `json:"createdAt"`
	UpdatedAt     time.Time         `json:"updatedAt"`
}

// CreateInput creates a saved list view.
type CreateInput struct {
	View          string            `json:"view"`
	Name          string            `json:"name"`
	Query         string            `json:"query"`
	Filters       map[string]string `json:"filters"`
	HiddenColumns []string          `json:"hiddenColumns"`
}

// PatchInput updates an existing saved list view.
type PatchInput struct {
	Name          *string            `json:"name"`
	Query         *string            `json:"query"`
	Filters       *map[string]string `json:"filters"`
	HiddenColumns *[]string          `json:"hiddenColumns"`
}

// Service is the saved-views application boundary.
type Service interface {
	List(ctx context.Context, tenantID, userID, viewKey string) ([]View, error)
	Create(ctx context.Context, tenantID, userID string, in CreateInput) (View, error)
	Patch(ctx context.Context, tenantID, userID, id string, in PatchInput) (View, error)
	Delete(ctx context.Context, tenantID, userID, id string) error
}

// FiltersJSON marshals filters for storage.
func FiltersJSON(m map[string]string) []byte {
	if m == nil {
		m = map[string]string{}
	}
	b, _ := json.Marshal(m)
	return b
}

// ColumnsJSON marshals hidden column ids for storage.
func ColumnsJSON(cols []string) []byte {
	if cols == nil {
		cols = []string{}
	}
	b, _ := json.Marshal(cols)
	return b
}

// ParseFilters unmarshals filters JSONB.
func ParseFilters(raw []byte) map[string]string {
	out := map[string]string{}
	if len(raw) == 0 || string(raw) == "null" {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		return map[string]string{}
	}
	return out
}

// ParseColumns unmarshals hidden_columns JSONB.
func ParseColumns(raw []byte) []string {
	out := []string{}
	if len(raw) == 0 || string(raw) == "null" {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		return []string{}
	}
	return out
}
