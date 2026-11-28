package economy

import (
	"context"
	"encoding/json"
	"testing"
)

func TestPostgresEconomyViewBatchKeepsOwnershipAndRecoversAfterFailure(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	owner, other := player(t, f, "view-owner", 2000), player(t, f, "view-other", 2000)
	raw, err := f.s.CreateBusiness(ctx, owner, "view-farm", BusinessRequest{Name: "View Farm", Region: f.region, Recipe: "GRAIN"})
	must(t, err)
	var farm Actor
	must(t, json.Unmarshal(raw, &farm))
	for _, actor := range []string{owner, other, ""} {
		view, err := f.s.View(ctx, actor, f.region, "GRAIN")
		must(t, err)
		for _, name := range []string{"summary", "regions", "businesses", "routes", "ticks", "commodities", "prices", "public_projects", "budgets", "feed", "cpi", "orders", "trades", "inspector"} {
			if view[name] == nil || !json.Valid(view[name].(json.RawMessage)) {
				t.Fatal("missing or invalid read model", name)
			}
		}
		if actor == "" {
			for _, name := range []string{"actors", "inventory", "my_orders", "jobs", "work", "shipments", "ledger", "reports"} {
				if _, present := view[name]; present {
					t.Fatal("anonymous view gained private field", name)
				}
			}
			continue
		}
		var accounts []Actor
		must(t, json.Unmarshal(view["actors"].(json.RawMessage), &accounts))
		want := 1
		if actor == owner {
			want = 2
		}
		if len(accounts) != want {
			t.Fatal("private actor count changed", len(accounts), want)
		}
		for _, a := range accounts {
			if a.ID != actor && a.Owner != actor {
				t.Fatal("another player's wallet escaped the batch")
			}
		}
	}
	if _, err := f.s.View(ctx, owner, "not-a-uuid", "GRAIN"); err == nil {
		t.Fatal("invalid region unexpectedly succeeded")
	}
	// A failed pipelined result must be drained/rolled back, leaving the pool
	// usable for another player's complete, correctly scoped response.
	view, err := f.s.View(ctx, other, f.region, "")
	must(t, err)
	var accounts []Actor
	must(t, json.Unmarshal(view["actors"].(json.RawMessage), &accounts))
	if len(accounts) != 1 || accounts[0].ID != other {
		t.Fatal("failed batch contaminated the next request")
	}
	assertIntegrity(t, f)
}
