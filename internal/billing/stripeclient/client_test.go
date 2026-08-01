package stripeclient_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/billing/stripeclient"
)

func TestVerifyWebhookSignature(t *testing.T) {
	secret := "whsec_test"
	payload := []byte(`{"id":"evt_1","type":"checkout.session.completed","data":{"object":{}}}`)
	ts := time.Now().Unix()
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(strconv.FormatInt(ts, 10)))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(payload)
	sig := hex.EncodeToString(mac.Sum(nil))
	header := fmt.Sprintf("t=%d,v1=%s", ts, sig)
	if err := stripeclient.VerifyWebhookSignature(payload, header, secret, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := stripeclient.VerifyWebhookSignature(payload, header, "wrong", time.Minute); err == nil {
		t.Fatal("expected mismatch")
	}
}
