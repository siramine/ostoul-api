package v1

import (
	"errors"
	"net/http"
	"time"

	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/construction"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireConstruction(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementConstruction)
}

func (h *Handler) constructionSvc(w http.ResponseWriter) construction.Service {
	if h.deps.Construction == nil {
		httpx.WriteError(w, apperr.Unavailable("construction unavailable"))
		return nil
	}
	return h.deps.Construction
}

func (h *Handler) getConstructionAsset(w http.ResponseWriter, r *http.Request) {
	if !h.requireConstruction(w, r) {
		return
	}
	svc := h.constructionSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.GetAsset(r.Context(), tid, r.PathValue("vehicleId"))
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Code == apperr.CodeNotFound {
			out, err = svc.EnsureAsset(r.Context(), tid, r.PathValue("vehicleId"))
		}
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) patchConstructionAsset(w http.ResponseWriter, r *http.Request) {
	if !h.requireConstruction(w, r) {
		return
	}
	svc := h.constructionSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in construction.PatchAssetInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.PatchAsset(r.Context(), tid, r.PathValue("vehicleId"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "construction.asset.patch", out.VehicleID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) listConstructionAssets(w http.ResponseWriter, r *http.Request) {
	if !h.requireConstruction(w, r) {
		return
	}
	svc := h.constructionSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.ListAssets(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listConstructionHours(w http.ResponseWriter, r *http.Request) {
	if !h.requireConstruction(w, r) {
		return
	}
	svc := h.constructionSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	from, to := parseFromTo(r)
	if r.URL.Query().Get("from") == "" && r.URL.Query().Get("to") == "" {
		to = time.Now().UTC()
		from = to.AddDate(0, 0, -30)
	}
	items, err := svc.ListHours(r.Context(), tid, construction.ListHoursOpts{
		VehicleID: r.URL.Query().Get("vehicleId"),
		From:      from,
		To:        to,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) constructionUtilization(w http.ResponseWriter, r *http.Request) {
	if !h.requireConstruction(w, r) {
		return
	}
	svc := h.constructionSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	from, to := parseFromTo(r)
	if r.URL.Query().Get("from") == "" && r.URL.Query().Get("to") == "" {
		to = time.Now().UTC()
		from = to.AddDate(0, 0, -30)
	}
	items, err := svc.Utilization(r.Context(), tid, construction.UtilizationOpts{From: from, To: to})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}
