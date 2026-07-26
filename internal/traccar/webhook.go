package traccar

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// AuditStore optionally records raw webhook payloads.
type AuditStore interface {
	Save(ctx context.Context, status string, body []byte, errMsg string) error
}

// WebhookHandler receives Traccar event bridge / webhook POSTs.
type WebhookHandler struct {
	Bridge  *Bridge
	Secret  string
	Audit   AuditStore
	Enabled bool
}

func (h *WebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.Secret != "" && r.Header.Get("X-Ostoul-Webhook-Secret") != h.Secret {
		httpx.WriteError(w, apperr.Unauthorized("invalid webhook secret"))
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		httpx.WriteError(w, apperr.Internal("read body", err))
		return
	}

	var envelope struct {
		Event    string          `json:"event"`
		Position *RawPosition    `json:"position"`
		Device   *RawDeviceEvent `json:"device"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		if h.Audit != nil {
			_ = h.Audit.Save(r.Context(), "bad_json", body, err.Error())
		}
		httpx.WriteError(w, apperr.Validation("invalid JSON body"))
		return
	}

	ctx := r.Context()
	switch {
	case envelope.Position != nil:
		EnrichRaw(envelope.Position)
		err = h.Bridge.OnPosition(ctx, *envelope.Position)
	case envelope.Device != nil:
		err = h.Bridge.OnDeviceEvent(ctx, *envelope.Device)
	default:
		if h.Audit != nil {
			_ = h.Audit.Save(ctx, "ignored", body, "")
		}
		httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "ignored"})
		return
	}
	if err != nil {
		if h.Audit != nil {
			_ = h.Audit.Save(ctx, "error", body, err.Error())
		}
		var ae *apperr.Error
		if errors.As(err, &ae) {
			httpx.WriteError(w, ae)
			return
		}
		httpx.WriteError(w, apperr.Internal("webhook processing failed", err))
		return
	}
	if h.Audit != nil {
		_ = h.Audit.Save(ctx, "accepted", body, "")
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

// PoolAuditor writes audit rows via a callback (typically pool.Exec).
type PoolAuditor struct {
	Exec func(ctx context.Context, sql string, arguments ...any) error
}

func (a PoolAuditor) Save(ctx context.Context, status string, body []byte, errMsg string) error {
	if a.Exec == nil {
		return nil
	}
	return a.Exec(ctx, `
		INSERT INTO traccar_webhook_audit (id, received_at, status, body, error)
		VALUES ($1, now(), $2, $3::jsonb, $4)`, ids.New("aud"), status, string(body), errMsg)
}

// PositionIdempotencyKey builds traccar:{deviceId}:{positionId}.
func PositionIdempotencyKey(deviceID, positionID int64) string {
	return "traccar:" + strconv.FormatInt(deviceID, 10) + ":" + strconv.FormatInt(positionID, 10)
}

// EnrichRaw ensures fix time defaults.
func EnrichRaw(raw *RawPosition) {
	if raw.FixTime.IsZero() {
		raw.FixTime = time.Now().UTC()
	}
}
