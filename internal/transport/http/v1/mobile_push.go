package v1

import (
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/mobilepush"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) registerOrgPushToken(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok || strings.TrimSpace(p.UserID) == "" {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	if auth.IsSchoolParent(p.Roles) || strings.HasPrefix(p.UserID, "apikey:") {
		httpx.WriteError(w, apperr.Forbidden("org user required"))
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var in school.RegisterPushTokenInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	appID := strings.TrimSpace(in.AppID)
	if !mobilepush.ValidOrgAppID(appID) {
		httpx.WriteError(w, apperr.Validation("appId must be fleet_manager, ostoul_driver, or ostoul_install",
			apperr.FieldIssue{Field: "appId", Issue: "invalid"}))
		return
	}
	subjectType := mobilepush.SubjectForOrgApp(appID)
	item, err := svc.RegisterPushToken(r.Context(), p.TenantID, subjectType, p.UserID, appID, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, p.TenantID, "mobile.push_token.register", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) unregisterOrgPushToken(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok || strings.TrimSpace(p.UserID) == "" {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	if auth.IsSchoolParent(p.Roles) || strings.HasPrefix(p.UserID, "apikey:") {
		httpx.WriteError(w, apperr.Forbidden("org user required"))
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	tokenID := r.PathValue("id")
	// Token may be user or driver_user depending on app_id; try both.
	err := svc.UnregisterPushToken(r.Context(), p.TenantID, school.PushSubjectUser, p.UserID, tokenID)
	if err != nil {
		if apperr.IsNotFound(err) {
			err = svc.UnregisterPushToken(r.Context(), p.TenantID, school.PushSubjectDriver, p.UserID, tokenID)
		}
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, p.TenantID, "mobile.push_token.unregister", tokenID)
	w.WriteHeader(http.StatusNoContent)
}
