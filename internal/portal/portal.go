// Package portal is COMP-13 customer-facing portal settings (tenant defaults + locale).
package portal

import (
	"context"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/trackinglinks"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

const (
	LocaleEN = "en"
	LocaleFR = "fr"
	LocaleAR = "ar"
)

// Settings are tenant defaults for public tracking links and portal locale.
type Settings struct {
	DefaultLocale      string    `json:"defaultLocale"`
	VisibilityHours    int       `json:"visibilityHours"`
	LocationPrecisionM int       `json:"locationPrecisionM"`
	ShowPOD            bool      `json:"showPod"`
	ShowVehicleApprox  bool      `json:"showVehicleApprox"`
	ShowCustomerName   bool      `json:"showCustomerName"`
	ShowETAWindow      bool      `json:"showEtaWindow"`
	UpdatedAt          time.Time `json:"updatedAt,omitempty"`
}

// PatchInput updates portal settings (Admin). Nil pointers = leave unchanged.
type PatchInput struct {
	DefaultLocale      *string `json:"defaultLocale"`
	VisibilityHours    *int    `json:"visibilityHours"`
	LocationPrecisionM *int    `json:"locationPrecisionM"`
	ShowPOD            *bool   `json:"showPod"`
	ShowVehicleApprox  *bool   `json:"showVehicleApprox"`
	ShowCustomerName   *bool   `json:"showCustomerName"`
	ShowETAWindow      *bool   `json:"showEtaWindow"`
}

// Service reads/writes tenant portal defaults.
type Service interface {
	GetSettings(ctx context.Context, tenantID string) (Settings, error)
	PatchSettings(ctx context.Context, tenantID string, in PatchInput) (Settings, error)
}

// DefaultSettings returns code defaults when no row exists.
func DefaultSettings() Settings {
	return Settings{
		DefaultLocale:      LocaleEN,
		VisibilityHours:    trackinglinks.DefaultVisibilityHours,
		LocationPrecisionM: trackinglinks.DefaultPrecisionM,
		ShowPOD:            true,
		ShowVehicleApprox:  true,
		ShowCustomerName:   true,
		ShowETAWindow:      true,
	}
}

// NormalizeLocale returns en|fr|ar or validation error.
func NormalizeLocale(v string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case LocaleEN, "":
		return LocaleEN, nil
	case LocaleFR:
		return LocaleFR, nil
	case LocaleAR:
		return LocaleAR, nil
	default:
		return "", apperr.Validation("defaultLocale must be en, fr, or ar", apperr.FieldIssue{Field: "defaultLocale", Issue: "invalid"})
	}
}

// ApplyToCreate fills omitted create fields from portal settings.
func ApplyToCreate(in trackinglinks.CreateInput, s Settings) trackinglinks.CreateInput {
	if in.VisibilityHours <= 0 {
		in.VisibilityHours = s.VisibilityHours
	}
	if in.LocationPrecisionM <= 0 {
		in.LocationPrecisionM = s.LocationPrecisionM
	}
	if in.ShowPOD == nil {
		v := s.ShowPOD
		in.ShowPOD = &v
	}
	if in.ShowVehicleApprox == nil {
		v := s.ShowVehicleApprox
		in.ShowVehicleApprox = &v
	}
	return in
}
