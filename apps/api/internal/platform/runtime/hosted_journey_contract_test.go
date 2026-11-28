package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Validate the operator runner's HTTP payloads/read models against the real
// domain stack and isolated PostgreSQL. JWKS and deadline advancement are local
// fixtures only; this is contract evidence, never a hosted E2E claim.
func TestPostgresArchitectureHTTPGrainJourneyContract(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	subjects := []string{"26c72d65-f0c8-48d3-9079-8ece6c0ec78b", "693c3320-d5e6-47c8-a5ab-8aef82422537", "82c898a0-1c09-4619-9a62-11cf0eddd7fb"}
	call := func(player int, method, path, key string, body any) map[string]any {
		t.Helper()
		text := ""
		if body != nil {
			raw, err := json.Marshal(body)
			must(t, err)
			text = string(raw)
		}
		response := f.request(method, path, f.token(t, subjects[player]), key, "http://127.0.0.1:3000", text, nil)
		if response.Code < 200 || response.Code >= 300 {
			t.Fatalf("%s %s returned %d: %s", method, path, response.Code, response.Body.String())
		}
		var envelope struct {
			Data json.RawMessage `json:"data"`
		}
		must(t, json.Unmarshal(response.Body.Bytes(), &envelope))
		var data map[string]any
		must(t, json.Unmarshal(envelope.Data, &data))
		return data
	}
	actors := []string{}
	for i, name := range []string{"E2E Farmer 261102", "E2E Neighbor 261102", "E2E Member 261102"} {
		v := call(i, "POST", "/v1/characters", "character", map[string]any{"world_code": "NUSA_ALPHA", "display_name": name, "residence_region_code": "SUMBERJATI"})
		actors = append(actors, v["actor_id"].(string))
		me := call(i, "GET", "/v1/characters/me", "", nil)
		if me["display_name"] != name || me["residence"].(map[string]any)["code"] != "SUMBERJATI" {
			t.Fatal("character read contract mismatch")
		}
	}
	view := call(0, "GET", "/v1/economy", "", nil)
	var region, employer string
	for _, item := range view["regions"].([]any) {
		r := item.(map[string]any)
		if r["code"] == "SUMBERJATI" {
			region = r["id"].(string)
		}
	}
	jobs := call(0, "GET", "/v1/economy/jobs", "", nil)
	for _, item := range jobs["jobs"].([]any) {
		j := item.(map[string]any)
		if j["region_id"] == region && j["available_positions"].(float64) > 0 {
			employer = j["id"].(string)
			break
		}
	}
	workBody := map[string]any{"employer_id": employer}
	work := call(0, "POST", "/v1/economy/work", "work", workBody)
	ends, err := time.Parse(time.RFC3339Nano, work["finish_at"].(string))
	must(t, err)
	must(t, f.a.HandleJob(ctx, "scheduled_actions", ends.Add(time.Second)))
	view = call(0, "GET", "/v1/economy", "", nil)
	wages := 0
	for _, item := range view["ledger"].([]any) {
		j := item.(map[string]any)
		if j["reason"] == "EMPLOYMENT_WAGE" && j["actor_id"] == actors[0] && j["amount_minor"] == float64(50) {
			wages++
		}
	}
	if wages != 1 {
		t.Fatal("runner cannot observe one wage journal")
	}
	if replay := call(0, "POST", "/v1/economy/work", "work", workBody); replay["id"] != work["id"] {
		t.Fatal("work receipt replay changed")
	}
	farm := call(0, "POST", "/v1/economy/businesses", "farm", map[string]any{"name": "E2E Farm 261102", "region_id": region, "recipe": "GRAIN"})
	production := call(0, "POST", "/v1/economy/production", "grain", map[string]any{"business_id": farm["id"], "batches": 1})
	finish, err := time.Parse(time.RFC3339Nano, production["finish_at"].(string))
	must(t, err)
	must(t, f.a.HandleJob(ctx, "scheduled_actions", finish.Add(time.Second)))
	job := call(0, "GET", "/v1/economy/production-jobs/"+production["id"].(string), "", nil)
	if job["status"] != "completed" || job["output_quantity"] != production["output_quantity"] {
		t.Fatal("production detail read contract mismatch")
	}
	order := map[string]any{"actor_id": farm["id"], "region_id": region, "commodity": "GRAIN", "side": "sell", "price_minor": 1, "quantity": production["output_quantity"], "ioc": false}
	call(0, "POST", "/v1/economy/orders", "sell", order)
	order["actor_id"], order["side"], order["ioc"] = actors[1], "buy", true
	call(1, "POST", "/v1/economy/orders", "buy", order)
	buyer := call(1, "GET", "/v1/economy", "", nil)
	grain := float64(0)
	for _, item := range buyer["inventory"].([]any) {
		v := item.(map[string]any)
		if v["commodity"] == "GRAIN" && v["bucket"] == "available" {
			grain += v["quantity"].(float64)
		}
	}
	if grain != production["output_quantity"] {
		t.Fatal("buyer did not receive actual farm output")
	}
	org := call(0, "POST", "/v1/social/organizations", "cooperative", map[string]any{"name": "E2E Cooperative 261102", "description": "Authorized hosted E2E test", "organization_type": "cooperative", "scope": "region", "capacity": 20})
	base := "/v1/social/organizations/" + org["id"].(string)
	for _, i := range []int{1, 2} {
		call(i, "POST", base+"/join", "join", map[string]any{})
		call(0, "POST", base+"/members/"+actors[i]+"/approve", fmt.Sprint("approve-", i), map[string]any{})
	}
	call(0, "POST", base+"/contributions", "contribute", map[string]any{"quantity": 100})
	organization := call(0, "GET", base, "", nil)
	if len(organization["members"].([]any)) != 3 || organization["cash_minor"] != float64(100) {
		t.Fatal("cooperative read contract mismatch")
	}
	d := call(0, "POST", base+"/decisions", "decision", map[string]any{"kind": "GOVERNANCE_PROPOSAL", "parameters": map[string]any{"template_code": "MARKET_FACILITY"}})
	did := d["id"].(string)
	for _, i := range []int{0, 1} {
		call(i, "POST", "/v1/social/decisions/"+did+"/votes", "vote", map[string]any{"approve": true})
	}
	regionView := call(0, "GET", "/v1/regions/"+region, "", nil)
	before := regionView["state"].(map[string]any)["public_services"].(float64)
	proposal := call(2, "POST", "/v1/social/decisions/"+did+"/execute", "forward", map[string]any{})
	if proposal["proposal_id"] == "" {
		t.Fatal("missing proposal receipt")
	}
	for _, seconds := range []int{33, 34, 95, 3700} {
		must(t, f.a.HandleJob(ctx, "scheduled_actions", finish.Add(time.Duration(seconds)*time.Second)))
	}
	g := call(0, "GET", "/v1/governance?region_id="+region, "", nil)
	found := false
	for _, item := range g["projects"].([]any) {
		p := item.(map[string]any)
		if p["proposal_id"] == proposal["proposal_id"] {
			found = p["status"] == "completed" && p["materials_consumed"] == true && len(p["bids"].([]any)) > 0
		}
	}
	if !found {
		t.Fatal("runner project/procurement read contract mismatch")
	}
	regionView = call(0, "GET", "/v1/regions/"+region, "", nil)
	if regionView["state"].(map[string]any)["public_services"].(float64) != before+5 {
		t.Fatal("world public service benefit missing")
	}
	call(0, "GET", "/v1/dashboard", "", nil)
	inspector := call(0, "GET", "/v1/economy/inspector", "", nil)
	for key, value := range inspector {
		if strings.HasSuffix(key, "mismatches") || key == "unbalanced_journals" {
			if value != float64(0) {
				t.Fatal("HTTP journey integrity failed", key)
			}
		}
	}
}
