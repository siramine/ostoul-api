package auth_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/ostoul/ostoul-api/internal/auth"
)

func TestJWKSParsesRSAKeys(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	n := base64.RawURLEncoding.EncodeToString(key.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())

	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()

	jwksBody, _ := json.Marshal(map[string]any{
		"keys": []map[string]string{{
			"kty": "RSA", "kid": "test-kid", "use": "sig", "alg": "RS256", "n": n, "e": e,
		}},
	})
	discBody, _ := json.Marshal(map[string]string{
		"issuer":   srv.URL,
		"jwks_uri": srv.URL + "/jwks",
	})
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(discBody)
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(jwksBody)
	})

	a := auth.NewJWKSAuthenticator(auth.OIDCConfig{Issuer: srv.URL, Audience: "ostoul"})
	a.Client = srv.Client()

	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub":   "u1",
		"email": "a@b.c",
		"aud":   "ostoul",
		"iss":   srv.URL,
		"exp":   time.Now().Add(time.Hour).Unix(),
	})
	tok.Header["kid"] = "test-kid"
	signed, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	p, err := a.Authenticate(context.Background(), signed)
	if err != nil {
		t.Fatal(err)
	}
	if p.UserID != "u1" || p.Email != "a@b.c" {
		t.Fatalf("%+v", p)
	}
}
