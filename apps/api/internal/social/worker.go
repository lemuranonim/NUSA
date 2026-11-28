package social

import (
	"context"
	"github.com/jackc/pgx/v5"
	"nusa/api/internal/world/domain"
	"time"
)

func (s *Service) Run(ctx context.Context, now time.Time) error {
	return s.Economy.WithWorldTransaction(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT c.id::text,c.event_id::text,c.quantity FROM social.contributions c JOIN social.community_events e ON e.id=c.event_id WHERE e.world_id=$1 AND c.kind='labor' AND c.status='running' AND c.finish_at<=$2 ORDER BY c.finish_at,c.id LIMIT 100", s.World, now.UTC())
		if err != nil {
			return err
		}
		type labor struct {
			id, event string
			q         int64
		}
		jobs := []labor{}
		for rows.Next() {
			var l labor
			if err = rows.Scan(&l.id, &l.event, &l.q); err != nil {
				rows.Close()
				return err
			}
			jobs = append(jobs, l)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, l := range jobs {
			if _, err = tx.Exec(ctx, "UPDATE social.contributions SET status='verified' WHERE id=$1", l.id); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "UPDATE social.community_events SET labor_verified=labor_verified+$2 WHERE id=$1", l.event, l.q); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, "UPDATE social.community_events SET status='contribution' WHERE world_id=$1 AND status='registration' AND starts_at<=$2", s.World, now.UTC()); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, "SELECT id::text FROM social.community_events WHERE world_id=$1 AND status='contribution' ORDER BY starts_at,id LIMIT 100", s.World)
		if err != nil {
			return err
		}
		ids := []string{}
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, eid := range ids {
			e, err := s.event(ctx, tx, eid)
			if err != nil {
				return err
			}
			if err = s.completeEvent(ctx, tx, e, now); err != nil {
				return err
			}
		}
		rows, err = tx.Query(ctx, "SELECT d.id::text FROM social.organization_decisions d JOIN social.organizations o ON o.id=d.organization_id WHERE o.world_id=$1 AND ((d.status='voting' AND d.closes_at<=$2) OR (d.status='approved' AND d.expires_at<=$2)) ORDER BY d.id LIMIT 100", s.World, now.UTC())
		if err != nil {
			return err
		}
		ids = []string{}
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, did := range ids {
			d, err := s.decision(ctx, tx, did)
			if err != nil {
				return err
			}
			o, err := s.organization(ctx, tx, d.Org)
			if err != nil {
				return err
			}
			if err = s.releaseDecision(ctx, tx, d, o); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "UPDATE social.organization_decisions SET status='expired' WHERE id=$1", did); err != nil {
				return err
			}
		}
		return s.ingestReputation(ctx, tx, now)
	})
}
func (s *Service) Work(ctx context.Context, report func(error)) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if err := s.Run(ctx, now); err != nil && ctx.Err() == nil {
				report(err)
			}
		}
	}
}
func (s *Service) Tick(ctx context.Context, tx pgx.Tx, next *domain.Snapshot) error {
	at := next.World.EpochAt.Add(time.Duration(next.World.LastTick*next.World.TickSeconds) * time.Second)
	for _, st := range next.States {
		var oldC, oldP, oldS, oldT int
		err := tx.QueryRow(ctx, "SELECT social_cohesion,civic_participation,community_satisfaction,local_trust FROM social.region_indicators WHERE region_id=$1", st.RegionID).Scan(&oldC, &oldP, &oldS, &oldT)
		if err == pgx.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		var complete, failed, participation int
		var trust int
		if err = tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM social.community_events WHERE region_id=$1 AND status='completed' AND completed_at<=$2),(SELECT count(*) FROM social.community_events WHERE region_id=$1 AND status='failed' AND completed_at<=$2),(SELECT count(DISTINCT c.actor_id) FROM social.contributions c JOIN social.community_events e ON e.id=c.event_id WHERE e.region_id=$1 AND e.status='completed' AND e.completed_at<=$2),COALESCE((SELECT avg(score)::integer FROM social.reputation_scores r JOIN social.residencies h ON h.actor_id=r.actor_id WHERE h.region_id=$1 AND h.ended_at IS NULL AND r.dimension='social_trust'),50)`, st.RegionID, at).Scan(&complete, &failed, &participation, &trust); err != nil {
			return err
		}
		success := 50
		if complete+failed > 0 {
			success = 100 * complete / (complete + failed)
		}
		p := Smooth(oldP, min(100, 50+participation*2))
		sat := Smooth(oldS, st.Welfare)
		local := Smooth(oldT, trust)
		cohesion := Smooth(oldC, Cohesion(local, p, sat, success))
		if _, err = tx.Exec(ctx, "UPDATE social.region_indicators SET tick_no=$2,social_cohesion=$3,civic_participation=$4,community_satisfaction=$5,local_trust=$6 WHERE region_id=$1", st.RegionID, next.World.LastTick, cohesion, p, sat, local); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO social.indicator_history VALUES($1,$2,$3,$4,$5,$6)", st.RegionID, next.World.LastTick, cohesion, p, sat, local); err != nil {
			return err
		}
	}
	return nil
}
