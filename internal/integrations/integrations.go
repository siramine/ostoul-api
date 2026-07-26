package integrations

import "context"

// Webhook is an outbound integration endpoint.
type Webhook struct {
	ID       string
	TenantID string
	Name     string
	Endpoint string
	Events   []string
	Active   bool
}

// Service is the integrations application boundary.
type Service interface {
	ListWebhooks(ctx context.Context, tenantID string) ([]Webhook, error)
	CreateWebhook(ctx context.Context, tenantID string, wh Webhook) (Webhook, error)
}
