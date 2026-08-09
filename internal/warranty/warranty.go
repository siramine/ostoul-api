package warranty

import (
	"context"
	"time"
)

const (
	StatusActive  = "active"
	StatusExpired = "expired"
	StatusVoid    = "void"
)

const (
	RMAOpen      = "open"
	RMAApproved  = "approved"
	RMAShipped   = "shipped"
	RMAReceived  = "received"
	RMAReplaced  = "replaced"
	RMAClosed    = "closed"
	RMARejected  = "rejected"
)

type Warranty struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenantId"`
	DeviceID  string    `json:"deviceId"`
	StartsAt  time.Time `json:"startsAt"`
	EndsAt    time.Time `json:"endsAt"`
	Provider  string    `json:"provider,omitempty"`
	Terms     string    `json:"terms,omitempty"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Case struct {
	ID                   string    `json:"id"`
	TenantID             string    `json:"tenantId"`
	WarrantyID           string    `json:"warrantyId,omitempty"`
	DeviceID             string    `json:"deviceId"`
	Status               string    `json:"status"`
	Reason               string    `json:"reason,omitempty"`
	CostCents            int64     `json:"costCents"`
	Currency             string    `json:"currency,omitempty"`
	ReplacementDeviceID  string    `json:"replacementDeviceId,omitempty"`
	Notes                string    `json:"notes,omitempty"`
	OpenedBy             string    `json:"openedBy,omitempty"`
	CreatedAt            time.Time `json:"createdAt"`
	UpdatedAt            time.Time `json:"updatedAt"`
}

type CreateWarrantyInput struct {
	DeviceID string     `json:"deviceId"`
	StartsAt time.Time  `json:"startsAt"`
	EndsAt   time.Time  `json:"endsAt"`
	Provider string     `json:"provider"`
	Terms    string     `json:"terms"`
	Status   string     `json:"status"`
}

type PatchWarrantyInput struct {
	StartsAt *time.Time `json:"startsAt"`
	EndsAt   *time.Time `json:"endsAt"`
	Provider *string    `json:"provider"`
	Terms    *string    `json:"terms"`
	Status   *string    `json:"status"`
}

type CreateRMAInput struct {
	WarrantyID string `json:"warrantyId"`
	DeviceID   string `json:"deviceId"`
	Reason     string `json:"reason"`
	CostCents  int64  `json:"costCents"`
	Currency   string `json:"currency"`
	Notes      string `json:"notes"`
}

type PatchRMAInput struct {
	Reason    *string `json:"reason"`
	CostCents *int64  `json:"costCents"`
	Currency  *string `json:"currency"`
	Notes     *string `json:"notes"`
	Status    *string `json:"status"`
}

type ReplaceInput struct {
	ReplacementDeviceID string `json:"replacementDeviceId"`
}

type ListFilter struct {
	DeviceID string
	Status   string
	Limit    int
}

type Service interface {
	CreateWarranty(ctx context.Context, tenantID string, in CreateWarrantyInput) (Warranty, error)
	GetWarranty(ctx context.Context, tenantID, id string) (Warranty, error)
	ListWarranties(ctx context.Context, tenantID string, f ListFilter) ([]Warranty, error)
	PatchWarranty(ctx context.Context, tenantID, id string, in PatchWarrantyInput) (Warranty, error)

	CreateRMA(ctx context.Context, tenantID, actorID string, in CreateRMAInput) (Case, error)
	GetRMA(ctx context.Context, tenantID, id string) (Case, error)
	ListRMA(ctx context.Context, tenantID string, f ListFilter) ([]Case, error)
	PatchRMA(ctx context.Context, tenantID, id string, in PatchRMAInput) (Case, error)
	ApproveRMA(ctx context.Context, tenantID, id string) (Case, error)
	RejectRMA(ctx context.Context, tenantID, id string) (Case, error)
	ReplaceRMA(ctx context.Context, tenantID, id, actorID string, in ReplaceInput) (Case, error)
	CloseRMA(ctx context.Context, tenantID, id string) (Case, error)
}
