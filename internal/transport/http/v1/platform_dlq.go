package v1

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) registerPlatformDLQRoutes() {
	h.mux.Handle("GET /api/v1/platform/dlq", h.requirePlatform(true, platformcontrol.PermOps, h.platformListDLQ))
	h.mux.Handle("POST /api/v1/platform/dlq/{id}/replay", h.requirePlatform(true, platformcontrol.PermOps, h.platformReplayDLQ))
	h.mux.Handle("POST /api/v1/platform/dlq/{id}/discard", h.requirePlatform(true, platformcontrol.PermOps, h.platformDiscardDLQ))
}

func (h *Handler) platformListDLQ(w http.ResponseWriter, r *http.Request) {
	if h.deps.DLQ == nil {
		httpx.WriteError(w, apperr.Unavailable("dlq store unavailable"))
		return
	}
	status := r.URL.Query().Get("status")
	if status == "" {
		status = outbox.DLQStatusPending
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	// Cross-tenant: empty tenantID (Appendix A).
	rows, err := h.deps.DLQ.List(r.Context(), "", status, limit)
	if err != nil {
		httpx.WriteError(w, apperr.Internal("list dlq", err))
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, e := range rows {
		items = append(items, platformDLQItem(e))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (h *Handler) platformReplayDLQ(w http.ResponseWriter, r *http.Request) {
	h.platformMutateDLQ(w, r, "replay", "platform.dlq.replay", outbox.DLQStatusReplayed)
}

func (h *Handler) platformDiscardDLQ(w http.ResponseWriter, r *http.Request) {
	h.platformMutateDLQ(w, r, "discard", "platform.dlq.discard", outbox.DLQStatusDiscarded)
}

func (h *Handler) platformMutateDLQ(w http.ResponseWriter, r *http.Request, op, auditAction, resultStatus string) {
	if err := h.requireMFAStepUp(r); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.DLQ == nil {
		httpx.WriteError(w, apperr.Unavailable("dlq store unavailable"))
		return
	}
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}

	var body platformReasonBody
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		httpx.WriteError(w, apperr.Validation("reason is required", apperr.FieldIssue{Field: "reason", Issue: "required"}))
		return
	}

	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		httpx.WriteError(w, apperr.Validation("id is required", apperr.FieldIssue{Field: "id", Issue: "required"}))
		return
	}

	var before map[string]any
	var targetTenant string
	if entry, err := h.deps.DLQ.Get(r.Context(), id); err == nil {
		targetTenant = entry.TenantID
		before = map[string]any{
			"id":           entry.ID,
			"tenantId":     entry.TenantID,
			"status":       entry.Status,
			"reason":       entry.Reason,
			"attempts":     entry.Attempts,
			"consumerName": entry.ConsumerName,
		}
	}

	var err error
	switch op {
	case "replay":
		err = h.deps.DLQ.Replay(r.Context(), "", id)
	case "discard":
		err = h.deps.DLQ.Discard(r.Context(), "", id)
	default:
		httpx.WriteError(w, apperr.Internal("unknown dlq op", nil))
		return
	}
	if err != nil {
		if outbox.IsDLQNotPending(err) {
			httpx.WriteError(w, apperr.Conflict("dlq entry is not pending"))
			return
		}
		httpx.WriteError(w, err)
		return
	}

	if h.deps.PlatformAuditor != nil {
		ip, ua := requestMeta(r)
		_, _ = h.deps.PlatformAuditor.Record(r.Context(), platformcontrol.AuditRecordInput{
			OperatorID:     p.OperatorID,
			OperatorEmail:  p.Email,
			Action:         auditAction,
			TargetTenantID: targetTenant,
			TargetResource: "dlq:" + id,
			Reason:         reason,
			BeforeData:     before,
			AfterData:      map[string]any{"id": id, "status": resultStatus},
			IP:             ip,
			UserAgent:      ua,
			RequestID:      strings.TrimSpace(r.Header.Get("X-Request-Id")),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": resultStatus})
}

func platformDLQItem(e outbox.DLQEntry) map[string]any {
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
	return item
}
