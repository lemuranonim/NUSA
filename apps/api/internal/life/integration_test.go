package life

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/http/httptest"
	"net/url"
	"nusa/api/internal/economy"
	"nusa/api/internal/governance"
	"nusa/api/internal/social"
	"nusa/api/internal/world/config"
	"nusa/api/internal/world/postgres"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

var ctx = context.Background()

type fixture struct {
	s      *Service
	r      *postgres.Repository
	g      *governance.Service
	c      *social.Service
	at     time.Time
	region string
}

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func setup(t *testing.T) fixture {
	t.Helper()
	conn := os.Getenv("WORLD_TEST_DATABASE_URL")
	if conn == "" {
		t.Skip("npm run test:world:integration")
	}
	admin, e := pgxpool.New(ctx, conn)
	must(t, e)
	name := fmt.Sprintf("nusa_test_life_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{name}.Sanitize()
	_, e = admin.Exec(ctx, "CREATE DATABASE "+quoted)
	must(t, e)
	u, e := url.Parse(conn)
	must(t, e)
	u.Path = "/" + name
	r, e := postgres.Open(ctx, u.String())
	must(t, e)
	t.Cleanup(func() {
		r.Close()
		if !strings.HasPrefix(name, "nusa_test_life_") {
			panic("unsafe cleanup")
		}
		_, e := admin.Exec(ctx, "DROP DATABASE "+quoted+" WITH (FORCE)")
		if e != nil {
			t.Error(e)
		}
		admin.Close()
	})
	must(t, r.Migrate(ctx))
	seed, rules, e := config.Load()
	must(t, e)
	at := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	must(t, r.Initialize(ctx, seed, rules, at))
	w, e := r.Current(ctx, seed.Code)
	must(t, e)
	eco := &economy.Store{Pool: r.Pool, World: w.World.ID, Rules: economy.DefaultRules()}
	must(t, eco.Initialize(ctx, w))
	g := &governance.Service{Economy: eco, WorldRepo: r, World: w.World.ID, Rules: governance.DefaultRules()}
	must(t, g.Initialize(ctx, w, at))
	g.Attach()
	c := &social.Service{Economy: eco, Governance: g, WorldRepo: r, World: w.World.ID, Rules: social.DefaultRules()}
	must(t, c.Initialize(ctx, w, at))
	c.Attach()
	s := &Service{Economy: eco, World: w.World.ID}
	must(t, s.Initialize(ctx, at))
	s.Attach()
	f := fixture{s: s, r: r, g: g, c: c, at: at}
	for _, r := range w.Regions {
		if r.Code == "SUMBERJATI" {
			f.region = r.ID
		}
	}
	return f
}
func (f fixture) player(t *testing.T, name string) (string, string) {
	t.Helper()
	sum := sha256.Sum256([]byte(name))
	raw, _ := json.Marshal(map[string]string{"name": name, "region_id": f.region})
	req := httptest.NewRequest("POST", "/v1/economy/session", strings.NewReader(string(raw)))
	req.Header.Set("Origin", "http://127.0.0.1:3000")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", hex.EncodeToString(sum[:]))
	res := httptest.NewRecorder()
	economy.NewHTTP(f.s.Economy, true).ServeHTTP(res, req)
	if res.Code != 201 {
		t.Fatal(res.Code, res.Body.String())
	}
	var v map[string]string
	must(t, json.Unmarshal(res.Body.Bytes(), &v))
	a := v["id"]
	must(t, f.g.Touch(ctx, a, f.at))
	must(t, f.c.Touch(ctx, a, f.at))
	must(t, f.s.Economy.WithWorldTransaction(ctx, func(tx pgx.Tx) error { return f.s.ensure(ctx, tx, a, f.at) }))
	return a, res.Result().Cookies()[0].Value
}
func (f fixture) n(t *testing.T, q string, args ...any) int64 {
	t.Helper()
	var n int64
	must(t, f.r.Pool.QueryRow(ctx, q, args...).Scan(&n))
	return n
}
func (f fixture) integrity(t *testing.T) {
	t.Helper()
	v, e := f.s.Economy.Inspector(ctx)
	must(t, e)
	var m map[string]any
	must(t, json.Unmarshal(v, &m))
	for _, k := range []string{"unbalanced_journals", "balance_mismatches", "inventory_mismatches"} {
		if m[k].(float64) != 0 {
			t.Fatal(k, m[k])
		}
	}
	if f.n(t, "SELECT sum(balance_minor) FROM economy.money_accounts WHERE NOT monetary_control") != 10000000 {
		t.Fatal("supply changed")
	}
}
func TestPostgresLifeHarvestLearningAndMarketContinuity(t *testing.T) {
	f := setup(t)
	a, _ := f.player(t, "farmer")
	b, _ := f.player(t, "buyer")
	water := f.n(t, "SELECT quantity FROM world.region_resources WHERE region_id=$1 AND resource_code='WATER'", f.region)
	var wg sync.WaitGroup
	errs := make(chan error, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := f.s.Start(ctx, a, "same-harvest", "harvest", "", f.at); errs <- e }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		must(t, e)
	}
	if f.n(t, "SELECT count(*) FROM life.jobs") != 1 || f.n(t, "SELECT energy FROM life.profiles WHERE actor_id=$1", a) != 80 || f.n(t, "SELECT quantity FROM world.region_resources WHERE region_id=$1 AND resource_code='WATER'", f.region) != water-3 {
		t.Fatal("retry duplicated resource or energy cost")
	}
	if _, e := f.s.Start(ctx, a, "overlap", "learn", "trade", f.at); !errors.Is(e, economy.ErrCapacity) {
		t.Fatal("overlapping personal job", e)
	}
	must(t, f.s.Run(ctx, f.at.Add(181*time.Second)))
	must(t, f.s.Run(ctx, f.at.Add(182*time.Second)))
	q := f.n(t, "SELECT quantity FROM economy.inventory_balances WHERE actor_id=$1 AND commodity='GRAIN' AND bucket='available'", a)
	if q < 1 || f.n(t, "SELECT xp FROM life.profiles WHERE actor_id=$1", a) != 15 {
		t.Fatal("harvest not credited exactly once")
	}
	_, e := f.s.Economy.PlaceOrder(ctx, a, "sell-harvest", economy.OrderRequest{Actor: a, Region: f.region, Commodity: "GRAIN", Side: "sell", Price: 1, Quantity: q}, f.at.Add(182*time.Second))
	must(t, e)
	_, e = f.s.Economy.PlaceOrder(ctx, b, "buy-harvest", economy.OrderRequest{Actor: b, Region: f.region, Commodity: "GRAIN", Side: "buy", Price: 1, Quantity: q, IOC: true}, f.at.Add(182*time.Second))
	must(t, e)
	_, e = f.s.Start(ctx, a, "study", "learn", "agriculture", f.at.Add(183*time.Second))
	must(t, e)
	must(t, f.s.Run(ctx, f.at.Add(304*time.Second)))
	must(t, f.s.Run(ctx, f.at.Add(305*time.Second)))
	if f.n(t, "SELECT xp FROM life.profiles WHERE actor_id=$1", a) != 35 || f.n(t, "SELECT agriculture FROM life.profiles WHERE actor_id=$1", a) != 4 {
		t.Fatal("learning rewards")
	}
	restored := &Service{Economy: f.s.Economy, World: f.s.World}
	must(t, restored.Initialize(ctx, f.at.Add(306*time.Second)))
	v, e := restored.View(ctx, a, f.at.Add(306*time.Second))
	must(t, e)
	if len(v) == 0 {
		t.Fatal("missing restored view")
	}
	governmentView, err := f.g.View(ctx, a, f.region, f.at.Add(306*time.Second))
	must(t, err)
	var citizen []struct {
		Level int `json:"level"`
	}
	must(t, json.Unmarshal(governmentView["citizen"].(json.RawMessage), &citizen))
	if len(citizen) != 1 || citizen[0].Level != 1 {
		t.Fatal("governance did not use the same character level")
	}
	f.integrity(t)
}
func TestPostgresLifeWorkAndCommunityShareEnergyAndProgress(t *testing.T) {
	f := setup(t)
	a, _ := f.player(t, "worker")
	b, _ := f.player(t, "volunteer")
	var employer string
	must(t, f.r.Pool.QueryRow(ctx, "SELECT a.id::text FROM economy.actors a JOIN economy.businesses b ON b.actor_id=a.id WHERE a.region_id=$1 AND b.npc ORDER BY a.id LIMIT 1", f.region).Scan(&employer))
	_, e := f.s.Economy.StartWork(ctx, a, "work", employer, f.at)
	must(t, e)
	if _, e = f.s.Start(ctx, a, "blocked-learning", "learn", "trade", f.at); !errors.Is(e, economy.ErrCapacity) {
		t.Fatal("work and study overlapped", e)
	}
	must(t, f.s.Economy.CompleteDue(ctx, f.at.Add(301*time.Second)))
	must(t, f.s.Run(ctx, f.at.Add(302*time.Second)))
	must(t, f.s.Run(ctx, f.at.Add(303*time.Second)))
	if f.n(t, "SELECT xp FROM life.profiles WHERE actor_id=$1", a) != 12 {
		t.Fatal("payroll XP missing or duplicated")
	}
	start := f.at.Add(400 * time.Second)
	raw, e := f.c.CreateEvent(ctx, a, "meeting", social.EventRequest{Title: "Shared activity", Template: "COMMUNITY_MEETING", Starts: start.Format(time.RFC3339), Capacity: 5}, f.at.Add(350*time.Second))
	must(t, e)
	var v map[string]any
	must(t, json.Unmarshal(raw, &v))
	eid := v["id"].(string)
	for _, p := range []string{a, b} {
		_, e = f.c.Register(ctx, p, "register", eid, f.at.Add(351*time.Second))
		must(t, e)
	}
	must(t, f.c.Run(ctx, start))
	for _, p := range []string{a, b} {
		_, e = f.c.Contribute(ctx, p, "labor", eid, social.ContributionRequest{Kind: "labor"}, start.Add(time.Second))
		must(t, e)
	}
	if _, e = f.s.Economy.StartWork(ctx, b, "overlap", employer, start.Add(time.Second)); !errors.Is(e, economy.ErrCapacity) {
		t.Fatal("community work and employment overlapped", e)
	}
	must(t, f.c.Run(ctx, start.Add(122*time.Second)))
	must(t, f.s.Run(ctx, start.Add(123*time.Second)))
	must(t, f.s.Run(ctx, start.Add(124*time.Second)))
	if f.n(t, "SELECT xp FROM life.profiles WHERE actor_id=$1", a) != 22 || f.n(t, "SELECT xp FROM life.profiles WHERE actor_id=$1", b) != 10 {
		t.Fatal("community XP proof")
	}
	f.integrity(t)
}
func TestPostgresLifeFailedStartAndLegacyLinkNeverDuplicateAssets(t *testing.T) {
	f := setup(t)
	a, _ := f.player(t, "canonical")
	b, _ := f.player(t, "other")
	_, e := f.r.Pool.Exec(ctx, "UPDATE life.profiles SET energy=5 WHERE actor_id=$1", a)
	must(t, e)
	_, e = f.s.Start(ctx, a, "no-energy", "learn", "trade", f.at)
	if !errors.Is(e, ErrEnergy) {
		t.Fatal(e)
	}
	if f.n(t, "SELECT count(*) FROM life.jobs") != 0 || f.n(t, "SELECT count(*) FROM life.activity_costs") != 0 {
		t.Fatal("failed action partially committed")
	}
	secret := []byte(strings.Repeat("k", 64))
	legacyID := strings.Repeat("a", 32)
	f.s.Legacy = &LegacyArchive{players: map[string]*LegacyPlayer{legacyID: {ID: legacyID, Name: "Old character", XP: 50, Skills: map[string]int{"agriculture": 4, "trade": 2, "civic": 3}}}, secret: secret, hash: strings.Repeat("b", 64)}
	payload := legacyID + "." + fmt.Sprint(f.at.Add(time.Hour).Unix())
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(payload))
	token := payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if _, e = f.s.Import(ctx, a, "bad-signature", token+"x", f.at); !errors.Is(e, economy.ErrForbidden) {
		t.Fatal("legacy identity spoofed")
	}
	_, e = f.s.Import(ctx, a, "import", token, f.at)
	must(t, e)
	_, e = f.s.Import(ctx, a, "import", token, f.at)
	must(t, e)
	if _, e = f.s.Import(ctx, b, "second-claim", token, f.at); !errors.Is(e, economy.ErrConflict) {
		t.Fatal("archive reused", e)
	}
	if f.n(t, "SELECT xp FROM life.profiles WHERE actor_id=$1", a) != 50 || f.n(t, "SELECT balance_minor FROM economy.money_accounts WHERE actor_id=$1 AND purpose='cash'", a) != 2000 {
		t.Fatal("legacy duplicated money or XP")
	}
	f.integrity(t)
}
func TestPostgresLifeHTTPUsesOneSessionAndRejectsUntrustedRewards(t *testing.T) {
	f := setup(t)
	_, token := f.player(t, "http-player")
	h := &HTTP{f.s, func() time.Time { return f.at }}
	r := httptest.NewRecorder()
	h.ServeHTTP(r, httptest.NewRequest("GET", "/v1/life", nil))
	if r.Code != 401 {
		t.Fatal(r.Code)
	}
	req := httptest.NewRequest("GET", "/v1/life", nil)
	req.AddCookie(&http.Cookie{Name: "nusa_economy", Value: token})
	r = httptest.NewRecorder()
	h.ServeHTTP(r, req)
	if r.Code != 200 || !strings.Contains(r.Body.String(), "wallet_minor") {
		t.Fatal(r.Code, r.Body.String())
	}
	for _, csrf := range []bool{false, true} {
		req = httptest.NewRequest("POST", "/v1/life/activities", strings.NewReader(`{"kind":"learn","skill":"trade","xp":999}`))
		req.AddCookie(&http.Cookie{Name: "nusa_economy", Value: token})
		req.Header.Set("Origin", "http://127.0.0.1:3000")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "untrusted")
		if csrf {
			sum := sha256.Sum256([]byte("nusa-economy-csrf:" + token))
			req.Header.Set("X-CSRF-Token", hex.EncodeToString(sum[:]))
		}
		r = httptest.NewRecorder()
		h.ServeHTTP(r, req)
		want := 403
		if csrf {
			want = 400
		}
		if r.Code != want {
			t.Fatal(r.Code, r.Body.String())
		}
	}
	f.integrity(t)
}
