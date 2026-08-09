package secrets_test

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/ostoul/ostoul-api/internal/platform/secrets"
)

func TestBoxRoundTrip(t *testing.T) {
	key := strings.Repeat("k", 32)
	box, err := secrets.New(key)
	if err != nil {
		t.Fatal(err)
	}
	ct := box.Encrypt("client-secret-value")
	if !strings.HasPrefix(ct, "enc:v1:") {
		t.Fatalf("prefix: %q", ct)
	}
	if ct == "client-secret-value" {
		t.Fatal("expected encryption")
	}
	pt, err := box.Decrypt(ct)
	if err != nil {
		t.Fatal(err)
	}
	if pt != "client-secret-value" {
		t.Fatalf("got %q", pt)
	}
}

func TestBoxLegacyPlaintext(t *testing.T) {
	box, err := secrets.New(strings.Repeat("a", 32))
	if err != nil {
		t.Fatal(err)
	}
	pt, err := box.Decrypt("legacy-plain")
	if err != nil || pt != "legacy-plain" {
		t.Fatalf("%q %v", pt, err)
	}
}

func TestBoxEmptyKeyNoop(t *testing.T) {
	box, err := secrets.New("")
	if err != nil {
		t.Fatal(err)
	}
	if got := box.Encrypt("plain"); got != "plain" {
		t.Fatalf("got %q", got)
	}
	pt, err := box.Decrypt("plain")
	if err != nil || pt != "plain" {
		t.Fatalf("%q %v", pt, err)
	}
}

func TestBoxBase64Key(t *testing.T) {
	raw := []byte(strings.Repeat("b", 32))
	b64 := base64.StdEncoding.EncodeToString(raw)
	box, err := secrets.New(b64)
	if err != nil {
		t.Fatal(err)
	}
	ct := box.Encrypt("x")
	pt, err := box.Decrypt(ct)
	if err != nil || pt != "x" {
		t.Fatalf("%q %v", pt, err)
	}
}

func TestBoxIdempotentEncrypt(t *testing.T) {
	box, err := secrets.New(strings.Repeat("c", 32))
	if err != nil {
		t.Fatal(err)
	}
	ct := box.Encrypt("once")
	again := box.Encrypt(ct)
	if again != ct {
		t.Fatalf("re-encrypt changed value")
	}
}

func TestBoxDecryptRequiresKey(t *testing.T) {
	keyed, err := secrets.New(strings.Repeat("d", 32))
	if err != nil {
		t.Fatal(err)
	}
	ct := keyed.Encrypt("secret")
	empty, _ := secrets.New("")
	if _, err := empty.Decrypt(ct); err == nil {
		t.Fatal("expected error without key")
	}
}

func TestBoxInvalidKey(t *testing.T) {
	if _, err := secrets.New("too-short"); err == nil {
		t.Fatal("expected error")
	}
}
