package notifications

import "context"

// Channel is email|push|sms|in_app (placeholder).
type Channel string

// Message is a notification to deliver.
type Message struct {
	TenantID string
	UserID   string
	Channel  Channel
	Title    string
	Body     string
}

// Sender delivers notifications.
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// Service is the notifications application boundary.
type Service interface {
	Notify(ctx context.Context, msg Message) error
}
