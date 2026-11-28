package social

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/url"
	"nusa/api/internal/economy"
	"nusa/api/internal/governance"
	"nusa/api/internal/world/config"
	"nusa/api/internal/world/domain"
	"nusa/api/internal/world/postgres"
	"os"
	"strings"
	"testing"
	"time"
)

var bg = context.Background()

type fixture struct {
	s             *Service
	r             *postgres.Repository
	at            time.Time
	region, other string
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func setup(t *testing.T) fixture {
	t.Helper()
	conn := os.Getenv("WORLD_TEST_DATABASE_URL")
	if conn == "" {
		t.Skip("npm run test:world:integration")
	}
	admin, err := pgxpool.New(bg, conn)
	must(t, err)
	name := fmt.Sprintf("nusa_test_social_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{name}.Sanitize()
	_, err = admin.Exec(bg, "CREATE DATABASE "+quoted)
	must(t, err)
	u, err := url.Parse(conn)
	must(t, err)
	u.Path = "/" + name
	r, err := postgres.Open(bg, u.String())
	must(t, err)
	t.Cleanup(func() {
		r.Close()
		if !strings.HasPrefix(name, "nusa_test_social_") {
			panic("unsafe cleanup")
		}
		_, err := admin.Exec(bg, "DROP DATABASE "+quoted+" WITH (FORCE)")
		if err != nil {
			t.Error(err)
		}
		admin.Close()
	})
	must(t, r.Migrate(bg))
	seed, rules, err := config.Load()
	must(t, err)
	at := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	must(t, r.Initialize(bg, seed, rules, at))
	w, err := r.Current(bg, seed.Code)
	must(t, err)
	eco := &economy.Store{Pool: r.Pool, World: w.World.ID, Rules: economy.DefaultRules()}
	must(t, eco.Initialize(bg, w))
	gov := &governance.Service{Economy: eco, WorldRepo: r, World: w.World.ID, Rules: governance.DefaultRules()}
	must(t, gov.Initialize(bg, w, at))
	gov.Attach()
	s := &Service{Economy: eco, Governance: gov, WorldRepo: r, World: w.World.ID, Rules: DefaultRules()}
	must(t, s.Initialize(bg, w, at))
	s.Attach()
	f := fixture{s: s, r: r, at: at}
	for _, r := range w.Regions {
		if r.Code == "SUMBERJATI" {
			f.region = r.ID
		}
		if r.Code == "TIRTAASRI" {
			f.other = r.ID
		}
	}
	return f
}
func (f fixture) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	_, err := f.r.Pool.Exec(bg, q, args...)
	must(t, err)
}
func (f fixture) n(t *testing.T, q string, args ...any) int64 {
	t.Helper()
	var n int64
	must(t, f.r.Pool.QueryRow(bg, q, args...).Scan(&n))
	return n
}
func value(t *testing.T, b []byte, key string) string {
	t.Helper()
	var v map[string]any
	must(t, json.Unmarshal(b, &v))
	return v[key].(string)
}
func (f fixture) player(t *testing.T, name string) string {
	t.Helper()
	actor := id(f.s.World + ":test-player:" + name)
	must(t, f.s.Economy.WithWorldTransaction(bg, func(tx pgx.Tx) error {
		if _, err := tx.Exec(bg, "INSERT INTO economy.actors(id,world_id,kind,name,region_id) VALUES($1,$2,'player',$3,$4)", actor, f.s.World, name, f.region); err != nil {
			return err
		}
		acct := domain.StableID("economy:" + actor + ":cash")
		if _, err := tx.Exec(bg, "INSERT INTO economy.money_accounts(id,world_id,actor_id) VALUES($1,$2,$3)", acct, f.s.World, actor); err != nil {
			return err
		}
		reserve := domain.StableID("economy:" + f.s.World + ":reserve")
		reserveAccount := domain.StableID("economy:" + reserve + ":cash")
		journal := id(actor + ":starter")
		if _, err := tx.Exec(bg, "INSERT INTO economy.journals(id,world_id,journal_key,reason,created_at) VALUES($1,$2,$3,'STARTER_RESERVE_TRANSFER',$4)", journal, f.s.World, "test-starter:"+actor, f.at); err != nil {
			return err
		}
		if _, err := tx.Exec(bg, "INSERT INTO economy.ledger_entries(world_id,journal_id,account_id,amount_minor) VALUES($1,$2,$3,-2000),($1,$2,$4,2000)", f.s.World, journal, reserveAccount, acct); err != nil {
			return err
		}
		return nil
	}))
	must(t, f.s.Governance.Touch(bg, actor, f.at))
	must(t, f.s.Touch(bg, actor, f.at))
	return actor
}
func (f fixture) integrity(t *testing.T) {
	t.Helper()
	for _, q := range []string{`SELECT count(*) FROM (SELECT journal_id FROM economy.ledger_entries GROUP BY journal_id HAVING sum(amount_minor)<>0) x`, `SELECT count(*) FROM economy.money_accounts m WHERE balance_minor<>(SELECT COALESCE(sum(amount_minor),0) FROM economy.ledger_entries WHERE account_id=m.id)`, `SELECT count(*) FROM economy.inventory_balances b WHERE quantity<>(SELECT COALESCE(sum(quantity_delta),0) FROM economy.inventory_movements m WHERE m.actor_id=b.actor_id AND m.region_id=b.region_id AND m.commodity=b.commodity AND m.bucket=b.bucket)`, `SELECT count(*) FROM economy.inventory_balances b WHERE bucket='reserved' AND quantity<>(SELECT COALESCE(sum(remaining),0) FROM economy.inventory_reservations r WHERE r.actor_id=b.actor_id AND r.region_id=b.region_id AND r.commodity=b.commodity)`} {
		if f.n(t, q) != 0 {
			t.Fatal("integrity", q)
		}
	}
	if f.n(t, "SELECT sum(balance_minor) FROM economy.money_accounts WHERE NOT monetary_control") != 10000000 {
		t.Fatal("money created")
	}
}
func (f fixture) org(t *testing.T, a, b, c string) string {
	t.Helper()
	raw, err := f.s.CreateOrganization(bg, a, "create-org", OrganizationRequest{Name: "Koperasi Uji", Type: "cooperative", Scope: "region", Capacity: 20}, f.at)
	must(t, err)
	org := value(t, raw, "id")
	for _, member := range []string{b, c} {
		_, err = f.s.Join(bg, member, "join-org", org, f.at)
		must(t, err)
		_, err = f.s.Membership(bg, a, "approve-"+member, org, member, "approve", f.at)
		must(t, err)
	}
	return org
}
func TestPostgresSocialBootstrapAndReadModel(t *testing.T) {
	f := setup(t)
	a := f.player(t, "warga")
	v, err := f.s.View(bg, a, f.at)
	must(t, err)
	if len(v) == 0 || f.n(t, "SELECT count(*) FROM social.neighborhoods") != 24 {
		t.Fatal("bootstrap RT/RW")
	}
	w, err := f.r.Current(bg, "NUSA_ALPHA")
	must(t, err)
	sid := id(id(f.region+":RT001") + ":feed")
	_, err = f.s.Send(bg, a, "persistent-message", sid, "Persist after service recreation", "en-US", f.at)
	must(t, err)
	before, err := f.s.Messages(bg, a, sid, 0)
	must(t, err)
	// A new connection pool and service have no access to the original process
	// state. Initialization must preserve the persisted world and social records.
	pool, err := pgxpool.NewWithConfig(bg, f.r.Pool.Config())
	must(t, err)
	defer pool.Close()
	restored := &Service{Economy: &economy.Store{Pool: pool, World: f.s.World, Rules: economy.DefaultRules()}, World: f.s.World, Rules: DefaultRules()}
	must(t, restored.Initialize(bg, w, f.at))
	after, err := restored.Messages(bg, a, sid, 0)
	must(t, err)
	if !bytes.Equal(before, after) {
		t.Fatal("service recreation lost persisted messages")
	}
	_, err = restored.View(bg, a, f.at)
	must(t, err)
	f.integrity(t)
}
func TestSocialIndicatorSmoothing(t *testing.T) {
	if Smooth(50, 100) != 55 || Smooth(50, 0) != 45 || Cohesion(50, 50, 50, 50) != 50 {
		t.Fatal("social indicator math")
	}
}
