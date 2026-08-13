package notifications_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/ostoul/ostoul-api/internal/notifications"
	notifypg "github.com/ostoul/ostoul-api/internal/notifications/postgres"
)

type memStore struct {
	mu      sync.Mutex
	rows    []notifications.Notification
	targets []notifications.FanOutTarget
	prefs   map[string]notifications.Prefs
	subs    map[string][]notifications.WebPushSubscription
}

func (m *memStore) Insert(_ context.Context, n notifications.Notification) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, n)
	return nil
}
func (m *memStore) List(context.Context, string, string, bool, int) ([]notifications.Notification, error) {
	return nil, nil
}
func (m *memStore) UnreadCount(context.Context, string, string) (int, error) { return 0, nil }
func (m *memStore) MarkRead(context.Context, string, string, string) (notifications.Notification, error) {
	return notifications.Notification{}, nil
}
func (m *memStore) MarkAllRead(context.Context, string, string) (int, error) { return 0, nil }
func (m *memStore) ListFanOutTargets(context.Context, string) ([]notifications.FanOutTarget, error) {
	return m.targets, nil
}
func (m *memStore) GetPrefs(_ context.Context, userID string) (notifications.Prefs, error) {
	return m.prefs[userID], nil
}
func (m *memStore) UpdatePrefs(_ context.Context, userID string, p notifications.Prefs) error {
	if m.prefs == nil {
		m.prefs = map[string]notifications.Prefs{}
	}
	m.prefs[userID] = p
	return nil
}
func (m *memStore) UpsertWebPushSubscription(_ context.Context, sub notifications.WebPushSubscription) (notifications.WebPushSubscription, error) {
	if m.subs == nil {
		m.subs = map[string][]notifications.WebPushSubscription{}
	}
	m.subs[sub.UserID] = append(m.subs[sub.UserID], sub)
	return sub, nil
}
func (m *memStore) DeleteWebPushSubscription(context.Context, string, string, string) error {
	return nil
}
func (m *memStore) DeleteAllWebPushSubscriptions(context.Context, string, string) error { return nil }
func (m *memStore) ListWebPushSubscriptions(_ context.Context, _, userID string) ([]notifications.WebPushSubscription, error) {
	return m.subs[userID], nil
}
func (m *memStore) DeleteWebPushByEndpoint(context.Context, string) error { return nil }

type captureEmail struct {
	mu   sync.Mutex
	sent []string
	err  error
}

func (c *captureEmail) SendEmail(_ context.Context, to, subject, body string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sent = append(c.sent, to+"|"+subject+"|"+body)
	return c.err
}

type captureWebPush struct {
	mu   sync.Mutex
	sent []string
}

func (c *captureWebPush) PublicKey() string { return "pub" }
func (c *captureWebPush) SendWebPush(_ context.Context, endpoint, p256dh, auth, title, body string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sent = append(c.sent, endpoint+"|"+title+"|"+body)
	return nil
}

func TestFanOut_CallsEmailSenderForSubscribedUsers(t *testing.T) {
	store := &memStore{
		targets: []notifications.FanOutTarget{
			{UserID: "u1", Email: "a@ex.com", NotifyEmail: true},
			{UserID: "u2", Email: "b@ex.com", NotifyEmail: false},
		},
	}
	email := &captureEmail{}
	svc := &notifypg.Service{
		Store:  store,
		Sender: &notifications.MultiSender{Email: email},
	}
	if err := svc.FanOut(context.Background(), "org1", "Overspeed alert", "Vehicle v1 at 140", "overspeed.detected", "a1"); err != nil {
		t.Fatal(err)
	}
	if len(store.rows) != 2 {
		t.Fatalf("expected 2 in-app rows, got %d", len(store.rows))
	}
	email.mu.Lock()
	defer email.mu.Unlock()
	if len(email.sent) != 1 {
		t.Fatalf("expected 1 email, got %d (%v)", len(email.sent), email.sent)
	}
	if email.sent[0] != "a@ex.com|Overspeed alert|Vehicle v1 at 140" {
		t.Fatalf("unexpected email payload %q", email.sent[0])
	}
}

func TestFanOut_NoEmailWhenProviderUnset(t *testing.T) {
	store := &memStore{
		targets: []notifications.FanOutTarget{
			{UserID: "u1", Email: "a@ex.com", NotifyEmail: true},
		},
	}
	svc := &notifypg.Service{Store: store, Sender: &notifications.MultiSender{}}
	if err := svc.FanOut(context.Background(), "org1", "t", "b", "overspeed.detected", "a1"); err != nil {
		t.Fatal(err)
	}
	if len(store.rows) != 1 {
		t.Fatalf("expected in-app only, got %d rows", len(store.rows))
	}
}

func TestFanOut_CallsWebPushWhenConfigured(t *testing.T) {
	store := &memStore{
		targets: []notifications.FanOutTarget{
			{UserID: "u1", NotifyWebPush: true},
			{UserID: "u2", NotifyWebPush: false},
		},
		subs: map[string][]notifications.WebPushSubscription{
			"u1": {{Endpoint: "https://push.example/1", P256dh: "k", Auth: "a"}},
		},
	}
	push := &captureWebPush{}
	svc := &notifypg.Service{
		Store:  store,
		Sender: &notifications.MultiSender{WebPush: push},
	}
	if err := svc.FanOut(context.Background(), "org1", "Overspeed alert", "Vehicle v1", "overspeed.detected", "a1"); err != nil {
		t.Fatal(err)
	}
	push.mu.Lock()
	defer push.mu.Unlock()
	if len(push.sent) != 1 {
		t.Fatalf("expected 1 webpush, got %d (%v)", len(push.sent), push.sent)
	}
	if push.sent[0] != "https://push.example/1|Overspeed alert|Vehicle v1" {
		t.Fatalf("unexpected push %q", push.sent[0])
	}
}

func TestFanOut_NoWebPushWhenProviderUnset(t *testing.T) {
	store := &memStore{
		targets: []notifications.FanOutTarget{
			{UserID: "u1", NotifyWebPush: true},
		},
		subs: map[string][]notifications.WebPushSubscription{
			"u1": {{Endpoint: "https://push.example/1", P256dh: "k", Auth: "a"}},
		},
	}
	svc := &notifypg.Service{Store: store, Sender: &notifications.MultiSender{}}
	if err := svc.FanOut(context.Background(), "org1", "t", "b", "overspeed.detected", "a1"); err != nil {
		t.Fatal(err)
	}
	if len(store.rows) != 1 {
		t.Fatalf("expected in-app only, got %d", len(store.rows))
	}
}

func TestMultiSender_SMSErrors(t *testing.T) {
	m := &notifications.MultiSender{}
	err := m.Send(context.Background(), notifications.Message{Channel: notifications.ChannelSMS, ToPhone: "+1", Body: "hi"})
	if !errors.Is(err, notifications.ErrSMSNotConfigured) {
		t.Fatalf("got %v", err)
	}
	m.SMS = stubSMS{}
	err = m.Send(context.Background(), notifications.Message{Channel: notifications.ChannelSMS, Body: "hi"})
	if !errors.Is(err, notifications.ErrSMSNoPhone) {
		t.Fatalf("got %v", err)
	}
}

type stubSMS struct{}

func (stubSMS) SendSMS(context.Context, string, string) error { return nil }
