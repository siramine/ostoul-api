package v1

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/realtime"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// withParentAuth authenticates a school_parent JWT and requires school_transport.
func (h *Handler) withParentAuth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearer(r.Header.Get("Authorization"))
		// EventSource cannot set Authorization; school parent live SSE keeps query JWT (IPC W3).
		if token == "" {
			token = h.takeQueryAccessToken(w, r)
		}
		if token == "" {
			httpx.WriteError(w, apperr.Unauthorized(""))
			return
		}
		p, err := h.deps.Auth.Authenticate(r.Context(), token)
		if err != nil || !auth.IsSchoolParent(p.Roles) {
			httpx.WriteError(w, apperr.Unauthorized(""))
			return
		}
		if p.TenantID == "" || p.UserID == "" {
			httpx.WriteError(w, apperr.Unauthorized("tenant required"))
			return
		}
		ctx := auth.WithPrincipal(r.Context(), p)
		r = r.WithContext(ctx)
		if !h.requireEntitlement(w, r, billing.EntitlementSchoolTransport) {
			return
		}
		next(w, r)
	})
}

func (h *Handler) requestSchoolParentMagicLink(w http.ResponseWriter, r *http.Request) {
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var body school.ParentMagicLinkRequest
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.allowAuthAttempt(w, r, body.Email) {
		return
	}
	_ = svc.RequestParentMagicLink(r.Context(), body.Email)
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{
		"ok": true,
		"message": "If that email is registered, a magic link was sent.",
	})
}

func (h *Handler) verifySchoolParentMagicLink(w http.ResponseWriter, r *http.Request) {
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var body school.ParentMagicLinkVerify
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.allowAuthAttempt(w, r, "parent-magic") {
		return
	}
	out, err := svc.VerifyParentMagicLink(r.Context(), body.Token)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAuditAs(r, out.Guardian.TenantID, out.Guardian.Email, "school.parent.magic_link.verify", out.Guardian.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) inviteSchoolGuardian(w http.ResponseWriter, r *http.Request) {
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
	var in school.InviteGuardianInput
	_ = httpx.DecodeJSON(r, &in) // body optional
	item, err := svc.InviteGuardian(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.guardian.invite", item.Guardian.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) registerSchoolDriverPushToken(w http.ResponseWriter, r *http.Request) {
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
	p, ok := auth.FromContext(r.Context())
	if !ok || strings.TrimSpace(p.UserID) == "" || strings.HasPrefix(p.UserID, "apikey:") {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	if strings.TrimSpace(h.schoolActorDriverID(r)) == "" {
		httpx.WriteError(w, apperr.Forbidden("driver profile required"))
		return
	}
	var in school.RegisterPushTokenInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	// subject_id = org user id so ListDriverUserIDs fan-out matches (M0).
	item, err := svc.RegisterPushToken(r.Context(), tid, school.PushSubjectDriver, p.UserID, school.PushAppOstoulDriver, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.driver.push_token.register", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) unregisterSchoolDriverPushToken(w http.ResponseWriter, r *http.Request) {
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
	p, ok := auth.FromContext(r.Context())
	if !ok || strings.TrimSpace(p.UserID) == "" {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	if strings.TrimSpace(h.schoolActorDriverID(r)) == "" {
		httpx.WriteError(w, apperr.Forbidden("driver profile required"))
		return
	}
	if err := svc.UnregisterPushToken(r.Context(), tid, school.PushSubjectDriver, p.UserID, r.PathValue("id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.driver.push_token.unregister", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) registerSchoolParentPushToken(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok || !auth.IsSchoolParent(p.Roles) {
		httpx.WriteError(w, apperr.Unauthorized(""))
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
	item, err := svc.RegisterPushToken(r.Context(), p.TenantID, school.PushSubjectGuardian, p.UserID, school.PushAppSchoolParent, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAuditAs(r, p.TenantID, p.Email, "school.parent.push_token.register", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) unregisterSchoolParentPushToken(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok || !auth.IsSchoolParent(p.Roles) {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	if err := svc.UnregisterPushToken(r.Context(), p.TenantID, school.PushSubjectGuardian, p.UserID, r.PathValue("id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAuditAs(r, p.TenantID, p.Email, "school.parent.push_token.unregister", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) getSchoolParentMe(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok || !auth.IsSchoolParent(p.Roles) {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.ParentMe(r.Context(), p.TenantID, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) listSchoolParentStudents(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok || !auth.IsSchoolParent(p.Roles) {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListParentStudents(r.Context(), p.TenantID, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getSchoolParentStudentToday(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok || !auth.IsSchoolParent(p.Roles) {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetParentStudentToday(r.Context(), p.TenantID, p.UserID, r.PathValue("id"), strings.TrimSpace(r.URL.Query().Get("date")))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) getSchoolParentStudentLive(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok || !auth.IsSchoolParent(p.Roles) {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetParentStudentLive(r.Context(), p.TenantID, p.UserID, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

// streamSchoolParentStudentLive is GET …/live/stream (SSE; poll live remains supported).
func (h *Handler) streamSchoolParentStudentLive(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok || !auth.IsSchoolParent(p.Roles) {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	studentID := r.PathValue("id")
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	// Validate link before opening the stream (anti-enumeration).
	first, err := svc.GetParentStudentLive(r.Context(), p.TenantID, p.UserID, studentID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	lastFP := ""
	emit := func(item school.ParentLive) bool {
		fp := parentLiveFingerprint(item)
		if fp == lastFP {
			return true
		}
		lastFP = fp
		b, err := json.Marshal(item)
		if err != nil {
			return true
		}
		if _, err := fmt.Fprintf(w, "event: live\ndata: %s\n\n", b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !emit(first) {
		return
	}

	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()

	var (
		sigCh  <-chan realtime.Signal
		cancel func()
		poll   *time.Ticker
	)
	if h.deps.Realtime != nil {
		sigCh, cancel = h.deps.Realtime.Subscribe(p.TenantID)
		defer cancel()
		poll = time.NewTicker(reconcilePoll)
	} else {
		poll = time.NewTicker(legacyPoll)
	}
	defer poll.Stop()

	refresh := func() bool {
		item, err := svc.GetParentStudentLive(r.Context(), p.TenantID, p.UserID, studentID)
		if err != nil {
			return false
		}
		return emit(item)
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepalive.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-poll.C:
			if !refresh() {
				return
			}
		case _, ok := <-sigCh:
			if !ok {
				return
			}
			if !refresh() {
				return
			}
		}
	}
}

func parentLiveFingerprint(item school.ParentLive) string {
	var lat, lng float64
	var updated string
	if item.Vehicle != nil {
		lat, lng = item.Vehicle.Lat, item.Vehicle.Lng
		updated = item.Vehicle.UpdatedAt.UTC().Format(time.RFC3339Nano)
	}
	var dist float64
	if item.DistanceM != nil {
		dist = *item.DistanceM
	}
	att := ""
	if item.Attendance != nil {
		att = item.Attendance.Status
	}
	return fmt.Sprintf("%s|%s|%s|%.6f|%.6f|%s|%.1f|%s",
		item.StudentID, item.RunID, item.RunStatus, lat, lng, updated, dist, att)
}

func (h *Handler) listSchoolParentStudentAttendance(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok || !auth.IsSchoolParent(p.Roles) {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListParentStudentAttendance(r.Context(), p.TenantID, p.UserID, r.PathValue("id"), school.ParentAttendanceFilter{
		From: strings.TrimSpace(r.URL.Query().Get("from")),
		To:   strings.TrimSpace(r.URL.Query().Get("to")),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) patchSchoolParentPreferences(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok || !auth.IsSchoolParent(p.Roles) {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var in school.PatchParentPreferencesInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchParentPreferences(r.Context(), p.TenantID, p.UserID, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAuditAs(r, p.TenantID, p.Email, "school.parent.preferences.patch", p.UserID)
	httpx.WriteJSON(w, http.StatusOK, item)
}
