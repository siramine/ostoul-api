package auth

import "strings"

// Canonical roles for human users (tenant_memberships.role / JWT claims).
const (
	RoleAdmin      = "Admin"
	RoleDispatcher = "Dispatcher"
	RoleManager    = "Manager"
	RoleViewer     = "Viewer"
	RoleDriver       = "Driver"
	RoleSchoolParent = "SchoolParent"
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
	// PermDriverWrite is for driver-safe mutations (own jobs, POD, DVIR, fuel logs, shifts).
	// Dispatchers/managers/admins also satisfy it; RoleDriver does not get PermWrite.
	PermDriverWrite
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

// IsSchoolParent reports whether the principal is a guardian (parent app) JWT.
func IsSchoolParent(roles []string) bool {
	for _, r := range roles {
		if NormalizeRole(r) == RoleSchoolParent {
			return true
		}
	}
	return false
}

// HasPermission reports whether any of the principal's roles grants p.
func HasPermission(roles []string, p Permission) bool {
	if IsSchoolParent(roles) {
		return false
	}
	switch p {
	case PermRead:
		return len(roles) > 0
	case PermWrite:
		for _, r := range roles {
			switch NormalizeRole(r) {
			case RoleAdmin, RoleDispatcher, RoleManager, RoleAPIKeyWrite, RoleAPIKeyAdmin:
				return true
			}
		}
		return false
	case PermDriverWrite:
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
// Administration is Admin-only; Organization (branches) is visible to members.
// Integrations/Devices mutations still need write on the API.
func CanAccessNav(roles []string, group string) bool {
	if group == "Administration" {
		return HasPermission(roles, PermAdmin)
	}
	return HasPermission(roles, PermRead)
}

// CanMutateUI is true when create/edit/delete affordances should show (not Drivers).
func CanMutateUI(roles []string) bool {
	return HasPermission(roles, PermWrite)
}

// CanDriverMutateUI is true for driver-safe action affordances (and full writers).
func CanDriverMutateUI(roles []string) bool {
	return HasPermission(roles, PermDriverWrite)
}
