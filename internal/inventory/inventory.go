package inventory

import (
	"context"
	"time"
)

// Stock statuses for hardware units and SIMs (not client inventory).
const (
	StatusInStock  = "in_stock"
	StatusReserved = "reserved"
	StatusAssigned = "assigned"
	StatusReturned = "returned"
	StatusRetired  = "retired"
)

// Item is a tracker/hardware stock row, located at a tenant site.
type Item struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenantId"`
	SiteID      string    `json:"siteId"`
	SKU         string    `json:"sku,omitempty"`
	Model       string    `json:"model,omitempty"`
	Serial      string    `json:"serial,omitempty"`
	IMEI        string    `json:"imei,omitempty"`
	Status      string    `json:"status"`
	DeviceID    string    `json:"deviceId,omitempty"`
	VehicleID   string    `json:"vehicleId,omitempty"`
	SimID       string    `json:"simId,omitempty"`
	ReservedFor string    `json:"reservedFor,omitempty"`
	Notes       string    `json:"notes,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// SIM is a SIM card stock row at a tenant site.
type SIM struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenantId"`
	SiteID      string    `json:"siteId"`
	ICCID       string    `json:"iccid"`
	MSISDN      string    `json:"msisdn,omitempty"`
	Carrier     string    `json:"carrier,omitempty"`
	Status      string    `json:"status"`
	ItemID      string    `json:"itemId,omitempty"`
	DeviceID    string    `json:"deviceId,omitempty"`
	ReservedFor string    `json:"reservedFor,omitempty"`
	Notes       string    `json:"notes,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// StockBucket is one site+status count for the dashboard.
type StockBucket struct {
	SiteID   string `json:"siteId"`
	SiteName string `json:"siteName"`
	Kind     string `json:"kind"` // item | sim
	Status   string `json:"status"`
	Count    int    `json:"count"`
}

// CreateItemInput receives device hardware stock at a site.
// When deviceId is omitted, IMEI+serial+model are required and a telematics device
// is find-or-provisioned and linked.
type CreateItemInput struct {
	SiteID   string `json:"siteId"`
	SKU      string `json:"sku"`
	Model    string `json:"model"`
	Serial   string `json:"serial"`
	IMEI     string `json:"imei"`
	DeviceID string `json:"deviceId"`
	SimID    string `json:"simId"`
	Notes    string `json:"notes"`
}

// PatchItemInput updates mutable item fields (not status transitions).
type PatchItemInput struct {
	SiteID   *string `json:"siteId"`
	SKU      *string `json:"sku"`
	Model    *string `json:"model"`
	Serial   *string `json:"serial"`
	IMEI     *string `json:"imei"`
	DeviceID *string `json:"deviceId"`
	SimID    *string `json:"simId"`
	Notes    *string `json:"notes"`
}

// ReserveInput reserves stock.
type ReserveInput struct {
	ReservedFor string `json:"reservedFor"`
}

// AssignItemInput assigns item stock to a vehicle (optionally linking a device).
type AssignItemInput struct {
	VehicleID string `json:"vehicleId"`
	DeviceID  string `json:"deviceId"`
}

// CreateSIMInput receives SIM stock at a site.
type CreateSIMInput struct {
	SiteID   string `json:"siteId"`
	ICCID    string `json:"iccid"`
	MSISDN   string `json:"msisdn"`
	Carrier  string `json:"carrier"`
	ItemID   string `json:"itemId"`
	DeviceID string `json:"deviceId"`
	Notes    string `json:"notes"`
}

// PatchSIMInput updates mutable SIM fields.
type PatchSIMInput struct {
	SiteID   *string `json:"siteId"`
	MSISDN   *string `json:"msisdn"`
	Carrier  *string `json:"carrier"`
	ItemID   *string `json:"itemId"`
	DeviceID *string `json:"deviceId"`
	Notes    *string `json:"notes"`
}

// AssignSIMInput links a SIM to an item and/or device.
type AssignSIMInput struct {
	ItemID   string `json:"itemId"`
	DeviceID string `json:"deviceId"`
}

// ItemListFilter filters hardware stock items.
type ItemListFilter struct {
	Status string
	SiteID string
	Limit  int
}

// SIMListFilter filters SIMs.
type SIMListFilter struct {
	Status string
	SiteID string
	Limit  int
}

// Service is the hardware-stock application boundary (not client inventory).
type Service interface {
	CreateItem(ctx context.Context, tenantID string, in CreateItemInput) (Item, error)
	GetItem(ctx context.Context, tenantID, id string) (Item, error)
	ListItems(ctx context.Context, tenantID string, f ItemListFilter) ([]Item, error)
	PatchItem(ctx context.Context, tenantID, id string, in PatchItemInput) (Item, error)
	ReserveItem(ctx context.Context, tenantID, id string, in ReserveInput) (Item, error)
	AssignItem(ctx context.Context, tenantID, id, actorID string, in AssignItemInput) (Item, error)
	ReturnItem(ctx context.Context, tenantID, id string) (Item, error)
	RetireItem(ctx context.Context, tenantID, id string) (Item, error)

	CreateSIM(ctx context.Context, tenantID string, in CreateSIMInput) (SIM, error)
	GetSIM(ctx context.Context, tenantID, id string) (SIM, error)
	ListSIMs(ctx context.Context, tenantID string, f SIMListFilter) ([]SIM, error)
	PatchSIM(ctx context.Context, tenantID, id string, in PatchSIMInput) (SIM, error)
	ReserveSIM(ctx context.Context, tenantID, id string, in ReserveInput) (SIM, error)
	AssignSIM(ctx context.Context, tenantID, id string, in AssignSIMInput) (SIM, error)
	ReturnSIM(ctx context.Context, tenantID, id string) (SIM, error)
	RetireSIM(ctx context.Context, tenantID, id string) (SIM, error)

	StockSummary(ctx context.Context, tenantID string) ([]StockBucket, error)
}
