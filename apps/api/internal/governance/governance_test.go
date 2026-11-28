package governance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http/httptest"
	"net/url"
	"nusa/api/internal/economy"
	"nusa/api/internal/world/config"
	"nusa/api/internal/world/domain"
	"nusa/api/internal/world/postgres"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

var bg = context.Background()

type fixture struct {
	s                                                    *Service
	r                                                    *postgres.Repository
	at                                                   time.Time
	region, other, eid, seat, head, treasurer, inspector string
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
	admin, e := pgxpool.New(bg, conn)
	must(t, e)
	name := fmt.Sprintf("nusa_test_governance_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{name}.Sanitize()
	_, e = admin.Exec(bg, "CREATE DATABASE "+quoted)
	must(t, e)
	u, e := url.Parse(conn)
	must(t, e)
	u.Path = "/" + name
	r, e := postgres.Open(bg, u.String())
	must(t, e)
	t.Cleanup(func() {
		r.Close()
		if !strings.HasPrefix(name, "nusa_test_governance_") {
			panic("unsafe test cleanup")
		}
		_, e := admin.Exec(bg, "DROP DATABASE "+quoted+" WITH (FORCE)")
		if e != nil {
			t.Error(e)
		}
		admin.Close()
	})
	must(t, r.Migrate(bg))
	seed, rules, e := config.Load()
	must(t, e)
	at := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	must(t, r.Initialize(bg, seed, rules, at))
	w, e := r.Current(bg, seed.Code)
	must(t, e)
	eco := &economy.Store{Pool: r.Pool, World: w.World.ID, Rules: economy.DefaultRules()}
	must(t, eco.Initialize(bg, w))
	s := &Service{Economy: eco, WorldRepo: r, World: w.World.ID, Rules: DefaultRules()}
	must(t, s.Initialize(bg, w, at))
	s.Attach()
	f := fixture{s: s, r: r, at: at}
	for _, v := range w.Regions {
		if v.Code == "SUMBERJATI" {
			f.region = v.ID
		}
		if v.Code == "TIRTAASRI" {
			f.other = v.ID
		}
	}
	must(t, r.Pool.QueryRow(bg, `SELECT e.id::text,e.seat_id::text,t.holder_id::text FROM governance.elections e JOIN governance.office_terms t ON t.seat_id=e.seat_id AND t.status='active'`).Scan(&f.eid, &f.seat, &f.head))
	must(t, r.Pool.QueryRow(bg, `SELECT t.holder_id::text FROM governance.office_terms t JOIN governance.office_seats s ON s.id=t.seat_id JOIN governance.offices o ON o.id=s.office_id WHERE o.region_id=$1 AND o.code='TREASURER' AND t.status='active'`, f.region).Scan(&f.treasurer))
	must(t, r.Pool.QueryRow(bg, `SELECT t.holder_id::text FROM governance.office_terms t JOIN governance.office_seats s ON s.id=t.seat_id JOIN governance.offices o ON o.id=s.office_id WHERE o.code='REGENT' AND t.status='active'`).Scan(&f.inspector))
	return f
}
func (f fixture) exec(t *testing.T, q string, a ...any) {
	t.Helper()
	_, e := f.r.Pool.Exec(bg, q, a...)
	must(t, e)
}
func (f fixture) n(t *testing.T, q string, a ...any) int64 {
	t.Helper()
	var n int64
	must(t, f.r.Pool.QueryRow(bg, q, a...).Scan(&n))
	return n
}
func (f fixture) player(t *testing.T, name string) string {
	t.Helper()
	actor := id(f.s.World + ":test-player:" + name)
	f.exec(t, "INSERT INTO economy.actors(id,world_id,kind,name,region_id) VALUES($1,$2,'player',$3,$4)", actor, f.s.World, name, f.region)
	f.exec(t, "INSERT INTO economy.money_accounts(id,world_id,actor_id) VALUES($1,$2,$3)", domain.StableID("economy:"+actor+":cash"), f.s.World, actor)
	must(t, f.s.Touch(bg, actor, f.at))
	return actor
}
func (f fixture) run(t *testing.T, at time.Time) { t.Helper(); must(t, f.s.Run(bg, at)) }
func (f fixture) candidate(t *testing.T) string {
	t.Helper()
	var a string
	must(t, f.r.Pool.QueryRow(bg, "SELECT actor_id::text FROM governance.election_candidates WHERE election_id=$1 ORDER BY actor_id LIMIT 1", f.eid).Scan(&a))
	return a
}
func (f fixture) project(t *testing.T, actor, key string) string {
	t.Helper()
	raw, e := f.s.Propose(bg, actor, key, ProposalRequest{Region: f.region, Template: "MARKET_FACILITY"}, f.at)
	must(t, e)
	var v map[string]string
	must(t, json.Unmarshal(raw, &v))
	f.run(t, f.at.Add(31*time.Second))
	return id(v["id"] + ":project")
}
func (f fixture) integrity(t *testing.T) {
	t.Helper()
	checks := []string{`SELECT count(*) FROM (SELECT journal_id FROM economy.ledger_entries GROUP BY journal_id HAVING sum(amount_minor)<>0) x`, `SELECT count(*) FROM economy.money_accounts m WHERE balance_minor<>(SELECT COALESCE(sum(amount_minor),0) FROM economy.ledger_entries e WHERE e.account_id=m.id)`, `SELECT count(*) FROM governance.budget_lines WHERE spent_minor+committed_minor>authorized_minor OR committed_minor<0`, `SELECT count(*) FROM economy.inventory_balances b WHERE quantity<>(SELECT COALESCE(sum(quantity_delta),0) FROM economy.inventory_movements m WHERE m.actor_id=b.actor_id AND m.region_id=b.region_id AND m.commodity=b.commodity AND m.bucket=b.bucket)`}
	for _, q := range checks {
		if n := f.n(t, q); n != 0 {
			t.Fatalf("integrity %d: %s", n, q)
		}
	}
	if f.n(t, "SELECT sum(balance_minor) FROM economy.money_accounts WHERE NOT monetary_control") != 10000000 {
		t.Fatal("supply changed")
	}
}

func TestPostgresGovernanceBootstrapView(t *testing.T) {
	f := setup(t)
	a := f.player(t, "warga")
	v, e := f.s.View(bg, a, f.region, f.at)
	must(t, e)
	if len(v) == 0 {
		t.Fatal("empty view")
	}
	f.run(t, f.at)
	_, e = f.s.Diagnostics(bg, f.at)
	must(t, e)
	must(t, f.s.Initialize(bg, domain.Snapshot{World: domain.World{ID: f.s.World}}, f.at))
	if f.n(t, "SELECT count(*) FROM governance.office_seats") != 20 {
		t.Fatal("office seat count")
	}
	f.integrity(t)
}
func TestNPCPreferencesAndHybridRules(t *testing.T) {
	r := DefaultRules()
	cs := []Candidate{{ID: "b", Reputation: 50, Record: 50, Community: 50, Focus: "roads"}, {ID: "a", Reputation: 50, Record: 50, Community: 50, Focus: "irrigation"}}
	groups := []Cohort{{"AGRICULTURE", 1001}, {"INDUSTRY", 333}}
	a, b := NPCPreferences(42, "x", cs, groups, 40, 50), NPCPreferences(42, "x", []Candidate{cs[1], cs[0]}, groups, 40, 50)
	if hash(a) != hash(b) {
		t.Fatal("GOV-017 non deterministic")
	}
	var total int64
	for _, v := range a {
		total += v.Votes
	}
	if total != 1334 {
		t.Fatal("NPC vote conservation")
	}
	_, win, w := Tally(r, map[string]int64{"a": 1}, map[string]int64{"a": 500, "b": 500})
	if w != 200 || len(win) != 1 || win[0] != "a" {
		t.Fatal("adaptive weight")
	}
	_, tie, w := Tally(r, nil, map[string]int64{"a": 10, "b": 10})
	if len(tie) != 2 || w != 0 {
		t.Fatal("GOV-007 tie")
	}
	if NextTrust(30, 100, 0) != 35 || GovernancePerformance(50, 50, 50, 50) != 50 {
		t.Fatal("GPI bounds")
	}
}
func TestPostgresAuthorityAndSuccession(t *testing.T) {
	f := setup(t)
	a := f.player(t, "ordinary")
	pid := f.project(t, a, "p")
	_, e := f.s.AuthorizeProject(bg, a, "deny", pid, f.at.Add(32*time.Second))
	if !errors.Is(e, ErrForbidden) {
		t.Fatalf("GOV-001 %v", e)
	}
	var otherHead string
	must(t, f.r.Pool.QueryRow(bg, `SELECT t.holder_id::text FROM governance.office_terms t JOIN governance.office_seats s ON s.id=t.seat_id JOIN governance.offices o ON o.id=s.office_id WHERE o.code='KADES' AND o.region_id=$1 AND t.status='active'`, f.other).Scan(&otherHead))
	_, e = f.s.AuthorizeProject(bg, otherHead, "cross", pid, f.at.Add(32*time.Second))
	if !errors.Is(e, ErrForbidden) {
		t.Fatalf("GOV-002 %v", e)
	}
	_, e = f.s.JoinCouncil(bg, a, "join", f.region, f.at)
	must(t, e)
	must(t, f.s.Economy.WithWorldTransaction(bg, func(tx pgx.Tx) error { return f.s.check(bg, tx, a, f.region, "proposal.review", f.at) }))
	f.exec(t, "UPDATE governance.citizens SET last_active_at=$2 WHERE actor_id=$1", a, f.at.Add(-6*24*time.Hour))
	f.run(t, f.at)
	if f.n(t, "SELECT count(*) FROM governance.office_terms WHERE holder_id=$1 AND status='active' AND delegated_at IS NOT NULL", a) != 1 {
		t.Fatal("GOV-008 delegation")
	}
	must(t, f.s.Touch(bg, a, f.at))
	f.exec(t, "UPDATE governance.office_terms SET ends_at=$2 WHERE holder_id=$1 AND status='active'", a, f.at.Add(time.Second))
	e = f.s.Economy.WithWorldTransaction(bg, func(tx pgx.Tx) error { return f.s.check(bg, tx, a, f.region, "proposal.review", f.at.Add(time.Second)) })
	if !errors.Is(e, ErrForbidden) {
		t.Fatal("GOV-009 expired permission")
	}
	f.run(t, f.at.Add(2*time.Second))
	if f.n(t, "SELECT count(*) FROM governance.office_terms WHERE holder_id=$1 AND status='active'", a) != 0 {
		t.Fatal("GOV-015 succession")
	}
	f.integrity(t)
}
func TestPostgresHundredConcurrentPrivateBallots(t *testing.T) {
	f := setup(t)
	a := f.player(t, "voter")
	f.run(t, f.at.Add(601*time.Second))
	candidate := f.candidate(t)
	var wg sync.WaitGroup
	errs := make(chan error, 100)
	receipts := make(chan string, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			raw, e := f.s.Vote(bg, a, fmt.Sprintf("ballot-%d", i), f.eid, candidate, f.at.Add(602*time.Second))
			if e != nil {
				errs <- e
				return
			}
			var v map[string]any
			if e = json.Unmarshal(raw, &v); e != nil {
				errs <- e
				return
			}
			receipts <- v["receipt"].(string)
		}(i)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	close(receipts)
	same := ""
	for r := range receipts {
		if same == "" {
			same = r
		}
		if r != same {
			t.Fatal("duplicate receipt")
		}
	}
	if f.n(t, "SELECT count(*) FROM governance_private.ballots") != 1 {
		t.Fatal("GOV-003/005 duplicate ballots")
	}
	v, e := f.s.View(bg, a, f.region, f.at.Add(603*time.Second))
	must(t, e)
	raw, _ := json.Marshal(v)
	if strings.Contains(string(raw), "player_votes") || strings.Contains(string(raw), "npc_votes") {
		t.Fatal("GOV-018 early results leaked")
	}
	must(t, f.s.MoveResidence(bg, a, f.other, f.at.Add(604*time.Second)))
	if f.n(t, "SELECT count(*) FROM governance.electoral_register WHERE actor_id=$1", a) != 1 {
		t.Fatal("GOV-004 duplicate register")
	}
	must(t, f.s.Economy.WithWorldTransaction(bg, func(tx pgx.Tx) error {
		var seat string
		if err := tx.QueryRow(bg, "SELECT s.id::text FROM governance.office_seats s JOIN governance.offices o ON o.id=s.office_id WHERE o.region_id=$1 AND o.code='KADES'", f.other).Scan(&seat); err != nil {
			return err
		}
		if err := f.s.createElection(bg, tx, seat, f.other, 1, f.at.Add(10*time.Second), true); err != nil {
			return err
		}
		otherElection := id(fmt.Sprintf("%s:election:1:1", seat))
		e, err := f.s.election(bg, tx, otherElection)
		if err != nil {
			return err
		}
		if err = f.s.freeze(bg, tx, e, f.at.Add(611*time.Second)); err != nil {
			return err
		}
		var eligible bool
		if err = tx.QueryRow(bg, "SELECT EXISTS(SELECT 1 FROM governance.eligible_voters WHERE election_id=$1 AND actor_id=$2)", otherElection, a).Scan(&eligible); err != nil {
			return err
		}
		if eligible {
			t.Fatal("GOV-004 moved voter registered twice")
		}
		return nil
	}))
	late := f.player(t, "late-voter")
	_, e = f.s.Vote(bg, late, "late", f.eid, candidate, f.at.Add(612*time.Second))
	if !errors.Is(e, ErrIneligible) {
		t.Fatal("post-cutoff voter admitted", e)
	}
	f.run(t, f.at.Add(961*time.Second))
	f.run(t, f.at.Add(962*time.Second))
	if f.n(t, "SELECT count(*) FROM governance.election_certifications WHERE election_id=$1", f.eid) != 1 {
		t.Fatal("GOV-014 duplicate certification")
	}
	f.integrity(t)
}
func TestPostgresElectionCrashAndNoCandidate(t *testing.T) {
	t.Run("crash", func(t *testing.T) {
		f := setup(t)
		f.player(t, "v")
		f.run(t, f.at.Add(601*time.Second))
		injected := errors.New("injected crash")
		e := f.s.Economy.WithWorldTransaction(bg, func(tx pgx.Tx) error {
			e, err := f.s.election(bg, tx, f.eid)
			if err != nil {
				return err
			}
			if err = f.s.certify(bg, tx, e, f.at.Add(961*time.Second)); err != nil {
				return err
			}
			return injected
		})
		if !errors.Is(e, injected) {
			t.Fatal(e)
		}
		if f.n(t, "SELECT count(*) FROM governance.election_certifications") != 0 {
			t.Fatal("uncommitted certificate")
		}
		f.run(t, f.at.Add(961*time.Second))
		if f.n(t, "SELECT count(*) FROM governance.election_certifications") != 1 {
			t.Fatal("GOV-014 recovery")
		}
	})
	t.Run("empty", func(t *testing.T) {
		f := setup(t)
		f.exec(t, "DELETE FROM governance.election_candidates")
		f.run(t, f.at.Add(301*time.Second))
		f.run(t, f.at.Add(602*time.Second))
		if f.n(t, "SELECT count(*) FROM governance.office_terms WHERE seat_id=$1 AND status='active' AND caretaker", f.seat) != 1 {
			t.Fatal("GOV-006 caretaker")
		}
	})
}
func TestPostgresPolicyAndHTTPPrivacy(t *testing.T) {
	f := setup(t)
	a := f.player(t, "citizen")
	_, e := f.s.Propose(bg, a, "out-of-range", ProposalRequest{Region: f.region, Template: "MARKET_FEE_ADJUSTMENT", Parameters: Params{FeeBP: 999, DurationTicks: 8}}, f.at)
	if !errors.Is(e, ErrInvalid) {
		t.Fatal("GOV-016 fee bounds", e)
	}
	h := &HTTP{f.s, func() time.Time { return f.at }}
	for _, path := range []string{"/v1/governance", "/v1/governance/ballots", "/v1/governance/elections/" + f.eid + "/ballots"} {
		r := httptest.NewRequest("GET", path, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 401 {
			t.Fatalf("GOV-018 unauth %s %d", path, w.Code)
		}
	}
	f.integrity(t)
}
