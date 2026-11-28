package governance

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"time"
)

func (s *Service) validateProposal(ctx context.Context, tx pgx.Tx, actor string, r ProposalRequest, now time.Time) error {
	if r.Template == "BUDGET" {
		if err := s.check(ctx, tx, actor, r.Region, "budget.draft", now); err != nil {
			return err
		}
		if r.Parameters.BudgetID == "" {
			return ErrInvalid
		}
		return nil
	}
	if err := s.resident(ctx, tx, actor, r.Region); err != nil {
		return err
	}
	p := r.Parameters
	if spec, ok := s.Rules.Project(r.Template); ok {
		_ = spec
		if p.FeeBP != 0 || p.DurationTicks != 0 || p.Jobs != 0 || p.Wage != 0 || p.BudgetID != "" {
			return ErrInvalid
		}
		if r.Template == "ROAD_UPGRADE" {
			var ok bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM economy.routes WHERE world_id=$1 AND id=$2 AND source_id=$3 AND infrastructure<100)", s.World, p.Route, r.Region).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrInvalid
			}
		} else if p.Route != "" {
			return ErrInvalid
		}
		return nil
	}
	if p.DurationTicks < s.Rules.PolicyMinTicks || p.DurationTicks > s.Rules.PolicyMaxTicks || p.Route != "" || p.BudgetID != "" {
		return ErrInvalid
	}
	switch r.Template {
	case "MARKET_FEE_ADJUSTMENT":
		if p.FeeBP < s.Rules.FeeMin || p.FeeBP > s.Rules.FeeMax || p.Jobs != 0 || p.Wage != 0 {
			return ErrInvalid
		}
	case "PUBLIC_EMPLOYMENT":
		if p.Jobs < 1 || p.Jobs > 20 || p.Wage < 30 || p.Wage > 100 || p.FeeBP != 0 {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}
func (s *Service) propose(ctx context.Context, tx pgx.Tx, actor string, r ProposalRequest, proposal string, now time.Time) (string, error) {
	if err := s.validateProposal(ctx, tx, actor, r, now); err != nil {
		return "", err
	}
	var count int64
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM governance.proposals WHERE world_id=$1 AND author_id=$2 AND created_at>$3", s.World, actor, now.Add(-24*time.Hour)).Scan(&count); err != nil {
		return "", err
	}
	if count >= 20 {
		return "", ErrState
	}
	b, _ := json.Marshal(r.Parameters)
	if _, err := tx.Exec(ctx, "INSERT INTO governance.proposals(id,world_id,region_id,author_id,template,parameters,status,created_at,closes_at) VALUES($1,$2,$3,$4,$5,$6,'deliberation',$7,$8)", proposal, s.World, r.Region, actor, r.Template, b, now.UTC(), now.Add(time.Duration(s.Rules.DeliberationSeconds)*time.Second).UTC()); err != nil {
		return "", err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO governance.deliberation_seats(proposal_id,seat_id)
 SELECT $1,s.id FROM governance.office_seats s JOIN governance.offices o ON o.id=s.office_id JOIN world.regions r ON r.id=$3
 WHERE o.world_id=$2 AND ((o.code='BPD' AND o.region_id=$3) OR (r.region_type='urban_village' AND ((o.code='LURAH' AND o.region_id=$3) OR EXISTS(SELECT 1 FROM governance.delegations d WHERE d.office_id=o.id AND d.region_id=$3 AND d.permission='proposal.review')))) ORDER BY o.code,s.seat_no`, proposal, s.World, r.Region)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 3 {
		return "", ErrInvalid
	}
	return proposal, s.audit(ctx, tx, "proposal:"+proposal, "governance.proposal.submitted", r.Region, actor, proposal, map[string]string{"template_key": r.Template}, "public", now)
}
func (s *Service) Propose(ctx context.Context, actor, key string, r ProposalRequest, now time.Time) ([]byte, error) {
	if r.Template == "BUDGET" {
		return nil, ErrForbidden
	}
	return s.command(ctx, actor, key, "proposal.create", r, now, func(tx pgx.Tx) (any, error) {
		p, err := s.propose(ctx, tx, actor, r, id(actor+":proposal:"+key), now)
		if err != nil {
			return nil, err
		}
		return map[string]string{"id": p, "status": "deliberation"}, nil
	})
}
func (s *Service) Decide(ctx context.Context, actor, key, proposal string, approve bool, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "proposal.vote", struct {
		Proposal string
		Approve  bool
	}{proposal, approve}, now, func(tx pgx.Tx) (any, error) {
		var region, status string
		var closes time.Time
		if err := tx.QueryRow(ctx, "SELECT region_id::text,status,closes_at FROM governance.proposals WHERE world_id=$1 AND id=$2", s.World, proposal).Scan(&region, &status, &closes); err != nil {
			return nil, err
		}
		if status != "deliberation" || !now.Before(closes) {
			return nil, ErrState
		}
		if err := s.check(ctx, tx, actor, region, "proposal.review", now); err != nil {
			return nil, err
		}
		var own bool
		if err := tx.QueryRow(ctx, "SELECT author_id=$2 FROM governance.proposals WHERE id=$1", proposal, actor).Scan(&own); err != nil {
			return nil, err
		}
		if own {
			return nil, ErrForbidden
		}
		var seat string
		if err := tx.QueryRow(ctx, `SELECT d.seat_id::text FROM governance.deliberation_seats d JOIN governance.office_terms t ON t.seat_id=d.seat_id WHERE d.proposal_id=$1 AND t.holder_id=$2 AND t.status='active' AND t.starts_at<=$3 AND t.ends_at>$3`, proposal, actor, now.UTC()).Scan(&seat); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO governance.deliberation_votes VALUES($1,$2,$3,$4,$5)", proposal, seat, actor, approve, now.UTC()); err != nil {
			return nil, err
		}
		return map[string]bool{"received": true}, s.audit(ctx, tx, "deliberation:"+proposal+":"+seat, "governance.deliberation.vote", region, actor, proposal, map[string]bool{"approve": approve}, "public", now)
	})
}
func (s *Service) Comment(ctx context.Context, actor, key, proposal, body string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "proposal.comment", struct{ Proposal, Body string }{proposal, body}, now, func(tx pgx.Tx) (any, error) {
		if !validText(body, 1000) {
			return nil, ErrInvalid
		}
		var region string
		if err := tx.QueryRow(ctx, "SELECT region_id::text FROM governance.proposals WHERE world_id=$1 AND id=$2", s.World, proposal).Scan(&region); err != nil {
			return nil, err
		}
		if err := s.resident(ctx, tx, actor, region); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO governance.proposal_comments VALUES($1,$2,$3,$4,$5)", id(actor+":comment:"+key), proposal, actor, body, now.UTC()); err != nil {
			return nil, err
		}
		return map[string]bool{"received": true}, nil
	})
}
func (s *Service) npcDecision(ctx context.Context, tx pgx.Tx, region, template string) (bool, error) {
	var infrastructure, services int
	if err := tx.QueryRow(ctx, "SELECT infrastructure,public_services FROM world.region_states WHERE region_id=$1", region).Scan(&infrastructure, &services); err != nil {
		return false, err
	}
	switch template {
	case "ROAD_UPGRADE":
		return infrastructure < 95, nil
	case "IRRIGATION":
		var water, cap int64
		if err := tx.QueryRow(ctx, "SELECT quantity,max_quantity FROM world.region_resources WHERE region_id=$1 AND resource_code='WATER'", region).Scan(&water, &cap); err != nil {
			return false, err
		}
		return water*100 < cap*95, nil
	case "MARKET_FACILITY":
		return services < 95, nil
	default:
		return true, nil
	}
}
func (s *Service) processProposals(ctx context.Context, tx pgx.Tx, now time.Time) error {
	rows, err := tx.Query(ctx, "SELECT id::text,region_id::text,template,parameters FROM governance.proposals WHERE world_id=$1 AND status='deliberation' AND closes_at<=$2 ORDER BY created_at,id", s.World, now.UTC())
	if err != nil {
		return err
	}
	type proposal struct {
		id, region, template string
		params               []byte
	}
	items := []proposal{}
	for rows.Next() {
		var p proposal
		if err = rows.Scan(&p.id, &p.region, &p.template, &p.params); err != nil {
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
		authorities, err := s.authorities(ctx, tx, p.region, "proposal.review", now)
		if err != nil {
			return err
		}
		decision, err := s.npcDecision(ctx, tx, p.region, p.template)
		if err != nil {
			return err
		}
		for _, a := range authorities {
			if a.Kind != "official" {
				continue
			}
			if _, err = tx.Exec(ctx, "INSERT INTO governance.deliberation_votes(proposal_id,seat_id,actor_id,approve,cast_at) SELECT $1,$2,$3,$4,$5 WHERE EXISTS(SELECT 1 FROM governance.deliberation_seats WHERE proposal_id=$1 AND seat_id=$2) AND NOT EXISTS(SELECT 1 FROM governance.proposals WHERE id=$1 AND author_id=$3) ON CONFLICT DO NOTHING", p.id, a.Seat, a.Actor, decision, now.UTC()); err != nil {
				return err
			}
		}
		var total, yes int64
		if err = tx.QueryRow(ctx, "SELECT count(*),count(*) FILTER(WHERE approve) FROM governance.deliberation_votes WHERE proposal_id=$1", p.id).Scan(&total, &yes); err != nil {
			return err
		}
		if total < 2 || yes*2 == total {
			if _, err = tx.Exec(ctx, "UPDATE governance.proposals SET reason_key='governance.deliberation.no_quorum_or_tie',closes_at=$2 WHERE id=$1", p.id, now.Add(time.Duration(s.Rules.DeliberationSeconds)*time.Second)); err != nil {
				return err
			}
			continue
		}
		approved := yes*2 > total
		reason := "governance.deliberation.majority"
		var params Params
		if err = json.Unmarshal(p.params, &params); err != nil {
			return err
		}
		if approved && p.template == "BUDGET" {
			err = s.approveBudget(ctx, tx, params.BudgetID, p.region, now)
			if errors.Is(err, ErrFunds) || errors.Is(err, ErrState) {
				approved = false
				reason = "governance.budget.stale_or_unfunded"
			} else if err != nil {
				return err
			}
		}
		status := "rejected"
		if approved {
			status = "approved"
		}
		if _, err = tx.Exec(ctx, "UPDATE governance.proposals SET status=$2,decided_at=$3,reason_key=$4 WHERE id=$1", p.id, status, now.UTC(), reason); err != nil {
			return err
		}
		if approved {
			if spec, ok := s.Rules.Project(p.template); ok {
				if _, err = tx.Exec(ctx, "INSERT INTO governance.projects(id,world_id,region_id,proposal_id,template,route_id,status,ceiling_minor,labor_units,wage_minor) VALUES($1,$2,$3,$4,$5,NULLIF($6,'')::uuid,'approved',$7,$8,$9)", id(p.id+":project"), s.World, p.region, p.id, p.template, params.Route, spec.Ceiling, spec.Labor, spec.Wage); err != nil {
					return err
				}
				for _, r := range []struct {
					code string
					q    int64
				}{{"LUMBER", spec.Lumber}, {"TOOLS", spec.Tools}} {
					if _, err = tx.Exec(ctx, "INSERT INTO governance.project_requirements VALUES($1,$2,$3)", id(p.id+":project"), r.code, r.q); err != nil {
						return err
					}
				}
			}
		}
		if err = s.audit(ctx, tx, "decision:"+p.id, "governance.proposal."+status, p.region, "", p.id, map[string]any{"votes_yes": yes, "votes_total": total, "reason_key": reason}, "public", now); err != nil {
			return err
		}
	}
	return nil
}
