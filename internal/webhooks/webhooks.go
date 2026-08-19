package webhooks

import (
	"context"
	"encoding/json"
	"time"
)

// Delivery is one outbound HTTP attempt for a webhook subscription.
type Delivery struct {
	ID          string          `json:"id"`
	TenantID    string          `json:"tenantId"`
	WebhookID   string          `json:"webhookId"`
	Event       string          `json:"event"`
	Payload     json.RawMessage `json:"-"`
	Status      string          `json:"status"` // pending | success | failed
	HTTPStatus  *int            `json:"httpStatus,omitempty"`
	Attempts    int             `json:"attempts"`
	LastError   string          `json:"lastError,omitempty"`
	CreatedAt   time.Time       `json:"-"`
	DeliveredAt *time.Time      `json:"-"`
	AttemptedAt string          `json:"attemptedAt"`
}

// PendingClaim is a row locked for delivery.
type PendingClaim struct {
	Delivery
	Endpoint      string
	SigningSecret string
}

// Store claims, completes, and lists deliveries.
type Store interface {
	ClaimPending(ctx context.Context, limit int) ([]PendingClaim, error)
	MarkResult(ctx context.Context, id string, status string, httpStatus int, lastErr string, nextAttemptAt time.Time) error
	BumpWebhookStats(ctx context.Context, webhookID string, success bool) error
	ListByWebhook(ctx context.Context, tenantID, webhookID string, limit int) ([]Delivery, error)
	GetDelivery(ctx context.Context, tenantID, webhookID, deliveryID string) (Delivery, error)
	RetryDelivery(ctx context.Context, tenantID, webhookID, deliveryID string) (Delivery, error)
	ListRecentFailed(ctx context.Context, tenantID string, limit int) ([]Delivery, error)
	CountRecentFailed(ctx context.Context, tenantID string, since time.Time) (int, error)
}
