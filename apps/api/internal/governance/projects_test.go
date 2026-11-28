package governance

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"sync"
	"testing"
	"time"
)

func TestPostgresProcurementReceiptPaymentAndVerifiedEffect(t *testing.T) {
	f := setup(t)
	a := f.player(t, "proposer")
	pid := f.project(t, a, "market")
	f.run(t, f.at.Add(32*time.Second))
	if f.n(t, "SELECT count(*) FROM governance.procurement_bids WHERE project_id=$1 AND status='reserved'", pid) != 2 {
		t.Fatal("NPC goods not reserved")
	}
	f.run(t, f.at.Add(92*time.Second))
	if f.n(t, "SELECT count(*) FROM governance.projects WHERE id=$1 AND status='construction' AND materials_consumed", pid) != 1 {
		t.Fatal("no construction")
	}
	var c string
	must(t, f.r.Pool.QueryRow(bg, "SELECT id::text FROM governance.public_contracts WHERE project_id=$1 ORDER BY id LIMIT 1", pid).Scan(&c))
	journals := f.n(t, "SELECT count(*) FROM economy.journals")
	_, e := f.s.PayContract(bg, f.treasurer, "payment-retry", c, f.at.Add(93*time.Second))
	must(t, e)
	if f.n(t, "SELECT count(*) FROM economy.journals") != journals {
		t.Fatal("GOV-011 duplicate payment")
	}
	before := f.n(t, "SELECT public_services FROM world.region_states WHERE region_id=$1", f.region)
	_, e = f.s.CompleteProject(bg, f.treasurer, "premature", pid, f.at.Add(100*time.Second))
	if !errors.Is(e, ErrState) {
		t.Fatal("GOV-012 premature effect", e)
	}
	f.run(t, f.at.Add(3693*time.Second))
	if f.n(t, "SELECT public_services FROM world.region_states WHERE region_id=$1", f.region) != before+5 {
		t.Fatal("verified effect missing")
	}
	_, e = f.s.CompleteProject(bg, f.treasurer, "retry-complete", pid, f.at.Add(3694*time.Second))
	must(t, e)
	if f.n(t, "SELECT public_services FROM world.region_states WHERE region_id=$1", f.region) != before+5 {
		t.Fatal("duplicate effect")
	}
	if f.n(t, "SELECT sum(committed_minor) FROM governance.budget_lines") != 0 {
		t.Fatal("unused funds not released")
	}
	f.integrity(t)
}

func TestPostgresMissingMaterialsNeverCreateWorldBenefit(t *testing.T) {
	f := setup(t)
	a := f.player(t, "proposer")
	pid := f.project(t, a, "missing")
	before := f.n(t, "SELECT public_services FROM world.region_states WHERE region_id=$1", f.region)
	f.run(t, f.at.Add(4000*time.Second))
	if f.n(t, "SELECT public_services FROM world.region_states WHERE region_id=$1", f.region) != before {
		t.Fatal("GOV-012 unfunded materials produced effect")
	}
	if f.n(t, "SELECT count(*) FROM governance.projects WHERE id=$1 AND status='procurement'", pid) != 1 {
		t.Fatal("missing material project advanced")
	}
	f.integrity(t)
}
func TestPostgresConcurrentBudgetAndOwnershipConflict(t *testing.T) {
	f := setup(t)
	a := f.player(t, "owner")
	p1, p2 := f.project(t, a, "one"), f.project(t, a, "two") // NPC authorizes these; restore approved state in a rolled back worker-free fixture below.
	f.integrity(t)
	_ = p1
	_ = p2
	f.exec(t, "UPDATE governance.budget_lines SET authorized_minor=spent_minor+committed_minor WHERE category='INFRASTRUCTURE'")
	// Two additional approved projects compete for one remaining 40k allocation.
	raw, e := f.s.Propose(bg, a, "three", ProposalRequest{Region: f.region, Template: "MARKET_FACILITY"}, f.at.Add(33*time.Second))
	must(t, e)
	var m map[string]string
	must(t, json.Unmarshal(raw, &m))
	p3 := id(m["id"] + ":project")
	raw, e = f.s.Propose(bg, a, "four", ProposalRequest{Region: f.region, Template: "MARKET_FACILITY"}, f.at.Add(33*time.Second))
	must(t, e)
	must(t, json.Unmarshal(raw, &m))
	p4 := id(m["id"] + ":project")
	must(t, f.s.Economy.WithWorldTransaction(bg, func(tx pgx.Tx) error { return f.s.processProposals(bg, tx, f.at.Add(64*time.Second)) }))
	f.exec(t, `UPDATE governance.budget_lines l SET authorized_minor=authorized_minor+40000 FROM governance.budgets b JOIN governance.fiscal_periods fp ON fp.id=b.fiscal_id WHERE l.budget_id=b.id AND b.status='approved' AND fp.region_id=$1 AND l.category='INFRASTRUCTURE'`, f.region)
	var wg sync.WaitGroup
	out := make(chan error, 2)
	for i, p := range []string{p3, p4} {
		wg.Add(1)
		go func(i int, p string) {
			defer wg.Done()
			_, e := f.s.AuthorizeProject(bg, f.head, fmt.Sprintf("authorize-%d", i), p, f.at.Add(65*time.Second))
			out <- e
		}(i, p)
	}
	wg.Wait()
	close(out)
	ok, denied := 0, 0
	for e := range out {
		if e == nil {
			ok++
		} else if errors.Is(e, ErrFunds) {
			denied++
		} else {
			t.Fatal(e)
		}
	}
	if ok != 1 || denied != 1 {
		t.Fatalf("GOV-010 %d %d", ok, denied)
	}
	// A proposer cannot sell through a company, including after transferring it.
	var business string
	must(t, f.r.Pool.QueryRow(bg, `SELECT a.id::text FROM economy.actors a JOIN economy.businesses b ON b.actor_id=a.id WHERE a.region_id=$1 AND b.recipe='LUMBER' LIMIT 1`, f.region).Scan(&business))
	f.exec(t, "UPDATE economy.actors SET owner_id=$2 WHERE id=$1", business, a)
	var activeProject string
	must(t, f.r.Pool.QueryRow(bg, "SELECT id::text FROM governance.projects WHERE id IN ($1,$2) AND status='procurement'", p3, p4).Scan(&activeProject))
	_, e = f.s.Bid(bg, a, "own-business", activeProject, BidRequest{business, "LUMBER", 1}, f.at.Add(66*time.Second))
	if !errors.Is(e, ErrForbidden) {
		t.Fatal("GOV-013 own business", e)
	}
	b := f.player(t, "transferee")
	f.exec(t, "UPDATE economy.actors SET owner_id=$2 WHERE id=$1", business, b)
	_, e = f.s.Bid(bg, b, "historical-owner", activeProject, BidRequest{business, "LUMBER", 1}, time.Now().UTC())
	if !errors.Is(e, ErrState) {
		t.Fatal("closed tender expected", e)
	}
	must(t, f.s.Economy.WithWorldTransaction(bg, func(tx pgx.Tx) error {
		p, e := f.s.project(bg, tx, activeProject)
		if e != nil {
			return e
		}
		bad, e := f.s.conflict(bg, tx, business, p, "", time.Now().UTC())
		if e != nil {
			return e
		}
		if !bad {
			t.Fatal("ownership history bypass")
		}
		return nil
	}))
	f.integrity(t)
}
func TestPostgresBudgetRevisionAndFuturePolicy(t *testing.T) {
	f := setup(t)
	a := f.player(t, "proposer")
	f.project(t, a, "committed")
	cash := f.n(t, "SELECT sum(balance_minor) FROM economy.money_accounts WHERE NOT monetary_control")
	lines := map[string]int64{"INFRASTRUCTURE": 80000, "ECONOMIC_DEVELOPMENT": 60000, "PUBLIC_SERVICES": 36000, "ADMINISTRATION": 12000, "EMERGENCY": 12000}
	raw, e := f.s.DraftBudget(bg, f.head, "draft", BudgetRequest{f.region, lines}, f.at.Add(32*time.Second))
	must(t, e)
	var v map[string]any
	must(t, json.Unmarshal(raw, &v))
	budget := v["id"].(string)
	_, e = f.s.SubmitBudget(bg, f.head, "submit", budget, f.at.Add(33*time.Second))
	must(t, e)
	f.run(t, f.at.Add(64*time.Second))
	if f.n(t, "SELECT count(*) FROM governance.budgets WHERE id=$1 AND status='approved'", budget) != 1 {
		t.Fatal("budget not approved")
	}
	if f.n(t, "SELECT sum(balance_minor) FROM economy.money_accounts WHERE NOT monetary_control") != cash {
		t.Fatal("budget minted money")
	}
	if f.n(t, "SELECT count(*) FROM governance.budget_commitments c JOIN governance.budget_lines l ON l.id=c.line_id WHERE l.budget_id=$1", budget) != 1 {
		t.Fatal("commitment not carried forward")
	}
	raw, e = f.s.Propose(bg, a, "fee", ProposalRequest{Region: f.region, Template: "MARKET_FEE_ADJUSTMENT", Parameters: Params{FeeBP: 75, DurationTicks: 8}}, f.at.Add(65*time.Second))
	must(t, e)
	f.run(t, f.at.Add(96*time.Second))
	must(t, f.s.Economy.WithWorldTransaction(bg, func(tx pgx.Tx) error {
		fee, e := f.s.EffectiveFee(bg, tx, f.region)
		if fee != 100 {
			t.Fatal("retroactive fee")
		}
		return e
	}))
	w, e := f.r.Current(bg, "NUSA_ALPHA")
	must(t, e)
	w.World.LastTick = 1
	must(t, f.s.Economy.WithWorldTransaction(bg, func(tx pgx.Tx) error {
		if e := f.s.BeforeTick(bg, tx, &w); e != nil {
			return e
		}
		fee, e := f.s.EffectiveFee(bg, tx, f.region)
		if fee != 75 {
			t.Fatal("policy missing")
		}
		return e
	}))
	w.World.LastTick = 9
	must(t, f.s.Economy.WithWorldTransaction(bg, func(tx pgx.Tx) error {
		if e := f.s.BeforeTick(bg, tx, &w); e != nil {
			return e
		}
		fee, e := f.s.EffectiveFee(bg, tx, f.region)
		if fee != 100 {
			t.Fatal("fee expiry")
		}
		return e
	}))
	f.integrity(t)
}
