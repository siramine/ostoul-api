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
	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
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

	poll := time.NewTicker(3 * time.Second)
	keepalive := time.NewTicker(15 * time.Second)
	defer poll.Stop()
	defer keepalive.Stop()

	last := map[string]string{}
	first := true
	emit := func() bool {
		if h.deps.Alerts == nil {
			return true
		}
		res, err := h.deps.Alerts.List(r.Context(), tid, paging.Params{Page: 1, PageSize: 100}.Normalize())
		if err != nil {
			return false
		}
		for _, a := range res.Items {
			fp := alertFingerprint(a)
			if !first {
				if prev, ok := last[a.ID]; ok && prev == fp {
					continue
				}
			}
			last[a.ID] = fp
			b, err := json.Marshal(a)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "event: alert\ndata: %s\n\n", b); err != nil {
				return false
			}
		}
		first = false
		flusher.Flush()
		return true
	}
	if !emit() {
		return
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
			if !emit() {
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
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true,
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

	poll := time.NewTicker(2 * time.Second)
	defer poll.Stop()
	posLast := map[string]string{}
	alertLast := map[string]string{}
	first := true

	for {
		select {
		case <-ctx.Done():
			return
		case <-poll.C:
			if h.deps.Positions != nil {
				items, err := h.deps.Positions.ListLatest(ctx, tid, 200)
				if err == nil {
					for _, p := range items {
						fp := positionFingerprint(p)
						key := p.ID
						if key == "" {
							key = p.VehicleID
						}
						if !first {
							if prev, ok := posLast[key]; ok && prev == fp {
								continue
							}
						}
						posLast[key] = fp
						_ = writeWS(ctx, conn, map[string]any{"type": "position", "payload": p})
					}
				}
			}
			if h.deps.Alerts != nil {
				res, err := h.deps.Alerts.List(ctx, tid, paging.Params{Page: 1, PageSize: 50}.Normalize())
				if err == nil {
					for _, a := range res.Items {
						fp := alertFingerprint(a)
						if !first {
							if prev, ok := alertLast[a.ID]; ok && prev == fp {
								continue
							}
						}
						alertLast[a.ID] = fp
						_ = writeWS(ctx, conn, map[string]any{"type": "alert", "payload": a})
					}
				}
			}
			first = false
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

// pushOtaFirmware sends Traccar custom commands for pending/failed campaign devices.
func (h *Handler) pushOtaFirmware(ctx context.Context, tid string, c catalog.OtaCampaign) {
	if h.deps.Catalog == nil || h.deps.Devices == nil {
		return
	}
	rows, err := h.deps.Catalog.ListOtaCampaignDevices(ctx, tid, c.ID)
	if err != nil {
		return
	}
	for _, row := range rows {
		if row.State != "pending" && row.State != "failed" && row.State != "queued" {
			continue
		}
		err := func() error {
			_, err := h.deps.Devices.Configure(ctx, tid, row.DeviceID, map[string]any{
				"action":     "firmwareUpdate",
				"version":    c.Firmware,
				"campaignId": c.ID,
			})
			return err
		}()
		if err != nil {
			_ = h.deps.Catalog.SetOtaDeviceState(ctx, tid, c.ID, row.DeviceID, "failed", err.Error())
			continue
		}
		_ = h.deps.Catalog.SetOtaDeviceState(ctx, tid, c.ID, row.DeviceID, "updating", "firmware command queued via Traccar")
	}
}
