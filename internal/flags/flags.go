package flags

import (
	"context"
	"strings"

	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// Well-known flag keys (feature_flags.name). Documented in identity-ent.md.
const (
	KeyOTAEnabled          = "ota.enabled"
	KeyExperimentalWSFleet = "experimental.ws_fleet"
)

// Lookup resolves per-tenant feature flags by name.
type Lookup interface {
	FlagEnabled(ctx context.Context, tenantID, name string) (enabled bool, found bool, err error)
}

// Service evaluates runtime feature flags.
type Service struct {
	Flags Lookup
}

// Enabled reports whether an explicit enabled flag row exists for key.
// Missing rows are treated as disabled (opt-in).
func (s *Service) Enabled(ctx context.Context, tenantID, key string) bool {
	if s == nil || s.Flags == nil {
		return false
	}
	key = strings.TrimSpace(key)
	if key == "" || tenantID == "" {
		return false
	}
	enabled, found, err := s.Flags.FlagEnabled(ctx, tenantID, key)
	if err != nil || !found {
		return false
	}
	return enabled
}

// Allowed returns whether the surface may proceed.
// When defaultOn is true, a missing flag is allowed (opt-out); when false, missing means deny (opt-in).
// An explicit disabled row always denies.
func (s *Service) Allowed(ctx context.Context, tenantID, key string, defaultOn bool) bool {
	if s == nil || s.Flags == nil {
		return defaultOn
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return defaultOn
	}
	enabled, found, err := s.Flags.FlagEnabled(ctx, tenantID, key)
	if err != nil {
		return defaultOn
	}
	if !found {
		return defaultOn
	}
	return enabled
}

// Require returns forbidden when Allowed is false.
func (s *Service) Require(ctx context.Context, tenantID, key string, defaultOn bool) error {
	if s.Allowed(ctx, tenantID, key, defaultOn) {
		return nil
	}
	ae := apperr.Forbidden("feature flag disabled: " + key)
	ae.Meta = map[string]string{"reason": "feature_flag", "flag": key}
	return ae
}
