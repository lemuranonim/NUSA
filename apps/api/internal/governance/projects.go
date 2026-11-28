package governance

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"nusa/api/internal/economy"
	"time"
)

type project struct {
	ID, Region, Proposal, Template, Route, Status, Authorizer string
	Ceiling, Labor, Wage                                      int64
	Procurement, Finish                                       *time.Time
	Consumed                                                  bool
	Verified                                                  string
}

func (s *Service) project(ctx context.Context, tx pgx.Tx, p string) (project, error) {
	var v project
	err := tx.QueryRow(ctx, "SELECT id::text,region_id::text,proposal_id::text,template,COALESCE(route_id::text,''),status,COALESCE(authorizer_id::text,''),ceiling_minor,labor_units,wage_minor,procurement_closes_at,finish_at,materials_consumed,COALESCE(verified_by::text,'') FROM governance.projects WHERE world_id=$1 AND id=$2", s.World, p).Scan(&v.ID, &v.Region, &v.Proposal, &v.Template, &v.Route, &v.Status, &v.Authorizer, &v.Ceiling, &v.Labor, &v.Wage, &v.Procurement, &v.Finish, &v.Consumed, &v.Verified)
	return v, err
}
func (s *Service) AuthorizeProject(ctx context.Context, actor, key, p string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "project.authorize", p, now, func(tx pgx.Tx) (any, error) {
		err := s.authorizeProject(ctx, tx, actor, p, now)
		return map[string]string{"id": p, "status": "procurement"}, err
	})
}
func (s *Service) authorizeProject(ctx context.Context, tx pgx.Tx, actor, pid string, now time.Time) error {
	p, err := s.project(ctx, tx, pid)
	if err != nil {
		return err
	}
	if err = s.check(ctx, tx, actor, p.Region, "project.authorize", now); err != nil {
		return err
	}
	if p.Status != "approved" {
		return ErrState
	}
	var approved bool
	if err = tx.QueryRow(ctx, "SELECT status='approved' FROM governance.proposals WHERE id=$1", p.Proposal).Scan(&approved); err != nil {
		return err
	}
	if !approved {
		return ErrState
	}
	var own bool
	if err = tx.QueryRow(ctx, "SELECT author_id=$2 FROM governance.proposals WHERE id=$1", p.Proposal, actor).Scan(&own); err != nil {
		return err
	}
	if own {
		return ErrForbidden
	}
	if err = s.commit(ctx, tx, p.ID, p.Region, "INFRASTRUCTURE", p.ID, "", p.Ceiling); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE governance.projects SET status='procurement',authorizer_id=$2,authorized_at=$3,procurement_closes_at=$4 WHERE id=$1", p.ID, actor, now.UTC(), now.Add(time.Duration(s.Rules.ProcurementSeconds)*time.Second).UTC()); err != nil {
		return err
	}
	return s.audit(ctx, tx, "authorize:"+p.ID, "governance.project.authorized", p.Region, actor, p.ID, map[string]int64{"committed_minor": p.Ceiling}, "public", now)
}
func (s *Service) conflict(ctx context.Context, tx pgx.Tx, business string, p project, extra string, now time.Time) (bool, error) {
	var conflict bool
	err := tx.QueryRow(ctx, `WITH reviewers AS (SELECT author_id AS actor_id FROM governance.proposals WHERE id=$2 UNION SELECT authorizer_id FROM governance.projects WHERE id=$3 UNION SELECT actor_id FROM governance.deliberation_votes WHERE proposal_id=$2 UNION SELECT NULLIF($4,'')::uuid)
 SELECT EXISTS(SELECT 1 FROM economy.actors a WHERE a.world_id=$1 AND a.id=$5 AND a.owner_id IN (SELECT actor_id FROM reviewers)) OR EXISTS(SELECT 1 FROM governance.ownership_history h WHERE h.world_id=$1 AND h.business_id=$5 AND h.owner_id IN (SELECT actor_id FROM reviewers) AND (h.ends_at IS NULL OR h.ends_at>=$6))`, s.World, p.Proposal, p.ID, extra, business, now.Add(-time.Duration(s.Rules.OwnershipLookbackSeconds)*time.Second)).Scan(&conflict)
	if err == nil && !conflict && s.ConflictExtra != nil {
		return s.ConflictExtra(ctx, tx, business, p.Proposal, extra, now)
	}
	return conflict, err
}

type BidRequest struct {
	Business  string `json:"business_id"`
	Commodity string `json:"commodity"`
	Price     int64  `json:"unit_price_minor"`
}

func (s *Service) Bid(ctx context.Context, actor, key, pid string, r BidRequest, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "procurement.bid", struct {
		Project string
		Request BidRequest
	}{pid, r}, now, func(tx pgx.Tx) (any, error) {
		bid, err := s.bid(ctx, tx, actor, pid, r, id(actor+":bid:"+key), false, now)
		return map[string]string{"id": bid, "status": "reserved"}, err
	})
}
func (s *Service) bid(ctx context.Context, tx pgx.Tx, actor, pid string, r BidRequest, bidID string, npc bool, now time.Time) (string, error) {
	p, err := s.project(ctx, tx, pid)
	if err != nil {
		return "", err
	}
	if p.Status != "procurement" || p.Procurement == nil || !now.Before(*p.Procurement) {
		return "", ErrState
	}
	if r.Price < 1 || r.Price > 1000000 {
		return "", ErrInvalid
	}
	var owner string
	var isNPC bool
	if err = tx.QueryRow(ctx, "SELECT COALESCE(a.owner_id::text,''),b.npc FROM economy.businesses b JOIN economy.actors a ON a.id=b.actor_id WHERE a.world_id=$1 AND a.id=$2 AND b.status='active'", s.World, r.Business).Scan(&owner, &isNPC); err != nil {
		return "", err
	}
	if (!npc && owner != actor) || (npc && (!isNPC || owner != "")) {
		return "", ErrForbidden
	}
	bad, err := s.conflict(ctx, tx, r.Business, p, "", now)
	if err != nil {
		return "", err
	}
	if bad {
		return "", ErrForbidden
	}
	var q int64
	if err = tx.QueryRow(ctx, "SELECT quantity FROM governance.project_requirements WHERE project_id=$1 AND commodity=$2", pid, r.Commodity).Scan(&q); err != nil {
		return "", err
	}
	if q*r.Price > p.Ceiling-p.Wage {
		return "", ErrFunds
	}
	if err = s.Economy.ReservePublicSupply(ctx, tx, bidID, r.Business, p.Region, r.Commodity, q, npc); err != nil {
		return "", err
	}
	seq, err := s.nextSequence(ctx, tx)
	if err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO governance.procurement_bids VALUES($1,$2,$3,$4,$5,$6,$7,'reserved',$8)", bidID, pid, r.Business, r.Commodity, q, r.Price, seq, now.UTC()); err != nil {
		return "", err
	}
	return bidID, s.audit(ctx, tx, "bid:"+bidID, "governance.procurement.bid_reserved", p.Region, actor, pid, map[string]any{"commodity": r.Commodity, "quantity": q, "unit_price_minor": r.Price}, "public", now)
}
func (s *Service) npcBids(ctx context.Context, tx pgx.Tx, p project, now time.Time) error {
	rows, err := tx.Query(ctx, `SELECT a.id::text,b.recipe,c.base_price_minor FROM economy.businesses b JOIN economy.actors a ON a.id=b.actor_id JOIN economy.commodities c ON c.code=b.recipe JOIN governance.project_requirements r ON r.project_id=$2 AND r.commodity=b.recipe WHERE a.world_id=$1 AND a.region_id=$3 AND b.npc AND b.status='active' AND a.owner_id IS NULL AND NOT EXISTS(SELECT 1 FROM governance.procurement_bids x WHERE x.project_id=$2 AND x.business_id=a.id AND x.commodity=b.recipe) ORDER BY a.id`, s.World, p.ID, p.Region)
	if err != nil {
		return err
	}
	type bidder struct {
		business, code string
		price          int64
	}
	bids := []bidder{}
	for rows.Next() {
		var b bidder
		if err = rows.Scan(&b.business, &b.code, &b.price); err != nil {
			rows.Close()
			return err
		}
		bids = append(bids, b)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, b := range bids {
		if err = s.attempt(ctx, tx, func(t pgx.Tx) error {
			_, err := s.bid(ctx, t, b.business, p.ID, BidRequest{b.business, b.code, b.price}, id(p.ID+":npc-bid:"+b.business), true, now)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) award(ctx context.Context, tx pgx.Tx, p project, now time.Time) error {
	type bid struct {
		id, business, code string
		q, price           int64
	}
	rows, err := tx.Query(ctx, "SELECT id::text,business_id::text,commodity,quantity,unit_price_minor FROM governance.procurement_bids WHERE project_id=$1 AND status='reserved' ORDER BY commodity,unit_price_minor,sequence", p.ID)
	if err != nil {
		return err
	}
	bids := []bid{}
	for rows.Next() {
		var b bid
		if err = rows.Scan(&b.id, &b.business, &b.code, &b.q, &b.price); err != nil {
			rows.Close()
			return err
		}
		bids = append(bids, b)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	var contracts int64
	if err = tx.QueryRow(ctx, "SELECT count(*) FROM governance.public_contracts WHERE project_id=$1", p.ID).Scan(&contracts); err != nil {
		return err
	}
	if contracts > 0 {
		return nil
	}
	winners := map[string]bid{}
	total := p.Wage
	for _, b := range bids {
		bad, err := s.conflict(ctx, tx, b.business, p, "", now)
		if err != nil {
			return err
		}
		if bad {
			if err = s.Economy.ReleasePublicSupply(ctx, tx, b.id, b.business, p.Region, b.code); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "UPDATE governance.procurement_bids SET status='released' WHERE id=$1", b.id); err != nil {
				return err
			}
			continue
		}
		if _, exists := winners[b.code]; !exists {
			winners[b.code] = b
			total += b.price * b.q
		}
	}
	if len(winners) != 2 || total > p.Ceiling {
		_, err = tx.Exec(ctx, "UPDATE governance.projects SET procurement_closes_at=$2 WHERE id=$1", p.ID, now.Add(time.Duration(s.Rules.ProcurementSeconds)*time.Second))
		return err
	}
	for _, b := range bids {
		if winner, ok := winners[b.code]; !ok || winner.id != b.id {
			var status string
			if err = tx.QueryRow(ctx, "SELECT status FROM governance.procurement_bids WHERE id=$1", b.id).Scan(&status); err != nil {
				return err
			}
			if status == "reserved" {
				if err = s.Economy.ReleasePublicSupply(ctx, tx, b.id, b.business, p.Region, b.code); err != nil {
					return err
				}
				if _, err = tx.Exec(ctx, "UPDATE governance.procurement_bids SET status='released' WHERE id=$1", b.id); err != nil {
					return err
				}
			}
			continue
		}
		if err = s.Economy.ReceivePublicSupply(ctx, tx, b.id, b.business, p.Region, b.code, b.q, b.price*b.q); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE governance.procurement_bids SET status='awarded' WHERE id=$1", b.id); err != nil {
			return err
		}
		contract := id(b.id + ":contract")
		if _, err = tx.Exec(ctx, "INSERT INTO governance.public_contracts(id,project_id,bid_id,amount_minor,received_at) VALUES($1,$2,$3,$4,$5)", contract, p.ID, b.id, b.price*b.q, now.UTC()); err != nil {
			return err
		}
		if err = s.audit(ctx, tx, "contract:"+contract, "governance.procurement.received", p.Region, "", p.ID, map[string]any{"contract_id": contract, "commodity": b.code, "quantity": b.q}, "public", now); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) PayContract(ctx context.Context, actor, key, contract string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "contract.pay", contract, now, func(tx pgx.Tx) (any, error) {
		err := s.payContract(ctx, tx, actor, contract, now)
		return map[string]bool{"paid": err == nil}, err
	})
}
func (s *Service) payContract(ctx context.Context, tx pgx.Tx, actor, contract string, now time.Time) error {
	var pid, business string
	var amount int64
	var received, paid *time.Time
	if err := tx.QueryRow(ctx, "SELECT c.project_id::text,b.business_id::text,c.amount_minor,c.received_at,c.paid_at FROM governance.public_contracts c JOIN governance.procurement_bids b ON b.id=c.bid_id JOIN governance.projects p ON p.id=c.project_id WHERE p.world_id=$1 AND c.id=$2", s.World, contract).Scan(&pid, &business, &amount, &received, &paid); err != nil {
		return err
	}
	p, err := s.project(ctx, tx, pid)
	if err != nil {
		return err
	}
	if err = s.check(ctx, tx, actor, p.Region, "payment.execute", now); err != nil {
		return err
	}
	if paid != nil {
		return nil
	}
	if received == nil || p.Status != "procurement" || actor == p.Authorizer {
		return ErrState
	}
	bad, err := s.conflict(ctx, tx, business, p, actor, now)
	if err != nil {
		return err
	}
	if bad {
		return ErrForbidden
	}
	if err = s.spend(ctx, tx, p.ID, p.Region, business, contract, amount); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE governance.public_contracts SET paid_at=$2,paid_by=$3 WHERE id=$1", contract, now.UTC(), actor); err != nil {
		return err
	}
	return s.audit(ctx, tx, "payment:"+contract, "governance.contract.paid", p.Region, actor, p.ID, map[string]any{"contract_id": contract, "amount_minor": amount}, "public", now)
}
func (s *Service) startConstruction(ctx context.Context, tx pgx.Tx, p project, now time.Time) error {
	var ready bool
	if err := tx.QueryRow(ctx, `SELECT count(*)=2 AND bool_and(c.received_at IS NOT NULL AND c.paid_at IS NOT NULL) FROM governance.public_contracts c WHERE c.project_id=$1`, p.ID).Scan(&ready); err != nil {
		return err
	}
	if !ready {
		return nil
	}
	var labor, reserved, legacy, production int64
	if err := tx.QueryRow(ctx, "SELECT COALESCE(sum(working_age_count-employed_count),0) FROM world.population_cohorts WHERE region_id=$1", p.Region).Scan(&labor); err != nil {
		return err
	}
	reserved, err := s.ReservedLabor(ctx, tx, p.Region)
	if err != nil {
		return err
	}
	if err = tx.QueryRow(ctx, "SELECT COALESCE(sum(labor_units),0) FROM economy.public_projects WHERE region_id=$1 AND status='construction'", p.Region).Scan(&legacy); err != nil {
		return err
	}
	if err = tx.QueryRow(ctx, "SELECT COALESCE(sum(labor_units),0) FROM economy.production_jobs WHERE region_id=$1 AND status='running'", p.Region).Scan(&production); err != nil {
		return err
	}
	if labor-reserved-legacy-production < p.Labor {
		return nil
	}
	spec, _ := s.Rules.Project(p.Template)
	for _, material := range []struct {
		code string
		q    int64
	}{{"LUMBER", spec.Lumber}, {"TOOLS", spec.Tools}} {
		if err = s.Economy.ConsumePublicMaterial(ctx, tx, p.ID, p.Region, material.code, material.q); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, "UPDATE governance.projects SET status='construction',materials_consumed=true,construction_started_at=$2,finish_at=$3 WHERE id=$1", p.ID, now.UTC(), now.Add(time.Duration(s.Rules.ConstructionSeconds)*time.Second).UTC()); err != nil {
		return err
	}
	return s.audit(ctx, tx, "construction:"+p.ID, "governance.project.construction", p.Region, "", p.ID, map[string]int64{"labor_units": p.Labor}, "public", now)
}
func (s *Service) VerifyProject(ctx context.Context, actor, key, pid string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "project.verify", pid, now, func(tx pgx.Tx) (any, error) {
		err := s.verifyProject(ctx, tx, actor, pid, now)
		return map[string]bool{"verified": err == nil}, err
	})
}
func (s *Service) verifyProject(ctx context.Context, tx pgx.Tx, actor, pid string, now time.Time) error {
	p, err := s.project(ctx, tx, pid)
	if err != nil {
		return err
	}
	if err = s.check(ctx, tx, actor, p.Region, "audit.verify", now); err != nil {
		return err
	}
	if p.Status != "verification" || p.Finish == nil || now.Before(*p.Finish) || !p.Consumed || actor == p.Authorizer {
		return ErrState
	}
	if p.Verified != "" {
		if p.Verified == actor {
			return nil
		}
		return ErrState
	}
	var ready bool
	if err = tx.QueryRow(ctx, `SELECT count(*)=2 AND bool_and(c.received_at IS NOT NULL AND c.paid_at IS NOT NULL AND c.paid_by<>$2) FROM governance.public_contracts c JOIN governance.procurement_bids b ON b.id=c.bid_id JOIN governance.project_requirements r ON r.project_id=c.project_id AND r.commodity=b.commodity WHERE c.project_id=$1 AND b.quantity>=r.quantity`, p.ID, actor).Scan(&ready); err != nil {
		return err
	}
	if !ready {
		return ErrState
	}
	if _, err = tx.Exec(ctx, "UPDATE governance.projects SET verified_by=$2 WHERE id=$1", p.ID, actor); err != nil {
		return err
	}
	return s.audit(ctx, tx, "verification:"+p.ID, "governance.project.verified", p.Region, actor, p.ID, nil, "public", now)
}
func (s *Service) CompleteProject(ctx context.Context, actor, key, pid string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "project.complete", pid, now, func(tx pgx.Tx) (any, error) {
		err := s.completeProject(ctx, tx, actor, pid, now)
		return map[string]bool{"completed": err == nil}, err
	})
}
func (s *Service) completeProject(ctx context.Context, tx pgx.Tx, actor, pid string, now time.Time) error {
	p, err := s.project(ctx, tx, pid)
	if err != nil {
		return err
	}
	if err = s.check(ctx, tx, actor, p.Region, "payment.execute", now); err != nil {
		return err
	}
	if p.Status == "completed" {
		return nil
	}
	if p.Status != "verification" || p.Verified == "" || p.Verified == actor || p.Authorizer == actor || !p.Consumed || p.Finish == nil || now.Before(*p.Finish) {
		return ErrState
	}
	if err = s.spend(ctx, tx, p.ID, p.Region, s.Economy.GovernmentHousehold(p.Region), p.ID+":labor", p.Wage); err != nil {
		return err
	}
	if err = s.release(ctx, tx, p.ID, p.Region); err != nil {
		return err
	}
	if p.Template == "ROAD_UPGRADE" {
		if err = s.Economy.ImprovePublicRoute(ctx, tx, p.Route); err != nil {
			return err
		}
	}
	if err = s.WorldRepo.ApplyPublicEffect(ctx, tx, s.World, p.Region, p.Template); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE governance.projects SET status='completed',completed_at=$2 WHERE id=$1", p.ID, now.UTC()); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE governance.performance SET completed_projects=completed_projects+1 WHERE region_id=$1", p.Region); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE governance.citizens SET community=LEAST(100,community+2) WHERE actor_id=(SELECT author_id FROM governance.proposals WHERE id=$1)", p.Proposal); err != nil {
		return err
	}
	return s.audit(ctx, tx, "completed:"+p.ID, "governance.project.completed", p.Region, actor, p.ID, map[string]string{"template_key": p.Template}, "public", now)
}
func (s *Service) attempt(ctx context.Context, tx pgx.Tx, fn func(pgx.Tx) error) error {
	sub, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	if err = fn(sub); err != nil {
		_ = sub.Rollback(ctx)
		if errors.Is(err, ErrFunds) || errors.Is(err, ErrForbidden) || errors.Is(err, ErrState) || errors.Is(err, economy.ErrFunds) || errors.Is(err, economy.ErrStock) || errors.Is(err, economy.ErrCapacity) {
			return nil
		}
		return err
	}
	return sub.Commit(ctx)
}
func (s *Service) processProjects(ctx context.Context, tx pgx.Tx, now time.Time) error {
	rows, err := tx.Query(ctx, "SELECT id::text FROM governance.projects WHERE world_id=$1 AND status NOT IN ('completed','cancelled','suspended') ORDER BY id", s.World)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var p string
		if err = rows.Scan(&p); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, pid := range ids {
		p, err := s.project(ctx, tx, pid)
		if err != nil {
			return err
		}
		if p.Status == "approved" {
			a, ok, err := s.npcAuthority(ctx, tx, p.Region, "project.authorize", now)
			if err != nil {
				return err
			}
			if ok {
				if err = s.attempt(ctx, tx, func(t pgx.Tx) error { return s.authorizeProject(ctx, t, a.Actor, pid, now) }); err != nil {
					return err
				}
			}
			continue
		}
		if p.Status == "procurement" {
			if p.Procurement != nil && now.Before(*p.Procurement) {
				if err = s.npcBids(ctx, tx, p, now); err != nil {
					return err
				}
				continue
			}
			if err = s.award(ctx, tx, p, now); err != nil {
				return err
			}
			a, ok, err := s.npcAuthority(ctx, tx, p.Region, "payment.execute", now)
			if err != nil {
				return err
			}
			if ok {
				rows, err := tx.Query(ctx, "SELECT id::text FROM governance.public_contracts WHERE project_id=$1 AND paid_at IS NULL ORDER BY id", p.ID)
				if err != nil {
					return err
				}
				contracts := []string{}
				for rows.Next() {
					var c string
					if err = rows.Scan(&c); err != nil {
						rows.Close()
						return err
					}
					contracts = append(contracts, c)
				}
				err = rows.Err()
				rows.Close()
				if err != nil {
					return err
				}
				for _, c := range contracts {
					if err = s.attempt(ctx, tx, func(t pgx.Tx) error { return s.payContract(ctx, t, a.Actor, c, now) }); err != nil {
						return err
					}
				}
			}
			if err = s.attempt(ctx, tx, func(t pgx.Tx) error { return s.startConstruction(ctx, t, p, now) }); err != nil {
				return err
			}
			continue
		}
		if p.Status == "construction" && p.Finish != nil && !now.Before(*p.Finish) {
			if _, err = tx.Exec(ctx, "UPDATE governance.projects SET status='verification' WHERE id=$1", p.ID); err != nil {
				return err
			}
			p.Status = "verification"
		}
		if p.Status == "verification" {
			if p.Verified == "" {
				a, ok, err := s.npcAuthority(ctx, tx, p.Region, "audit.verify", now)
				if err != nil {
					return err
				}
				if ok {
					if err = s.attempt(ctx, tx, func(t pgx.Tx) error { return s.verifyProject(ctx, t, a.Actor, pid, now) }); err != nil {
						return err
					}
				}
			}
			a, ok, err := s.npcAuthority(ctx, tx, p.Region, "payment.execute", now)
			if err != nil {
				return err
			}
			if ok {
				if err = s.attempt(ctx, tx, func(t pgx.Tx) error { return s.completeProject(ctx, t, a.Actor, pid, now) }); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
