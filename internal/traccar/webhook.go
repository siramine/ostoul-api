package traccar

import (
	"context"
	"errors"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platform/observ"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// AuditStore optionally records raw webhook payloads.
type AuditStore interface {
	Save(ctx context.Context, tenantID, status string, body []byte, errMsg string) error
}

// RawPublisher enqueues a validated webhook body for async Bridge processing.
type RawPublisher interface {
	PublishWebhook(ctx context.Context, partitionKey string, body []byte) error
}

// WebhookHandler receives Traccar event bridge / webhook POSTs.
type WebhookHandler struct {
	Bridge  *Bridge
	Secret  string
	Audit   AuditStore
	Enabled bool
	// AsyncPublisher when set: validate + enqueue raw body, return 202 without Bridge work.
	AsyncPublisher RawPublisher
	Metrics        *observ.Registry
}

func (h *WebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	status := "ok"
	defer func() {
		if h.Metrics != nil {
			h.Metrics.Inc("ostoul_traccar_webhook_total", map[string]string{"status": status})
			h.Metrics.Observe("ostoul_traccar_webhook_duration", time.Since(start).Seconds(), map[string]string{"status": status})
		}
	}()

	if !h.Enabled {
		status = "disabled"
		httpx.WriteError(w, apperr.Unavailable("traccar webhook disabled"))
		return
	}
	if strings.TrimSpace(h.Secret) == "" || r.Header.Get("X-Ostoul-Webhook-Secret") != h.Secret {
		status = "unauthorized"
		httpx.WriteError(w, apperr.Unauthorized("invalid webhook secret"))
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		status = "read_error"
		httpx.WriteError(w, apperr.Internal("read body", err))
		return
	}

	positions, device, cmdResult, err := parseWebhookBody(body)
	if err != nil {
		status = "bad_json"
		if h.Audit != nil {
			_ = h.Audit.Save(r.Context(), "", "bad_json", body, err.Error())
		}
		httpx.WriteError(w, apperr.Validation("invalid JSON body"))
		return
	}

	ctx := r.Context()
	if len(positions) == 0 && device == nil && cmdResult == nil {
		status = "ignored"
		if h.Audit != nil {
			_ = h.Audit.Save(ctx, "", "ignored", body, "")
		}
		httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "ignored"})
		return
	}

	// Fast path: enqueue for async processing (Phase B).
	if h.AsyncPublisher != nil {
		key := webhookPartitionKey(positions, device, cmdResult)
		enqStart := time.Now()
		err := h.AsyncPublisher.PublishWebhook(ctx, key, body)
		if h.Metrics != nil {
			h.Metrics.Observe("ostoul_traccar_webhook_enqueue_duration", time.Since(enqStart).Seconds(), nil)
		}
		if err != nil {
			status = "enqueue_error"
			if h.Metrics != nil {
				h.Metrics.Inc("ostoul_raw_webhook_publish_errors_total", nil)
			}
			if h.Audit != nil {
				_ = h.Audit.Save(ctx, "", "error", body, err.Error())
			}
			httpx.WriteError(w, apperr.Internal("webhook enqueue failed", err))
			return
		}
		status = "queued"
		if h.Audit != nil {
			_ = h.Audit.Save(ctx, "", "accepted", body, "")
		}
		httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "queued"})
		return
	}

	if err = h.ProcessParsed(ctx, positions, device, cmdResult); err != nil {
		status = "error"
		tenantID := h.resolveAuditTenant(ctx, positions, device, cmdResult)
		if h.Audit != nil {
			_ = h.Audit.Save(ctx, tenantID, "error", body, err.Error())
		}
		var ae *apperr.Error
		if errors.As(err, &ae) {
			httpx.WriteError(w, ae)
			return
		}
		httpx.WriteError(w, apperr.Internal("webhook processing failed", err))
		return
	}
	tenantID := h.resolveAuditTenant(ctx, positions, device, cmdResult)
	if h.Audit != nil {
		_ = h.Audit.Save(ctx, tenantID, "accepted", body, "")
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

// ProcessBody parses and runs Bridge handlers (used by raw Kafka consumer).
func (h *WebhookHandler) ProcessBody(ctx context.Context, body []byte) error {
	positions, device, cmdResult, err := parseWebhookBody(body)
	if err != nil {
		return apperr.Validation("invalid webhook body")
	}
	if len(positions) == 0 && device == nil && cmdResult == nil {
		return nil
	}
	return h.ProcessParsed(ctx, positions, device, cmdResult)
}

// ClassifyProcessError reports whether a Bridge/ProcessBody error should be retried.
// Non-retryable errors (bad JSON, unmapped device, validation) go to DLQ.
func ClassifyProcessError(err error) bool {
	if err == nil {
		return true
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Retryable
	}
	return true
}

// ProcessParsed runs Bridge handlers for already-parsed webhook payloads.
func (h *WebhookHandler) ProcessParsed(ctx context.Context, positions []RawPosition, device *RawDeviceEvent, cmdResult *RawCommandResult) error {
	if h.Bridge == nil {
		return fmt.Errorf("webhook bridge not configured")
	}
	if len(positions) > 0 {
		for i := range positions {
			EnrichRaw(&positions[i])
		}
		if err := h.Bridge.OnPositions(ctx, positions); err != nil {
			return err
		}
	}
	if device != nil {
		if err := h.Bridge.OnDeviceEvent(ctx, *device); err != nil {
			return err
		}
	}
	if cmdResult != nil {
		if err := h.Bridge.OnCommandResult(ctx, itoa(cmdResult.DeviceID), cmdResult.Result); err != nil {
			return err
		}
	}
	return nil
}

// ProcessBodies applies many raw webhook Kafka payloads, batching position-only
// bodies into one pipeline TX. Presence/command bodies flush any pending batch first.
func (h *WebhookHandler) ProcessBodies(ctx context.Context, bodies [][]byte) error {
	if len(bodies) == 0 {
		return nil
	}
	if len(bodies) == 1 {
		return h.ProcessBody(ctx, bodies[0])
	}
	var pending []RawPosition
	flush := func() error {
		if len(pending) == 0 {
			return nil
		}
		batch := pending
		pending = nil
		return h.ProcessParsed(ctx, batch, nil, nil)
	}
	for _, body := range bodies {
		positions, device, cmdResult, err := parseWebhookBody(body)
		if err != nil {
			return apperr.Validation("invalid webhook body")
		}
		if len(positions) == 0 && device == nil && cmdResult == nil {
			continue
		}
		if device != nil || cmdResult != nil {
			if err := flush(); err != nil {
				return err
			}
			if err := h.ProcessParsed(ctx, positions, device, cmdResult); err != nil {
				return err
			}
			continue
		}
		for i := range positions {
			EnrichRaw(&positions[i])
			pending = append(pending, positions[i])
		}
	}
	return flush()
}

func webhookPartitionKey(positions []RawPosition, device *RawDeviceEvent, cmd *RawCommandResult) string {
	if len(positions) > 0 && positions[0].DeviceID != 0 {
		return itoa(positions[0].DeviceID)
	}
	if device != nil && device.DeviceID != 0 {
		return itoa(device.DeviceID)
	}
	if cmd != nil && cmd.DeviceID != 0 {
		return itoa(cmd.DeviceID)
	}
	return "unknown"
}

// resolveAuditTenant looks up the Ostoul tenant from device_mappings only.
// Unmapped devices leave tenant empty — never guess an org.
func (h *WebhookHandler) resolveAuditTenant(ctx context.Context, positions []RawPosition, device *RawDeviceEvent, cmd *RawCommandResult) string {
	if h.Bridge == nil || h.Bridge.Mapper == nil {
		return ""
	}
	var traccarID string
	if len(positions) > 0 && positions[0].DeviceID != 0 {
		traccarID = itoa(positions[0].DeviceID)
	} else if device != nil && device.DeviceID != 0 {
		traccarID = itoa(device.DeviceID)
	} else if cmd != nil && cmd.DeviceID != 0 {
		traccarID = itoa(cmd.DeviceID)
	}
	if traccarID == "" {
		return ""
	}
	m, err := h.Bridge.Mapper.OstoulID(ctx, traccarID)
	if err != nil {
		return ""
	}
	return m.TenantID
}

// RawCommandResult is a Traccar commandResult event payload.
type RawCommandResult struct {
	DeviceID int64
	Result   string
}

// parseWebhookBody accepts:
//   - Ostoul envelope / modern PositionData: { "position": {...}, "device"?: {...} }
//   - Legacy flat Position at root
//   - Array of positions
//   - Traccar EventData: { "event": { "type", "deviceId", ... }, "position"?: ... }
//   - Ostoul slim device presence: { "device": { "deviceId", "status", "eventTime" } }
func parseWebhookBody(body []byte) ([]RawPosition, *RawDeviceEvent, *RawCommandResult, error) {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return nil, nil, nil, errors.New("empty body")
	}

	if trimmed[0] == '[' {
		var list []RawPosition
		if err := json.Unmarshal(body, &list); err != nil {
			return nil, nil, nil, err
		}
		return list, nil, nil, nil
	}

	var root map[string]json.RawMessage
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, nil, nil, err
	}

	var positions []RawPosition
	if rawPos, ok := root["position"]; ok && string(rawPos) != "null" {
		var pos RawPosition
		if err := json.Unmarshal(rawPos, &pos); err != nil {
			return nil, nil, nil, err
		}
		positions = append(positions, pos)
	}

	// Traccar EventData: event is an object with type/deviceId.
	if rawEvt, ok := root["event"]; ok && len(rawEvt) > 0 && rawEvt[0] == '{' {
		var evt struct {
			Type       string         `json:"type"`
			DeviceID   int64          `json:"deviceId"`
			ServerTime TraccarTime    `json:"serverTime"`
			Attributes map[string]any `json:"attributes"`
		}
		if err := json.Unmarshal(rawEvt, &evt); err != nil {
			return nil, nil, nil, err
		}
		if isCommandResultEvent(evt.Type) {
			result := ""
			if evt.Attributes != nil {
				if v, ok := evt.Attributes["result"]; ok {
					result = fmt.Sprint(v)
				}
			}
			return positions, nil, &RawCommandResult{DeviceID: evt.DeviceID, Result: result}, nil
		}
		status := eventTypeToStatus(evt.Type)
		if status != "" {
			dev := &RawDeviceEvent{
				DeviceID:  evt.DeviceID,
				Status:    status,
				EventTime: evt.ServerTime,
			}
			return positions, dev, nil, nil
		}
		if len(positions) > 0 {
			return positions, nil, nil, nil
		}
		return nil, nil, nil, nil
	}

	if len(positions) > 0 {
		return positions, nil, nil, nil
	}

	// Ostoul slim device presence (status online|offline).
	if rawDev, ok := root["device"]; ok && string(rawDev) != "null" {
		var slim RawDeviceEvent
		if err := json.Unmarshal(rawDev, &slim); err == nil && slim.DeviceID != 0 && (slim.Status == "online" || slim.Status == "offline") {
			return nil, &slim, nil, nil
		}
	}

	// Legacy flat Position at root.
	if _, hasLat := root["latitude"]; hasLat {
		if _, hasDev := root["deviceId"]; hasDev {
			var pos RawPosition
			if err := json.Unmarshal(body, &pos); err != nil {
				return nil, nil, nil, err
			}
			return []RawPosition{pos}, nil, nil, nil
		}
	}

	return nil, nil, nil, nil
}

func isCommandResultEvent(eventType string) bool {
	switch strings.ToLower(strings.TrimSpace(eventType)) {
	case "commandresult", "command_result", "command-result":
		return true
	default:
		return false
	}
}

func eventTypeToStatus(eventType string) string {
	switch strings.ToLower(strings.TrimSpace(eventType)) {
	case "deviceonline", "device_online", "online":
		return "online"
	case "deviceoffline", "device_offline", "offline":
		return "offline"
	default:
		return ""
	}
}

// PoolAuditor writes audit rows via a callback (typically pool.Exec).
type PoolAuditor struct {
	Exec func(ctx context.Context, sql string, arguments ...any) error
}

func (a PoolAuditor) Save(ctx context.Context, tenantID, status string, body []byte, errMsg string) error {
	if a.Exec == nil {
		return nil
	}
	return a.Exec(ctx, `
		INSERT INTO traccar_webhook_audit (id, tenant_id, received_at, status, body, error)
		VALUES ($1, $2, now(), $3, $4::jsonb, $5)`, ids.New("aud"), tenantID, status, string(body), errMsg)
}

// PositionIdempotencyKey builds traccar:{deviceId}:{positionId}.
func PositionIdempotencyKey(deviceID, positionID int64) string {
	return "traccar:" + strconv.FormatInt(deviceID, 10) + ":" + strconv.FormatInt(positionID, 10)
}

// EnrichRaw ensures fix time defaults.
func EnrichRaw(raw *RawPosition) {
	if raw.FixTime.IsZero() {
		raw.FixTime = TraccarTime{Time: time.Now().UTC()}
	}
}
