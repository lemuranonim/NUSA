package ops

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

type JobCount struct {
	Kind   string `json:"job_type"`
	Status string `json:"status"`
	Count  int64  `json:"count"`
}
type Status struct {
	CheckedAt           time.Time  `json:"checked_at"`
	Jobs                []JobCount `json:"jobs"`
	OutboxPending       int64      `json:"outbox_pending"`
	OldestOutboxSeconds int64      `json:"oldest_outbox_seconds"`
	DueJobs             int64      `json:"due_jobs"`
	OldestDueSeconds    int64      `json:"oldest_due_seconds"`
	ExpiredLeases       int64      `json:"expired_job_leases"`
	TerminalJobs        int64      `json:"terminal_failed_jobs"`
	PoolAcquired        int32      `json:"pool_acquired"`
	Alerts              []string   `json:"alerts"`
}

// This contains operational counts and ages only, never player or message data.
// The caller must enforce the separate operations.read grant before calling it.
func ReadStatus(ctx context.Context, pool *pgxpool.Pool, world string, at time.Time) (Status, error) {
	s := Status{CheckedAt: at.UTC(), Jobs: []JobCount{}, Alerts: []string{}, PoolAcquired: pool.Stat().AcquiredConns()}
	rows, err := pool.Query(ctx, "SELECT job_type,status,count(*) FROM ops.scheduled_jobs WHERE world_id=$1 GROUP BY job_type,status ORDER BY job_type,status", world)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var j JobCount
		if err = rows.Scan(&j.Kind, &j.Status, &j.Count); err != nil {
			rows.Close()
			return s, err
		}
		s.Jobs = append(s.Jobs, j)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return s, err
	}
	err = pool.QueryRow(ctx, `SELECT
 count(*) FILTER(WHERE due_at<=$2 AND status IN ('pending','retryable_failed','leased')),
 COALESCE(GREATEST(0,floor(extract(epoch FROM ($2-min(due_at) FILTER(WHERE due_at<=$2 AND status IN ('pending','retryable_failed','leased'))))))::bigint,0),
 count(*) FILTER(WHERE status='leased' AND lease_expires_at<=$2),
 count(*) FILTER(WHERE status='terminal_failed')
 FROM ops.scheduled_jobs WHERE world_id=$1`, world, at.UTC()).Scan(&s.DueJobs, &s.OldestDueSeconds, &s.ExpiredLeases, &s.TerminalJobs)
	if err != nil {
		return s, err
	}
	err = pool.QueryRow(ctx, `SELECT count(*),COALESCE(GREATEST(0,floor(extract(epoch FROM ($2-min(occurred_at)))))::bigint,0) FROM core.outbox_events WHERE world_id=$1 AND published_at IS NULL`, world, at.UTC()).Scan(&s.OutboxPending, &s.OldestOutboxSeconds)
	if err != nil {
		return s, err
	}
	if s.OldestDueSeconds > 90 {
		s.Alerts = append(s.Alerts, "scheduled_action_lag")
	}
	if s.OldestOutboxSeconds > 90 {
		s.Alerts = append(s.Alerts, "outbox_lag")
	}
	if s.ExpiredLeases > 0 {
		s.Alerts = append(s.Alerts, "expired_job_leases")
	}
	if s.TerminalJobs > 0 {
		s.Alerts = append(s.Alerts, "terminal_jobs")
	}
	return s, nil
}
