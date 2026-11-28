package runtime

import (
	"context"
	"encoding/json"
	"nusa/api/internal/ops"
	"strings"
	"testing"
	"time"
)

func TestPostgresArchitectureOperationsAlertsAndRevokedGrant(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	subject := "26c72d65-f0c8-48d3-9079-8ece6c0ec78b"
	f.create(t, subject, "create", "Operations Citizen")
	token := f.token(t, subject)
	if w := f.request("GET", "/v1/admin/operations", token, "", "", "", nil); w.Code != 403 {
		t.Fatal("operator privilege inferred from character")
	}
	// Provision and revoke only the test operator, inside this disposable DB.
	_, err := f.a.Repo.Pool.Exec(ctx, "INSERT INTO core.operator_grants VALUES($1,$2,'operations.read')", subject, f.a.World)
	must(t, err)
	must(t, f.a.Scheduler.Enqueue(ctx, "scheduled_actions", f.at.Add(-3*time.Minute)))
	_, err = f.a.Repo.Pool.Exec(ctx, "UPDATE ops.scheduled_jobs SET status='leased',lease_owner=$2,lease_expires_at=$3 WHERE world_id=$1", f.a.World, RandomID(), f.at.Add(-time.Minute))
	must(t, err)
	must(t, f.a.Scheduler.Enqueue(ctx, "outbox", f.at.Add(-2*time.Minute)))
	_, err = f.a.Repo.Pool.Exec(ctx, "UPDATE ops.scheduled_jobs SET status='terminal_failed',attempt_count=5 WHERE job_type='outbox' AND world_id=$1", f.a.World)
	must(t, err)
	w := f.request("GET", "/v1/admin/operations", token, "", "", "", nil)
	if w.Code != 200 {
		t.Fatal("operations status", w.Code, w.Body.String())
	}
	var v struct {
		Data ops.Status `json:"data"`
	}
	must(t, json.Unmarshal(w.Body.Bytes(), &v))
	if v.Data.ExpiredLeases != 1 || v.Data.TerminalJobs != 1 || v.Data.OldestDueSeconds < 180 || len(v.Data.Alerts) < 3 {
		t.Fatal("missing worker alerts", v.Data)
	}
	if strings.Contains(w.Body.String(), "Operations Citizen") || strings.Contains(w.Body.String(), token) {
		t.Fatal("private player details in metrics")
	}
	_, err = f.a.Repo.Pool.Exec(ctx, "DELETE FROM core.operator_grants WHERE auth_user_id=$1", subject)
	must(t, err)
	if w := f.request("GET", "/v1/admin/operations", token, "", "", "", nil); w.Code != 403 || strings.Contains(w.Body.String(), "oldest_due_seconds") {
		t.Fatal("revoked grant still reads operations", w.Code)
	}
}
