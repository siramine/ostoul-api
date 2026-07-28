package notifications

import (
	"context"
	"time"
)

// Channel is email|push|sms|in_app.
type Channel string

const (
	ChannelInApp Channel = "in_app"
	ChannelEmail Channel = "email"
)

// Notification is a persisted in-app (or outbound) notice.
type Notification struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenantId"`
	UserID     string     `json:"userId"`
	Channel    Channel    `json:"channel"`
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	SourceType string     `json:"sourceType"`
	SourceID   string     `json:"sourceId"`
	ReadAt     *time.Time `json:"readAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
}

// Message is a notification to deliver (legacy Sender boundary).
type Message struct {
	TenantID   string
	UserID     string
	Channel    Channel
	Title      string
	Body       string
	SourceType string
	SourceID   string
}

// Sender delivers notifications on non-in-app channels (email stub ok for I6).
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// Store persists and queries in-app notifications.
type Store interface {
	Insert(ctx context.Context, n Notification) error
	List(ctx context.Context, tenantID, userID string, unreadOnly bool, limit int) ([]Notification, error)
	UnreadCount(ctx context.Context, tenantID, userID string) (int, error)
	MarkRead(ctx context.Context, tenantID, userID, id string) (Notification, error)
	MarkAllRead(ctx context.Context, tenantID, userID string) (int, error)
	ListTenantUserIDs(ctx context.Context, tenantID string) ([]string, error)
}

// Service is the notifications application boundary.
type Service interface {
	List(ctx context.Context, tenantID, userID string, unreadOnly bool, limit int) ([]Notification, error)
	UnreadCount(ctx context.Context, tenantID, userID string) (int, error)
	MarkRead(ctx context.Context, tenantID, userID, id string) (Notification, error)
	MarkAllRead(ctx context.Context, tenantID, userID string) (int, error)
	Notify(ctx context.Context, msg Message) error
	FanOut(ctx context.Context, tenantID, title, body, sourceType, sourceID string) error
}

// NoopSender discards outbound channel sends.
type NoopSender struct{}

func (NoopSender) Send(context.Context, Message) error { return nil }
