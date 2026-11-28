package governance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"net/http/httptest"
	"nusa/api/internal/world/domain"
	"strings"
	"testing"
	"time"
)

func TestPostgresPrivateHTTPContractAndCouncilSeparation(t *testing.T) {
	f := setup(t)
	a := f.player(t, "representative")
	token := strings.Repeat("a", 64)
	sum := sha256.Sum256([]byte(token))
	f.exec(t, "INSERT INTO economy.sessions VALUES($1,$2,$3)", hex.EncodeToString(sum[:]), a, f.at.Add(24*time.Hour))
	h := &HTTP{f.s, func() time.Time { return f.at }}
	paths := map[string]int{"/v1/governance": 200, "/v1/governance/regions/" + f.region + "/offices": 200, "/v1/governance/elections/" + f.eid: 200, "/v1/governance/elections/" + f.eid + "/eligibility": 200, "/v1/governance/elections/" + f.eid + "/results": 409, "/v1/governance/elections/" + f.eid + "/ballots": 403, "/v1/governance/characters/me/offices": 200, "/v1/governance/audit-events": 200, "/v1/governance/metrics": 200}
	for p, want := range paths {
		r := httptest.NewRequest("GET", p, nil)
		r.AddCookie(&http.Cookie{Name: "nusa_economy", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%s: %d %s", p, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "voter_id") {
			t.Fatal("GOV-018 voter identity leaked")
		}
	}
	r := httptest.NewRequest("POST", "/v1/governance/proposals", strings.NewReader(`{}`))
	r.AddCookie(&http.Cookie{Name: "nusa_economy", Value: token})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("CSRF bypass", w.Code)
	}
	_, e := f.s.JoinCouncil(bg, a, "join", f.region, f.at)
	must(t, e)
	raw, e := f.s.Propose(bg, a, "own", ProposalRequest{Region: f.region, Template: "MARKET_FACILITY"}, f.at)
	must(t, e)
	var proposal map[string]string
	must(t, json.Unmarshal(raw, &proposal))
	_, e = f.s.Decide(bg, a, "self-review", proposal["id"], true, f.at)
	if e != ErrForbidden {
		t.Fatal("proposer self review", e)
	}
	f.run(t, f.at.Add(31*time.Second))
	if f.n(t, "SELECT count(*) FROM governance.deliberation_votes WHERE proposal_id=$1", proposal["id"]) != 2 {
		t.Fatal("independent quorum")
	}
	// A restricted SQL role cannot read the ballot store even when its schema is
	// explicitly made visible for this negative test. Rollback removes the role.
	tx, e := f.r.Pool.Begin(bg)
	must(t, e)
	defer tx.Rollback(bg)
	role := fmt.Sprintf("nusa_ballot_test_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{role}.Sanitize()
	_, e = tx.Exec(bg, "CREATE ROLE "+quoted+" NOLOGIN")
	must(t, e)
	_, e = tx.Exec(bg, "GRANT USAGE ON SCHEMA governance_private TO "+quoted)
	must(t, e)
	_, e = tx.Exec(bg, "SET LOCAL ROLE "+quoted)
	must(t, e)
	_, e = tx.Exec(bg, "SELECT * FROM governance_private.ballots")
	if e == nil {
		t.Fatal("GOV-018 SQL ballot access")
	}
}
func TestPostgresPublicWorkAndGovernanceTickReplay(t *testing.T) {
	f := setup(t)
	a := f.player(t, "worker")
	raw, e := f.s.Propose(bg, a, "jobs", ProposalRequest{Region: f.region, Template: "PUBLIC_EMPLOYMENT", Parameters: Params{DurationTicks: 8, Jobs: 2, Wage: 50}}, f.at)
	must(t, e)
	_ = raw
	f.run(t, f.at.Add(31*time.Second))
	var policy string
	must(t, f.r.Pool.QueryRow(bg, "SELECT id::text FROM governance.active_policies").Scan(&policy))
	world, e := f.r.Current(bg, "NUSA_ALPHA")
	must(t, e)
	world.World.LastTick = 1
	must(t, f.s.Economy.WithWorldTransaction(bg, func(tx pgx.Tx) error { return f.s.BeforeTick(bg, tx, &world) }))
	_, e = f.s.AcceptPublicWork(bg, a, "accept", policy, f.at.Add(32*time.Second))
	must(t, e)
	_, e = f.s.AcceptPublicWork(bg, a, "duplicate", policy, f.at.Add(33*time.Second))
	if e != ErrIneligible {
		t.Fatal("duplicate active work", e)
	}
	f.run(t, f.at.Add(333*time.Second))
	f.run(t, f.at.Add(334*time.Second))
	if f.n(t, "SELECT balance_minor FROM economy.money_accounts WHERE actor_id=$1 AND purpose='cash'", a) != 50 {
		t.Fatal("public payroll once")
	}
	world.World.LastTick = 9
	must(t, f.s.Economy.WithWorldTransaction(bg, func(tx pgx.Tx) error { return f.s.BeforeTick(bg, tx, &world) }))
	if f.n(t, "SELECT remaining_minor FROM governance.budget_commitments WHERE id=$1", policy) != 0 {
		t.Fatal("unclaimed job funds not returned")
	}
	f.integrity(t)
	t.Run("replay", func(t *testing.T) {
		one, two := setup(t), setup(t)
		for _, f := range []fixture{one, two} {
			f.r.TickHook = func(ctx context.Context, tx pgx.Tx, next *domain.Snapshot) error {
				if e := f.s.BeforeTick(ctx, tx, next); e != nil {
					return e
				}
				if e := f.s.Economy.Tick(ctx, tx, next); e != nil {
					return e
				}
				return f.s.AfterTick(ctx, tx, next)
			}
		}
		for tick := 1; tick <= 12; tick++ {
			for _, f := range []fixture{one, two} {
				f.run(t, f.at.Add(time.Duration(tick)*6*time.Hour))
				_, _, e := f.r.CommitNext(bg, "NUSA_ALPHA", f.at.Add(time.Duration(tick)*6*time.Hour))
				must(t, e)
			}
		}
		w1, e := one.r.Current(bg, "NUSA_ALPHA")
		must(t, e)
		w2, e := two.r.Current(bg, "NUSA_ALPHA")
		must(t, e)
		h1, e := w1.Hash()
		must(t, e)
		h2, e := w2.Hash()
		must(t, e)
		if h1 != h2 {
			t.Fatal("GOV-017 replay hash differs")
		}
		if one.n(t, "SELECT count(*) FROM governance.performance_history") != 48 {
			t.Fatal("governance tick history")
		}
		one.integrity(t)
		two.integrity(t)
	})
}
func TestPostgresRunoffAfterExactTie(t *testing.T) {
	f := setup(t)
	f.run(t, f.at.Add(601*time.Second))
	f.exec(t, "UPDATE governance.npc_vote_results SET votes=100")
	f.run(t, f.at.Add(961*time.Second))
	if f.n(t, "SELECT count(*) FROM governance.elections WHERE parent_id=$1 AND round=2", f.eid) != 1 {
		t.Fatal("GOV-007 no runoff")
	}
	if f.n(t, "SELECT count(*) FROM governance.election_certifications WHERE election_id=$1", f.eid) != 0 {
		t.Fatal("tie certified")
	}
	f.integrity(t)
}

func TestPostgresPlayerCandidacyWinsAndPreservesCommunity(t *testing.T) {
	f := setup(t)
	a := f.player(t, "candidate")
	_, err := f.s.JoinCouncil(bg, a, "council", f.region, f.at)
	must(t, err)
	_, err = f.s.Nominate(bg, a, "nominate", f.eid, Manifesto{Focus: "roads", Statement: "Connect farms to the market"}, f.at.Add(time.Second))
	must(t, err)
	// Trusted fixture supplies an earned reputation/community record. Wealth is
	// untouched and remains absent from the electoral utility function.
	f.exec(t, "UPDATE governance.citizens SET reputation=100,community=100,governance_record=100 WHERE actor_id=$1", a)
	f.run(t, f.at.Add(601*time.Second))
	_, err = f.s.Vote(bg, a, "vote", f.eid, a, f.at.Add(602*time.Second))
	must(t, err)
	f.run(t, f.at.Add(961*time.Second))
	if f.n(t, "SELECT count(*) FROM governance.office_terms WHERE holder_id=$1 AND seat_id=$2 AND status='active'", a, f.seat) != 1 {
		t.Fatal("player winner not installed")
	}
	if f.n(t, "SELECT count(*) FROM governance.office_terms WHERE holder_id=$1 AND status='active'", a) != 1 {
		t.Fatal("BPD seat not relinquished")
	}
	view, err := f.s.View(bg, a, f.region, f.at.Add(962*time.Second))
	must(t, err)
	found := false
	for _, p := range view["permissions"].([]string) {
		if p == "budget.draft" {
			found = true
		}
	}
	if !found {
		t.Fatal("elected head lacks scoped authority")
	}
	must(t, f.s.Economy.WithWorldTransaction(bg, func(tx pgx.Tx) error {
		if _, err := tx.Exec(bg, "UPDATE governance.office_terms SET status='ended' WHERE holder_id=$1 AND status='active'", a); err != nil {
			return err
		}
		if err := f.s.installTerm(bg, tx, f.seat, a, f.at.Add(963*time.Second), f.at.Add(24*time.Hour), false); err != nil {
			return err
		}
		ok, reasons, err := f.s.eligible(bg, tx, a, f.region, f.at.Add(964*time.Second), true)
		if err != nil {
			return err
		}
		if ok || !strings.Contains(strings.Join(reasons, ","), "term_limit") {
			t.Fatal("lifetime term limit")
		}
		return nil
	}))
	f.integrity(t)
}
