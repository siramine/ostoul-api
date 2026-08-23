package v1

import (
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/portal"
	"github.com/ostoul/ostoul-api/internal/trackinglinks"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) createTrackingLink(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementTrackingLinks) {
		return
	}
	if !h.requireDispatch(w, r) {
		return
	}
	if h.deps.TrackingLinks == nil {
		httpx.WriteError(w, apperr.Unavailable("tracking links unavailable"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	jobID := r.PathValue("id")
	j, err := h.deps.Dispatch.GetJob(r.Context(), tid, jobID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.assertJobAccess(r, j); err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		VisibilityHours    int        `json:"visibilityHours"`
		LocationPrecisionM int        `json:"locationPrecisionM"`
		ShowPOD            *bool      `json:"showPod"`
		ShowVehicleApprox  *bool      `json:"showVehicleApprox"`
		Label              string     `json:"label"`
		ExpiresAt          *time.Time `json:"expiresAt"`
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
	in := trackinglinks.CreateInput{
		VisibilityHours:    body.VisibilityHours,
		LocationPrecisionM: body.LocationPrecisionM,
		ShowPOD:            body.ShowPOD,
		ShowVehicleApprox:  body.ShowVehicleApprox,
		Label:              body.Label,
		ExpiresAt:          body.ExpiresAt,
	}
	if h.deps.Portal != nil {
		if settings, err := h.deps.Portal.GetSettings(r.Context(), tid); err == nil {
			in = portal.ApplyToCreate(in, settings)
		}
	}
	link, err := h.deps.TrackingLinks.Create(r.Context(), tid, jobID, actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "tracking_link.create", link.ID)
	httpx.WriteJSON(w, http.StatusCreated, link)
}

func (h *Handler) listTrackingLinks(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementTrackingLinks) {
		return
	}
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	jobID := r.PathValue("id")
	j, err := h.deps.Dispatch.GetJob(r.Context(), tid, jobID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.assertJobAccess(r, j); err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.deps.TrackingLinks.List(r.Context(), tid, jobID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) revokeTrackingLink(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementTrackingLinks) {
		return
	}
	if h.deps.TrackingLinks == nil {
		httpx.WriteError(w, apperr.Unavailable("tracking links unavailable"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	linkID := r.PathValue("id")
	link, err := h.deps.TrackingLinks.Revoke(r.Context(), tid, linkID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "tracking_link.revoke", link.ID)
	httpx.WriteJSON(w, http.StatusOK, link)
}

func (h *Handler) publicTrack(w http.ResponseWriter, r *http.Request) {
	if h.deps.TrackingLinks == nil {
		httpx.WriteError(w, apperr.NotFound("tracking link"))
		return
	}
	token := r.PathValue("token")
	if h.deps.PublicTrackLimiter != nil && !h.deps.PublicTrackLimiter.Allow(clientIP(r)+":"+token) {
		httpx.WriteJSON(w, http.StatusTooManyRequests, apperr.Envelope{
			Error: apperr.New(apperr.CodeUnavailable, "rate limit exceeded", true),
		})
		return
	}
	view, err := h.deps.TrackingLinks.PublicView(r.Context(), token)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, view)
}

func (h *Handler) publicTrackPOD(w http.ResponseWriter, r *http.Request) {
	if h.deps.TrackingLinks == nil || h.deps.Storage == nil {
		httpx.WriteError(w, apperr.NotFound("tracking link"))
		return
	}
	token := r.PathValue("token")
	kind := r.PathValue("kind")
	if h.deps.PublicTrackLimiter != nil && !h.deps.PublicTrackLimiter.Allow(clientIP(r)+":pod:"+token) {
		httpx.WriteJSON(w, http.StatusTooManyRequests, apperr.Envelope{
			Error: apperr.New(apperr.CodeUnavailable, "rate limit exceeded", true),
		})
		return
	}
	key, ct, err := h.deps.TrackingLinks.PublicPOD(r.Context(), token, kind)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	obj, err := h.deps.Storage.Get(r.Context(), key)
	if err != nil {
		httpx.WriteError(w, apperr.NotFound("tracking link"))
		return
	}
	defer obj.Body.Close()
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=60")
	_, _ = io.Copy(w, obj.Body)
}

func (h *Handler) publicTrackLogo(w http.ResponseWriter, r *http.Request) {
	if h.deps.TrackingLinks == nil || h.deps.Storage == nil {
		httpx.WriteError(w, apperr.NotFound("tracking link"))
		return
	}
	token := r.PathValue("token")
	if h.deps.PublicTrackLimiter != nil && !h.deps.PublicTrackLimiter.Allow(clientIP(r)+":logo:"+token) {
		httpx.WriteJSON(w, http.StatusTooManyRequests, apperr.Envelope{
			Error: apperr.New(apperr.CodeUnavailable, "rate limit exceeded", true),
		})
		return
	}
	key, err := h.deps.TrackingLinks.PublicLogo(r.Context(), token)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	obj, err := h.deps.Storage.Get(r.Context(), key)
	if err != nil {
		httpx.WriteError(w, apperr.NotFound("tracking link"))
		return
	}
	defer obj.Body.Close()
	ct := obj.ContentType
	if ct == "" {
		ct = "image/png"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=60")
	_, _ = io.Copy(w, obj.Body)
}

func (h *Handler) trackingLinksTenantAnalytics(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementTrackingLinks) {
		return
	}
	if h.deps.TrackingLinks == nil {
		httpx.WriteError(w, apperr.Unavailable("tracking links unavailable"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	days := 7
	if v := strings.TrimSpace(r.URL.Query().Get("days")); v == "30" {
		days = 30
	}
	out, err := h.deps.TrackingLinks.TenantAnalytics(r.Context(), tid, days)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) trackingLinksJobAnalytics(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementTrackingLinks) {
		return
	}
	if !h.requireDispatch(w, r) {
		return
	}
	if h.deps.TrackingLinks == nil {
		httpx.WriteError(w, apperr.Unavailable("tracking links unavailable"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	jobID := r.PathValue("id")
	j, err := h.deps.Dispatch.GetJob(r.Context(), tid, jobID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.assertJobAccess(r, j); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.deps.TrackingLinks.JobAnalytics(r.Context(), tid, jobID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i > 0 {
		return host[:i]
	}
	return host
}
