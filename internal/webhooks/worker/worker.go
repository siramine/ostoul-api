package worker

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"time"

	"github.com/ostoul/ostoul-api/internal/webhooks"
)

const maxAttempts = 5

// retryBackoff mirrors eventbus.DefaultRetry (1s → 30s exponential).
var retryBackoff = struct {
	Base time.Duration
	Max  time.Duration
}{Base: time.Second, Max: 30 * time.Second}

// RetryDelay returns exponential backoff for a 1-based attempt index after a failure.
func RetryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	base := retryBackoff.Base
	max := retryBackoff.Max
	shift := attempt - 1
	if shift > 5 {
		shift = 5
	}
	d := base * time.Duration(1<<uint(shift))
	if d > max {
		d = max
	}
	return d
}

// SignBody returns X-Ostoul-Signature value: sha256=<hex HMAC-SHA256 of body>.
func SignBody(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// DeliveryWorker polls pending webhook_deliveries and POSTs to endpoints.
type DeliveryWorker struct {
	Store  webhooks.Store
	Client *http.Client
	Log    *slog.Logger
	Every  time.Duration
	Batch  int
}

func (w *DeliveryWorker) Run(ctx context.Context) {
	if w.Every <= 0 {
		w.Every = 2 * time.Second
	}
	if w.Batch <= 0 {
		w.Batch = 20
	}
	if w.Client == nil {
		w.Client = &http.Client{Timeout: 15 * time.Second}
	}
	log := w.Log
	if log == nil {
		log = slog.Default()
	}
	ticker := time.NewTicker(w.Every)
	defer ticker.Stop()
	log.Info("webhook delivery worker started")
	for {
		select {
		case <-ctx.Done():
			log.Info("webhook delivery worker stopped")
			return
		case <-ticker.C:
			if err := w.tick(ctx); err != nil {
				log.Error("webhook delivery tick", "err", err)
			}
		}
	}
}

func (w *DeliveryWorker) tick(ctx context.Context) error {
	claims, err := w.Store.ClaimPending(ctx, w.Batch)
	if err != nil {
		return err
	}
	for _, c := range claims {
		status, code, lastErr := w.deliver(ctx, c)
		var nextAt time.Time
		if status == "pending" {
			// c.Attempts is pre-claim; ClaimPending already incremented.
			nextAt = time.Now().UTC().Add(RetryDelay(c.Attempts + 1))
		}
		if err := w.Store.MarkResult(ctx, c.ID, status, code, lastErr, nextAt); err != nil {
			return err
		}
		if status == "success" || status == "failed" {
			_ = w.Store.BumpWebhookStats(ctx, c.WebhookID, status == "success")
		}
	}
	return nil
}

func (w *DeliveryWorker) deliver(ctx context.Context, c webhooks.PendingClaim) (status string, httpStatus int, lastErr string) {
	if c.Endpoint == "" {
		return "failed", 0, "empty endpoint"
	}
	body := c.Payload
	if len(body) == 0 {
		body = []byte("{}")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(body))
	if err != nil {
		return "failed", 0, err.Error()
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "ostoul-webhook-delivery/1.0")
	req.Header.Set("X-Ostoul-Event", c.Event)
	req.Header.Set("X-Ostoul-Delivery-Id", c.ID)
	if c.SigningSecret != "" {
		req.Header.Set("X-Ostoul-Signature", SignBody(c.SigningSecret, body))
	}

	resp, err := w.Client.Do(req)
	if err != nil {
		if c.Attempts+1 >= maxAttempts {
			return "failed", 0, err.Error()
		}
		// Re-queue for retry with backoff.
		return "pending", 0, err.Error()
	}
	defer resp.Body.Close()
	httpStatus = resp.StatusCode
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return "success", httpStatus, ""
	}
	if c.Attempts+1 >= maxAttempts || resp.StatusCode < 500 {
		return "failed", httpStatus, resp.Status
	}
	return "pending", httpStatus, resp.Status
}
