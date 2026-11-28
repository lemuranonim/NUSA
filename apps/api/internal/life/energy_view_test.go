package life

import (
	"bytes"
	"encoding/json"
	"errors"
	"nusa/api/internal/economy"
	"testing"
	"time"
)

func TestPostgresEnergyViewsShowRestWithoutWritingRecovery(t *testing.T) {
	f := setup(t)
	actor, _ := f.player(t, "energy-read-projection")
	var employer string
	must(t, f.r.Pool.QueryRow(ctx, "SELECT a.id::text FROM economy.actors a JOIN economy.businesses b ON b.actor_id=a.id WHERE a.region_id=$1 AND b.npc ORDER BY a.id LIMIT 1", f.region).Scan(&employer))
	_, err := f.s.Economy.StartWork(ctx, actor, "view-work", employer, f.at)
	must(t, err)
	snapshot := func() []byte {
		var raw []byte
		must(t, f.r.Pool.QueryRow(ctx, `SELECT to_jsonb(p) FROM life.profiles p WHERE actor_id=$1`, actor).Scan(&raw))
		return raw
	}
	before := snapshot()
	energy := func(view map[string]any) int {
		t.Helper()
		var profiles []struct {
			Energy int `json:"energy"`
		}
		must(t, json.Unmarshal(view["profile"].(json.RawMessage), &profiles))
		if len(profiles) != 1 {
			t.Fatal("missing profile")
		}
		return profiles[0].Energy
	}
	for _, tc := range []struct {
		offset time.Duration
		want   int
	}{
		{30 * time.Second, 75},
		{299 * time.Second, 75},
		{359 * time.Second, 75},
		{361 * time.Second, 80},
		{420 * time.Second, 85},
		{time.Hour, 100},
		{-time.Minute, 75},
	} {
		at := f.at.Add(tc.offset)
		full, err := f.s.View(ctx, actor, at)
		must(t, err)
		compact, err := f.s.Dashboard(ctx, actor, at)
		must(t, err)
		if got := energy(full); got != tc.want || energy(compact) != tc.want {
			t.Fatalf("at %s got %d want %d", tc.offset, got, tc.want)
		}
		for _, key := range []string{"profile", "reputation"} {
			if !bytes.Equal(full[key].(json.RawMessage), compact[key].(json.RawMessage)) {
				t.Fatal("compact/full response mismatch", key)
			}
		}
		if !bytes.Equal(before, snapshot()) {
			t.Fatal("read endpoint persisted recovery or changed profile")
		}
	}
	if _, err := f.s.Dashboard(ctx, "00000000-0000-0000-0000-000000000001", f.at); !errors.Is(err, economy.ErrForbidden) {
		t.Fatal("unknown actor accessed dashboard", err)
	}
	// The pending work interval still excludes its full duration even if the
	// worker was delayed. A normal command persists exactly the previewed rest.
	must(t, f.s.Economy.Activity(ctx, actor, f.at.Add(420*time.Second)))
	if got := f.n(t, "SELECT energy FROM life.profiles WHERE actor_id=$1", actor); got != 85 {
		t.Fatal("preview disagreed with real recovery", got)
	}
	f.integrity(t)
}
