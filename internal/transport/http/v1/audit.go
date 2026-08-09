package v1

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/catalog"
)

func (h *Handler) recordAudit(r *http.Request, tenantID, action, entity string) {
	if h.deps.Catalog == nil || action == "" {
		return
	}
	p, _ := auth.FromContext(r.Context())
	actor := p.Email
	if actor == "" {
		actor = p.UserID
	}
	if actor == "" {
		actor = "system"
	}
	h.recordAuditAs(r, tenantID, actor, action, entity)
}

func (h *Handler) recordAuditAs(r *http.Request, tenantID, actor, action, entity string) {
	if h.deps.Catalog == nil || action == "" || tenantID == "" {
		return
	}
	if actor == "" {
		actor = "system"
	}
	ip := r.RemoteAddr
	if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
		ip = strings.TrimSpace(strings.Split(xf, ",")[0])
	}
	_, _ = h.deps.Catalog.InsertAudit(r.Context(), tenantID, catalog.AuditEntry{
		Actor:  actor,
		Action: action,
		Entity: entity,
		IP:     ip,
	})
}

func auditEntityID(v any) string {
	if v == nil {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return ""
	}
	if id, ok := m["id"].(string); ok {
		return id
	}
	return ""
}

func principalUserID(r *http.Request) string {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return ""
	}
	if p.UserID != "" {
		return p.UserID
	}
	return p.Email
}
