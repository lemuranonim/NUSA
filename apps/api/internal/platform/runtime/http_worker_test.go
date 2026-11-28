package runtime

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"nusa/api/internal/ops"
	"strings"
	"testing"
	"time"
)

func TestPostgresArchitectureHTTPWorkerCompletesWageExactlyOnce(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	actor := f.create(t, "26c72d65-f0c8-48d3-9079-8ece6c0ec78b", "http-worker-character", "HTTP Worker Citizen")
	var employer string
	must(t, f.a.Repo.Pool.QueryRow(ctx, `SELECT b.actor_id::text FROM economy.businesses b JOIN core.actors a ON a.id=b.actor_id WHERE b.npc AND a.region_id=(SELECT region_id FROM core.actors WHERE id=$1) ORDER BY b.actor_id LIMIT 1`, actor).Scan(&employer))
	_, err := f.a.Economy.StartWork(ctx, actor, "http-worker-wage", employer, f.at)
	must(t, err)
	due := f.at.Add(301 * time.Second)
	h := ops.NewHTTPWorker(func(work context.Context) error { return f.a.Scheduler.Run(work, "scheduled_actions", due) }, f.a.Repo.Pool.Ping, nil)
	for i := 0; i < 2; i++ {
		r := httptest.NewRequest("POST", "/run", strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal("HTTP worker failed", w.Code)
		}
		if f.n(t, "SELECT balance_minor FROM economy.money_accounts WHERE actor_id=$1 AND purpose='cash'", actor) != 2050 {
			t.Fatal("missing or duplicate wage")
		}
	}
	if f.n(t, "SELECT count(*) FROM ops.worker_leases") != 0 {
		t.Fatal("completed HTTP work retained a lease")
	}
	raw, err := f.a.Economy.Inspector(ctx)
	must(t, err)
	var audit map[string]any
	must(t, json.Unmarshal(raw, &audit))
	for _, key := range []string{"unbalanced_journals", "balance_mismatches", "inventory_mismatches"} {
		if audit[key] != float64(0) {
			t.Fatal("audit mismatch", key)
		}
	}
}
