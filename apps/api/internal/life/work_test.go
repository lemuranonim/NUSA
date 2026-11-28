package life

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"nusa/api/internal/economy"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPostgresRepeatWorkConsumesEnergyUntilRested(t *testing.T) {
	f := setup(t)
	a, _ := f.player(t, "repeat-worker")
	var employer string
	must(t, f.r.Pool.QueryRow(ctx, "SELECT a.id::text FROM economy.actors a JOIN economy.businesses b ON b.actor_id=a.id WHERE a.region_id=$1 AND b.npc ORDER BY a.id LIMIT 1", f.region).Scan(&employer))
	for i := 0; i < 4; i++ {
		start := f.at.Add(time.Duration(i) * 5 * time.Minute)
		// Different concurrent keys must still start only one contract/cost.
		var accepted atomic.Int32
		var group sync.WaitGroup
		for attempt := 0; attempt < 12; attempt++ {
			group.Add(1)
			go func(attempt int) {
				defer group.Done()
				_, err := f.s.Economy.StartWork(ctx, a, fmt.Sprintf("work-%d-%d", i, attempt), employer, start)
				if err == nil {
					accepted.Add(1)
				} else if !errors.Is(err, economy.ErrCapacity) {
					t.Error(err)
				}
			}(attempt)
		}
		group.Wait()
		if accepted.Load() != 1 {
			t.Fatal("overlapping work", accepted.Load())
		}
		// Frequent reads retain partial resting time and never recover on shift.
		for _, offset := range []time.Duration{30 * time.Second, 61 * time.Second, 299 * time.Second} {
			must(t, f.s.Economy.Activity(ctx, a, start.Add(offset)))
		}
		if got := f.n(t, "SELECT energy FROM life.profiles WHERE actor_id=$1", a); got != int64(75-i*25) {
			t.Fatal("energy recovered during work", got)
		}
		finish := start.Add(5 * time.Minute)
		must(t, f.s.Economy.CompleteDue(ctx, finish))
		must(t, f.s.Run(ctx, finish))
		must(t, f.s.Economy.Activity(ctx, a, finish))
	}
	end := f.at.Add(20 * time.Minute)
	if _, err := f.s.Economy.StartWork(ctx, a, "exhausted", employer, end); !errors.Is(err, economy.ErrEnergy) {
		t.Fatal("work accepted without energy", err)
	}
	if f.n(t, "SELECT count(*) FROM life.activity_costs WHERE actor_id=$1", a) != 4 || f.n(t, "SELECT count(*) FROM economy.employment_contracts WHERE employee_id=$1", a) != 4 {
		t.Fatal("failed start partially committed")
	}
	if f.n(t, "SELECT balance_minor FROM economy.money_accounts WHERE actor_id=$1 AND purpose='cash'", a) != 2200 || f.n(t, "SELECT xp FROM life.profiles WHERE actor_id=$1", a) != 48 {
		t.Fatal("wages or XP")
	}
	// A rested player must be able to see enough energy to start again even
	// when no command has persisted recovery since exhaustion. Reads must not
	// consume that resting interval or move the stored recovery clock.
	for _, sample := range []struct {
		offset time.Duration
		energy int
	}{{299 * time.Second, 20}, {5 * time.Minute, 25}} {
		view, err := f.s.Dashboard(ctx, a, end.Add(sample.offset))
		must(t, err)
		var profiles []struct {
			Energy int `json:"energy"`
		}
		must(t, json.Unmarshal(view["profile"].(json.RawMessage), &profiles))
		if len(profiles) != 1 || profiles[0].Energy != sample.energy {
			t.Fatal("rested read did not unblock work at the correct time", profiles)
		}
		if f.n(t, "SELECT energy FROM life.profiles WHERE actor_id=$1", a) != 0 {
			t.Fatal("read persisted recovery")
		}
	}
	for _, offset := range []time.Duration{30 * time.Second, 59 * time.Second, time.Minute, 4*time.Minute + 59*time.Second} {
		must(t, f.s.Economy.Activity(ctx, a, end.Add(offset)))
	}
	if _, err := f.s.Economy.StartWork(ctx, a, "not-yet", employer, end.Add(299*time.Second)); !errors.Is(err, economy.ErrEnergy) {
		t.Fatal("recovered too early", err)
	}
	_, err := f.s.Economy.StartWork(ctx, a, "rested", employer, end.Add(5*time.Minute))
	must(t, err)
	if f.n(t, "SELECT energy FROM life.profiles WHERE actor_id=$1", a) != 0 {
		t.Fatal("rest/spend mismatch")
	}
	f.integrity(t)
}

func TestPostgresWorkRecoverySurvivesOfflineRestartAndFractionalRest(t *testing.T) {
	f := setup(t)
	a, _ := f.player(t, "offline-worker")
	var employer string
	must(t, f.r.Pool.QueryRow(ctx, "SELECT a.id::text FROM economy.actors a JOIN economy.businesses b ON b.actor_id=a.id WHERE a.region_id=$1 AND b.npc ORDER BY a.id LIMIT 1", f.region).Scan(&employer))
	// Twenty seconds resting before work plus forty after equals one minute.
	start := f.at.Add(20 * time.Second)
	_, err := f.s.Economy.StartWork(ctx, a, "offline-work", employer, start)
	must(t, err)
	must(t, f.s.Economy.Activity(ctx, a, start.Add(30*time.Second)))
	// Reinitialization must retain both the activation and fractional recovery.
	restarted := &Service{Economy: f.s.Economy, World: f.s.World}
	must(t, restarted.Initialize(ctx, start.Add(time.Minute)))
	finish := start.Add(5 * time.Minute)
	must(t, f.s.Economy.CompleteDue(ctx, finish.Add(40*time.Second)))
	must(t, f.s.Economy.Activity(ctx, a, finish.Add(39*time.Second)))
	if f.n(t, "SELECT energy FROM life.profiles WHERE actor_id=$1", a) != 75 {
		t.Fatal("fractional rest rounded early")
	}
	must(t, f.s.Economy.Activity(ctx, a, finish.Add(40*time.Second)))
	if f.n(t, "SELECT energy FROM life.profiles WHERE actor_id=$1", a) != 80 {
		t.Fatal("fractional rest lost across shift/restart")
	}
	// A regressing server clock never awards energy or replays elapsed time.
	must(t, f.s.Economy.Activity(ctx, a, start.Add(time.Minute)))
	if f.n(t, "SELECT energy FROM life.profiles WHERE actor_id=$1", a) != 80 {
		t.Fatal("backwards clock awarded energy")
	}
	f.integrity(t)
}

func TestPostgresWorkRecoveryUpgradePreservesLegacyShift(t *testing.T) {
	f := setup(t)
	a, _ := f.player(t, "legacy-shift")
	var employer string
	must(t, f.r.Pool.QueryRow(ctx, "SELECT a.id::text FROM economy.actors a JOIN economy.businesses b ON b.actor_id=a.id WHERE a.region_id=$1 AND b.npc ORDER BY a.id LIMIT 1", f.region).Scan(&employer))
	_, err := f.s.Economy.StartWork(ctx, a, "legacy-work", employer, f.at)
	must(t, err)
	// Model a persisted v0.5.1 state without editing its immutable rules.
	previous, _ := json.Marshal(previousRuleset())
	checksum := sha256.Sum256(previous)
	_, err = f.r.Pool.Exec(ctx, "INSERT INTO life.rulesets VALUES($1,$2,$3)", previousRuleset().Version, hex.EncodeToString(checksum[:]), previous)
	must(t, err)
	_, err = f.r.Pool.Exec(ctx, "UPDATE life.states SET ruleset_version=$2,work_recovery_from=NULL WHERE world_id=$1", f.s.World, previousRuleset().Version)
	must(t, err)
	_, err = f.r.Pool.Exec(ctx, "UPDATE life.profiles SET xp=33 WHERE actor_id=$1", a)
	must(t, err)
	must(t, f.s.Initialize(ctx, f.at.Add(time.Minute)))
	if f.n(t, "SELECT energy FROM life.profiles WHERE actor_id=$1", a) != 75 || f.n(t, "SELECT xp FROM life.profiles WHERE actor_id=$1", a) != 33 || f.n(t, "SELECT balance_minor FROM economy.money_accounts WHERE actor_id=$1 AND purpose='cash'", a) != 2000 {
		t.Fatal("upgrade reset character assets/progress")
	}
	must(t, f.s.Economy.Activity(ctx, a, f.at.Add(3*time.Minute)))
	if f.n(t, "SELECT energy FROM life.profiles WHERE actor_id=$1", a) != 90 {
		t.Fatal("legacy work recovery changed retroactively")
	}
	finish := f.at.Add(5 * time.Minute)
	must(t, f.s.Economy.CompleteDue(ctx, finish))
	_, err = f.s.Economy.StartWork(ctx, a, "new-work", employer, finish)
	must(t, err)
	must(t, f.s.Initialize(ctx, finish.Add(time.Minute)))
	must(t, f.s.Economy.Activity(ctx, a, finish.Add(5*time.Minute)))
	if f.n(t, "SELECT energy FROM life.profiles WHERE actor_id=$1", a) != 75 {
		t.Fatal("restart moved activation or new work recovered energy")
	}
	f.integrity(t)
}
