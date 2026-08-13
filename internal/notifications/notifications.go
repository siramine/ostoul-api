package notifications

import (
	"context"
	"time"
)

// Channel is email|sms|in_app|webpush.
type Channel string

const (
	ChannelInApp   Channel = "in_app"
	ChannelEmail   Channel = "email"
	ChannelSMS     Channel = "sms"
	ChannelWebPush Channel = "webpush"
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
	// Web Push subscription fields (when ChannelWebPush).
	Endpoint string
	P256dh   string
	Auth     string
}

// Prefs are per-user outbound notification toggles.
type Prefs struct {
	Email   bool `json:"email"`
	SMS     bool `json:"sms"`
	WebPush bool `json:"webpush"`
}

// Providers reports which outbound channels are configured on this process.
type Providers struct {
	Email   bool `json:"email"`
	SMS     bool `json:"sms"`
	WebPush bool `json:"webpush"`
}

// FanOutTarget is a tenant user eligible for in-app (+ optional email/webpush) fan-out.
type FanOutTarget struct {
	UserID        string
	Email         string
	NotifyEmail   bool
	NotifyWebPush bool
}

// WebPushSubscription is a browser Push API subscription.
type WebPushSubscription struct {
	ID        string `json:"id"`
	TenantID  string `json:"tenantId"`
	UserID    string `json:"userId"`
	Endpoint  string `json:"endpoint"`
	P256dh    string `json:"p256dh"`
	Auth      string `json:"auth"`
	UserAgent string `json:"userAgent,omitempty"`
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

// WebPushSender delivers a browser push notification.
type WebPushSender interface {
	SendWebPush(ctx context.Context, endpoint, p256dh, auth, title, body string) error
	PublicKey() string
}

// MultiSender routes by Message.Channel.
type MultiSender struct {
	Email   EmailSender
	SMS     SMSSender
	WebPush WebPushSender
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
	case ChannelWebPush:
		if m.WebPush == nil {
			return nil
		}
		if msg.Endpoint == "" || msg.P256dh == "" || msg.Auth == "" {
			return nil
		}
		return m.WebPush.SendWebPush(ctx, msg.Endpoint, msg.P256dh, msg.Auth, msg.Title, msg.Body)
	default:
		return nil
	}
}

func (m *MultiSender) Providers() Providers {
	if m == nil {
		return Providers{}
	}
	return Providers{Email: m.Email != nil, SMS: m.SMS != nil, WebPush: m.WebPush != nil}
}

func (m *MultiSender) VAPIDPublicKey() string {
	if m == nil || m.WebPush == nil {
		return ""
	}
	return m.WebPush.PublicKey()
}

// Store persists and queries in-app notifications + web push subscriptions.
type Store interface {
	Insert(ctx context.Context, n Notification) error
	List(ctx context.Context, tenantID, userID string, unreadOnly bool, limit int) ([]Notification, error)
	UnreadCount(ctx context.Context, tenantID, userID string) (int, error)
	MarkRead(ctx context.Context, tenantID, userID, id string) (Notification, error)
	MarkAllRead(ctx context.Context, tenantID, userID string) (int, error)
	ListFanOutTargets(ctx context.Context, tenantID string) ([]FanOutTarget, error)
	GetPrefs(ctx context.Context, userID string) (Prefs, error)
	UpdatePrefs(ctx context.Context, userID string, p Prefs) error
	UpsertWebPushSubscription(ctx context.Context, sub WebPushSubscription) (WebPushSubscription, error)
	DeleteWebPushSubscription(ctx context.Context, tenantID, userID, endpoint string) error
	DeleteAllWebPushSubscriptions(ctx context.Context, tenantID, userID string) error
	ListWebPushSubscriptions(ctx context.Context, tenantID, userID string) ([]WebPushSubscription, error)
	DeleteWebPushByEndpoint(ctx context.Context, endpoint string) error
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
	VAPIDPublicKey() string
	RegisterWebPush(ctx context.Context, sub WebPushSubscription) (WebPushSubscription, error)
	UnregisterWebPush(ctx context.Context, tenantID, userID, endpoint string) error
}

// NoopSender discards outbound channel sends.
type NoopSender struct{}

func (NoopSender) Send(context.Context, Message) error { return nil }
