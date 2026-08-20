package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/catalog"
)

// AuditInserter persists audit rows. catalog.Service satisfies this; tests may stub it.
type AuditInserter interface {
	InsertAudit(ctx context.Context, tenantID string, e catalog.AuditEntry) (catalog.AuditEntry, error)
}

func (h *Handler) auditInserter() AuditInserter {
	if h.deps.Audit != nil {
		return h.deps.Audit
	}
	return h.deps.Catalog
}

func (h *Handler) recordAudit(r *http.Request, tenantID, action, entity string) {
	if h.auditInserter() == nil || action == "" {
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
	ins := h.auditInserter()
	if ins == nil || action == "" || tenantID == "" {
		return
	}
	if actor == "" {
		actor = "system"
	}
	ip := r.RemoteAddr
	if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
		ip = strings.TrimSpace(strings.Split(xf, ",")[0])
	}
	if p, ok := auth.FromContext(r.Context()); ok && p.BreakGlassGrantID != "" && entity != "" {
		entity = entity + ";breakGlass=" + p.BreakGlassGrantID
	} else if p, ok := auth.FromContext(r.Context()); ok && p.BreakGlassGrantID != "" {
		entity = "breakGlass=" + p.BreakGlassGrantID
	}
	_, _ = ins.InsertAudit(r.Context(), tenantID, catalog.AuditEntry{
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
