package platformcontrol

import "strings"

// Platform operator roles (platform_operators.roles).
const (
	RoleOwner   = "PlatformOwner"
	RoleBilling = "PlatformBilling"
	RoleSupport = "PlatformSupport"
	RoleOps     = "PlatformOps"
)

// Permission keys checked by platform HTTP middleware (Phase 1+).
type Permission string

const (
	PermRead      Permission = "platform.read"
	PermWrite     Permission = "platform.write"
	PermBilling   Permission = "platform.billing"
	PermOps       Permission = "platform.ops"
	PermAudit     Permission = "platform.audit"
	PermOperators Permission = "platform.operators"
	PermSupport   Permission = "platform.support" // Phase 7 support sessions + read proxies
)

// NormalizeRole maps aliases onto canonical platform roles.
func NormalizeRole(role string) string {
	switch strings.TrimSpace(role) {
	case "owner", "platform_owner":
		return RoleOwner
	case "billing", "platform_billing":
		return RoleBilling
	case "support", "platform_support":
		return RoleSupport
	case "ops", "platform_ops":
		return RoleOps
	default:
		return strings.TrimSpace(role)
	}
}

// ValidRole reports whether r is a known platform role.
func ValidRole(role string) bool {
	switch NormalizeRole(role) {
	case RoleOwner, RoleBilling, RoleSupport, RoleOps:
		return true
	default:
		return false
	}
}

// HasPermission reports whether any of the operator's roles grants p.
func HasPermission(roles []string, p Permission) bool {
	for _, r := range roles {
		if roleHasPermission(NormalizeRole(r), p) {
			return true
		}
	}
	return false
}

func roleHasPermission(role string, p Permission) bool {
	switch role {
	case RoleOwner:
		return true
	case RoleBilling:
		switch p {
		case PermRead, PermWrite, PermBilling, PermAudit:
			return true
		}
	case RoleSupport:
		switch p {
		case PermRead, PermAudit, PermSupport:
			return true
		}
	case RoleOps:
		switch p {
		case PermRead, PermOps, PermAudit:
			return true
		}
	}
	return false
}
