package mobilepush_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ostoul/ostoul-api/internal/mobilepush"
)

func TestMultiSenderRoutesByPlatform(t *testing.T) {
	var fcmN, apnsN int
	m := &mobilepush.Multi{
		FCM:  &countSender{n: &fcmN},
		APNs: &countSender{n: &apnsN},
	}
	tokens := []mobilepush.DeviceToken{
		{Platform: "android", Token: "a1", AppID: mobilepush.AppFleetManager},
		{Platform: "ios", Token: "i1", AppID: mobilepush.AppFleetManager},
		{Platform: "android", Token: "a2", AppID: mobilepush.AppOstoulDriver},
	}
	if err := m.Send(context.Background(), tokens, "t", "b", map[string]string{"k": "v"}); err != nil {
		t.Fatal(err)
	}
	if fcmN != 1 || apnsN != 1 {
		t.Fatalf("expected one fcm + one apns call, got fcm=%d apns=%d", fcmN, apnsN)
	}
}

type countSender struct{ n *int }

func (c *countSender) Send(context.Context, []mobilepush.DeviceToken, string, string, map[string]string) error {
	*c.n++
	return nil
}

func TestFCMSenderPostsMessage(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	var sawAuth bool
	var sawToken string
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("grant_type") == "" || r.Form.Get("assertion") == "" {
			t.Errorf("missing oauth form")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at-1", "expires_in": 3600})
	})
	mux.HandleFunc("/v1/projects/p1/messages:send", func(w http.ResponseWriter, r *http.Request) {
		sawAuth = strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ")
		body, _ := io.ReadAll(r.Body)
		var payload struct {
			Message struct {
				Token string `json:"token"`
			} `json:"message"`
		}
		_ = json.Unmarshal(body, &payload)
		sawToken = payload.Message.Token
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	s := &mobilepush.FCMSender{
		ProjectID:   "p1",
		ClientEmail: "svc@example.com",
		PrivateKey:  key,
		HTTPClient:  srv.Client(),
		TokenURL:    srv.URL + "/token",
		SendURLFmt:  srv.URL + "/v1/projects/%s/messages:send",
	}
	err = s.Send(context.Background(), []mobilepush.DeviceToken{{Platform: "android", Token: "dev-1"}}, "Hi", "Body", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !sawAuth || sawToken != "dev-1" {
		t.Fatalf("auth=%v token=%q", sawAuth, sawToken)
	}
}

func TestAPNsSenderPosts(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var gotTopic, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTopic = r.Header.Get("apns-topic")
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	s := &mobilepush.APNsSender{
		KeyID:      "KEY1",
		TeamID:     "TEAM1",
		Key:        key,
		Topics:     map[string]string{mobilepush.AppFleetManager: "ma.ostoul.fleet"},
		HTTPClient: srv.Client(),
		BaseURL:    srv.URL,
	}
	err = s.Send(context.Background(), []mobilepush.DeviceToken{
		{Platform: "ios", Token: "deadbeef", AppID: mobilepush.AppFleetManager},
	}, "t", "b", map[string]string{"type": "test"})
	if err != nil {
		t.Fatal(err)
	}
	if gotTopic != "ma.ostoul.fleet" || gotPath != "/3/device/deadbeef" {
		t.Fatalf("topic=%q path=%q", gotTopic, gotPath)
	}
}

func TestValidOrgAppID(t *testing.T) {
	if !mobilepush.ValidOrgAppID(mobilepush.AppFleetManager) {
		t.Fatal("fleet_manager")
	}
	if mobilepush.ValidOrgAppID(mobilepush.AppSchoolParent) {
		t.Fatal("school_parent is not org route")
	}
	if mobilepush.SubjectForOrgApp(mobilepush.AppOstoulDriver) != mobilepush.SubjectDriver {
		t.Fatal("driver subject")
	}
	if mobilepush.SubjectForOrgApp(mobilepush.AppFleetManager) != mobilepush.SubjectUser {
		t.Fatal("user subject")
	}
}
