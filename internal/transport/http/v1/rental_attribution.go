package v1

import (
	"net/http"
	"time"

	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/rental"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/internal/trips"
)

// hasRentalEntitlement reports whether the tenant may use rental features.
// Best-effort: missing billing outside production is treated as allowed (same as requireEntitlement).
func (h *Handler) hasRentalEntitlement(r *http.Request, tid string) bool {
	if h.deps.Rental == nil {
		return false
	}
	if h.deps.Billing == nil {
		return true
	}
	if err := h.deps.Billing.Require(r.Context(), tid, billing.EntitlementRental); err != nil {
		return false
	}
	return true
}

func (h *Handler) lookupAttribution(r *http.Request, tid string, keys []rental.AttributionKey) map[string]rental.Attribution {
	if len(keys) == 0 || !h.hasRentalEntitlement(r, tid) {
		return nil
	}
	m, err := h.deps.Rental.FindAttributionByVehicles(r.Context(), tid, keys)
	if err != nil || len(m) == 0 {
		return nil
	}
	return m
}

func (h *Handler) enrichAlertAttribution(r *http.Request, tid string, items []alerts.Alert) {
	keys := make([]rental.AttributionKey, 0, len(items))
	for _, a := range items {
		if a.VehicleID == "" {
			continue
		}
		asOf := a.Time
		if asOf.IsZero() {
			asOf = a.CreatedAt
		}
		keys = append(keys, rental.AttributionKey{VehicleID: a.VehicleID, AsOf: asOf})
	}
	m := h.lookupAttribution(r, tid, keys)
	if m == nil {
		return
	}
	for i := range items {
		if items[i].VehicleID == "" {
			continue
		}
		asOf := items[i].Time
		if asOf.IsZero() {
			asOf = items[i].CreatedAt
		}
		if attr, ok := m[rental.AttributionMapKey(items[i].VehicleID, asOf)]; ok {
			items[i].RentalAgreementID = attr.AgreementID
			items[i].CustomerID = attr.CustomerID
		}
	}
}

func (h *Handler) enrichOneAlertAttribution(r *http.Request, tid string, a *alerts.Alert) {
	if a == nil || a.VehicleID == "" || !h.hasRentalEntitlement(r, tid) {
		return
	}
	asOf := a.Time
	if asOf.IsZero() {
		asOf = a.CreatedAt
	}
	attr, ok, err := h.deps.Rental.FindAttributionByVehicle(r.Context(), tid, a.VehicleID, asOf)
	if err != nil || !ok {
		return
	}
	a.RentalAgreementID = attr.AgreementID
	a.CustomerID = attr.CustomerID
}

func (h *Handler) enrichTripAttribution(r *http.Request, tid string, items []trips.Trip) {
	keys := make([]rental.AttributionKey, 0, len(items))
	for _, t := range items {
		if t.VehicleID == "" {
			continue
		}
		keys = append(keys, rental.AttributionKey{VehicleID: t.VehicleID, AsOf: t.StartedAt})
	}
	m := h.lookupAttribution(r, tid, keys)
	if m == nil {
		return
	}
	for i := range items {
		if items[i].VehicleID == "" {
			continue
		}
		if attr, ok := m[rental.AttributionMapKey(items[i].VehicleID, items[i].StartedAt)]; ok {
			items[i].RentalAgreementID = attr.AgreementID
			items[i].CustomerID = attr.CustomerID
		}
	}
}

func (h *Handler) enrichOneTripAttribution(r *http.Request, tid string, t *trips.Trip) {
	if t == nil || t.VehicleID == "" || !h.hasRentalEntitlement(r, tid) {
		return
	}
	attr, ok, err := h.deps.Rental.FindAttributionByVehicle(r.Context(), tid, t.VehicleID, t.StartedAt)
	if err != nil || !ok {
		return
	}
	t.RentalAgreementID = attr.AgreementID
	t.CustomerID = attr.CustomerID
}

func (h *Handler) enrichPositionAttribution(r *http.Request, tid string, items []telemetry.Position) {
	keys := make([]rental.AttributionKey, 0, len(items))
	asOfs := make([]time.Time, len(items))
	now := time.Now().UTC()
	for i, p := range items {
		if p.VehicleID == "" {
			continue
		}
		asOf := p.RecordedAt
		if asOf.IsZero() {
			asOf = now
		}
		asOfs[i] = asOf
		keys = append(keys, rental.AttributionKey{VehicleID: p.VehicleID, AsOf: asOf})
	}
	m := h.lookupAttribution(r, tid, keys)
	if m == nil {
		return
	}
	for i := range items {
		if items[i].VehicleID == "" {
			continue
		}
		if attr, ok := m[rental.AttributionMapKey(items[i].VehicleID, asOfs[i])]; ok {
			items[i].RentalAgreementID = attr.AgreementID
			items[i].CustomerID = attr.CustomerID
		}
	}
}
