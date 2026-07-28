package worker

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/ostoul/ostoul-api/internal/webhooks"
)

const maxAttempts = 5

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
		if err := w.Store.MarkResult(ctx, c.ID, status, code, lastErr); err != nil {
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

	resp, err := w.Client.Do(req)
	if err != nil {
		if c.Attempts+1 >= maxAttempts {
			return "failed", 0, err.Error()
		}
		// Re-queue for retry.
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
