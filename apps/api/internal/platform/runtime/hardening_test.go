package runtime

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func (f testApp) request(method, path, token, key, origin, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:30001"
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	r.Header.Set("Origin", origin)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Idempotency-Key", key)
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	f.a.Handler().ServeHTTP(w, r)
	return w
}
func (f testApp) localPlayer(t *testing.T, name, key string) (string, *http.Cookie) {
	t.Helper()
	var region string
	must(t, f.a.Repo.Pool.QueryRow(context.Background(), "SELECT id::text FROM world.regions WHERE world_id=$1 AND code='SUMBERJATI'", f.a.World).Scan(&region))
	w := f.request("POST", "/v1/economy/session", "", strings.Repeat(key, 64), "http://127.0.0.1:3000", `{"name":"`+name+`","region_id":"`+region+`"}`, nil)
	if w.Code != 201 {
		t.Fatal("local onboarding", w.Code, w.Body.String())
	}
	var value struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	must(t, json.Unmarshal(w.Body.Bytes(), &value))
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == "nusa_economy" && cookie.Value != "" {
			return value.Data.ID, cookie
		}
	}
	t.Fatal("missing local session")
	return "", nil
}
func (f testApp) assetHash(t *testing.T, actor string) string {
	t.Helper()
	var hash string
	must(t, f.a.Repo.Pool.QueryRow(context.Background(), `SELECT md5(jsonb_build_object(
 'money',(SELECT jsonb_agg(to_jsonb(m) ORDER BY id) FROM economy.money_accounts m WHERE actor_id=$1),
 'inventory',(SELECT jsonb_agg(to_jsonb(i) ORDER BY region_id,commodity,bucket) FROM economy.inventory_balances i WHERE actor_id=$1),
 'progress',(SELECT to_jsonb(p) FROM life.profiles p WHERE actor_id=$1))::text)`, actor).Scan(&hash))
	return hash
}
func TestPostgresArchitectureLocalClaimPreservesAssetsAndRevokesCookie(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	actor, cookie := f.localPlayer(t, "Legacy Citizen", "a")
	if w := f.request("GET", "/v1/life", "", "", "", "", cookie); w.Code != 200 {
		t.Fatal("local journey unavailable", w.Code)
	}
	_, err := f.a.Life.Start(ctx, actor, "prior-harvest", "harvest", "", f.at)
	must(t, err)
	must(t, f.a.Life.Run(ctx, f.at.Add(181*time.Second)))
	before := f.assetHash(t, actor)
	subject := "26c72d65-f0c8-48d3-9079-8ece6c0ec78b"
	token := f.token(t, subject)
	if w := f.request("POST", "/v1/characters/link-local", token, "link", "http://127.0.0.1:3000", "{}", nil); w.Code != 403 {
		t.Fatal("claim without local proof", w.Code)
	}
	w := f.request("POST", "/v1/characters/link-local", token, "claim-local", "http://127.0.0.1:3000", "{}", cookie)
	if w.Code != 200 {
		t.Fatal("claim failed", w.Code, w.Body.String())
	}
	if f.assetHash(t, actor) != before {
		t.Fatal("link altered money, inventory or progress")
	}
	if f.n(t, "SELECT count(*) FROM economy.sessions WHERE actor_id=$1", actor) != 0 {
		t.Fatal("local capability survived claim")
	}
	if w := f.request("GET", "/v1/life", "", "", "", "", cookie); w.Code != 401 {
		t.Fatal("revoked local session still works", w.Code)
	}
	if w := f.request("GET", "/v1/characters/me", token, "", "", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), actor) {
		t.Fatal("linked account missing its character", w.Code)
	}
	if w := f.request("POST", "/v1/characters/link-local", token, "claim-local", "http://127.0.0.1:3000", "{}", cookie); w.Code != 200 {
		t.Fatal("lost-response retry was not idempotent", w.Code)
	}
	other := f.token(t, "693c3320-d5e6-47c8-a5ab-8aef82422537")
	if w := f.request("POST", "/v1/characters/link-local", other, "steal", "http://127.0.0.1:3000", "{}", cookie); w.Code != 409 {
		t.Fatal("stale local session could steal character", w.Code)
	}
}
func TestPostgresArchitectureIdentityOriginAndClaimIsolation(t *testing.T) {
	f := setup(t)
	_, cookie := f.localPlayer(t, "Private Local", "b")
	subject := "26c72d65-f0c8-48d3-9079-8ece6c0ec78b"
	actor := f.create(t, subject, "create", "Existing Account")
	token := f.token(t, subject)
	if w := f.request("GET", "/v1/life", token+"forged", "", "", "", cookie); w.Code != 401 || !strings.Contains(w.Body.String(), "INVALID_ACCESS_TOKEN") {
		t.Fatal("invalid Bearer fell back to cookie", w.Code)
	}
	if w := f.request("POST", "/v1/characters/link-local", token, "bad-origin", "https://untrusted.example", "{}", cookie); w.Code != 403 {
		t.Fatal("untrusted origin accepted", w.Code)
	}
	if w := f.request("POST", "/v1/characters/link-local", token, "second-character", "http://127.0.0.1:3000", "{}", cookie); w.Code != 409 {
		t.Fatal("one account claimed a second character", w.Code, w.Body.String())
	}
	if f.n(t, "SELECT count(*) FROM game.characters WHERE auth_user_id=$1 AND actor_id=$2", subject, actor) != 1 {
		t.Fatal("failed link damaged original binding")
	}
	if w := f.request("GET", "/v1/life", "", "", "", "", cookie); w.Code != 200 {
		t.Fatal("failed claim revoked an unrelated local session", w.Code)
	}
	f.a.Config.Mode = "production"
	if w := f.request("POST", "/v1/characters/link-local", token, "prod-link", "http://127.0.0.1:3000", "{}", cookie); w.Code != 403 || !strings.Contains(w.Body.String(), "LOCAL_LINK_DISABLED") {
		t.Fatal("production local linking enabled", w.Code)
	}
	if w := f.request("POST", "/v1/economy/session", "", strings.Repeat("c", 64), "http://127.0.0.1:3000", "{}", nil); w.Code != 403 {
		t.Fatal("production local onboarding enabled", w.Code)
	}
}
