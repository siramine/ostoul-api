package tenants

import (
	"context"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// Require returns the authenticated principal's tenant ID or an unauthorized error.
func Require(ctx context.Context) (string, error) {
	p, ok := auth.FromContext(ctx)
	if !ok || p.TenantID == "" {
		return "", apperr.Unauthorized("tenant required")
	}
	return p.TenantID, nil
}

// FromPrincipal is a typed helper when the principal is already loaded.
func FromPrincipal(p auth.Principal) (string, error) {
	if p.TenantID == "" {
		return "", apperr.Unauthorized("tenant required")
	}
	return p.TenantID, nil
}
