package notifications

import (
	"context"
	"time"
)

// Channel is email|sms|in_app.
type Channel string

const (
	ChannelInApp Channel = "in_app"
	ChannelEmail Channel = "email"
	ChannelSMS   Channel = "sms"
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

// Message is a notification to deliver via Sender.
type Message struct {
	TenantID   string
	UserID     string
	Channel    Channel
	Title      string
	Body       string
	SourceType string
	SourceID   string
	ToEmail    string
	ToPhone    string
}

// Prefs are per-user outbound notification toggles.
type Prefs struct {
	Email bool `json:"email"`
	SMS   bool `json:"sms"`
}

// Providers reports which outbound channels are configured on this process.
type Providers struct {
	Email bool `json:"email"`
	SMS   bool `json:"sms"`
}

// FanOutTarget is a tenant user eligible for in-app (+ optional email) fan-out.
type FanOutTarget struct {
	UserID      string
	Email       string
	NotifyEmail bool
}

// Sender delivers notifications on non-in-app channels.
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// EmailSender sends a single email.
type EmailSender interface {
	SendEmail(ctx context.Context, to, subject, body string) error
}

// SMSSender sends a single SMS.
type SMSSender interface {
	SendSMS(ctx context.Context, to, body string) error
}

// MultiSender routes by Message.Channel.
type MultiSender struct {
	Email EmailSender
	SMS   SMSSender
}

func (m *MultiSender) Send(ctx context.Context, msg Message) error {
	if m == nil {
		return nil
	}
	switch msg.Channel {
	case ChannelEmail:
		if m.Email == nil {
			return nil
		}
		to := msg.ToEmail
		if to == "" {
			return nil
		}
		return m.Email.SendEmail(ctx, to, msg.Title, msg.Body)
	case ChannelSMS:
		if m.SMS == nil {
			return ErrSMSNotConfigured
		}
		to := msg.ToPhone
		if to == "" {
			return ErrSMSNoPhone
		}
		return m.SMS.SendSMS(ctx, to, msg.Body)
	default:
		return nil
	}
}

func (m *MultiSender) Providers() Providers {
	if m == nil {
		return Providers{}
	}
	return Providers{Email: m.Email != nil, SMS: m.SMS != nil}
}

// Store persists and queries in-app notifications.
type Store interface {
	Insert(ctx context.Context, n Notification) error
	List(ctx context.Context, tenantID, userID string, unreadOnly bool, limit int) ([]Notification, error)
	UnreadCount(ctx context.Context, tenantID, userID string) (int, error)
	MarkRead(ctx context.Context, tenantID, userID, id string) (Notification, error)
	MarkAllRead(ctx context.Context, tenantID, userID string) (int, error)
	ListFanOutTargets(ctx context.Context, tenantID string) ([]FanOutTarget, error)
	GetPrefs(ctx context.Context, userID string) (Prefs, error)
	UpdatePrefs(ctx context.Context, userID string, p Prefs) error
}

// Service is the notifications application boundary.
type Service interface {
	List(ctx context.Context, tenantID, userID string, unreadOnly bool, limit int) ([]Notification, error)
	UnreadCount(ctx context.Context, tenantID, userID string) (int, error)
	MarkRead(ctx context.Context, tenantID, userID, id string) (Notification, error)
	MarkAllRead(ctx context.Context, tenantID, userID string) (int, error)
	Notify(ctx context.Context, msg Message) error
	FanOut(ctx context.Context, tenantID, title, body, sourceType, sourceID string) error
	GetPrefs(ctx context.Context, userID string) (Prefs, error)
	UpdatePrefs(ctx context.Context, userID string, p Prefs) error
	Providers() Providers
}

// NoopSender discards outbound channel sends.
type NoopSender struct{}

func (NoopSender) Send(context.Context, Message) error { return nil }
