package roles

import (
	"context"
	"strings"
	"time"
)

// Fine-grained permission keys (catalog). Built-in roles map via auth.HasPermission.
const (
	PermVehiclesRead      = "vehicles.read"
	PermVehiclesWrite     = "vehicles.write"
	PermDriversRead       = "drivers.read"
	PermDriversWrite      = "drivers.write"
	PermJobsRead          = "jobs.read"
	PermJobsWrite         = "jobs.write"
	PermWorkOrdersRead    = "work_orders.read"
	PermWorkOrdersWrite   = "work_orders.write"
	PermWorkOrdersApprove = "work_orders.approve"
	PermUsersAdmin        = "users.admin"
	PermBranchesAdmin     = "branches.admin"
	PermRolesAdmin        = "roles.admin"
	PermCatalogWrite      = "catalog.write"
	// COMP-12 enterprise governance depth.
	PermExportsCreate       = "exports.create"
	PermExportsDownload     = "exports.download"
	PermImmobilizeRequest   = "immobilize.request"
	PermImmobilizeApprove   = "immobilize.approve"
	PermImmobilizeRestore   = "immobilize.restore"
	PermImmobilizePolicy    = "immobilize.policy"
)

// Catalog is the stable permission list exposed to Admin UI.
func Catalog() []PermissionDef {
	return []PermissionDef{
		{Key: PermVehiclesRead, Label: "View vehicles", Group: "Fleet"},
		{Key: PermVehiclesWrite, Label: "Manage vehicles", Group: "Fleet"},
		{Key: PermDriversRead, Label: "View drivers", Group: "Drivers"},
		{Key: PermDriversWrite, Label: "Manage drivers", Group: "Drivers"},
		{Key: PermJobsRead, Label: "View jobs", Group: "Dispatch"},
		{Key: PermJobsWrite, Label: "Manage jobs", Group: "Dispatch"},
		{Key: PermWorkOrdersRead, Label: "View work orders", Group: "Maintenance"},
		{Key: PermWorkOrdersWrite, Label: "Manage work orders", Group: "Maintenance"},
		{Key: PermWorkOrdersApprove, Label: "Approve work orders", Group: "Maintenance"},
		{Key: PermCatalogWrite, Label: "Manage catalog entities", Group: "Fleet"},
		{Key: PermExportsCreate, Label: "Create data exports", Group: "Data"},
		{Key: PermExportsDownload, Label: "Download export artifacts", Group: "Data"},
		{Key: PermImmobilizeRequest, Label: "Request immobilize", Group: "Safety"},
		{Key: PermImmobilizeApprove, Label: "Approve or reject immobilize", Group: "Safety"},
		{Key: PermImmobilizeRestore, Label: "Restore mobility", Group: "Safety"},
		{Key: PermImmobilizePolicy, Label: "Manage immobilize policy", Group: "Safety"},
		{Key: PermUsersAdmin, Label: "Manage users", Group: "Admin"},
		{Key: PermBranchesAdmin, Label: "Manage branches", Group: "Admin"},
		{Key: PermRolesAdmin, Label: "Manage custom roles", Group: "Admin"},
	}
}

// AdminOnlyCapability reports keys that built-in Dispatcher/Manager must not receive via requireCapability.
func AdminOnlyCapability(key string) bool {
	switch key {
	case PermUsersAdmin, PermRolesAdmin, PermBranchesAdmin,
		PermImmobilizeApprove, PermImmobilizeRestore, PermImmobilizePolicy:
		return true
	default:
		return false
	}
}

// WriteEquivalentCapability reports keys that expand a custom role to coarse write (Dispatcher).
func WriteEquivalentCapability(key string) bool {
	switch key {
	case PermWorkOrdersApprove, PermBranchesAdmin,
		PermExportsCreate, PermImmobilizeRequest,
		PermImmobilizeApprove, PermImmobilizeRestore, PermImmobilizePolicy:
		return true
	default:
		return strings.HasSuffix(key, ".write")
	}
}

type PermissionDef struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Group string `json:"group"`
}

type Role struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenantId"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Permissions []string  `json:"permissions"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type CreateInput struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

type PatchInput struct {
	Name        *string  `json:"name"`
	Description *string  `json:"description"`
	Permissions *[]string `json:"permissions"`
}

type ListFilter struct {
	Limit int
}

// Service manages tenant custom roles.
type Service interface {
	Create(ctx context.Context, tenantID string, in CreateInput) (Role, error)
	Get(ctx context.Context, tenantID, id string) (Role, error)
	List(ctx context.Context, tenantID string, f ListFilter) ([]Role, error)
	Patch(ctx context.Context, tenantID, id string, in PatchInput) (Role, error)
	Delete(ctx context.Context, tenantID, id string) error
	// ResolvePermissions returns fine-grained keys for a membership role string
	// (built-in name or custom role id). Built-ins return nil (use auth.HasPermission).
	ResolvePermissions(ctx context.Context, tenantID, role string) ([]string, error)
}

// ValidPermission reports whether key is in the catalog.
func ValidPermission(key string) bool {
	for _, p := range Catalog() {
		if p.Key == key {
			return true
		}
	}
	return false
}

// Has reports whether perms contains key.
func Has(perms []string, key string) bool {
	for _, p := range perms {
		if p == key {
			return true
		}
	}
	return false
}
