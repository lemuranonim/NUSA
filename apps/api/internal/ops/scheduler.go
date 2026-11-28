package ops

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"nusa/api/internal/platform/security"
	"nusa/api/internal/world/domain"
	"time"
)

type Scheduler struct {
	Pool         *pgxpool.Pool
	World, Owner string
	Handler      func(context.Context, string, time.Time) error
}

var Kinds = []string{"world_tick", "scheduled_actions", "outbox"}

func ValidKind(kind string) bool {
	for _, k := range Kinds {
		if kind == k {
			return true
		}
	}
	return false
}
func (s *Scheduler) Enqueue(ctx context.Context, kind string, at time.Time) error {
	if !ValidKind(kind) {
		return errors.New("invalid_worker_kind")
	}
	key := at.UTC().Truncate(time.Minute).Format(time.RFC3339)
	_, err := s.Pool.Exec(ctx, `INSERT INTO ops.scheduled_jobs(id,world_id,job_type,aggregate_id,due_at,idempotency_key) VALUES($1,$2,$3,$2,$4,$5) ON CONFLICT DO NOTHING`, domain.StableID("ops:"+s.World+":"+kind+":"+key), s.World, kind, at.UTC(), key)
	return err
}
func (s *Scheduler) Once(ctx context.Context, kind string, at time.Time) (bool, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if !ValidKind(kind) {
		return false, errors.New("invalid_worker_kind")
	}
	// One handler group per world, with expiring ownership for crashed workers.
	var owner string
	err = tx.QueryRow(ctx, `INSERT INTO ops.worker_leases VALUES($1,$2,$3,$4,$5) ON CONFLICT(world_id,worker_type) DO UPDATE SET owner_id=EXCLUDED.owner_id,expires_at=EXCLUDED.expires_at,heartbeat_at=EXCLUDED.heartbeat_at WHERE ops.worker_leases.expires_at<=$5 RETURNING owner_id::text`, s.World, kind, s.Owner, at.Add(2*time.Minute), at).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var id string
	err = tx.QueryRow(ctx, `SELECT id::text FROM ops.scheduled_jobs WHERE world_id=$1 AND job_type=$2 AND due_at<=$3 AND (status IN ('pending','retryable_failed') OR (status='leased' AND lease_expires_at<=$3)) ORDER BY due_at,id FOR UPDATE SKIP LOCKED LIMIT 1`, s.World, kind, at).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err = tx.Exec(ctx, "UPDATE ops.scheduled_jobs SET status='leased',lease_owner=$2,lease_expires_at=$3,attempt_count=attempt_count+1 WHERE id=$1", id, s.Owner, at.Add(2*time.Minute)); err != nil {
		return false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	workCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	workErr := s.Handler(security.WithTrace(workCtx, id), kind, at)
	// A cancelled process may leave the lease behind; the next worker reclaims
	// it after expiry and re-checks the authoritative domain completion proofs.
	finish, err := s.Pool.Begin(ctx)
	if err != nil {
		return true, err
	}
	defer finish.Rollback(ctx)
	if workErr == nil {
		_, err = finish.Exec(ctx, "UPDATE ops.scheduled_jobs SET status='completed',completed_at=$3,lease_owner=NULL,lease_expires_at=NULL,last_error_code=NULL WHERE id=$1 AND lease_owner=$2 AND status='leased'", id, s.Owner, at)
	} else {
		_, err = finish.Exec(ctx, "UPDATE ops.scheduled_jobs SET status=CASE WHEN attempt_count>=5 THEN 'terminal_failed' ELSE 'retryable_failed' END,due_at=$3,lease_owner=NULL,lease_expires_at=NULL,last_error_code='handler_failed' WHERE id=$1 AND lease_owner=$2 AND status='leased'", id, s.Owner, at.Add(time.Minute))
	}
	if err != nil {
		return true, err
	}
	if _, err = finish.Exec(ctx, "DELETE FROM ops.worker_leases WHERE world_id=$1 AND worker_type=$2 AND owner_id=$3", s.World, kind, s.Owner); err != nil {
		return true, err
	}
	if err = finish.Commit(ctx); err != nil {
		return true, err
	}
	return true, workErr
}
func (s *Scheduler) Run(ctx context.Context, kind string, at time.Time) error {
	kinds := Kinds
	if kind != "all" {
		kinds = []string{kind}
	}
	for _, k := range kinds {
		if err := s.Enqueue(ctx, k, at); err != nil {
			return err
		}
		for i := 0; i < 4; i++ {
			ran, err := s.Once(ctx, k, at)
			if err != nil {
				return err
			}
			if !ran {
				break
			}
		}
	}
	return nil
}
