package v1_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/notifications"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
)

type stubNotif struct {
	prefs notifications.Prefs
	subs  []notifications.WebPushSubscription
	vapid string
	prov  notifications.Providers
}

func (s *stubNotif) List(context.Context, string, string, bool, int) ([]notifications.Notification, error) {
	return nil, nil
}
func (s *stubNotif) UnreadCount(context.Context, string, string) (int, error) { return 0, nil }
func (s *stubNotif) MarkRead(context.Context, string, string, string) (notifications.Notification, error) {
	return notifications.Notification{}, nil
}
func (s *stubNotif) MarkAllRead(context.Context, string, string) (int, error) { return 0, nil }
func (s *stubNotif) Notify(context.Context, notifications.Message) error      { return nil }
func (s *stubNotif) FanOut(context.Context, string, string, string, string, string) error {
	return nil
}
func (s *stubNotif) GetPrefs(context.Context, string) (notifications.Prefs, error) {
	return s.prefs, nil
}
func (s *stubNotif) UpdatePrefs(_ context.Context, _ string, p notifications.Prefs) error {
	s.prefs = p
	return nil
}
func (s *stubNotif) Providers() notifications.Providers { return s.prov }
func (s *stubNotif) VAPIDPublicKey() string             { return s.vapid }
func (s *stubNotif) RegisterWebPush(_ context.Context, sub notifications.WebPushSubscription) (notifications.WebPushSubscription, error) {
	sub.ID = "wps_1"
	s.subs = append(s.subs, sub)
	return sub, nil
}
func (s *stubNotif) UnregisterWebPush(_ context.Context, _, _, endpoint string) error {
	out := s.subs[:0]
	for _, sub := range s.subs {
		if endpoint != "" && sub.Endpoint == endpoint {
			continue
		}
		if endpoint == "" {
			continue
		}
		out = append(out, sub)
	}
	s.subs = out
	return nil
}

func TestWebPushRegisterAndPrefs(t *testing.T) {
	jwt := auth.NewJWTManager("test-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID: "usr_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{auth.RoleDispatcher},
	})
	if err != nil {
		t.Fatal(err)
	}
	notif := &stubNotif{
		vapid: "vapid-pub",
		prov:  notifications.Providers{WebPush: true},
	}
	h := v1.NewHandler(v1.Dependencies{Auth: jwt, Notifications: notif})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/me/web-push", strings.NewReader(
		`{"endpoint":"https://push.example/1","keys":{"p256dh":"k","auth":"a"}}`))
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("register status %d body %s", rec.Code, rec.Body.String())
	}
	if len(notif.subs) != 1 || notif.subs[0].Endpoint != "https://push.example/1" {
		t.Fatalf("sub %+v", notif.subs)
	}

	req = httptest.NewRequest(http.MethodPatch, "/api/v1/auth/me/notification-prefs", strings.NewReader(`{"webpush":true}`))
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("prefs status %d body %s", rec.Code, rec.Body.String())
	}
	var prefs notifications.Prefs
	if err := json.Unmarshal(rec.Body.Bytes(), &prefs); err != nil {
		t.Fatal(err)
	}
	if !prefs.WebPush {
		t.Fatalf("want webpush on, got %+v", prefs)
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/v1/auth/me/web-push", strings.NewReader(`{"endpoint":"https://push.example/1"}`))
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status %d body %s", rec.Code, rec.Body.String())
	}
	if len(notif.subs) != 0 {
		t.Fatalf("expected pruned, got %+v", notif.subs)
	}
}
