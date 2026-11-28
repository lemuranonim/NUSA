package governance

import (
	"context"
	"time"
)

// Diagnostics is an in-process operator boundary. It is deliberately not a
// player HTTP endpoint: live ballot totals must not reveal early turnout.
func (s *Service) Diagnostics(ctx context.Context, now time.Time) (map[string]any, error) {
	var accepted, inactive, pending, completed, total int64
	var lag float64
	err := s.Economy.Pool.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM governance_private.ballots b JOIN governance.elections e ON e.id=b.election_id WHERE e.world_id=$1),
 (SELECT count(*) FROM governance.office_terms WHERE world_id=$1 AND status='active' AND delegated_at IS NOT NULL),
 (SELECT count(*) FROM governance.proposals WHERE world_id=$1 AND status='deliberation'),
 (SELECT count(*) FROM governance.projects WHERE world_id=$1 AND status='completed'),
 (SELECT count(*) FROM governance.projects WHERE world_id=$1),
 COALESCE((SELECT GREATEST(0,extract(epoch FROM ($2::timestamptz-min(finish_at)))) FROM governance.projects WHERE world_id=$1 AND status='construction'),0)`, s.World, now.UTC()).Scan(&accepted, &inactive, &pending, &completed, &total, &lag)
	if err != nil {
		return nil, err
	}
	rate := float64(0)
	if total > 0 {
		rate = float64(completed) / float64(total)
	}
	if last := s.LastRun.Load(); last > 0 {
		lag = max(lag, max(float64(0), float64(now.UnixMilli()-last)/1000-1))
	}
	return map[string]any{"governance_actions_denied_total": s.Denied.Load(), "election_ballots_accepted_total": accepted, "election_duplicate_attempts_total": s.DuplicateBallots.Load(), "inactive_offices_total": inactive, "unresolved_proposals_total": pending, "budget_commitment_failures_total": s.BudgetFailures.Load(), "public_project_completion_rate": rate, "governance_worker_lag_seconds": lag}, nil
}
