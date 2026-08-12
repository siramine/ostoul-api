package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/internal/flags"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/realtime"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

func (h *Handler) listOrgs(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	if h.deps.Membership == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"items": []auth.Org{{ID: p.TenantID, Name: p.TenantID, Role: firstRole(p.Roles)}},
		})
		return
	}
	items, err := h.deps.Membership.ListOrgs(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if len(items) == 0 {
		items = []auth.Org{{ID: p.TenantID, Name: p.TenantID, Role: firstRole(p.Roles)}}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) patchOrg(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Orgs == nil {
		httpx.WriteError(w, apperr.Unavailable("organization profile unavailable"))
		return
	}
	var body struct {
		Name           string `json:"name"`
		UpdateBranding bool   `json:"updateBranding"`
		ReportHeader   string `json:"reportHeader"`
		ReportFooter   string `json:"reportFooter"`
		Currency       string `json:"currency"`
		MFARequired    *bool  `json:"mfaRequired"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if body.UpdateBranding && !h.requireEntitlement(w, r, billing.EntitlementOrgBranding) {
		return
	}
	org, err := h.deps.Orgs.UpdateOrg(r.Context(), tid, auth.OrgUpdate{
		Name:          body.Name,
		ApplyBranding: body.UpdateBranding,
		ReportHeader:  body.ReportHeader,
		ReportFooter:  body.ReportFooter,
		Currency:      body.Currency,
		MFARequired:   body.MFARequired,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	action := "org.update"
	if body.UpdateBranding {
		action = "org.branding.update"
	}
	if body.MFARequired != nil {
		action = "org.mfa_required.update"
	}
	h.recordAudit(r, tid, action, tid)
	httpx.WriteJSON(w, http.StatusOK, org)
}

func firstRole(roles []string) string {
	if len(roles) == 0 {
		return ""
	}
	return roles[0]
}

func (h *Handler) streamAlerts(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()

	last := map[string]string{}
	emitOne := func(a alerts.Alert) bool {
		fp := alertFingerprint(a)
		if prev, ok := last[a.ID]; ok && prev == fp {
			return true
		}
		last[a.ID] = fp
		b, err := json.Marshal(a)
		if err != nil {
			return true
		}
		if _, err := fmt.Fprintf(w, "event: alert\ndata: %s\n\n", b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	emitSnapshot := func() bool {
		if h.deps.Alerts == nil {
			return true
		}
		res, err := h.deps.Alerts.List(r.Context(), tid, paging.Params{Page: 1, PageSize: 100}.Normalize(), "")
		if err != nil {
			return false
		}
		h.enrichAlertAttribution(r, tid, res.Items)
		for _, a := range res.Items {
			if !emitOne(a) {
				return false
			}
		}
		return true
	}
	emitAlert := func(id string) bool {
		if h.deps.Alerts == nil || id == "" {
			return true
		}
		a, err := h.deps.Alerts.Get(r.Context(), tid, id)
		if err != nil {
			return true
		}
		h.enrichOneAlertAttribution(r, tid, &a)
		return emitOne(a)
	}

	if !emitSnapshot() {
		return
	}

	var (
		sigCh  <-chan realtime.Signal
		cancel func()
		poll   *time.Ticker
	)
	if h.deps.Realtime != nil {
		sigCh, cancel = h.deps.Realtime.Subscribe(tid)
		defer cancel()
		poll = time.NewTicker(reconcilePoll)
	} else {
		poll = time.NewTicker(3 * time.Second)
	}
	defer poll.Stop()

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
			if !emitSnapshot() {
				return
			}
		case sig, ok := <-sigCh:
			if !ok {
				return
			}
			if sig.Kind != realtime.KindAlert {
				continue
			}
			if !emitAlert(sig.EntityID) {
				return
			}
		}
	}
}

func alertFingerprint(a alerts.Alert) string {
	ack := ""
	if a.AcknowledgedAt != nil {
		ack = a.AcknowledgedAt.UTC().Format(time.RFC3339Nano)
	}
	res := ""
	if a.ResolvedAt != nil {
		res = a.ResolvedAt.UTC().Format(time.RFC3339Nano)
	}
	return fmt.Sprintf("%s|%s|%s|%s|%s|%s", a.ID, a.Status, a.Severity, a.AssignedTo, ack, res)
}

func (h *Handler) fleetWebSocket(w http.ResponseWriter, r *http.Request) {
	if !h.requireFeatureFlag(w, r, flags.KeyExperimentalWSFleet, false) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.wsOriginAllowed(r.Header.Get("Origin")) {
		httpx.WriteError(w, apperr.Forbidden("origin not allowed"))
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: httpx.OriginHosts(h.deps.WSAllowedOrigins),
		// Negotiate ostoul so clients can also send bearer.<jwt> as a sibling protocol
		// for handshake auth (see bearerFromWSProtocols).
		Subprotocols: []string{"ostoul"},
	})
	if err != nil {
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	ctx := r.Context()
	_ = writeWS(ctx, conn, map[string]any{
		"type": "hello",
		"payload": map[string]any{
			"channels": []string{"positions", "alerts"},
			"tenantId": tid,
		},
	})

	posLast := map[string]string{}
	alertLast := map[string]string{}

	pushPosition := func(vehicleID string, snapshot bool) {
		if h.deps.Positions == nil {
			return
		}
		if !snapshot && vehicleID != "" {
			p, err := h.deps.Positions.LatestForVehicle(ctx, tid, vehicleID)
			if err != nil {
				return
			}
			fp := positionFingerprint(p)
			key := p.ID
			if key == "" {
				key = p.VehicleID
			}
			if prev, ok := posLast[key]; ok && prev == fp {
				return
			}
			posLast[key] = fp
			_ = writeWS(ctx, conn, map[string]any{"type": "position", "payload": p})
			return
		}
		items, err := h.deps.Positions.ListLatest(ctx, tid, 200)
		if err != nil {
			return
		}
		for _, p := range items {
			fp := positionFingerprint(p)
			key := p.ID
			if key == "" {
				key = p.VehicleID
			}
			if prev, ok := posLast[key]; ok && prev == fp {
				continue
			}
			posLast[key] = fp
			_ = writeWS(ctx, conn, map[string]any{"type": "position", "payload": p})
		}
	}
	pushAlert := func(alertID string, snapshot bool) {
		if h.deps.Alerts == nil {
			return
		}
		if !snapshot && alertID != "" {
			a, err := h.deps.Alerts.Get(ctx, tid, alertID)
			if err != nil {
				return
			}
			fp := alertFingerprint(a)
			if prev, ok := alertLast[a.ID]; ok && prev == fp {
				return
			}
			alertLast[a.ID] = fp
			_ = writeWS(ctx, conn, map[string]any{"type": "alert", "payload": a})
			return
		}
		res, err := h.deps.Alerts.List(ctx, tid, paging.Params{Page: 1, PageSize: 50}.Normalize(), "")
		if err != nil {
			return
		}
		for _, a := range res.Items {
			fp := alertFingerprint(a)
			if prev, ok := alertLast[a.ID]; ok && prev == fp {
				continue
			}
			alertLast[a.ID] = fp
			_ = writeWS(ctx, conn, map[string]any{"type": "alert", "payload": a})
		}
	}

	pushPosition("", true)
	pushAlert("", true)

	var (
		sigCh  <-chan realtime.Signal
		cancel func()
		poll   *time.Ticker
	)
	if h.deps.Realtime != nil {
		sigCh, cancel = h.deps.Realtime.Subscribe(tid)
		defer cancel()
		poll = time.NewTicker(reconcilePoll)
	} else {
		poll = time.NewTicker(legacyPoll)
	}
	defer poll.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-poll.C:
			pushPosition("", true)
			pushAlert("", true)
		case sig, ok := <-sigCh:
			if !ok {
				return
			}
			switch sig.Kind {
			case realtime.KindPosition:
				pushPosition(sig.EntityID, false)
			case realtime.KindAlert:
				pushAlert(sig.EntityID, false)
			}
		}
	}
}

func writeWS(ctx context.Context, conn *websocket.Conn, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return conn.Write(ctx, websocket.MessageText, b)
}

func (h *Handler) listDriverMessages(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Internal("catalog unavailable", nil))
		return
	}
	items, err := h.deps.Catalog.ListDriverMessages(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createDriverMessage(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, _ := auth.FromContext(r.Context())
	var body struct {
		Body      string `json:"body"`
		Channel   string `json:"channel"`
		JobID     string `json:"jobId"`
		Direction string `json:"direction"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if strings.TrimSpace(body.Body) == "" {
		httpx.WriteError(w, apperr.Validation("body required"))
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Internal("catalog unavailable", nil))
		return
	}
	driverID := r.PathValue("id")
	if _, err := h.deps.Catalog.GetDriver(r.Context(), tid, driverID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ch := body.Channel
	if ch == "" {
		ch = "log"
	}
	dir := body.Direction
	if dir == "" {
		dir = "to_driver"
	}
	msg, err := h.deps.Catalog.CreateDriverMessage(r.Context(), tid, catalog.DriverMessage{
		DriverID:  driverID,
		JobID:     body.JobID,
		Body:      body.Body,
		Channel:   ch,
		Direction: dir,
		CreatedBy: p.UserID,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Notifications != nil {
		_ = h.deps.Notifications.FanOut(r.Context(), tid,
			"Driver message",
			body.Body,
			"driver_message",
			msg.ID,
		)
	}
	h.recordAudit(r, tid, "driver.message", driverID)
	httpx.WriteJSON(w, http.StatusCreated, msg)
}

func (h *Handler) wsOriginAllowed(origin string) bool {
	allowed := h.deps.WSAllowedOrigins
	origin = strings.TrimSpace(origin)
	if len(allowed) == 0 {
		// No allowlist: rely on coder/websocket same-host check (no InsecureSkipVerify).
		// Empty Origin is allowed for non-browser clients; cross-origin is rejected at Accept.
		return true
	}
	return httpx.OriginAllowed(origin, allowed)
}

func (h *Handler) markDriverMessageRead(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Internal("catalog unavailable", nil))
		return
	}
	if err := h.deps.Catalog.MarkDriverMessageRead(r.Context(), tid, r.PathValue("id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}
