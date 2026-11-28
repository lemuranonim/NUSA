package social

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"nusa/api/internal/economy"
	"time"
)

type decision struct {
	ID, Org, Proposer, Kind, Status string
	Params                          DecisionParams
	Closes, Expires                 time.Time
	Reserved                        int64
	Goods                           bool
}

func (s *Service) decision(ctx context.Context, tx pgx.Tx, did string) (decision, error) {
	var d decision
	var raw []byte
	err := tx.QueryRow(ctx, "SELECT d.id::text,d.organization_id::text,d.proposer_id::text,d.kind,d.status,d.parameters,d.closes_at,d.expires_at,d.reserved_minor,d.goods_reserved FROM social.organization_decisions d JOIN social.organizations o ON o.id=d.organization_id WHERE o.world_id=$1 AND d.id=$2", s.World, did).Scan(&d.ID, &d.Org, &d.Proposer, &d.Kind, &d.Status, &raw, &d.Closes, &d.Expires, &d.Reserved, &d.Goods)
	if err == nil {
		err = json.Unmarshal(raw, &d.Params)
	}
	return d, err
}
func (s *Service) VoteDecision(ctx context.Context, actor, key, did string, approve bool, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "decision.vote", struct {
		ID      string
		Approve bool
	}{did, approve}, func(tx pgx.Tx) (any, error) {
		d, err := s.decision(ctx, tx, did)
		if err != nil {
			return nil, err
		}
		if err = s.member(ctx, tx, actor, d.Org); err != nil {
			return nil, err
		}
		if d.Status != "voting" || !now.Before(d.Closes) {
			return nil, ErrState
		}
		var allowed bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM social.decision_voters WHERE decision_id=$1 AND actor_id=$2)", did, actor).Scan(&allowed); err != nil {
			return nil, err
		}
		if !allowed {
			return nil, ErrForbidden
		}
		if _, err = tx.Exec(ctx, "INSERT INTO social.organization_votes VALUES($1,$2,$3,$4)", did, actor, approve, now.UTC()); err != nil {
			return nil, err
		}
		var yes, no, total int
		if err = tx.QueryRow(ctx, "SELECT (SELECT count(*) FROM social.organization_votes WHERE decision_id=$1 AND approve),(SELECT count(*) FROM social.organization_votes WHERE decision_id=$1 AND NOT approve),(SELECT count(*) FROM social.decision_voters WHERE decision_id=$1)", did).Scan(&yes, &no, &total); err != nil {
			return nil, err
		}
		if yes >= 2 && yes*2 > total {
			if err = s.reserveDecision(ctx, tx, d); err != nil {
				return nil, err
			}
			if _, err = tx.Exec(ctx, "UPDATE social.organization_decisions SET status='approved' WHERE id=$1", did); err != nil {
				return nil, err
			}
		} else if no >= 2 && no*2 > total {
			if _, err = tx.Exec(ctx, "UPDATE social.organization_decisions SET status='rejected' WHERE id=$1", did); err != nil {
				return nil, err
			}
		}
		return map[string]bool{"recorded": true}, s.audit(ctx, tx, actor+":decision-vote:"+key, "social.organization.vote", actor, d.Org, "organization", map[string]any{"decision_id": did, "approve": approve}, now)
	})
}
func (s *Service) reserveDecision(ctx context.Context, tx pgx.Tx, d decision) error {
	o, err := s.organization(ctx, tx, d.Org)
	if err != nil {
		return err
	}
	p := d.Params
	amount := int64(0)
	goods := false
	switch d.Kind {
	case "SPEND":
		amount = p.Amount
	case "MARKET_ORDER":
		if p.Side == "buy" {
			amount = p.Price * p.Quantity
		} else {
			goods = true
		}
	case "SHIPMENT":
		amount, err = s.Economy.SocialShippingCost(ctx, tx, economy.ShipmentRequest{Actor: o.Actor, Route: p.Route, Commodity: p.Commodity, Quantity: p.Quantity, RouteVersion: p.RouteVersion})
		if err != nil {
			return err
		}
		goods = true
	}
	if amount > 0 {
		if err = s.Economy.SocialReserveCash(ctx, tx, o.Actor, d.ID, amount); err != nil {
			return err
		}
	}
	if goods {
		if err = s.Economy.SocialReserveGoods(ctx, tx, d.ID, o.Actor, o.Region, p.Commodity, p.Quantity); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, "UPDATE social.organization_decisions SET reserved_minor=$2,goods_reserved=$3 WHERE id=$1", d.ID, amount, goods)
	return err
}
func (s *Service) releaseDecision(ctx context.Context, tx pgx.Tx, d decision, o organization) error {
	if d.Reserved > 0 {
		if err := s.Economy.SocialReleaseCash(ctx, tx, o.Actor, d.ID); err != nil {
			return err
		}
	}
	if d.Goods {
		if err := s.Economy.ReleasePublicSupply(ctx, tx, d.ID, o.Actor, o.Region, d.Params.Commodity); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) Execute(ctx context.Context, actor, key, did string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "decision.execute", did, func(tx pgx.Tx) (any, error) {
		d, err := s.decision(ctx, tx, did)
		if err != nil {
			return nil, err
		}
		o, err := s.organization(ctx, tx, d.Org)
		if err != nil {
			return nil, err
		}
		if err = s.member(ctx, tx, actor, d.Org); err != nil {
			return nil, err
		}
		if d.Status == "executed" {
			return map[string]string{"id": did, "status": "executed"}, nil
		}
		if d.Status != "approved" || !now.Before(d.Expires) || o.Status != "active" {
			return nil, ErrState
		}
		p := d.Params
		financial := d.Kind == "SPEND" || d.Kind == "MARKET_ORDER" || d.Kind == "SHIPMENT"
		if financial {
			if err = s.role(ctx, tx, actor, d.Org, now, "treasurer"); err != nil {
				return nil, err
			}
			if actor == d.Proposer || actor == p.Payee {
				return nil, ErrForbidden
			}
			if p.Payee != "" {
				var self bool
				if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM economy.actors WHERE id=$1 AND owner_id=$2)", p.Payee, actor).Scan(&self); err != nil {
					return nil, err
				}
				if self {
					return nil, ErrForbidden
				}
			}
			if err = s.releaseDecision(ctx, tx, d, o); err != nil {
				return nil, err
			}
		}
		var result any = map[string]string{"id": did, "status": "executed"}
		switch d.Kind {
		case "APPOINT":
			if err = s.member(ctx, tx, p.Member, d.Org); err != nil {
				return nil, err
			}
			if p.Role == "chairperson" || p.Role == "treasurer" {
				if _, err = tx.Exec(ctx, "UPDATE social.organization_memberships SET member_role='member',role_ends_at=NULL WHERE organization_id=$1 AND member_role=$2 AND status='active'", d.Org, p.Role); err != nil {
					return nil, err
				}
			}
			if _, err = tx.Exec(ctx, "UPDATE social.organization_memberships SET member_role=$3,role_ends_at=$4 WHERE organization_id=$1 AND member_actor_id=$2 AND status='active'", d.Org, p.Member, p.Role, now.Add(time.Duration(s.Rules.OfficerDays)*24*time.Hour)); err != nil {
				return nil, err
			}
		case "SPEND":
			if _, err = s.Economy.SocialTransfer(ctx, tx, "execute:"+did, "ORGANIZATION_MANDATE_PAYMENT", o.Actor, p.Payee, p.Amount); err != nil {
				return nil, err
			}
		case "MARKET_ORDER":
			order, err := s.Economy.SocialOrder(ctx, tx, did, economy.OrderRequest{Actor: o.Actor, Region: p.Region, Commodity: p.Commodity, Side: p.Side, Price: p.Price, Quantity: p.Quantity}, now)
			if err != nil {
				return nil, err
			}
			result = order
		case "SHIPMENT":
			shipment, err := s.Economy.SocialShipment(ctx, tx, did, economy.ShipmentRequest{Actor: o.Actor, Route: p.Route, Commodity: p.Commodity, Quantity: p.Quantity, RouteVersion: p.RouteVersion}, now)
			if err != nil {
				return nil, err
			}
			result = shipment
		case "GOVERNANCE_PROPOSAL":
			proposal, err := s.Governance.CommunityProposal(ctx, tx, d.Proposer, d.Org, did, o.Region, p.Template, p.Route, now)
			if err != nil {
				return nil, err
			}
			result = map[string]string{"proposal_id": proposal}
		default:
			return nil, ErrInvalid
		}
		if _, err = tx.Exec(ctx, "UPDATE social.organization_decisions SET status='executed',executed_by=$2,executed_at=$3 WHERE id=$1", did, actor, now.UTC()); err != nil {
			return nil, err
		}
		return result, s.audit(ctx, tx, "execute:"+did, "social.organization.mandate_executed", actor, d.Org, "organization", map[string]any{"decision_id": did, "kind": d.Kind}, now)
	})
}
func (s *Service) CancelMandate(ctx context.Context, actor, key, did string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "decision.cancel", did, func(tx pgx.Tx) (any, error) {
		d, err := s.decision(ctx, tx, did)
		if err != nil {
			return nil, err
		}
		if err = s.role(ctx, tx, actor, d.Org, now, "chairperson", "treasurer"); err != nil {
			return nil, err
		}
		if d.Status != "approved" && d.Status != "voting" {
			return nil, ErrState
		}
		o, err := s.organization(ctx, tx, d.Org)
		if err != nil {
			return nil, err
		}
		if err = s.releaseDecision(ctx, tx, d, o); err != nil {
			return nil, err
		}
		_, err = tx.Exec(ctx, "UPDATE social.organization_decisions SET status='cancelled' WHERE id=$1", did)
		return map[string]string{"status": "cancelled"}, err
	})
}
func (s *Service) CancelOrder(ctx context.Context, actor, key, org, order string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "cooperative.order.cancel", struct{ Org, Order string }{org, order}, func(tx pgx.Tx) (any, error) {
		if err := s.role(ctx, tx, actor, org, now, "treasurer"); err != nil {
			return nil, err
		}
		o, err := s.organization(ctx, tx, org)
		if err != nil {
			return nil, err
		}
		err = s.Economy.SocialCancelOrder(ctx, tx, o.Actor, order)
		return map[string]bool{"cancelled": err == nil}, err
	})
}
