package v1

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/fuelanalytics"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireFuelAnalytics(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementFuelAnalytics)
}

func (h *Handler) getFuelImportTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="ostoul-fuel-card-template.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, fuelanalytics.CSVTemplate())
}

func (h *Handler) listFuelSupplierMappings(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	items, err := h.deps.FuelAnalytics.ListMappings(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createFuelSupplierMapping(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	var body fuelanalytics.CreateMappingInput
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.deps.FuelAnalytics.CreateMapping(r.Context(), tid, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fuel.mapping.create", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) getFuelSupplierMapping(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	out, err := h.deps.FuelAnalytics.GetMapping(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) updateFuelSupplierMapping(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	var body fuelanalytics.UpdateMappingInput
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.deps.FuelAnalytics.UpdateMapping(r.Context(), tid, r.PathValue("id"), body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fuel.mapping.update", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) deleteFuelSupplierMapping(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	if err := h.deps.FuelAnalytics.DeleteMapping(r.Context(), tid, r.PathValue("id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fuel.mapping.delete", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) createFuelImport(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	var body []byte
	filename := "fuel-import.csv"
	dryRun := true
	var mappingID string
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			httpx.WriteError(w, apperr.Validation("invalid multipart CSV"))
			return
		}
		file, hdr, err := r.FormFile("file")
		if err != nil {
			httpx.WriteError(w, apperr.Validation("CSV file field required"))
			return
		}
		defer file.Close()
		if hdr != nil && hdr.Filename != "" {
			filename = hdr.Filename
		}
		body, err = io.ReadAll(io.LimitReader(file, 10<<20))
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if v := strings.TrimSpace(r.FormValue("dryRun")); v != "" {
			dryRun = parseBoolForm(v, true)
		}
		mappingID = strings.TrimSpace(r.FormValue("mappingId"))
	} else {
		body, err = io.ReadAll(io.LimitReader(r.Body, 10<<20))
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if v := r.URL.Query().Get("dryRun"); v != "" {
			dryRun = parseBoolForm(v, true)
		}
		mappingID = strings.TrimSpace(r.URL.Query().Get("mappingId"))
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	out, err := h.deps.FuelAnalytics.ImportCSV(r.Context(), tid, body, fuelanalytics.ImportOpts{
		DryRun: dryRun, MappingID: mappingID, Filename: filename, ActorID: actor,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fuel.import", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) listFuelImports(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	items, err := h.deps.FuelAnalytics.ListImports(r.Context(), tid, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getFuelImport(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	out, err := h.deps.FuelAnalytics.GetImport(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) listFuelTransactions(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	from, to := parseFromTo(r)
	if r.URL.Query().Get("from") == "" && r.URL.Query().Get("to") == "" {
		from, to = time.Time{}, time.Time{}
	}
	items, err := h.deps.FuelAnalytics.ListTransactions(r.Context(), tid, fuelanalytics.ListTransactionsOpts{
		VehicleID: r.URL.Query().Get("vehicleId"),
		Status:    r.URL.Query().Get("status"),
		From:      from,
		To:        to,
		Limit:     limit,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getFuelReconciliationSummary(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	out, err := h.deps.FuelAnalytics.ReconciliationSummary(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) detectFuelFillEvents(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	from, to := parseFromTo(r)
	n, err := h.deps.FuelAnalytics.DetectFillEvents(r.Context(), tid, from, to)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fuel.fill_events.detect", "")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"created": n})
}

func (h *Handler) matchFuelTransaction(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	var body struct {
		FillEventID string `json:"fillEventId"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if body.FillEventID == "" {
		httpx.WriteError(w, apperr.Validation("fillEventId required"))
		return
	}
	if err := h.deps.FuelAnalytics.MatchTransaction(r.Context(), tid, r.PathValue("id"), body.FillEventID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fuel.transaction.match", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) dismissFuelTransaction(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	var body struct {
		Note string `json:"note"`
	}
	_ = httpx.DecodeJSON(r, &body)
	if err := h.deps.FuelAnalytics.DismissTransaction(r.Context(), tid, r.PathValue("id"), body.Note); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fuel.transaction.dismiss", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listFuelFraudExceptions(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	out, err := h.deps.FuelAnalytics.ListFraudExceptions(r.Context(), tid, fuelanalytics.ListFraudOpts{
		VehicleID: r.URL.Query().Get("vehicleId"),
		Risk:      r.URL.Query().Get("risk"),
		Status:    r.URL.Query().Get("status"),
		Limit:     limit,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) getFuelFraudSummary(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	out, err := h.deps.FuelAnalytics.FraudSummary(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) resolveFuelFraudException(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	var body struct {
		Note string `json:"note"`
	}
	_ = httpx.DecodeJSON(r, &body)
	if err := h.deps.FuelAnalytics.ResolveFraudException(r.Context(), tid, r.PathValue("id"), body.Note, principalUserID(r)); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fuel.fraud.resolve", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) getFuelSpendPolicy(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	out, err := h.deps.FuelAnalytics.GetSpendPolicy(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) putFuelSpendPolicy(w http.ResponseWriter, r *http.Request) {
	if !h.requireFuelAnalytics(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	var body fuelanalytics.SpendPolicy
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.deps.FuelAnalytics.UpsertSpendPolicy(r.Context(), tid, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fuel.fraud.policy.upsert", tid)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func parseBoolForm(v string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}
