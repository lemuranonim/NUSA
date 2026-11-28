package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nusa/api/internal/game"
)

func setup(t *testing.T) http.Handler {
	t.Helper()
	store, err := game.NewFileStore("", game.NewWorld(time.Now(), 60))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := New(&game.Engine{Store: store, TickSeconds: 60, Now: time.Now}, Config{Mode: "development", Origin: "http://127.0.0.1:3000", Secret: strings.Repeat("s", 32)})
	if err != nil {
		t.Fatal(err)
	}
	return handler
}
func TestSessionCookieIsSignedAndMutationRejectsUntrustedOrigins(t *testing.T) {
	h := setup(t)
	req := httptest.NewRequest("POST", "/api/session", strings.NewReader(`{"name":"Tester","regionId":"sumberjati"}`))
	req.Header.Set("Origin", "http://127.0.0.1:3000")
	resp := httptest.NewRecorder()
	h.ServeHTTP(resp, req)
	if resp.Code != 200 {
		t.Fatal(resp.Body.String())
	}
	cookie := resp.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("unsafe session cookie")
	}
	for _, test := range []struct {
		origin string
		cookie *http.Cookie
		status int
	}{{"https://evil.example", cookie, 403}, {"http://127.0.0.1:3000", nil, 401}, {"http://127.0.0.1:3000", &http.Cookie{Name: cookie.Name, Value: cookie.Value + "tampered"}, 401}} {
		req = httptest.NewRequest("POST", "/api/actions", strings.NewReader(`{"kind":"work"}`))
		req.Header.Set("Origin", test.origin)
		if test.cookie != nil {
			req.AddCookie(test.cookie)
		}
		resp = httptest.NewRecorder()
		h.ServeHTTP(resp, req)
		if resp.Code != test.status {
			t.Fatalf("got %d, expected %d", resp.Code, test.status)
		}
	}
}
func TestClientCannotSendItsOwnReward(t *testing.T) {
	h := setup(t)
	req := httptest.NewRequest("POST", "/api/session", strings.NewReader(`{"name":"Tester","regionId":"sumberjati"}`))
	req.Header.Set("Origin", "http://127.0.0.1:3000")
	resp := httptest.NewRecorder()
	h.ServeHTTP(resp, req)
	cookie := resp.Result().Cookies()[0]
	req = httptest.NewRequest("POST", "/api/actions", strings.NewReader(`{"kind":"work","reward":999999}`))
	req.Header.Set("Origin", "http://127.0.0.1:3000")
	req.Header.Set("Idempotency-Key", "bad-reward")
	req.AddCookie(cookie)
	resp = httptest.NewRecorder()
	h.ServeHTTP(resp, req)
	if resp.Code != 400 {
		t.Fatal("client supplied reward accepted")
	}
}
func TestProductionCannotStartWithoutRealAuth(t *testing.T) {
	store, _ := game.NewFileStore("", game.NewWorld(time.Now(), 60))
	e := &game.Engine{Store: store, TickSeconds: 60, Now: time.Now}
	if _, err := New(e, Config{Mode: "production", Origin: "https://nusa.example", Secret: strings.Repeat("s", 32)}); err == nil {
		t.Fatal("production permitted unauthenticated mode")
	}
	if _, err := New(e, Config{Mode: "development", Origin: "http://127.0.0.1:3000", Secret: "short"}); err == nil {
		t.Fatal("short signing secret allowed")
	}
}
func TestSupabaseExchangeUsesVerifiedIdentity(t *testing.T) {
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/user" || r.Header.Get("Authorization") != "Bearer verified-token" || r.Header.Get("apikey") != "publishable-key" {
			w.WriteHeader(401)
			return
		}
		write(w, 200, map[string]string{"id": "verified-user"})
	}))
	defer auth.Close()
	store, _ := game.NewFileStore("", game.NewWorld(time.Now(), 60))
	e := &game.Engine{Store: store, TickSeconds: 60, Now: time.Now}
	h, err := New(e, Config{Mode: "production", Origin: "https://nusa.example", Secret: strings.Repeat("s", 32), SupabaseURL: auth.URL, SupabaseKey: "publishable-key"})
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"forged-token", "verified-token"} {
		req := httptest.NewRequest("POST", "/api/session", strings.NewReader(`{"name":"Tester","regionId":"sumberjati","accessToken":"`+token+`"}`))
		req.Header.Set("Origin", "https://nusa.example")
		resp := httptest.NewRecorder()
		h.ServeHTTP(resp, req)
		expected := 401
		if token == "verified-token" {
			expected = 200
		}
		if resp.Code != expected {
			t.Fatalf("token %s returned %d", token, resp.Code)
		}
		if expected == 200 && !resp.Result().Cookies()[0].Secure {
			t.Fatal("production cookie must be secure")
		}
	}
	w, _ := store.Read(context.Background())
	if w.Players["verified-user"] == nil {
		t.Fatal("verified identity not used")
	}
	if len(w.Players) != 1 {
		t.Fatal("forged user created")
	}
}
