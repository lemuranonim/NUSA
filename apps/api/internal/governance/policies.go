package governance

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"nusa/api/internal/world/domain"
	"time"
)

func (s *Service) EnactPolicy(ctx context.Context, actor, key, proposal string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "policy.enact", proposal, now, func(tx pgx.Tx) (any, error) {
		policy, err := s.enactPolicy(ctx, tx, actor, proposal, now)
		return map[string]string{"id": policy, "status": "scheduled"}, err
	})
}
func (s *Service) enactPolicy(ctx context.Context, tx pgx.Tx, actor, proposal string, now time.Time) (string, error) {
	var region, code, status string
	var raw []byte
	if err := tx.QueryRow(ctx, "SELECT region_id::text,template,status,parameters FROM governance.proposals WHERE world_id=$1 AND id=$2", s.World, proposal).Scan(&region, &code, &status, &raw); err != nil {
		return "", err
	}
	if err := s.check(ctx, tx, actor, region, "policy.enact", now); err != nil {
		return "", err
	}
	if status != "approved" || (code != "MARKET_FEE_ADJUSTMENT" && code != "PUBLIC_EMPLOYMENT") {
		return "", ErrState
	}
	var p Params
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", err
	}
	var tick, last int64
	if err := tx.QueryRow(ctx, "SELECT last_tick_no FROM world.worlds WHERE id=$1", s.World).Scan(&tick); err != nil {
		return "", err
	}
	effective := tick + 1
	if err := tx.QueryRow(ctx, "SELECT COALESCE(max(expires_tick),0) FROM governance.active_policies WHERE world_id=$1 AND region_id=$2 AND code=$3", s.World, region, code).Scan(&last); err != nil {
		return "", err
	}
	if last > 0 && effective < last+s.Rules.PolicyCooldown {
		return "", ErrState
	}
	policy := id(proposal + ":policy")
	if _, err := tx.Exec(ctx, "INSERT INTO governance.active_policies VALUES($1,$2,$3,$4,$5,$6,$7,$8,'scheduled',$9,$10)", policy, s.World, region, proposal, code, raw, effective, effective+p.DurationTicks, actor, s.Rules.Version); err != nil {
		return "", err
	}
	if code == "PUBLIC_EMPLOYMENT" {
		if err := s.commit(ctx, tx, policy, region, "ECONOMIC_DEVELOPMENT", "", policy, p.Jobs*p.Wage); err != nil {
			return "", err
		}
	}
	return policy, s.audit(ctx, tx, "enact:"+policy, "governance.policy.scheduled", region, actor, policy, map[string]any{"policy_key": code, "effective_tick": effective, "expires_tick": effective + p.DurationTicks}, "public", now)
}
func (s *Service) EffectiveFee(ctx context.Context, tx pgx.Tx, region string) (int64, error) {
	var bp int64
	err := tx.QueryRow(ctx, "SELECT COALESCE((SELECT (parameters->>'fee_bp')::bigint FROM governance.active_policies WHERE world_id=$1 AND region_id=$2 AND code='MARKET_FEE_ADJUSTMENT' AND status='active' ORDER BY effective_tick DESC LIMIT 1),$3)", s.World, region, s.Economy.Rules.FeeBP).Scan(&bp)
	return bp, err
}
func (s *Service) BeforeTick(ctx context.Context, tx pgx.Tx, next *domain.Snapshot) error {
	rows, err := tx.Query(ctx, "SELECT id::text,region_id::text,code FROM governance.active_policies WHERE world_id=$1 AND status='active' AND expires_tick<=$2 ORDER BY id", s.World, next.World.LastTick)
	if err != nil {
		return err
	}
	type policy struct{ id, region, code string }
	policies := []policy{}
	for rows.Next() {
		var p policy
		if err = rows.Scan(&p.id, &p.region, &p.code); err != nil {
			rows.Close()
			return err
		}
		policies = append(policies, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, p := range policies {
		if p.code == "PUBLIC_EMPLOYMENT" {
			var remaining, held int64
			var line string
			err = tx.QueryRow(ctx, "SELECT remaining_minor,line_id::text FROM governance.budget_commitments WHERE id=$1 AND status='active'", p.id).Scan(&remaining, &line)
			if err != nil && err != pgx.ErrNoRows {
				return err
			}
			if err == nil {
				if err = tx.QueryRow(ctx, "SELECT COALESCE(sum(wage_minor),0) FROM governance.public_work WHERE policy_id=$1 AND status='running'", p.id).Scan(&held); err != nil {
					return err
				}
				refund := remaining - held
				if refund > 0 {
					if err = s.Economy.RefundPublicFunds(ctx, tx, p.id, p.region, refund); err != nil {
						return err
					}
					if _, err = tx.Exec(ctx, "UPDATE governance.budget_lines SET committed_minor=committed_minor-$2 WHERE id=$1", line, refund); err != nil {
						return err
					}
					if _, err = tx.Exec(ctx, "UPDATE governance.budget_commitments SET remaining_minor=remaining_minor-$2 WHERE id=$1", p.id, refund); err != nil {
						return err
					}
				}
				if held == 0 {
					if _, err = tx.Exec(ctx, "UPDATE governance.budget_commitments SET status='settled' WHERE id=$1", p.id); err != nil {
						return err
					}
				}
			}
		}
		if _, err = tx.Exec(ctx, "UPDATE governance.active_policies SET status='expired' WHERE id=$1", p.id); err != nil {
			return err
		}
		if err = s.audit(ctx, tx, "expired:"+p.id, "governance.policy.expired", p.region, "", p.id, nil, "public", next.World.EpochAt.Add(time.Duration(next.World.LastTick*next.World.TickSeconds)*time.Second)); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, "UPDATE governance.active_policies SET status='active' WHERE world_id=$1 AND status='scheduled' AND effective_tick<=$2 AND expires_tick>$2", s.World, next.World.LastTick)
	return err
}
func (s *Service) AcceptPublicWork(ctx context.Context, actor, key, policy string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "public_work.accept", policy, now, func(tx pgx.Tx) (any, error) {
		if s.Economy.PublicWorkBusy != nil {
			busy, err := s.Economy.PublicWorkBusy(ctx, tx, actor)
			if err != nil {
				return nil, err
			}
			if busy {
				return nil, ErrIneligible
			}
		}
		var region string
		var raw []byte
		if err := tx.QueryRow(ctx, "SELECT region_id::text,parameters FROM governance.active_policies WHERE world_id=$1 AND id=$2 AND code='PUBLIC_EMPLOYMENT' AND status='active'", s.World, policy).Scan(&region, &raw); err != nil {
			return nil, err
		}
		if err := s.resident(ctx, tx, actor, region); err != nil {
			return nil, err
		}
		var p Params
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		var busy bool
		var count int64
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM governance.office_terms WHERE holder_id=$1 AND status='active' AND ends_at>$2) OR EXISTS(SELECT 1 FROM economy.employment_contracts WHERE employee_id=$1 AND status='running') OR EXISTS(SELECT 1 FROM governance.public_work WHERE actor_id=$1 AND status='running')", actor, now.UTC()).Scan(&busy); err != nil {
			return nil, err
		}
		if busy {
			return nil, ErrIneligible
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM governance.public_work WHERE policy_id=$1", policy).Scan(&count); err != nil {
			return nil, err
		}
		if count >= p.Jobs {
			return nil, ErrState
		}
		job := id(actor + ":public-work:" + key)
		if s.Economy.PersonalAction != nil {
			if err := s.Economy.PersonalAction(ctx, tx, actor, "public_work", job, now); err != nil {
				return nil, err
			}
		}
		finish := now.Add(time.Duration(s.Rules.PublicWorkSeconds) * time.Second).UTC()
		if _, err := tx.Exec(ctx, "INSERT INTO governance.public_work(id,policy_id,actor_id,wage_minor,starts_at,finish_at,status) VALUES($1,$2,$3,$4,$5,$6,'running')", job, policy, actor, p.Wage, now.UTC(), finish); err != nil {
			return nil, err
		}
		return map[string]any{"id": job, "finish_at": finish, "wage_minor": p.Wage}, s.audit(ctx, tx, "public-work:"+job, "governance.public_work.accepted", region, actor, job, map[string]int64{"wage_minor": p.Wage}, "public", now)
	})
}
func (s *Service) processPolicies(ctx context.Context, tx pgx.Tx, now time.Time) error {
	rows, err := tx.Query(ctx, "SELECT id::text,region_id::text FROM governance.proposals p WHERE world_id=$1 AND status='approved' AND template IN ('MARKET_FEE_ADJUSTMENT','PUBLIC_EMPLOYMENT') AND NOT EXISTS(SELECT 1 FROM governance.active_policies a WHERE a.proposal_id=p.id) ORDER BY id", s.World)
	if err != nil {
		return err
	}
	type item struct{ id, region string }
	items := []item{}
	for rows.Next() {
		var p item
		if err = rows.Scan(&p.id, &p.region); err != nil {
			rows.Close()
			return err
		}
		items = append(items, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, p := range items {
		a, ok, err := s.npcAuthority(ctx, tx, p.region, "policy.enact", now)
		if err != nil {
			return err
		}
		if ok {
			if err = s.attempt(ctx, tx, func(t pgx.Tx) error { _, err := s.enactPolicy(ctx, t, a.Actor, p.id, now); return err }); err != nil {
				return err
			}
		}
	}
	rows, err = tx.Query(ctx, "SELECT w.id::text,w.policy_id::text,w.actor_id::text,w.wage_minor,p.region_id::text FROM governance.public_work w JOIN governance.active_policies p ON p.id=w.policy_id WHERE p.world_id=$1 AND w.status='running' AND w.finish_at<=$2 ORDER BY w.id", s.World, now.UTC())
	if err != nil {
		return err
	}
	type work struct {
		id, policy, actor, region string
		wage                      int64
	}
	jobs := []work{}
	for rows.Next() {
		var w work
		if err = rows.Scan(&w.id, &w.policy, &w.actor, &w.wage, &w.region); err != nil {
			rows.Close()
			return err
		}
		jobs = append(jobs, w)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, w := range jobs {
		a, ok, err := s.npcAuthority(ctx, tx, w.region, "payment.execute", now)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if err = s.spend(ctx, tx, w.policy, w.region, w.actor, w.id, w.wage); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE governance.public_work SET status='completed',paid_at=$2 WHERE id=$1", w.id, now.UTC()); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE governance.budget_commitments SET status='settled' WHERE id=$1 AND remaining_minor=0", w.policy); err != nil {
			return err
		}
		if err = s.WorldRepo.ApplyPublicEffect(ctx, tx, s.World, w.region, "PUBLIC_WORK"); err != nil {
			return err
		}
		if err = s.audit(ctx, tx, "public-work-paid:"+w.id, "governance.public_work.paid", w.region, a.Actor, w.id, map[string]int64{"wage_minor": w.wage}, "public", now); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) AfterTick(ctx context.Context, tx pgx.Tx, next *domain.Snapshot) error {
	for i := range next.States {
		st := &next.States[i]
		var completed int64
		err := tx.QueryRow(ctx, "SELECT completed_projects FROM governance.performance WHERE region_id=$1", st.RegionID).Scan(&completed)
		if err == pgx.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		project := 50
		if completed > 0 {
			project = min(100, 50+int(completed)*5)
		}
		gpi := GovernancePerformance(st.Welfare, project, 100, 50)
		st.Trust = NextTrust(st.Trust, gpi, 0)
		if _, err = tx.Exec(ctx, "UPDATE governance.performance SET tick_no=$2,governance_index=$3,trust=$4 WHERE region_id=$1", st.RegionID, next.World.LastTick, gpi, st.Trust); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE governance.citizens c SET governance_record=$3 FROM governance.office_terms t JOIN governance.office_seats s ON s.id=t.seat_id JOIN governance.offices o ON o.id=s.office_id WHERE c.actor_id=t.holder_id AND o.region_id=$1 AND o.code IN ('KADES','LURAH') AND t.status='active' AND NOT t.caretaker AND t.starts_at<=$2 AND t.ends_at>$2`, st.RegionID, next.World.EpochAt.Add(time.Duration(next.World.LastTick*next.World.TickSeconds)*time.Second), gpi); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO governance.performance_history VALUES($1,$2,$3,$4)", st.RegionID, next.World.LastTick, gpi, st.Trust); err != nil {
			return err
		}
	}
	return nil
}
