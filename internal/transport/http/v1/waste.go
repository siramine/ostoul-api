package v1

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/waste"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireWaste(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementWaste)
}

func (h *Handler) wasteSvc(w http.ResponseWriter) waste.Service {
	if h.deps.Waste == nil {
		httpx.WriteError(w, apperr.Unavailable("waste unavailable"))
		return nil
	}
	return h.deps.Waste
}

func (h *Handler) listWasteContracts(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.ListContracts(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createWasteContract(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.CreateContractInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.CreateContract(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.contract.create", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) getWasteContract(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.GetContract(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) patchWasteContract(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.PatchContractInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.PatchContract(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.contract.patch", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) listWasteRoutes(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	f := waste.RouteListFilter{ContractID: strings.TrimSpace(r.URL.Query().Get("contractId"))}
	if v := strings.TrimSpace(r.URL.Query().Get("active")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			httpx.WriteError(w, apperr.Validation("invalid active", apperr.FieldIssue{Field: "active", Issue: "boolean"}))
			return
		}
		f.Active = &b
	}
	items, err := svc.ListRoutes(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createWasteRoute(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.CreateRouteInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.CreateRoute(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.route.create", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) getWasteRoute(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.GetRoute(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) patchWasteRoute(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.PatchRouteInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.PatchRoute(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.route.patch", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) listWasteRouteStops(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.ListStops(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createWasteRouteStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.CreateStopInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.CreateStop(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.stop.create", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) reorderWasteRouteStops(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.ReorderStopsInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.ReorderStops(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.stops.reorder", r.PathValue("id"))
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) patchWasteStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.PatchStopInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.PatchStop(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.stop.patch", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) deleteWasteStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	id := r.PathValue("id")
	if err := svc.DeleteStop(r.Context(), tid, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.stop.delete", id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) generateWasteRuns(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.GenerateRunsInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.GenerateRuns(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.runs.generate", in.Date)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listWasteRuns(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	f := waste.RunListFilter{
		Date:     strings.TrimSpace(r.URL.Query().Get("date")),
		Status:   strings.TrimSpace(r.URL.Query().Get("status")),
		RouteID:  strings.TrimSpace(r.URL.Query().Get("routeId")),
		DriverID: strings.TrimSpace(r.URL.Query().Get("driverId")),
	}
	items, err := svc.ListRuns(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getWasteRun(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.GetRun(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) patchWasteRun(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.PatchRunInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.PatchRun(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.run.patch", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) startWasteRun(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.StartRun(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.run.start", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) completeWasteRun(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.CompleteRun(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.run.complete", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) wasteRunProgress(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.GetRunProgress(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) serviceWasteRunStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.ServiceStopInput
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			httpx.WriteError(w, apperr.Validation("invalid json"))
			return
		}
	}
	if strings.TrimSpace(in.Method) == "" {
		in.Method = waste.VerifyDriverConfirm
	}
	out, err := svc.ServiceStop(r.Context(), tid, r.PathValue("id"), r.PathValue("stopId"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.stop.service", r.PathValue("id")+":"+r.PathValue("stopId"))
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) skipWasteRunStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.SkipStopInput
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			httpx.WriteError(w, apperr.Validation("invalid json"))
			return
		}
	}
	out, err := svc.SkipStop(r.Context(), tid, r.PathValue("id"), r.PathValue("stopId"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.stop.skip", r.PathValue("id")+":"+r.PathValue("stopId"))
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) listWasteMisses(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	f := waste.MissListFilter{
		Date:     strings.TrimSpace(r.URL.Query().Get("date")),
		RouteID:  strings.TrimSpace(r.URL.Query().Get("routeId")),
		RunID:    strings.TrimSpace(r.URL.Query().Get("runId")),
		Contract: strings.TrimSpace(r.URL.Query().Get("contractId")),
	}
	items, err := svc.ListMisses(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if items == nil {
		items = []waste.Miss{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}
