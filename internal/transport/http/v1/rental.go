package v1

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/immobilize"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/rental"
	"github.com/ostoul/ostoul-api/internal/roles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireRental(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementRental)
}

func (h *Handler) rentalSvc(w http.ResponseWriter) rental.Service {
	if h.deps.Rental == nil {
		httpx.WriteError(w, apperr.Unavailable("rental unavailable"))
		return nil
	}
	return h.deps.Rental
}

func (h *Handler) listRentalCustomers(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	f := rental.CustomerListFilter{Q: strings.TrimSpace(r.URL.Query().Get("q"))}
	if v := strings.TrimSpace(r.URL.Query().Get("blacklisted")); v != "" {
		b := v == "true" || v == "1"
		f.Blacklisted = &b
	}
	items, err := svc.ListCustomers(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createRentalCustomer(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var in rental.CreateCustomerInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateCustomer(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.customer.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getRentalCustomer(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetCustomer(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchRentalCustomer(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var raw map[string]any
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := rental.PatchCustomerInput{}
	if v, ok := raw["name"].(string); ok {
		in.Name = &v
	}
	if v, ok := raw["email"].(string); ok {
		in.Email = &v
	}
	if v, ok := raw["phone"].(string); ok {
		in.Phone = &v
	}
	if v, ok := raw["nationalId"].(string); ok {
		in.NationalID = &v
	}
	if v, ok := raw["licenseNo"].(string); ok {
		in.LicenseNo = &v
	}
	if v, ok := raw["docsNotes"].(string); ok {
		in.DocsNotes = &v
	}
	if v, ok := raw["notes"].(string); ok {
		in.Notes = &v
	}
	if v, ok := raw["blacklisted"].(bool); ok {
		in.Blacklisted = &v
	}
	item, err := svc.PatchCustomer(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.customer.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) listRentalRatePlans(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	f := rental.RatePlanListFilter{}
	if v := strings.TrimSpace(r.URL.Query().Get("active")); v != "" {
		b := v == "true" || v == "1"
		f.Active = &b
	}
	items, err := svc.ListRatePlans(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createRentalRatePlan(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var in rental.CreateRatePlanInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateRatePlan(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.rate_plan.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getRentalRatePlan(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetRatePlan(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchRentalRatePlan(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var raw map[string]any
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := rental.PatchRatePlanInput{}
	if v, ok := raw["name"].(string); ok {
		in.Name = &v
	}
	if v, ok := raw["currency"].(string); ok {
		in.Currency = &v
	}
	if v, ok := raw["notes"].(string); ok {
		in.Notes = &v
	}
	if v, ok := raw["active"].(bool); ok {
		in.Active = &v
	}
	for _, key := range []struct {
		name string
		dst  **int64
	}{
		{"dailyCents", &in.DailyCents},
		{"hourlyCents", &in.HourlyCents},
		{"perKmCents", &in.PerKmCents},
		{"overtimeCents", &in.OvertimeCents},
		{"excessKmCents", &in.ExcessKmCents},
	} {
		if n, ok := jsonInt64(raw[key.name]); ok {
			*key.dst = &n
		}
	}
	if n, ok := jsonInt(raw["includedKmPerDay"]); ok {
		in.IncludedKmPerDay = &n
	}
	item, err := svc.PatchRatePlan(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.rate_plan.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) listRentalAgreements(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListAgreements(r.Context(), tid, rental.AgreementListFilter{
		Status:     strings.TrimSpace(r.URL.Query().Get("status")),
		CustomerID: strings.TrimSpace(r.URL.Query().Get("customerId")),
		VehicleID:  strings.TrimSpace(r.URL.Query().Get("vehicleId")),
		Overdue:    strings.TrimSpace(r.URL.Query().Get("overdue")) == "true" || strings.TrimSpace(r.URL.Query().Get("overdue")) == "1",
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createRentalAgreement(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var raw struct {
		CustomerID          string   `json:"customerId"`
		VehicleID           string   `json:"vehicleId"`
		RatePlanID          string   `json:"ratePlanId"`
		BranchID            string   `json:"branchId"`
		StartAt             string   `json:"startAt"`
		EndAt               string   `json:"endAt"`
		DepositCents        int64    `json:"depositCents"`
		Currency            string   `json:"currency"`
		OdoBaselineKm       *float64 `json:"odoBaselineKm"`
		FuelBaseline        string   `json:"fuelBaseline"`
		MileageLimitKm      *float64 `json:"mileageLimitKm"`
		OverdueGraceMinutes *int     `json:"overdueGraceMinutes"`
		GeofenceIDs         []string `json:"geofenceIds"`
		Notes               string   `json:"notes"`
	}
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := rental.CreateAgreementInput{
		CustomerID: raw.CustomerID, VehicleID: raw.VehicleID, RatePlanID: raw.RatePlanID,
		BranchID: raw.BranchID, DepositCents: raw.DepositCents, Currency: raw.Currency,
		OdoBaselineKm: raw.OdoBaselineKm, FuelBaseline: raw.FuelBaseline,
		MileageLimitKm: raw.MileageLimitKm, OverdueGraceMinutes: raw.OverdueGraceMinutes,
		GeofenceIDs: raw.GeofenceIDs, Notes: raw.Notes,
	}
	if strings.TrimSpace(raw.StartAt) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw.StartAt))
		if err != nil {
			httpx.WriteError(w, apperr.Validation("startAt must be RFC3339", apperr.FieldIssue{Field: "startAt", Issue: "invalid"}))
			return
		}
		in.StartAt = &t
	}
	if strings.TrimSpace(raw.EndAt) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw.EndAt))
		if err != nil {
			httpx.WriteError(w, apperr.Validation("endAt must be RFC3339", apperr.FieldIssue{Field: "endAt", Issue: "invalid"}))
			return
		}
		in.EndAt = &t
	}
	item, err := svc.CreateAgreement(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.agreement.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getRentalAgreement(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetAgreement(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchRentalAgreement(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var raw map[string]any
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := rental.PatchAgreementInput{}
	if v, ok := raw["customerId"].(string); ok {
		in.CustomerID = &v
	}
	if v, ok := raw["vehicleId"].(string); ok {
		in.VehicleID = &v
	}
	if v, ok := raw["ratePlanId"].(string); ok {
		in.RatePlanID = &v
	}
	if v, ok := raw["branchId"].(string); ok {
		in.BranchID = &v
	}
	if v, ok := raw["currency"].(string); ok {
		in.Currency = &v
	}
	if v, ok := raw["fuelBaseline"].(string); ok {
		in.FuelBaseline = &v
	}
	if v, ok := raw["notes"].(string); ok {
		in.Notes = &v
	}
	if n, ok := jsonInt64(raw["depositCents"]); ok {
		in.DepositCents = &n
	}
	if n, ok := raw["odoBaselineKm"].(float64); ok {
		in.OdoBaselineKm = &n
	}
	if n, ok := raw["mileageLimitKm"].(float64); ok {
		in.MileageLimitKm = &n
	}
	if n, ok := jsonInt(raw["overdueGraceMinutes"]); ok {
		in.OverdueGraceMinutes = &n
	}
	if raw["geofenceIds"] != nil {
		in.ClearGeofenceIDs = true
		switch v := raw["geofenceIds"].(type) {
		case []any:
			for _, item := range v {
				if s, ok := item.(string); ok {
					in.GeofenceIDs = append(in.GeofenceIDs, s)
				}
			}
		case []string:
			in.GeofenceIDs = v
		}
	}
	if v, ok := raw["startAt"].(string); ok && strings.TrimSpace(v) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(v))
		if err != nil {
			httpx.WriteError(w, apperr.Validation("startAt must be RFC3339"))
			return
		}
		in.StartAt = &t
	}
	if v, ok := raw["endAt"].(string); ok && strings.TrimSpace(v) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(v))
		if err != nil {
			httpx.WriteError(w, apperr.Validation("endAt must be RFC3339"))
			return
		}
		in.EndAt = &t
	}
	item, err := svc.PatchAgreement(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.agreement.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) reserveRentalAgreement(w http.ResponseWriter, r *http.Request) {
	h.transitionRentalAgreement(w, r, "reserve", func(svc rental.Service, tid, id string) (rental.Agreement, error) {
		return svc.ReserveAgreement(r.Context(), tid, id)
	})
}

func (h *Handler) activateRentalAgreement(w http.ResponseWriter, r *http.Request) {
	h.transitionRentalAgreement(w, r, "activate", func(svc rental.Service, tid, id string) (rental.Agreement, error) {
		return svc.ActivateAgreement(r.Context(), tid, id)
	})
}

func (h *Handler) cancelRentalAgreement(w http.ResponseWriter, r *http.Request) {
	h.transitionRentalAgreement(w, r, "cancel", func(svc rental.Service, tid, id string) (rental.Agreement, error) {
		return svc.CancelAgreement(r.Context(), tid, id)
	})
}

func (h *Handler) closeRentalAgreement(w http.ResponseWriter, r *http.Request) {
	h.transitionRentalAgreement(w, r, "close", func(svc rental.Service, tid, id string) (rental.Agreement, error) {
		return svc.CloseAgreement(r.Context(), tid, id)
	})
}

func (h *Handler) transitionRentalAgreement(w http.ResponseWriter, r *http.Request, action string, fn func(rental.Service, string, string) (rental.Agreement, error)) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	item, err := fn(svc, tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.agreement."+action, item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) checkoutRentalAgreement(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var raw struct {
		CheckedOutAt string         `json:"checkedOutAt"`
		OdoKm        *float64       `json:"odoKm"`
		FuelLevel    string         `json:"fuelLevel"`
		PhotoKeys    []string       `json:"photoKeys"`
		SignatureKey string         `json:"signatureKey"`
		Checklist    map[string]any `json:"checklist"`
		Notes        string         `json:"notes"`
	}
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := rental.CheckoutInput{
		OdoKm: raw.OdoKm, FuelLevel: raw.FuelLevel, PhotoKeys: raw.PhotoKeys,
		SignatureKey: raw.SignatureKey, Checklist: raw.Checklist, Notes: raw.Notes,
	}
	if strings.TrimSpace(raw.CheckedOutAt) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw.CheckedOutAt))
		if err != nil {
			httpx.WriteError(w, apperr.Validation("checkedOutAt must be RFC3339"))
			return
		}
		in.CheckedOutAt = &t
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	item, err := svc.CheckoutAgreement(r.Context(), tid, r.PathValue("id"), actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.agreement.checkout", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getRentalCheckout(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetCheckout(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) returnRentalAgreement(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var raw struct {
		ReturnedAt   string         `json:"returnedAt"`
		OdoKm        *float64       `json:"odoKm"`
		FuelLevel    string         `json:"fuelLevel"`
		DamageStatus string         `json:"damageStatus"`
		DamageNotes  string         `json:"damageNotes"`
		PhotoKeys    []string       `json:"photoKeys"`
		SignatureKey string         `json:"signatureKey"`
		Checklist    map[string]any `json:"checklist"`
		Notes        string         `json:"notes"`
	}
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := rental.ReturnInput{
		OdoKm: raw.OdoKm, FuelLevel: raw.FuelLevel, DamageStatus: raw.DamageStatus, DamageNotes: raw.DamageNotes,
		PhotoKeys: raw.PhotoKeys, SignatureKey: raw.SignatureKey, Checklist: raw.Checklist, Notes: raw.Notes,
	}
	if strings.TrimSpace(raw.ReturnedAt) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw.ReturnedAt))
		if err != nil {
			httpx.WriteError(w, apperr.Validation("returnedAt must be RFC3339"))
			return
		}
		in.ReturnedAt = &t
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	item, err := svc.ReturnAgreement(r.Context(), tid, r.PathValue("id"), actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.agreement.return", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getRentalReturn(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetReturn(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) extendRentalAgreement(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var raw struct {
		EndAt string `json:"endAt"`
	}
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	end, err := time.Parse(time.RFC3339, strings.TrimSpace(raw.EndAt))
	if err != nil {
		httpx.WriteError(w, apperr.Validation("endAt must be RFC3339", apperr.FieldIssue{Field: "endAt", Issue: "invalid"}))
		return
	}
	item, err := svc.ExtendAgreement(r.Context(), tid, r.PathValue("id"), rental.ExtendInput{EndAt: end})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.agreement.extend", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) listRentalDamage(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListDamageReports(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createRentalDamage(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var raw struct {
		Checklist  map[string]any          `json:"checklist"`
		PhotoKeys  []string                `json:"photoKeys"`
		CostLines  []rental.DamageCostLine `json:"costLines"`
		Currency   string                  `json:"currency"`
		Notes      string                  `json:"notes"`
		ReportedAt string                  `json:"reportedAt"`
	}
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := rental.CreateDamageInput{
		Checklist: raw.Checklist, PhotoKeys: raw.PhotoKeys, CostLines: raw.CostLines,
		Currency: raw.Currency, Notes: raw.Notes,
	}
	if strings.TrimSpace(raw.ReportedAt) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw.ReportedAt))
		if err != nil {
			httpx.WriteError(w, apperr.Validation("reportedAt must be RFC3339"))
			return
		}
		in.ReportedAt = &t
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	item, err := svc.CreateDamageReport(r.Context(), tid, r.PathValue("id"), actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.damage.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) listRentalBreaches(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListBreaches(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listRentalOverdue(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListOverdueAgreements(r.Context(), tid, 200)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) setRentalAgreementLimits(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var raw map[string]any
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := rental.SetLimitsInput{}
	if n, ok := raw["mileageLimitKm"].(float64); ok {
		in.MileageLimitKm = &n
	}
	if b, ok := raw["clearMileageLimit"].(bool); ok && b {
		in.ClearMileageLimit = true
	}
	if n, ok := jsonInt(raw["overdueGraceMinutes"]); ok {
		in.OverdueGraceMinutes = &n
	}
	if raw["geofenceIds"] != nil {
		in.SetGeofenceIDs = true
		switch v := raw["geofenceIds"].(type) {
		case []any:
			for _, item := range v {
				if s, ok := item.(string); ok {
					in.GeofenceIDs = append(in.GeofenceIDs, s)
				}
			}
		case []string:
			in.GeofenceIDs = v
		}
	}
	item, err := svc.SetAgreementLimits(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.agreement.limits", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) listRentalAgreementGeofences(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	if _, err := svc.GetAgreement(r.Context(), tid, r.PathValue("id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.ListAgreementGeofences(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listRentalAvailability(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	fromRaw := strings.TrimSpace(r.URL.Query().Get("from"))
	toRaw := strings.TrimSpace(r.URL.Query().Get("to"))
	from, err := time.Parse(time.RFC3339, fromRaw)
	if err != nil {
		httpx.WriteError(w, apperr.Validation("from must be RFC3339", apperr.FieldIssue{Field: "from", Issue: "invalid"}))
		return
	}
	to, err := time.Parse(time.RFC3339, toRaw)
	if err != nil {
		httpx.WriteError(w, apperr.Validation("to must be RFC3339", apperr.FieldIssue{Field: "to", Issue: "invalid"}))
		return
	}
	items, err := svc.ListAvailability(r.Context(), tid, rental.AvailabilityFilter{
		From: from, To: to,
		BranchID:  strings.TrimSpace(r.URL.Query().Get("branchId")),
		VehicleID: strings.TrimSpace(r.URL.Query().Get("vehicleId")),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createRentalBlock(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var raw struct {
		VehicleID string `json:"vehicleId"`
		Kind      string `json:"kind"`
		StartAt   string `json:"startAt"`
		EndAt     string `json:"endAt"`
		Notes     string `json:"notes"`
	}
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := rental.CreateBlockInput{
		VehicleID: raw.VehicleID,
		Kind:      raw.Kind,
		Notes:     raw.Notes,
	}
	if strings.TrimSpace(raw.StartAt) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw.StartAt))
		if err != nil {
			httpx.WriteError(w, apperr.Validation("startAt must be RFC3339", apperr.FieldIssue{Field: "startAt", Issue: "invalid"}))
			return
		}
		in.StartAt = &t
	}
	if strings.TrimSpace(raw.EndAt) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw.EndAt))
		if err != nil {
			httpx.WriteError(w, apperr.Validation("endAt must be RFC3339", apperr.FieldIssue{Field: "endAt", Issue: "invalid"}))
			return
		}
		in.EndAt = &t
	}
	item, err := svc.CreateBlock(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.block.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getRentalBlock(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetBlock(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchRentalBlock(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var raw struct {
		VehicleID *string `json:"vehicleId"`
		Kind      *string `json:"kind"`
		StartAt   *string `json:"startAt"`
		EndAt     *string `json:"endAt"`
		Notes     *string `json:"notes"`
	}
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := rental.PatchBlockInput{
		VehicleID: raw.VehicleID,
		Kind:      raw.Kind,
		Notes:     raw.Notes,
	}
	if raw.StartAt != nil {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(*raw.StartAt))
		if err != nil {
			httpx.WriteError(w, apperr.Validation("startAt must be RFC3339", apperr.FieldIssue{Field: "startAt", Issue: "invalid"}))
			return
		}
		in.StartAt = &t
	}
	if raw.EndAt != nil {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(*raw.EndAt))
		if err != nil {
			httpx.WriteError(w, apperr.Validation("endAt must be RFC3339", apperr.FieldIssue{Field: "endAt", Issue: "invalid"}))
			return
		}
		in.EndAt = &t
	}
	item, err := svc.PatchBlock(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.block.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteRentalBlock(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	id := r.PathValue("id")
	if err := svc.DeleteBlock(r.Context(), tid, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.block.delete", id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listRentalCharges(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListCharges(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if wantsCSV(r) {
		writeRentalChargesCSV(w, items)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) recomputeRentalCharges(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.RecomputeCharges(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.agreement.charges.recompute", r.PathValue("id"))
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listRentalUtilization(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	fromRaw := strings.TrimSpace(r.URL.Query().Get("from"))
	toRaw := strings.TrimSpace(r.URL.Query().Get("to"))
	from, err := time.Parse(time.RFC3339, fromRaw)
	if err != nil {
		httpx.WriteError(w, apperr.Validation("from must be RFC3339", apperr.FieldIssue{Field: "from", Issue: "invalid"}))
		return
	}
	to, err := time.Parse(time.RFC3339, toRaw)
	if err != nil {
		httpx.WriteError(w, apperr.Validation("to must be RFC3339", apperr.FieldIssue{Field: "to", Issue: "invalid"}))
		return
	}
	items, err := svc.ListUtilization(r.Context(), tid, rental.UtilizationFilter{
		From: from, To: to,
		BranchID:  strings.TrimSpace(r.URL.Query().Get("branchId")),
		VehicleID: strings.TrimSpace(r.URL.Query().Get("vehicleId")),
		Limit:     200,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if wantsCSV(r) {
		writeRentalUtilizationCSV(w, items)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func wantsCSV(r *http.Request) bool {
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("format")), "csv") {
		return true
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	return strings.Contains(accept, "text/csv")
}

func writeRentalChargesCSV(w http.ResponseWriter, items []rental.UsageCharge) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="rental-charges.csv"`)
	w.WriteHeader(http.StatusOK)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"id", "agreementId", "kind", "label", "quantity", "unitCents", "amountCents", "currency", "createdAt"})
	for _, c := range items {
		_ = cw.Write([]string{
			c.ID, c.AgreementID, c.Kind, c.Label,
			strconv.FormatFloat(c.Quantity, 'f', -1, 64),
			strconv.FormatInt(c.UnitCents, 10),
			strconv.FormatInt(c.AmountCents, 10),
			c.Currency,
			c.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	cw.Flush()
}

func writeRentalUtilizationCSV(w http.ResponseWriter, items []rental.UtilizationRow) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="rental-utilization.csv"`)
	w.WriteHeader(http.StatusOK)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"agreementId", "customerId", "vehicleId", "branchId", "status",
		"startAt", "endAt", "checkedOutAt", "returnedAt", "daysOut", "distanceKm", "draftChargeCents", "currency",
	})
	for _, row := range items {
		_ = cw.Write([]string{
			row.AgreementID, row.CustomerID, row.VehicleID, row.BranchID, row.Status,
			formatOptTime(row.StartAt), formatOptTime(row.EndAt),
			formatOptTime(row.CheckedOutAt), formatOptTime(row.ReturnedAt),
			strconv.FormatFloat(row.DaysOut, 'f', 4, 64),
			strconv.FormatFloat(row.DistanceKm, 'f', 3, 64),
			strconv.FormatInt(row.DraftChargeCents, 10),
			row.Currency,
		})
	}
	cw.Flush()
}

func formatOptTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func (h *Handler) listRentalStolen(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	f := rental.StolenListFilter{
		Status:      strings.TrimSpace(r.URL.Query().Get("status")),
		AgreementID: strings.TrimSpace(r.URL.Query().Get("agreementId")),
	}
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			f.Limit = n
		}
	}
	items, err := svc.ListStolenCases(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getRentalStolen(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetStolenCase(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) declareRentalStolen(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var in rental.DeclareStolenInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	item, err := svc.DeclareStolen(r.Context(), tid, r.PathValue("id"), actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.stolen.declare", item.ID)

	if in.RequestImmobilize {
		item = h.tryLinkStolenImmobilize(r, tid, actor, item)
	}
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) tryLinkStolenImmobilize(r *http.Request, tid, actor string, item rental.StolenCase) rental.StolenCase {
	return h.tryLinkStolenImmobilizeWithReason(r, tid, actor, item, "")
}

func (h *Handler) tryLinkStolenImmobilizeWithReason(r *http.Request, tid, actor string, item rental.StolenCase, reasonOverride string) rental.StolenCase {
	if item.ImmobilizeRequestID != "" {
		return item
	}
	if h.deps.Immobilize == nil {
		item.ImmobilizeSkippedReason = "immobilize_unavailable"
		return item
	}
	if h.deps.Billing != nil {
		if err := h.deps.Billing.Require(r.Context(), tid, billing.EntitlementImmobilize); err != nil {
			item.ImmobilizeSkippedReason = "immobilize_entitlement_required"
			return item
		}
	}
	if !h.principalHasCapability(r, roles.PermImmobilizeRequest) {
		item.ImmobilizeSkippedReason = "immobilize_permission_required"
		return item
	}
	if item.VehicleID == "" {
		item.ImmobilizeSkippedReason = "vehicle_required"
		return item
	}
	reason := strings.TrimSpace(reasonOverride)
	if reason == "" {
		reason = "Stolen case " + item.ID
		if item.PoliceRef != "" {
			reason += " (police: " + item.PoliceRef + ")"
		}
	}
	req, err := h.deps.Immobilize.CreateRequest(r.Context(), tid, actor, immobilize.CreateRequestInput{
		VehicleID:   item.VehicleID,
		Reason:      reason,
		AgreementID: item.AgreementID,
	})
	if err != nil {
		item.ImmobilizeSkippedReason = immobilizeSkipReason(err)
		return item
	}
	linked, lerr := h.deps.Rental.LinkStolenImmobilizeRequest(r.Context(), tid, item.ID, req.ID)
	if lerr != nil {
		item.ImmobilizeRequestID = req.ID
		item.ImmobilizeSkippedReason = "link_failed"
		return item
	}
	h.recordAudit(r, tid, "immobilize.request.create", req.ID)
	return linked
}

func immobilizeSkipReason(err error) string {
	if ae, ok := err.(*apperr.Error); ok && ae.Meta != nil {
		if r := ae.Meta["reason"]; r != "" {
			return r
		}
	}
	return "immobilize_request_failed"
}

func (h *Handler) resolveRentalStolen(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var in rental.ResolveStolenInput
	_ = httpx.DecodeJSON(r, &in) // body optional fields
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	item, err := svc.ResolveStolen(r.Context(), tid, r.PathValue("id"), actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.stolen.resolve", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) requestStolenImmobilize(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetStolenCase(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if item.Status != rental.StolenStatusOpen {
		httpx.WriteError(w, apperr.Conflict("stolen case is already resolved"))
		return
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = httpx.DecodeJSON(r, &body)
	if reason := strings.TrimSpace(body.Reason); reason != "" {
		item = h.tryLinkStolenImmobilizeWithReason(r, tid, actor, item, reason)
	} else {
		item = h.tryLinkStolenImmobilize(r, tid, actor, item)
	}
	if item.ImmobilizeRequestID == "" && item.ImmobilizeSkippedReason != "" {
		httpx.WriteError(w, apperr.Conflict(item.ImmobilizeSkippedReason))
		return
	}
	if item.ImmobilizeRequestID != "" {
		h.recordAudit(r, tid, "rental.stolen.immobilize", item.ID)
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func jsonInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		if err != nil {
			return 0, false
		}
		return parsed, true
	default:
		return 0, false
	}
}

func jsonInt(v any) (int, bool) {
	n, ok := jsonInt64(v)
	if !ok {
		return 0, false
	}
	return int(n), true
}
