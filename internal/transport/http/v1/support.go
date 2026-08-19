package v1

import (
	"net/http"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/support"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireSupport(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementSupport)
}

func (h *Handler) supportSvc(w http.ResponseWriter) support.Service {
	if h.deps.Support == nil {
		httpx.WriteError(w, apperr.Unavailable("support unavailable"))
		return nil
	}
	return h.deps.Support
}

func (h *Handler) listSupportTickets(w http.ResponseWriter, r *http.Request) {
	if !h.requireSupport(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.supportSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListTickets(r.Context(), tid, support.ListFilter{
		Status:   strings.TrimSpace(r.URL.Query().Get("status")),
		Severity: strings.TrimSpace(r.URL.Query().Get("severity")),
		VehicleID: strings.TrimSpace(r.URL.Query().Get("vehicleId")),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createSupportTicket(w http.ResponseWriter, r *http.Request) {
	if !h.requireSupport(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.supportSvc(w)
	if svc == nil {
		return
	}
	var raw struct {
		Subject        string `json:"subject"`
		Description    string `json:"description"`
		Severity       string `json:"severity"`
		AssigneeUserID string `json:"assigneeUserId"`
		VehicleID      string `json:"vehicleId"`
		DeviceID       string `json:"deviceId"`
		SLADueAt       string `json:"slaDueAt"`
	}
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := support.CreateTicketInput{
		Subject: raw.Subject, Description: raw.Description, Severity: raw.Severity,
		AssigneeUserID: raw.AssigneeUserID, VehicleID: raw.VehicleID, DeviceID: raw.DeviceID,
	}
	if strings.TrimSpace(raw.SLADueAt) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw.SLADueAt))
		if err != nil {
			httpx.WriteError(w, apperr.Validation("slaDueAt must be RFC3339"))
			return
		}
		in.SLADueAt = &t
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	item, err := svc.CreateTicket(r.Context(), tid, actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "support.ticket.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getSupportTicket(w http.ResponseWriter, r *http.Request) {
	if !h.requireSupport(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.supportSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetTicket(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchSupportTicket(w http.ResponseWriter, r *http.Request) {
	if !h.requireSupport(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.supportSvc(w)
	if svc == nil {
		return
	}
	var in support.PatchTicketInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchTicket(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "support.ticket.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) resolveSupportTicket(w http.ResponseWriter, r *http.Request) {
	if !h.requireSupport(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.supportSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.ResolveTicket(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "support.ticket.resolve", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) closeSupportTicket(w http.ResponseWriter, r *http.Request) {
	if !h.requireSupport(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.supportSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.CloseTicket(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "support.ticket.close", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) listSupportTicketNotes(w http.ResponseWriter, r *http.Request) {
	if !h.requireSupport(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.supportSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListNotes(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) addSupportTicketNote(w http.ResponseWriter, r *http.Request) {
	if !h.requireSupport(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.supportSvc(w)
	if svc == nil {
		return
	}
	var in support.AddNoteInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	note, err := svc.AddNote(r.Context(), tid, r.PathValue("id"), actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "support.ticket.note", note.ID)
	httpx.WriteJSON(w, http.StatusCreated, note)
}
