package auth

import "strings"

// Canonical roles for human users (tenant_memberships.role / JWT claims).
const (
	RoleAdmin      = "Admin"
	RoleDispatcher = "Dispatcher"
	RoleManager    = "Manager"
	RoleViewer     = "Viewer"
	RoleDriver     = "Driver"
)

// API-key synthetic roles (scopesToRoles).
const (
	RoleAPIKeyRead  = "apikey:read"
	RoleAPIKeyWrite = "apikey:write"
	RoleAPIKeyAdmin = "apikey:admin"
)

// Permission is a coarse capability checked by HTTP middleware.
type Permission int

const (
	PermRead Permission = iota
	PermWrite
	PermAdmin
)

// NormalizeRole maps catalog aliases onto canonical roles.
func NormalizeRole(role string) string {
	switch strings.TrimSpace(role) {
	case "Fleet Manager", "fleet_manager", "manager":
		return RoleManager
	case "admin":
		return RoleAdmin
	case "dispatcher":
		return RoleDispatcher
	case "viewer":
		return RoleViewer
	case "driver":
		return RoleDriver
	default:
		return strings.TrimSpace(role)
	}
}

// HasPermission reports whether any of the principal's roles grants p.
func HasPermission(roles []string, p Permission) bool {
	switch p {
	case PermRead:
		return len(roles) > 0
	case PermWrite:
		for _, r := range roles {
			switch NormalizeRole(r) {
			case RoleAdmin, RoleDispatcher, RoleManager, RoleDriver, RoleAPIKeyWrite, RoleAPIKeyAdmin:
				return true
			}
		}
		return false
	case PermAdmin:
		for _, r := range roles {
			switch NormalizeRole(r) {
			case RoleAdmin, RoleAPIKeyAdmin:
				return true
			}
		}
		return false
	default:
		return false
	}
}

// CanAccessNav reports whether a web nav group should be shown for roles.
// Administration is Admin-only; Integrations mutations still need write on the API.
func CanAccessNav(roles []string, group string) bool {
	if group == "Administration" {
		return HasPermission(roles, PermAdmin)
	}
	return HasPermission(roles, PermRead)
}

// CanMutateUI is true when create/edit/delete affordances should show.
func CanMutateUI(roles []string) bool {
	return HasPermission(roles, PermWrite)
}
