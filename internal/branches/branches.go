package branches

import (
	"context"
	"time"
)

// Branch is a depot / subsidiary within a tenant.
type Branch struct {
	ID       string `json:"id"`
	TenantID string `json:"tenantId"`
	Name     string `json:"name"`
	Code     string `json:"code,omitempty"`
	Address  string `json:"address,omitempty"`
	City     string `json:"city,omitempty"`
	Contact  string `json:"contact,omitempty"`
	Notes    string `json:"notes,omitempty"`
	// Lat/Lng are WGS84 depot coordinates when set (nullable for legacy rows).
	Lat       *float64  `json:"lat,omitempty"`
	Lng       *float64  `json:"lng,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Member struct {
	TenantID  string    `json:"tenantId"`
	BranchID  string    `json:"branchId"`
	UserID    string    `json:"userId"`
	CreatedAt time.Time `json:"createdAt"`
}

type CreateInput struct {
	Name    string   `json:"name"`
	Code    string   `json:"code"`
	Address string   `json:"address"`
	City    string   `json:"city"`
	Contact string   `json:"contact"`
	Notes   string   `json:"notes"`
	Lat     *float64 `json:"lat"`
	Lng     *float64 `json:"lng"`
}

type PatchInput struct {
	Name    *string  `json:"name"`
	Code    *string  `json:"code"`
	Address *string  `json:"address"`
	City    *string  `json:"city"`
	Contact *string  `json:"contact"`
	Notes   *string  `json:"notes"`
	Lat     *float64 `json:"lat"`
	Lng     *float64 `json:"lng"`
}

type SetMembersInput struct {
	UserIDs []string `json:"userIds"`
}

type ListFilter struct {
	Limit int
}

// Service is the branches application boundary.
type Service interface {
	Create(ctx context.Context, tenantID string, in CreateInput) (Branch, error)
	Get(ctx context.Context, tenantID, id string) (Branch, error)
	List(ctx context.Context, tenantID string, f ListFilter) ([]Branch, error)
	Patch(ctx context.Context, tenantID, id string, in PatchInput) (Branch, error)
	Delete(ctx context.Context, tenantID, id string) error
	ListMembers(ctx context.Context, tenantID, branchID string) ([]Member, error)
	SetMembers(ctx context.Context, tenantID, branchID string, userIDs []string) ([]Member, error)
	// MemberBranchIDs returns branch ids for a user in the tenant.
	MemberBranchIDs(ctx context.Context, tenantID, userID string) ([]string, error)
}
