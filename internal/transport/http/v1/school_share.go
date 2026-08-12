package v1

import (
	"net/http"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) createSchoolShareLink(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var body struct {
		GuardianID      string     `json:"guardianId"`
		Label           string     `json:"label"`
		PrecisionM      int        `json:"precisionM"`
		VisibilityHours int        `json:"visibilityHours"`
		ExpiresAt       *time.Time `json:"expiresAt"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
		if actor == "" {
			actor = p.Email
		}
	}
	item, err := svc.CreateShareLink(r.Context(), tid, r.PathValue("id"), actor, school.CreateShareLinkInput{
		GuardianID: body.GuardianID, Label: body.Label, PrecisionM: body.PrecisionM,
		VisibilityHours: body.VisibilityHours, ExpiresAt: body.ExpiresAt,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.share_link.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) listSchoolShareLinks(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListShareLinks(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) revokeSchoolShareLink(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.RevokeShareLink(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.share_link.revoke", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) publicSchoolShare(w http.ResponseWriter, r *http.Request) {
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	token := strings.TrimSpace(r.PathValue("token"))
	if h.deps.PublicTrackLimiter != nil && !h.deps.PublicTrackLimiter.Allow(clientIP(r)+":school:"+token) {
		httpx.WriteJSON(w, http.StatusTooManyRequests, apperr.Envelope{
			Error: apperr.New(apperr.CodeUnavailable, "rate limit exceeded", true),
		})
		return
	}
	view, err := svc.PublicShareView(r.Context(), token)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, view)
}
