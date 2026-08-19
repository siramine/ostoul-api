package onboarding

import (
	"context"
	"time"
)

const ChecklistVersion = 1

// Step statuses.
const (
	StepPending   = "pending"
	StepComplete  = "complete"
	StepDismissed = "dismissed"
	StepBlocked   = "blocked"
)

// StepDef is a versioned checklist definition.
type StepDef struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Optional bool   `json:"optional"`
}

// StepState is persisted progress for one step.
type StepState struct {
	Status      string     `json:"status"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
	DismissedAt *time.Time `json:"dismissedAt,omitempty"`
	BlockedReason string   `json:"blockedReason,omitempty"`
}

// State is the tenant onboarding progress document.
type State struct {
	TenantID       string               `json:"tenantId"`
	Version        int                  `json:"version"`
	Steps          map[string]StepState `json:"steps"`
	UpdatedAt      time.Time            `json:"updatedAt"`
	CompletedCount int                  `json:"completedCount"`
	TotalCount     int                  `json:"totalCount"`
	Ready          bool                 `json:"ready"`
	Definitions    []StepDef            `json:"definitions"`
}

// DefaultSteps is the v1 checklist.
func DefaultSteps() []StepDef {
	return []StepDef{
		{ID: "org_profile", Title: "Organization profile"},
		{ID: "add_vehicles", Title: "Add vehicles"},
		{ID: "add_drivers", Title: "Add drivers"},
		{ID: "register_devices", Title: "Register devices"},
		{ID: "assign_devices", Title: "Assign devices to vehicles"},
		{ID: "verify_positions", Title: "Verify incoming positions"},
		{ID: "alert_rules", Title: "Configure alert rules", Optional: true},
		{ID: "sites_geofences", Title: "Add sites and geofences", Optional: true},
		{ID: "invite_users", Title: "Invite users", Optional: true},
		{ID: "configure_reports", Title: "Configure reports", Optional: true},
		{ID: "go_live", Title: "Validate go-live readiness"},
	}
}

// Summary is admin-visible funnel metrics (COMP-05a).
type Summary struct {
	Completed       int       `json:"completed"`
	Dismissed       int       `json:"dismissed"`
	Pending         int       `json:"pending"`
	Blocked         int       `json:"blocked"`
	Total           int       `json:"total"`
	PercentComplete int       `json:"percentComplete"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// SummaryFromState derives funnel counts from a checklist snapshot.
func SummaryFromState(st State) Summary {
	sum := Summary{
		Total:     len(st.Definitions),
		UpdatedAt: st.UpdatedAt,
	}
	if sum.Total == 0 {
		sum.Total = st.TotalCount
	}
	for _, d := range st.Definitions {
		cur, ok := st.Steps[d.ID]
		if !ok {
			sum.Pending++
			continue
		}
		switch cur.Status {
		case StepComplete:
			sum.Completed++
		case StepDismissed:
			sum.Dismissed++
		case StepBlocked:
			sum.Blocked++
		default:
			sum.Pending++
		}
	}
	done := sum.Completed + sum.Dismissed
	if sum.Total > 0 {
		sum.PercentComplete = done * 100 / sum.Total
	}
	return sum
}

// Service is the onboarding boundary.
type Service interface {
	Get(ctx context.Context, tenantID string) (State, error)
	Complete(ctx context.Context, tenantID, stepID string) (State, error)
	Dismiss(ctx context.Context, tenantID, stepID string) (State, error)
}
