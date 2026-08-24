package v1

import (
	"context"
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

func (h *Handler) registerPlatformSupportRoutes() {
	h.mux.Handle("GET /api/v1/platform/support/sessions", h.requirePlatform(true, platformcontrol.PermSupport, h.platformListSupportSessions))
	h.mux.Handle("POST /api/v1/platform/support/sessions", h.requirePlatform(true, platformcontrol.PermSupport, h.platformCreateSupportSession))
	h.mux.Handle("GET /api/v1/platform/support/sessions/active", h.requirePlatform(true, platformcontrol.PermSupport, h.platformActiveSupportSession))
	h.mux.Handle("GET /api/v1/platform/support/sessions/{id}", h.requirePlatform(true, platformcontrol.PermSupport, h.platformGetSupportSession))
	h.mux.Handle("POST /api/v1/platform/support/sessions/{id}/end", h.requirePlatform(true, platformcontrol.PermSupport, h.platformEndSupportSession))

	// Scoped read proxies — GET only; never immobilize / exports / GDPR / tenant JWT mint.
	h.mux.Handle("GET /api/v1/platform/support/sessions/{id}/vehicles", h.requirePlatform(true, platformcontrol.PermSupport, h.platformSupportProxyVehicles))
	h.mux.Handle("GET /api/v1/platform/support/sessions/{id}/devices", h.requirePlatform(true, platformcontrol.PermSupport, h.platformSupportProxyDevices))
	h.mux.Handle("GET /api/v1/platform/support/sessions/{id}/positions", h.requirePlatform(true, platformcontrol.PermSupport, h.platformSupportProxyPositions))
	h.mux.Handle("GET /api/v1/platform/support/sessions/{id}/alerts", h.requirePlatform(true, platformcontrol.PermSupport, h.platformSupportProxyAlerts))
}

func (h *Handler) platformListSupportSessions(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformSupportSessions == nil {
		httpx.WriteError(w, apperr.Internal("platform support sessions unavailable", nil))
		return
	}
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	q := r.URL.Query()
	f := platformcontrol.SupportSessionListFilter{
		Status:     q.Get("status"),
		TenantID:   q.Get("tenantId"),
		OperatorID: q.Get("operatorId"),
		Params:     platformPaging(r),
	}
	// Non-owners only see their own sessions.
	if !platformcontrol.HasRole(p.Roles, platformcontrol.RoleOwner) {
		f.OperatorID = p.OperatorID
	}
	res, err := h.deps.PlatformSupportSessions.List(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

type platformCreateSupportSessionBody struct {
	TenantID          string `json:"tenantId"`
	Reason            string `json:"reason"`
	TTLMinutes        int    `json:"ttlMinutes"`
	TenantApprovalRef string `json:"tenantApprovalRef"`
}

func (h *Handler) platformCreateSupportSession(w http.ResponseWriter, r *http.Request) {
	if err := h.requireMFAStepUp(r); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.PlatformSupportSessions == nil {
		httpx.WriteError(w, apperr.Internal("platform support sessions unavailable", nil))
		return
	}
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	var body platformCreateSupportSessionBody
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		httpx.WriteError(w, apperr.Validation("reason is required", apperr.FieldIssue{Field: "reason", Issue: "required"}))
		return
	}
	created, err := h.deps.PlatformSupportSessions.Create(r.Context(), platformcontrol.CreateSupportSessionInput{
		TenantID:          body.TenantID,
		Reason:            reason,
		TTLMinutes:        body.TTLMinutes,
		TenantApprovalRef: body.TenantApprovalRef,
		OperatorID:        p.OperatorID,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	auditID := ""
	if h.deps.PlatformAuditor != nil {
		ip, ua := requestMeta(r)
		entry, _ := h.deps.PlatformAuditor.Record(r.Context(), platformcontrol.AuditRecordInput{
			OperatorID:     p.OperatorID,
			OperatorEmail:  p.Email,
			Action:         "platform.support.session.start",
			TargetTenantID: created.TenantID,
			TargetResource: "support_session:" + created.ID,
			Reason:         reason,
			AfterData: map[string]any{
				"id":                created.ID,
				"tenantId":          created.TenantID,
				"expiresAt":         created.ExpiresAt,
				"tenantApprovalRef": created.TenantApprovalRef,
			},
			IP: ip, UserAgent: ua, RequestID: strings.TrimSpace(r.Header.Get("X-Request-Id")),
		})
		auditID = entry.ID
		if auditID != "" {
			_ = h.deps.PlatformSupportSessions.SetStartAuditID(r.Context(), created.ID, auditID)
			created.StartAuditID = auditID
		}
	}
	httpx.WriteJSON(w, http.StatusCreated, created)
}

func (h *Handler) platformActiveSupportSession(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformSupportSessions == nil {
		httpx.WriteError(w, apperr.Internal("platform support sessions unavailable", nil))
		return
	}
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	s, err := h.deps.PlatformSupportSessions.ActiveForOperator(r.Context(), p.OperatorID)
	if err != nil {
		if apperr.IsNotFound(err) {
			httpx.WriteJSON(w, http.StatusOK, map[string]any{"session": nil})
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"session": s})
}

func (h *Handler) platformGetSupportSession(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformSupportSessions == nil {
		httpx.WriteError(w, apperr.Internal("platform support sessions unavailable", nil))
		return
	}
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	s, err := h.deps.PlatformSupportSessions.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !platformcontrol.HasRole(p.Roles, platformcontrol.RoleOwner) && s.OperatorID != p.OperatorID {
		httpx.WriteError(w, apperr.Forbidden(""))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s)
}

func (h *Handler) platformEndSupportSession(w http.ResponseWriter, r *http.Request) {
	if err := h.requireMFAStepUp(r); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.PlatformSupportSessions == nil {
		httpx.WriteError(w, apperr.Internal("platform support sessions unavailable", nil))
		return
	}
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	before, err := h.deps.PlatformSupportSessions.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !platformcontrol.HasRole(p.Roles, platformcontrol.RoleOwner) && before.OperatorID != p.OperatorID {
		httpx.WriteError(w, apperr.Forbidden(""))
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
	after, err := h.deps.PlatformSupportSessions.End(r.Context(), id, platformcontrol.EndSupportSessionInput{
		Reason: reason, OperatorID: p.OperatorID,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.PlatformAuditor != nil {
		ip, ua := requestMeta(r)
		entry, _ := h.deps.PlatformAuditor.Record(r.Context(), platformcontrol.AuditRecordInput{
			OperatorID:     p.OperatorID,
			OperatorEmail:  p.Email,
			Action:         "platform.support.session.end",
			TargetTenantID: after.TenantID,
			TargetResource: "support_session:" + after.ID,
			Reason:         reason,
			BeforeData:     map[string]any{"status": before.Status, "expiresAt": before.ExpiresAt},
			AfterData:      map[string]any{"status": after.Status, "endedAt": after.EndedAt},
			IP:             ip,
			UserAgent:      ua,
			RequestID:      strings.TrimSpace(r.Header.Get("X-Request-Id")),
		})
		if entry.ID != "" {
			_ = h.deps.PlatformSupportSessions.SetEndAuditID(r.Context(), after.ID, entry.ID)
			after.EndAuditID = entry.ID
		}
	}
	httpx.WriteJSON(w, http.StatusOK, after)
}

func (h *Handler) requireOwnActiveSupportSession(r *http.Request) (platformcontrol.SupportSession, error) {
	if h.deps.PlatformSupportSessions == nil {
		return platformcontrol.SupportSession{}, apperr.Internal("platform support sessions unavailable", nil)
	}
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		return platformcontrol.SupportSession{}, apperr.Unauthorized("")
	}
	id := strings.TrimSpace(r.PathValue("id"))
	return h.deps.PlatformSupportSessions.RequireActive(r.Context(), id, p.OperatorID)
}

// supportPositionOut adds plate enrichment for support proxy rows.
type supportPositionOut struct {
	telemetry.Position
	Plate string `json:"plate,omitempty"`
}

// supportDeviceOut adds plate enrichment for support proxy rows.
type supportDeviceOut struct {
	devices.Device
	Plate string `json:"plate,omitempty"`
}

func (h *Handler) supportVehiclePlates(ctx context.Context, tenantID string) map[string]string {
	plates := map[string]string{}
	if h.deps.Vehicles == nil {
		return plates
	}
	res, err := h.deps.Vehicles.List(ctx, tenantID, paging.Params{Page: 1, PageSize: 5000}.Normalize())
	if err != nil {
		return plates
	}
	for _, v := range res.Items {
		if v.ID != "" && strings.TrimSpace(v.Plate) != "" {
			plates[v.ID] = v.Plate
		}
	}
	return plates
}

func enrichSupportPositions(items []telemetry.Position, plates map[string]string) []supportPositionOut {
	out := make([]supportPositionOut, 0, len(items))
	for _, p := range items {
		out = append(out, supportPositionOut{
			Position: p,
			Plate:    plates[p.VehicleID],
		})
	}
	return out
}

func enrichSupportDevices(items []devices.Device, plates map[string]string) []supportDeviceOut {
	out := make([]supportDeviceOut, 0, len(items))
	for _, d := range items {
		out = append(out, supportDeviceOut{
			Device: d,
			Plate:  plates[d.VehicleID],
		})
	}
	return out
}

func (h *Handler) platformSupportProxyVehicles(w http.ResponseWriter, r *http.Request) {
	s, err := h.requireOwnActiveSupportSession(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Vehicles == nil {
		httpx.WriteError(w, apperr.Internal("vehicles unavailable", nil))
		return
	}
	res, err := h.deps.Vehicles.List(r.Context(), s.TenantID, platformPaging(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) platformSupportProxyDevices(w http.ResponseWriter, r *http.Request) {
	s, err := h.requireOwnActiveSupportSession(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Devices == nil {
		httpx.WriteError(w, apperr.Internal("devices unavailable", nil))
		return
	}
	items, err := h.deps.Devices.List(r.Context(), s.TenantID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	plates := h.supportVehiclePlates(r.Context(), s.TenantID)
	enriched := enrichSupportDevices(items, plates)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": enriched, "total": len(enriched)})
}

func (h *Handler) platformSupportProxyPositions(w http.ResponseWriter, r *http.Request) {
	s, err := h.requireOwnActiveSupportSession(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Positions == nil {
		httpx.WriteError(w, apperr.Internal("positions unavailable", nil))
		return
	}
	limit := 100
	items, err := h.deps.Positions.ListLatest(r.Context(), s.TenantID, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	plates := h.supportVehiclePlates(r.Context(), s.TenantID)
	enriched := enrichSupportPositions(items, plates)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": enriched, "total": len(enriched)})
}

func (h *Handler) platformSupportProxyAlerts(w http.ResponseWriter, r *http.Request) {
	s, err := h.requireOwnActiveSupportSession(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Alerts == nil {
		httpx.WriteError(w, apperr.Internal("alerts unavailable", nil))
		return
	}
	status := alerts.Status(strings.TrimSpace(r.URL.Query().Get("status")))
	res, err := h.deps.Alerts.List(r.Context(), s.TenantID, platformPaging(r), status)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}
