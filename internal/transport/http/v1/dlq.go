package v1

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) metrics(w http.ResponseWriter, r *http.Request) {
	if h.deps.Metrics == nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("# no metrics registry\n"))
		return
	}
	h.deps.Metrics.ServeHTTP(w, r)
}

func (h *Handler) listDLQ(w http.ResponseWriter, r *http.Request) {
	if h.deps.DLQ == nil {
		httpx.WriteError(w, apperr.Unavailable("dlq store unavailable"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	status := r.URL.Query().Get("status")
	if status == "" {
		status = outbox.DLQStatusPending
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	rows, err := h.deps.DLQ.List(r.Context(), tid, status, limit)
	if err != nil {
		httpx.WriteError(w, apperr.Internal("list dlq", err))
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, e := range rows {
		item := map[string]any{
			"id":           e.ID,
			"tenantId":     e.TenantID,
			"reason":       e.Reason,
			"attempts":     e.Attempts,
			"status":       e.Status,
			"consumerName": e.ConsumerName,
			"createdAt":    e.CreatedAt,
		}
		if e.ResolvedAt != nil {
			item["resolvedAt"] = e.ResolvedAt
		}
		var payload any
		if json.Unmarshal(e.Payload, &payload) == nil {
			item["payload"] = payload
		}
		items = append(items, item)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (h *Handler) replayDLQ(w http.ResponseWriter, r *http.Request) {
	if h.deps.DLQ == nil {
		httpx.WriteError(w, apperr.Unavailable("dlq store unavailable"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	id := r.PathValue("id")
	if err := h.deps.DLQ.Replay(r.Context(), tid, id); err != nil {
		if outbox.IsDLQNotPending(err) {
			httpx.WriteError(w, apperr.Conflict("dlq entry is not pending"))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": outbox.DLQStatusReplayed})
}

func (h *Handler) discardDLQ(w http.ResponseWriter, r *http.Request) {
	if h.deps.DLQ == nil {
		httpx.WriteError(w, apperr.Unavailable("dlq store unavailable"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	id := r.PathValue("id")
	if err := h.deps.DLQ.Discard(r.Context(), tid, id); err != nil {
		if outbox.IsDLQNotPending(err) {
			httpx.WriteError(w, apperr.Conflict("dlq entry is not pending"))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": outbox.DLQStatusDiscarded})
}
