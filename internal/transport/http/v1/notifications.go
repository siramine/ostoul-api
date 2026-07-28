package v1

import (
	"net/http"
	"strconv"

	"github.com/ostoul/ostoul-api/internal/notifications"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) listNotifications(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Notifications == nil {
		httpx.WriteError(w, apperr.Internal("notifications unavailable", nil))
		return
	}
	unreadOnly := r.URL.Query().Get("unread") == "true" || r.URL.Query().Get("unread") == "1"
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	uid := principalUserID(r)
	items, err := h.deps.Notifications.List(r.Context(), tid, uid, unreadOnly, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if items == nil {
		items = []notifications.Notification{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) unreadNotificationCount(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Notifications == nil {
		httpx.WriteError(w, apperr.Internal("notifications unavailable", nil))
		return
	}
	n, err := h.deps.Notifications.UnreadCount(r.Context(), tid, principalUserID(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"count": n})
}

func (h *Handler) markNotificationRead(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Notifications == nil {
		httpx.WriteError(w, apperr.Internal("notifications unavailable", nil))
		return
	}
	n, err := h.deps.Notifications.MarkRead(r.Context(), tid, principalUserID(r), r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, n)
}

func (h *Handler) markAllNotificationsRead(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Notifications == nil {
		httpx.WriteError(w, apperr.Internal("notifications unavailable", nil))
		return
	}
	updated, err := h.deps.Notifications.MarkAllRead(r.Context(), tid, principalUserID(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"updated": updated})
}
