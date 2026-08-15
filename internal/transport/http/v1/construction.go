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
	items, err := svc.Utilization(r.Context(), tid, construction.UtilizationOpts{
		From: from, To: to, SiteID: r.URL.Query().Get("siteId"),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listConstructionWorksites(w http.ResponseWriter, r *http.Request) {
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
	items, err := svc.ListWorksites(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createConstructionWorksite(w http.ResponseWriter, r *http.Request) {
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
	var in construction.CreateWorksiteInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.CreateWorksite(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "construction.worksite.create", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) getConstructionWorksite(w http.ResponseWriter, r *http.Request) {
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
	out, err := svc.GetWorksite(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) patchConstructionWorksite(w http.ResponseWriter, r *http.Request) {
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
	var in construction.PatchWorksiteInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.PatchWorksite(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "construction.worksite.patch", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) createConstructionAssignment(w http.ResponseWriter, r *http.Request) {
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
	var in construction.CreateAssignmentInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.CreateAssignment(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "construction.assignment.create", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) listConstructionAssignments(w http.ResponseWriter, r *http.Request) {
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
	opts := construction.ListAssignmentsOpts{
		WorksiteID: r.URL.Query().Get("worksiteId"),
		VehicleID:  r.URL.Query().Get("vehicleId"),
	}
	if r.URL.Query().Get("active") == "1" || r.URL.Query().Get("active") == "true" {
		now := time.Now().UTC()
		opts.ActiveAt = &now
	}
	items, err := svc.ListAssignments(r.Context(), tid, opts)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listConstructionMovementEvents(w http.ResponseWriter, r *http.Request) {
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
	items, err := svc.ListMovementEvents(r.Context(), tid, construction.ListMovementOpts{
		VehicleID:  r.URL.Query().Get("vehicleId"),
		WorksiteID: r.URL.Query().Get("worksiteId"),
		Kind:       r.URL.Query().Get("kind"),
		Status:     r.URL.Query().Get("status"),
		From:       from,
		To:         to,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) ackConstructionMovementEvent(w http.ResponseWriter, r *http.Request) {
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
	out, err := svc.AckMovementEvent(r.Context(), tid, r.PathValue("id"), principalUserID(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "construction.movement.ack", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}
