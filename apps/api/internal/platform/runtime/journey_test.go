package runtime

import (
	"context"
	"encoding/json"
	"nusa/api/internal/economy"
	"nusa/api/internal/social"
	"testing"
	"time"
)

// Exercise real domain commands and deadline handlers against an isolated world.
// SQL is used only to observe committed state, never to grant money, stock,
// offices, memberships or project completion. Auth keys belong to the local
// JWKS test provider, not to a hosted Supabase user.
func TestPostgresArchitecturePlayerChangesWorldJourney(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	decodeID := func(raw []byte) string {
		t.Helper()
		var v map[string]string
		must(t, json.Unmarshal(raw, &v))
		return v["id"]
	}
	people := []string{}
	for i, name := range []string{"Journey Farmer", "Journey Neighbor", "Journey Member"} {
		subject := []string{"26c72d65-f0c8-48d3-9079-8ece6c0ec78b", "693c3320-d5e6-47c8-a5ab-8aef82422537", "82c898a0-1c09-4619-9a62-11cf0eddd7fb"}[i]
		response := f.request("POST", "/v1/characters", f.token(t, subject), "journey-character", "http://127.0.0.1:3000", `{"world_code":"NUSA_ALPHA","display_name":"`+name+`","residence_region_code":"SUMBERJATI"}`, nil)
		if response.Code != 201 {
			t.Fatal("character creation", response.Code, response.Body.String())
		}
		var v struct {
			Data struct {
				Actor string `json:"actor_id"`
			} `json:"data"`
		}
		must(t, json.Unmarshal(response.Body.Bytes(), &v))
		people = append(people, v.Data.Actor)
	}
	player, neighbor, member := people[0], people[1], people[2]
	var region, employer string
	must(t, f.a.Repo.Pool.QueryRow(ctx, "SELECT region_id::text FROM core.actors WHERE id=$1", player).Scan(&region))
	must(t, f.a.Repo.Pool.QueryRow(ctx, "SELECT actor_id::text FROM economy.businesses b JOIN core.actors a ON a.id=b.actor_id WHERE b.npc AND a.region_id=$1 ORDER BY actor_id LIMIT 1", region).Scan(&employer))
	_, err := f.a.Economy.StartWork(ctx, player, "journey-work", employer, f.at)
	must(t, err)
	must(t, f.a.HandleJob(ctx, "scheduled_actions", f.at.Add(301*time.Second)))
	if f.n(t, "SELECT balance_minor FROM economy.money_accounts WHERE actor_id=$1 AND purpose='cash'", player) != 2050 {
		t.Fatal("wage missing")
	}
	raw, err := f.a.Economy.CreateBusiness(ctx, player, "journey-business", economy.BusinessRequest{Name: "Journey Kitchen", Region: region, Recipe: "FOOD"})
	must(t, err)
	var business economy.Actor
	must(t, json.Unmarshal(raw, &business))
	_, err = f.a.Economy.PlaceOrder(ctx, player, "journey-input", economy.OrderRequest{Actor: business.ID, Region: region, Commodity: "GRAIN", Side: "buy", Price: 100, Quantity: 3, IOC: true}, f.at.Add(302*time.Second))
	must(t, err)
	raw, err = f.a.Economy.StartProduction(ctx, player, "journey-production", economy.ProductionRequest{Business: business.ID, Batches: 1}, f.at.Add(303*time.Second))
	must(t, err)
	var production economy.Job
	must(t, json.Unmarshal(raw, &production))
	at := production.Finish.Add(time.Second)
	must(t, f.a.HandleJob(ctx, "scheduled_actions", at))
	_, err = f.a.Economy.PlaceOrder(ctx, player, "journey-sell", economy.OrderRequest{Actor: business.ID, Region: region, Commodity: "FOOD", Side: "sell", Price: 1, Quantity: production.Output}, at)
	must(t, err)
	_, err = f.a.Economy.PlaceOrder(ctx, neighbor, "journey-buy", economy.OrderRequest{Actor: neighbor, Region: region, Commodity: "FOOD", Side: "buy", Price: 1, Quantity: production.Output, IOC: true}, at)
	must(t, err)
	if f.n(t, "SELECT COALESCE(sum(quantity),0) FROM economy.inventory_balances WHERE actor_id=$1 AND commodity='FOOD' AND bucket='available'", business.ID) != 0 {
		t.Fatal("produced goods not sold")
	}
	if f.n(t, "SELECT COALESCE(sum(quantity),0) FROM economy.inventory_balances WHERE actor_id=$1 AND commodity='FOOD' AND bucket='available'", neighbor) != production.Output {
		t.Fatal("buyer did not receive actual production")
	}
	at = at.Add(time.Second)
	raw, err = f.a.Social.CreateOrganization(ctx, player, "journey-coop", social.OrganizationRequest{Name: "Journey Cooperative", Type: "cooperative", Scope: "region", Capacity: 20}, at)
	must(t, err)
	org := decodeID(raw)
	for _, person := range []string{neighbor, member} {
		_, err = f.a.Social.Join(ctx, person, "journey-join", org, at)
		must(t, err)
		_, err = f.a.Social.Membership(ctx, player, "approve-"+person, org, person, "approve", at)
		must(t, err)
	}
	_, err = f.a.Social.Deposit(ctx, player, "journey-contribution", org, "", "", 100, at)
	must(t, err)
	raw, err = f.a.Social.Decision(ctx, player, "journey-proposal", org, social.DecisionRequest{Kind: "GOVERNANCE_PROPOSAL", Parameters: social.DecisionParams{Template: "MARKET_FACILITY"}}, at)
	must(t, err)
	decision := decodeID(raw)
	for _, person := range []string{player, neighbor} {
		_, err = f.a.Social.VoteDecision(ctx, person, "journey-vote", decision, true, at.Add(time.Second))
		must(t, err)
	}
	_, err = f.a.Social.Execute(ctx, member, "journey-forward", decision, at.Add(2*time.Second))
	must(t, err)
	var proposal, project string
	must(t, f.a.Repo.Pool.QueryRow(ctx, "SELECT id::text FROM governance.proposals WHERE source_organization_id=$1", org).Scan(&proposal))
	before := f.n(t, "SELECT public_services FROM world.region_states WHERE region_id=$1", region)
	for _, seconds := range []int{33, 34, 95, 3700} {
		must(t, f.a.HandleJob(ctx, "scheduled_actions", at.Add(time.Duration(seconds)*time.Second)))
	}
	must(t, f.a.Repo.Pool.QueryRow(ctx, "SELECT id::text FROM governance.projects WHERE proposal_id=$1 AND status='completed'", proposal).Scan(&project))
	if f.n(t, "SELECT public_services FROM world.region_states WHERE region_id=$1", region) != before+5 {
		t.Fatal("completed public project did not change world")
	}
	journals := f.n(t, "SELECT count(*) FROM economy.journals")
	must(t, f.a.HandleJob(ctx, "scheduled_actions", at.Add(3701*time.Second)))
	if f.n(t, "SELECT public_services FROM world.region_states WHERE region_id=$1", region) != before+5 || f.n(t, "SELECT count(*) FROM economy.journals") != journals {
		t.Fatal("deadline replay duplicated benefit or money")
	}
	view, err := f.a.Governance.View(ctx, player, region, at.Add(3701*time.Second))
	must(t, err)
	if view["projects"] == nil || view["audit"] == nil {
		t.Fatal("project history not visible")
	}
	raw, err = f.a.Economy.Inspector(ctx)
	must(t, err)
	var invariant map[string]any
	must(t, json.Unmarshal(raw, &invariant))
	for _, name := range []string{"unbalanced_journals", "balance_mismatches", "inventory_mismatches"} {
		if invariant[name] != float64(0) {
			t.Fatal("journey invariant", name, invariant[name])
		}
	}
	if f.n(t, "SELECT sum(balance_minor) FROM economy.money_accounts WHERE NOT monetary_control") != 10000000 {
		t.Fatal("journey changed money supply")
	}
	t.Log("character → wage → input purchase → production → trade → cooperative contribution → member mandate → lawful NPC review/procurement → completed world benefit → dashboard history; no direct SQL state edits", project)
}
