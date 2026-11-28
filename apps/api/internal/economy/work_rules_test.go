package economy

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPostgresWorkRulesUpgradePreservesContractsAndAssets(t *testing.T) {
	f := setupRules(t, dailyWorkRules())
	ctx := context.Background()
	a := player(t, f, "existing-worker", 2000)
	employer := npc(f.s.World, f.region, "GRAIN")
	_, err := f.s.StartWork(ctx, a, "before-upgrade", employer, f.epoch)
	must(t, err)
	snapshot, err := f.repo.Current(ctx, f.seed.Code)
	must(t, err)
	before := scalar(t, f, "SELECT count(*) FROM economy.journals")
	old := f.s
	next := &Store{Pool: f.s.Pool, World: f.s.World, Rules: DefaultRules()}
	must(t, next.Initialize(ctx, snapshot))
	must(t, next.Initialize(ctx, snapshot))
	f.s = next
	if scalar(t, f, "SELECT count(*) FROM economy.journals") != before || scalar(t, f, "SELECT count(*) FROM economy.employment_contracts WHERE status='running'") != 1 {
		t.Fatal("activation changed money or running contracts")
	}
	if scalar(t, f, "SELECT count(*) FROM economy.outbox_events WHERE event_type='RULESET_ACTIVATED'") != 1 {
		t.Fatal("activation was not recorded exactly once")
	}
	if _, err = next.StartWork(ctx, a, "while-running", employer, f.epoch.Add(time.Second)); !errors.Is(err, ErrCapacity) {
		t.Fatal("active contract overlap", err)
	}
	finish := f.epoch.Add(300 * time.Second)
	must(t, next.CompleteDue(ctx, finish))
	if _, err = old.StartWork(ctx, a, "old-still-restricted", employer, finish); !errors.Is(err, ErrCapacity) {
		t.Fatal("old immutable rule lost its cooldown", err)
	}
	_, err = next.StartWork(ctx, a, "repeat", employer, finish)
	must(t, err)
	if err = old.Initialize(ctx, snapshot); !errors.Is(err, ErrConflict) {
		t.Fatal("rules downgrade allowed", err)
	}
	var saved Rules
	must(t, next.Pool.QueryRow(ctx, "SELECT config FROM economy.rulesets WHERE version=$1", dailyWorkRules().Version).Scan(&saved))
	if hash(saved) != hash(dailyWorkRules()) {
		t.Fatal("old rules changed")
	}
	assertIntegrity(t, f)
}
