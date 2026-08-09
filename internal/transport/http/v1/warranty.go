package v1

import (
	"net/http"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/warranty"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireWarranty(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementWarranty)
}

func (h *Handler) warrantySvc(w http.ResponseWriter) warranty.Service {
	if h.deps.Warranty == nil {
		httpx.WriteError(w, apperr.Unavailable("warranty unavailable"))
		return nil
	}
	return h.deps.Warranty
}

func (h *Handler) listWarranties(w http.ResponseWriter, r *http.Request) {
	if !h.requireWarranty(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.warrantySvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListWarranties(r.Context(), tid, warranty.ListFilter{
		DeviceID: strings.TrimSpace(r.URL.Query().Get("deviceId")),
		Status:   strings.TrimSpace(r.URL.Query().Get("status")),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createWarranty(w http.ResponseWriter, r *http.Request) {
	if !h.requireWarranty(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.warrantySvc(w)
	if svc == nil {
		return
	}
	var raw struct {
		DeviceID string `json:"deviceId"`
		StartsAt string `json:"startsAt"`
		EndsAt   string `json:"endsAt"`
		Provider string `json:"provider"`
		Terms    string `json:"terms"`
		Status   string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	starts, err := time.Parse(time.RFC3339, strings.TrimSpace(raw.StartsAt))
	if err != nil {
		httpx.WriteError(w, apperr.Validation("startsAt must be RFC3339", apperr.FieldIssue{Field: "startsAt", Issue: "invalid"}))
		return
	}
	ends, err := time.Parse(time.RFC3339, strings.TrimSpace(raw.EndsAt))
	if err != nil {
		httpx.WriteError(w, apperr.Validation("endsAt must be RFC3339", apperr.FieldIssue{Field: "endsAt", Issue: "invalid"}))
		return
	}
	item, err := svc.CreateWarranty(r.Context(), tid, warranty.CreateWarrantyInput{
		DeviceID: raw.DeviceID, StartsAt: starts, EndsAt: ends,
		Provider: raw.Provider, Terms: raw.Terms, Status: raw.Status,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "warranty.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getWarranty(w http.ResponseWriter, r *http.Request) {
	if !h.requireWarranty(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.warrantySvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetWarranty(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchWarranty(w http.ResponseWriter, r *http.Request) {
	if !h.requireWarranty(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.warrantySvc(w)
	if svc == nil {
		return
	}
	var raw map[string]any
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := warranty.PatchWarrantyInput{}
	if v, ok := raw["provider"].(string); ok {
		in.Provider = &v
	}
	if v, ok := raw["terms"].(string); ok {
		in.Terms = &v
	}
	if v, ok := raw["status"].(string); ok {
		in.Status = &v
	}
	if v, ok := raw["endsAt"].(string); ok && strings.TrimSpace(v) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(v))
		if err != nil {
			httpx.WriteError(w, apperr.Validation("endsAt must be RFC3339"))
			return
		}
		in.EndsAt = &t
	}
	if v, ok := raw["startsAt"].(string); ok && strings.TrimSpace(v) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(v))
		if err != nil {
			httpx.WriteError(w, apperr.Validation("startsAt must be RFC3339"))
			return
		}
		in.StartsAt = &t
	}
	item, err := svc.PatchWarranty(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "warranty.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) listRMA(w http.ResponseWriter, r *http.Request) {
	if !h.requireWarranty(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.warrantySvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListRMA(r.Context(), tid, warranty.ListFilter{
		DeviceID: strings.TrimSpace(r.URL.Query().Get("deviceId")),
		Status:   strings.TrimSpace(r.URL.Query().Get("status")),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createRMA(w http.ResponseWriter, r *http.Request) {
	if !h.requireWarranty(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.warrantySvc(w)
	if svc == nil {
		return
	}
	var in warranty.CreateRMAInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	item, err := svc.CreateRMA(r.Context(), tid, actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rma.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getRMA(w http.ResponseWriter, r *http.Request) {
	if !h.requireWarranty(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.warrantySvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetRMA(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchRMA(w http.ResponseWriter, r *http.Request) {
	if !h.requireWarranty(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.warrantySvc(w)
	if svc == nil {
		return
	}
	var in warranty.PatchRMAInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchRMA(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rma.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) approveRMA(w http.ResponseWriter, r *http.Request) {
	h.transitionRMA(w, r, "approve")
}
func (h *Handler) rejectRMA(w http.ResponseWriter, r *http.Request) {
	h.transitionRMA(w, r, "reject")
}
func (h *Handler) replaceRMA(w http.ResponseWriter, r *http.Request) {
	h.transitionRMA(w, r, "replace")
}
func (h *Handler) closeRMA(w http.ResponseWriter, r *http.Request) {
	h.transitionRMA(w, r, "close")
}

func (h *Handler) transitionRMA(w http.ResponseWriter, r *http.Request, action string) {
	if !h.requireWarranty(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.warrantySvc(w)
	if svc == nil {
		return
	}
	id := r.PathValue("id")
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	var item warranty.Case
	switch action {
	case "approve":
		item, err = svc.ApproveRMA(r.Context(), tid, id)
	case "reject":
		item, err = svc.RejectRMA(r.Context(), tid, id)
	case "close":
		item, err = svc.CloseRMA(r.Context(), tid, id)
	case "replace":
		var in warranty.ReplaceInput
		if err := httpx.DecodeJSON(r, &in); err != nil {
			httpx.WriteError(w, err)
			return
		}
		item, err = svc.ReplaceRMA(r.Context(), tid, id, actor, in)
	default:
		httpx.WriteError(w, apperr.Validation("unknown action"))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rma."+action, item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}
