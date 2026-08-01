package twilio_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ostoul/ostoul-api/internal/notifications/twilio"
)

func TestSender_SendSMS(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method %s", r.Method)
		}
		user, pass, ok := r.BasicAuth()
		if !ok || user != "ACxxx" || pass != "token" {
			t.Fatalf("bad auth")
		}
		body, _ := io.ReadAll(r.Body)
		form := string(body)
		if !strings.Contains(form, "To=%2B1555") || !strings.Contains(form, "Body=hello") {
			t.Fatalf("form %s", form)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"sid":"SMxxx"}`))
	}))
	defer srv.Close()

	s := &twilio.Sender{
		AccountSID: "ACxxx",
		AuthToken:  "token",
		From:       "+1000",
		HTTP:       srv.Client(),
		BaseURL:    srv.URL,
	}
	if err := s.SendSMS(context.Background(), "+1555", "hello"); err != nil {
		t.Fatal(err)
	}
}

func TestSender_PropagatesError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"invalid phone"}`))
	}))
	defer srv.Close()
	s := &twilio.Sender{
		AccountSID: "ACxxx", AuthToken: "token", From: "+1000",
		HTTP: srv.Client(), BaseURL: srv.URL,
	}
	err := s.SendSMS(context.Background(), "bad", "x")
	if err == nil || !strings.Contains(err.Error(), "invalid phone") {
		t.Fatalf("got %v", err)
	}
}
