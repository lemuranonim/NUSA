package security

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/golang-jwt/jwt/v5"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSupabaseJWTSignatureClaimsAndKeyCache(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/auth/v1/.well-known/jwks.json" {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{"kid": "test-key", "kty": "RSA", "alg": "RS256", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
	}))
	defer server.Close()
	now := time.Now().UTC().Truncate(time.Second)
	verifier := &Verifier{URL: server.URL, Now: func() time.Time { return now }}
	base := Claims{RegisteredClaims: jwt.RegisteredClaims{Issuer: server.URL + "/auth/v1", Subject: "1425c00e-4ba2-4694-b270-ef7fa15eb0f1", Audience: jwt.ClaimStrings{"authenticated"}, ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)), IssuedAt: jwt.NewNumericDate(now)}, Role: "authenticated"}
	sign := func(c Claims, method jwt.SigningMethod, key any) string {
		token := jwt.NewWithClaims(method, c)
		token.Header["kid"] = "test-key"
		s, e := token.SignedString(key)
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	valid := sign(base, jwt.SigningMethodRS256, key)
	for i := 0; i < 3; i++ {
		p, e := verifier.Verify(context.Background(), valid)
		if e != nil || p.Subject != base.Subject {
			t.Fatal("valid token rejected", e)
		}
	}
	if requests != 1 {
		t.Fatal("key cache not used", requests)
	}
	cases := map[string]func(*Claims){"issuer": func(c *Claims) { c.Issuer = "https://other.example/auth/v1" }, "audience": func(c *Claims) { c.Audience = jwt.ClaimStrings{"anon"} }, "expired": func(c *Claims) { c.ExpiresAt = jwt.NewNumericDate(now.Add(-time.Second)) }, "missing-expiry": func(c *Claims) { c.ExpiresAt = nil }, "not-yet-valid": func(c *Claims) { c.NotBefore = jwt.NewNumericDate(now.Add(time.Hour)) }, "role": func(c *Claims) { c.Role = "service_role" }, "subject": func(c *Claims) { c.Subject = "attacker" }}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			c := base
			change(&c)
			if _, e := verifier.Verify(context.Background(), sign(c, jwt.SigningMethodRS256, key)); e == nil {
				t.Fatal("invalid claim accepted")
			}
		})
	}
	forged, _ := rsa.GenerateKey(rand.Reader, 2048)
	if _, e := verifier.Verify(context.Background(), sign(base, jwt.SigningMethodRS256, forged)); e == nil {
		t.Fatal("forged signature accepted")
	}
	if _, e := verifier.Verify(context.Background(), sign(base, jwt.SigningMethodHS256, []byte("test-only-secret"))); e == nil {
		t.Fatal("algorithm confusion accepted")
	}
}
func TestLegacySymmetricJWTRequiresAuthServerVerification(t *testing.T) {
	now := time.Now().UTC()
	accepted := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/user" || r.Header.Get("apikey") != "test-publishable" || r.Header.Get("Authorization") != "Bearer "+accepted {
			http.Error(w, "denied", 401)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"id": "1425c00e-4ba2-4694-b270-ef7fa15eb0f1"})
	}))
	defer server.Close()
	c := Claims{RegisteredClaims: jwt.RegisteredClaims{Issuer: server.URL + "/auth/v1", Subject: "1425c00e-4ba2-4694-b270-ef7fa15eb0f1", Audience: jwt.ClaimStrings{"authenticated"}, ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))}, Role: "authenticated"}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
	accepted, _ = token.SignedString([]byte("test-only-secret"))
	v := &Verifier{URL: server.URL, PublishableKey: "test-publishable"}
	if _, e := v.Verify(context.Background(), accepted); e != nil {
		t.Fatal(e)
	}
	if _, e := v.Verify(context.Background(), accepted+"x"); e == nil {
		t.Fatal("unverified token accepted")
	}
}
func TestOriginPolicyRequiresExactHTTPSProductionOrigins(t *testing.T) {
	for _, s := range []string{"", "*", "http://nusa.example", "https://nusa.example/path"} {
		if _, err := NewPolicy("production", s); err == nil {
			t.Fatal("unsafe production origin", s)
		}
	}
	p, err := NewPolicy("production", "https://nusa.example")
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "https://api.nusa.example/v1/economy/work", nil)
	r.Header.Set("Origin", "https://nusa.example")
	if !p.Allowed(r) {
		t.Fatal("configured origin denied")
	}
	r.Header.Set("Origin", "https://nusa.example.evil.test")
	if p.Allowed(r) {
		t.Fatal("origin suffix bypass")
	}
}
func TestAuthOutageAndServerKeysAreNotAcceptedAsUserIdentity(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "unavailable", 503) }))
	defer server.Close()
	c := Claims{RegisteredClaims: jwt.RegisteredClaims{Issuer: server.URL + "/auth/v1", Subject: "1425c00e-4ba2-4694-b270-ef7fa15eb0f1", Audience: jwt.ClaimStrings{"authenticated"}, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}, Role: "authenticated"}
	raw, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte("test-only-secret"))
	v := &Verifier{URL: server.URL, PublishableKey: "test-publishable"}
	if _, err := v.Verify(context.Background(), raw); !errors.Is(err, ErrAuthUnavailable) {
		t.Fatal("outage treated as valid/invalid identity", err)
	}
	if PublishableKey("sb_secret_" + strings.Repeat("x", 40)) {
		t.Fatal("server secret can reach public config")
	}
	serverKey, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"role": "service_role"}).SignedString([]byte("test-only-secret"))
	if PublishableKey(serverKey) {
		t.Fatal("legacy service role can reach public config")
	}
}
