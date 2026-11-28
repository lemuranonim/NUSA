package runtime

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"nusa/api/internal/character"
	"nusa/api/internal/ops"
	"nusa/api/internal/platform/security"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type testApp struct {
	a    *App
	at   time.Time
	auth *httptest.Server
	key  *rsa.PrivateKey
}

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}

// Keep real PostgreSQL constraints, row locks and transaction rollback in tests.
func setup(t *testing.T) testApp {
	t.Helper()
	connection := os.Getenv("WORLD_TEST_DATABASE_URL")
	if connection == "" {
		t.Skip("npm run test:world:integration")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, connection)
	must(t, e)
	name := fmt.Sprintf("nusa_test_arch_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{name}.Sanitize()
	_, e = admin.Exec(ctx, "CREATE DATABASE "+quoted)
	must(t, e)
	u, e := url.Parse(connection)
	must(t, e)
	u.Path = "/" + name
	app, e := Open(ctx, Config{Mode: "test", DatabaseURL: u.String()}, true)
	must(t, e)
	t.Cleanup(func() {
		app.Repo.Close()
		if !strings.HasPrefix(name, "nusa_test_arch_") {
			panic("unsafe test cleanup")
		}
		_, e := admin.Exec(context.Background(), "DROP DATABASE "+quoted+" WITH (FORCE)")
		if e != nil {
			t.Error(e)
		}
		admin.Close()
	})
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	must(t, e)
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/.well-known/jwks.json" {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{"kid": "integration", "kty": "RSA", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
	}))
	t.Cleanup(auth.Close)
	app.Verifier.URL = auth.URL
	return testApp{app, time.Now().UTC(), auth, key}
}
func (f testApp) principal(subject string) security.Principal {
	return security.Principal{Subject: subject, Issuer: f.auth.URL + "/auth/v1", Expires: f.at.Add(time.Hour)}
}
func (f testApp) token(t *testing.T, subject string) string {
	c := security.Claims{RegisteredClaims: jwt.RegisteredClaims{Subject: subject, Issuer: f.auth.URL + "/auth/v1", Audience: jwt.ClaimStrings{"authenticated"}, ExpiresAt: jwt.NewNumericDate(f.at.Add(time.Hour))}, Role: "authenticated"}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
	token.Header["kid"] = "integration"
	raw, e := token.SignedString(f.key)
	must(t, e)
	return raw
}
func (f testApp) n(t *testing.T, q string, args ...any) int64 {
	t.Helper()
	var n int64
	must(t, f.a.Repo.Pool.QueryRow(context.Background(), q, args...).Scan(&n))
	return n
}
func (f testApp) create(t *testing.T, subject, key, name string) string {
	t.Helper()
	raw, e := f.a.Character.Create(context.Background(), f.principal(subject), key, character.Request{World: "NUSA_ALPHA", Name: name, Region: "SUMBERJATI"}, f.at)
	must(t, e)
	var v map[string]string
	must(t, json.Unmarshal(raw, &v))
	return v["actor_id"]
}
func TestPostgresArchitectureCharacterAtomicConcurrencyAndRollback(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	subject := "26c72d65-f0c8-48d3-9079-8ece6c0ec78b"
	var group sync.WaitGroup
	for i := 0; i < 100; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			_, e := f.a.Character.Create(ctx, f.principal(subject), "create-once", character.Request{World: "NUSA_ALPHA", Name: "New Citizen", Region: "SUMBERJATI"}, f.at)
			if e != nil {
				t.Error(e)
			}
		}()
	}
	group.Wait()
	actor := f.create(t, subject, "retry-other-key", "New Citizen")
	for _, q := range []string{"SELECT count(*) FROM game.characters WHERE auth_user_id=$1", "SELECT count(*) FROM social.residencies WHERE actor_id=(SELECT actor_id FROM game.characters WHERE auth_user_id=$1)", "SELECT count(*) FROM life.profiles WHERE actor_id=(SELECT actor_id FROM game.characters WHERE auth_user_id=$1)"} {
		if f.n(t, q, subject) != 1 {
			t.Fatal("duplicate or missing identity")
		}
	}
	if f.n(t, "SELECT balance_minor FROM economy.money_accounts WHERE actor_id=$1 AND purpose='cash'", actor) != 2000 {
		t.Fatal("starter transfer duplicated")
	}
	if f.n(t, "SELECT count(*) FROM core.outbox_events WHERE event_type='character.created' AND actor_id=$1", actor) != 1 {
		t.Fatal("character event duplicated")
	}
	prev := f.a.Economy.CharacterCreated
	f.a.Economy.CharacterCreated = func(c context.Context, tx pgx.Tx, a string, n time.Time) error {
		if err := prev(c, tx, a, n); err != nil {
			return err
		}
		return errors.New("fault after residency")
	}
	second := "693c3320-d5e6-47c8-a5ab-8aef82422537"
	_, e := f.a.Character.Create(ctx, f.principal(second), "fault", character.Request{World: "NUSA_ALPHA", Name: "Rollback Citizen", Region: "SUMBERJATI"}, f.at)
	if e == nil {
		t.Fatal("fault committed")
	}
	if f.n(t, "SELECT count(*) FROM core.auth_identities WHERE id=$1", second) != 0 || f.n(t, "SELECT count(*) FROM core.actors WHERE name='Rollback Citizen'") != 0 {
		t.Fatal("partial character creation survived")
	}
	f.a.Economy.CharacterCreated = prev
	_, e = f.a.Character.Create(ctx, f.principal(second), "duplicate-name", character.Request{World: "NUSA_ALPHA", Name: "new citizen", Region: "SUMBERJATI"}, f.at)
	if !errors.Is(e, character.ErrName) {
		t.Fatal("duplicate name allowed", e)
	}
	_, e = f.a.Character.Create(ctx, f.principal(second), "bad-region", character.Request{World: "NUSA_ALPHA", Name: "Other Citizen", Region: "CENDANA"}, f.at)
	if e == nil {
		t.Fatal("district residence allowed")
	}
	_, e = f.a.Repo.Pool.Exec(ctx, "UPDATE core.actors SET kind='government' WHERE id=$1", actor)
	if e == nil {
		t.Fatal("actor kind changed")
	}
	if f.n(t, "SELECT COALESCE(sum(balance_minor),0) FROM economy.money_accounts WHERE NOT monetary_control") != 10000000 {
		t.Fatal("supply changed")
	}
}
func TestPostgresArchitectureHTTPEnvelopeAuthAndOwnership(t *testing.T) {
	f := setup(t)
	subject := "26c72d65-f0c8-48d3-9079-8ece6c0ec78b"
	actor := f.create(t, subject, "create", "HTTP Citizen")
	handler := f.a.Handler()
	call := func(method, path, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("Origin", "http://127.0.0.1:3000")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "http-work")
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	valid := f.token(t, subject)
	if r := call("GET", "/v1/auth/config", "", ""); !strings.Contains(r.Body.String(), `"realtime_enabled":false`) {
		t.Fatal("Realtime enabled without provider setup", r.Body.String())
	}
	f.a.Config.SupabaseURL = f.auth.URL
	f.a.Config.PublishableKey = "sb_publishable_integration_fixture"
	f.a.Config.BroadcastSecret = "integration-only-server-broadcast"
	if r := call("GET", "/v1/auth/config", "", ""); !strings.Contains(r.Body.String(), `"realtime_enabled":false`) {
		t.Fatal("server secret alone enabled subscriptions before policy opt-in")
	}
	f.a.Config.RealtimeEnabled = true
	if r := call("GET", "/v1/auth/config", "", ""); !strings.Contains(r.Body.String(), `"realtime_enabled":true`) || strings.Contains(r.Body.String(), f.a.Config.BroadcastSecret) {
		t.Fatal("Realtime public configuration invalid or leaked secret")
	}
	f.a.Config.BroadcastSecret = ""
	f.a.Config.RealtimeEnabled = false
	for _, path := range []string{"/v1/characters/me", "/v1/dashboard", "/v1/life", "/v1/economy"} {
		res := call("GET", path, valid, "")
		if res.Code != 200 || !strings.Contains(res.Body.String(), "\"meta\"") || res.Header().Get("X-Request-ID") == "" {
			t.Fatal(path, res.Code, res.Body.String())
		}
	}
	if r := call("GET", "/v1/characters/me", valid+"bad", ""); r.Code != 401 || !strings.Contains(r.Body.String(), "INVALID_ACCESS_TOKEN") {
		t.Fatal("forged token accepted", r.Code)
	}
	other := f.token(t, "693c3320-d5e6-47c8-a5ab-8aef82422537")
	if r := call("GET", "/v1/characters/me", other, ""); r.Code != 404 || strings.Contains(r.Body.String(), actor) {
		t.Fatal("private character leak", r.Code, r.Body.String())
	}
	if r := call("GET", "/v1/admin/operations", valid, ""); r.Code != 403 {
		t.Fatal("player became operator")
	}
	var employer string
	must(t, f.a.Repo.Pool.QueryRow(context.Background(), "SELECT actor_id::text FROM economy.businesses b JOIN core.actors a ON a.id=b.actor_id WHERE b.npc AND a.region_id=(SELECT region_id FROM core.actors WHERE id=$1) ORDER BY actor_id LIMIT 1", actor).Scan(&employer))
	r := call("POST", "/v1/economy/work", valid, `{"employer_id":"`+employer+`"}`)
	if r.Code != 200 {
		t.Fatal("Bearer work rejected", r.Code, r.Body.String())
	}
	if f.n(t, "SELECT energy FROM life.profiles WHERE actor_id=$1", actor) != 75 {
		t.Fatal("shared energy did not apply")
	}
	if f.n(t, "SELECT count(*) FROM ops.scheduled_jobs j JOIN economy.employment_contracts w ON w.id=j.aggregate_id WHERE w.employee_id=$1", actor) != 1 {
		t.Fatal("work deadline was not queued atomically")
	}
	must(t, f.a.Scheduler.Run(context.Background(), "scheduled_actions", f.at.Add(301*time.Second)))
	if f.n(t, "SELECT balance_minor FROM economy.money_accounts WHERE actor_id=$1 AND purpose='cash'", actor) != 2050 {
		t.Fatal("scheduled worker did not pay exactly one wage")
	}
}
func TestPostgresArchitectureLeasesRecoveryAndPrivateOutbox(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	owner := RandomID()
	job := &ops.Scheduler{Pool: f.a.Repo.Pool, World: f.a.World, Owner: owner, Handler: func(context.Context, string, time.Time) error { return nil }}
	must(t, job.Enqueue(ctx, "scheduled_actions", f.at))
	must(t, job.Enqueue(ctx, "scheduled_actions", f.at))
	if f.n(t, "SELECT count(*) FROM ops.scheduled_jobs") != 1 {
		t.Fatal("duplicate scheduled bucket")
	}
	_, e := f.a.Repo.Pool.Exec(ctx, "UPDATE ops.scheduled_jobs SET status='leased',lease_owner=$1,lease_expires_at=$2", RandomID(), f.at.Add(-time.Second))
	must(t, e)
	ran, e := job.Once(ctx, "scheduled_actions", f.at)
	must(t, e)
	if !ran || f.n(t, "SELECT count(*) FROM ops.scheduled_jobs WHERE status='completed'") != 1 {
		t.Fatal("expired lease was not recovered")
	}
	actor := f.create(t, "26c72d65-f0c8-48d3-9079-8ece6c0ec78b", "create", "Outbox Citizen")
	sent := []string{}
	broadcast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = append(sent, string(b))
		w.WriteHeader(202)
	}))
	defer broadcast.Close()
	f.a.Dispatcher.URL = broadcast.URL
	f.a.Dispatcher.Secret = "test-server-secret"
	must(t, f.a.Dispatcher.Run(ctx, time.Now().UTC()))
	before := len(sent)
	must(t, f.a.Dispatcher.Run(ctx, time.Now().UTC()))
	if len(sent) != before {
		t.Fatal("processed events replayed")
	}
	if before == 0 {
		t.Fatal("nothing dispatched")
	}
	for _, body := range sent {
		if strings.Contains(body, "Outbox Citizen") || strings.Contains(body, "2000") || strings.Contains(body, "test-server-secret") {
			t.Fatal("sensitive data broadcast", actor)
		}
	}
}
