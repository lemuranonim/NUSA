package social

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

func (s *Service) reward(ctx context.Context, tx pgx.Tx, actor, dimension, source, ref, partner string, delta int, now time.Time) error {
	var verified bool
	var occurred time.Time
	switch source {
	case "community_event":
		if !(dimension == "civic_contribution" && delta == 2) && !(dimension == "social_trust" && delta == 1) {
			return ErrForbidden
		}
		err := tx.QueryRow(ctx, `SELECT e.status='completed' AND ($5='civic_contribution' OR e.organization_id IS NOT NULL) AND EXISTS(SELECT 1 FROM social.contributions c WHERE c.event_id=e.id AND c.actor_id=$2 AND c.status IN ('confirmed','verified')),COALESCE(e.completed_at,$3) FROM social.community_events e WHERE e.world_id=$1 AND e.id=$4`, s.World, actor, now.UTC(), ref, dimension).Scan(&verified, &occurred)
		if err != nil {
			return err
		}
	case "employment":
		if dimension != "economic_reliability" || delta != 1 {
			return ErrForbidden
		}
		err := tx.QueryRow(ctx, `SELECT e.status='completed' AND e.employee_id=$2 AND EXISTS(SELECT 1 FROM economy.journals j WHERE j.world_id=$1 AND j.journal_key='work-wage:'||e.id::text AND j.reason='EMPLOYMENT_WAGE'),COALESCE(e.completed_at,$3) FROM economy.employment_contracts e WHERE e.world_id=$1 AND e.id=$4`, s.World, actor, now.UTC(), ref).Scan(&verified, &occurred)
		if err != nil {
			return err
		}
	case "public_work":
		if dimension != "civic_contribution" || delta != 2 {
			return ErrForbidden
		}
		err := tx.QueryRow(ctx, `SELECT w.status='completed' AND w.actor_id=$2 AND w.paid_at IS NOT NULL,COALESCE(w.paid_at,$3) FROM governance.public_work w JOIN governance.active_policies p ON p.id=w.policy_id WHERE p.world_id=$1 AND w.id=$4`, s.World, actor, now.UTC(), ref).Scan(&verified, &occurred)
		if err != nil {
			return err
		}
	case "public_project":
		if dimension != "civic_contribution" || delta != 3 {
			return ErrForbidden
		}
		err := tx.QueryRow(ctx, `SELECT p.status='completed' AND p.verified_by IS NOT NULL AND q.author_id=$2,COALESCE(p.completed_at,$3) FROM governance.projects p JOIN governance.proposals q ON q.id=p.proposal_id WHERE p.world_id=$1 AND p.id=$4`, s.World, actor, now.UTC(), ref).Scan(&verified, &occurred)
		if err != nil {
			return err
		}
	default:
		return ErrForbidden
	}
	if !verified {
		return ErrForbidden
	}
	if err := s.player(ctx, tx, actor); err != nil {
		return err
	}
	var exists bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM social.reputation_events WHERE actor_id=$1 AND dimension=$2 AND source_type=$3 AND source_id=$4)", actor, dimension, source, ref).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	day := occurred.UTC().Truncate(24 * time.Hour)
	var daily, paired int
	if err := tx.QueryRow(ctx, `SELECT (SELECT COALESCE(sum(GREATEST(applied_delta,0)),0) FROM social.reputation_events WHERE actor_id=$1 AND created_at>=$2 AND created_at<$3),(SELECT COALESCE(sum(GREATEST(applied_delta,0)),0) FROM social.reputation_events WHERE actor_id=$1 AND partner_id=NULLIF($4,'')::uuid AND created_at>=$5 AND created_at<=$6 AND dimension=$7)`, actor, day, day.Add(24*time.Hour), partner, occurred.Add(-7*24*time.Hour), occurred.UTC(), dimension).Scan(&daily, &paired); err != nil {
		return err
	}
	applied := min(delta, max(0, s.Rules.DailyReputationCap-daily))
	if partner != "" && partner != actor {
		applied = min(applied, max(0, s.Rules.PairWeeklyCap-paired))
	}
	reason := "social.reputation.verified_source"
	if applied < delta {
		reason = "social.reputation.capped"
	}
	if _, err := tx.Exec(ctx, "INSERT INTO social.reputation_events VALUES($1,$2,$3,$4,$5,$6,NULLIF($7,'')::uuid,$8,$9,'verified',$10,$11)", id(actor+":"+dimension+":"+source+":"+ref), s.World, actor, dimension, source, ref, partner, delta, applied, reason, occurred.UTC()); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "UPDATE social.reputation_scores SET score=LEAST(100,GREATEST(0,score+$3)) WHERE actor_id=$1 AND dimension=$2", actor, dimension, applied)
	return err
}
func (s *Service) CandidateScores(ctx context.Context, tx pgx.Tx, actor string) (int64, int64, error) {
	var reputation, civic int64
	err := tx.QueryRow(ctx, "SELECT COALESCE(avg(score) FILTER(WHERE dimension IN ('social_trust','economic_reliability')),50)::bigint,COALESCE(max(score) FILTER(WHERE dimension='civic_contribution'),50)::bigint FROM social.reputation_scores WHERE actor_id=$1", actor).Scan(&reputation, &civic)
	return reputation, civic, err
}
func (s *Service) GovernmentConflict(ctx context.Context, tx pgx.Tx, business, proposal, extra string, now time.Time) (bool, error) {
	var conflict bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM governance.proposals p JOIN social.organization_memberships m ON m.organization_id=p.source_organization_id JOIN economy.actors a ON a.world_id=p.world_id AND a.id=$3 WHERE p.world_id=$1 AND p.id=$2 AND m.member_actor_id=a.owner_id AND (m.status='active' OR m.ended_at>=$4))`, s.World, proposal, business, now.Add(-30*24*time.Hour)).Scan(&conflict)
	return conflict, err
}
func (s *Service) ingestReputation(ctx context.Context, tx pgx.Tx, now time.Time) error {
	// Replay completed sources in event-time order so a startup backlog observes
	// the same daily and partner caps as an online worker.
	rows, err := tx.Query(ctx, `SELECT source_id,actor_id,partner_id,source_type,dimension,delta FROM (
 SELECT e.id::text source_id,e.employee_id::text actor_id,COALESCE(a.owner_id::text,e.employer_id::text) partner_id,'employment' source_type,'economic_reliability' dimension,1 delta,e.completed_at occurred_at FROM economy.employment_contracts e JOIN economy.actors a ON a.id=e.employer_id JOIN social.profiles p ON p.actor_id=e.employee_id WHERE e.world_id=$1 AND e.status='completed' AND EXISTS(SELECT 1 FROM governance.citizens g WHERE g.actor_id=e.employee_id AND NOT g.suspended) AND NOT EXISTS(SELECT 1 FROM social.reputation_events r WHERE r.actor_id=e.employee_id AND r.source_id=e.id AND r.source_type='employment')
 UNION ALL SELECT w.id::text,w.actor_id::text,'','public_work','civic_contribution',2,w.paid_at FROM governance.public_work w JOIN governance.active_policies p ON p.id=w.policy_id JOIN social.profiles c ON c.actor_id=w.actor_id WHERE p.world_id=$1 AND w.status='completed' AND EXISTS(SELECT 1 FROM governance.citizens g WHERE g.actor_id=w.actor_id AND NOT g.suspended) AND NOT EXISTS(SELECT 1 FROM social.reputation_events r WHERE r.actor_id=w.actor_id AND r.source_id=w.id AND r.source_type='public_work')
 UNION ALL SELECT p.id::text,q.author_id::text,'','public_project','civic_contribution',3,p.completed_at FROM governance.projects p JOIN governance.proposals q ON q.id=p.proposal_id JOIN social.profiles c ON c.actor_id=q.author_id WHERE p.world_id=$1 AND p.status='completed' AND EXISTS(SELECT 1 FROM governance.citizens g WHERE g.actor_id=q.author_id AND NOT g.suspended) AND NOT EXISTS(SELECT 1 FROM social.reputation_events r WHERE r.actor_id=q.author_id AND r.source_id=p.id AND r.source_type='public_project')
 ) sources ORDER BY occurred_at,source_id LIMIT 100`, s.World)
	if err != nil {
		return err
	}
	type item struct {
		id, actor, partner, source, dim string
		delta                           int
	}
	items := []item{}
	for rows.Next() {
		var i item
		if err = rows.Scan(&i.id, &i.actor, &i.partner, &i.source, &i.dim, &i.delta); err != nil {
			rows.Close()
			return err
		}
		items = append(items, i)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, i := range items {
		if err = s.reward(ctx, tx, i.actor, i.dim, i.source, i.id, i.partner, i.delta, now); err != nil {
			return err
		}
	}
	return nil
}
