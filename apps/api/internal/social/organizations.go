package social

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"nusa/api/internal/economy"
	"time"
)

type organization struct {
	ID, Actor, Region, Type, Scope, Status string
	Capacity                               int
}

func (s *Service) organization(ctx context.Context, tx pgx.Tx, org string) (organization, error) {
	var o organization
	err := tx.QueryRow(ctx, "SELECT id::text,economic_actor_id::text,home_region_id::text,organization_type,scope,status,capacity FROM social.organizations WHERE world_id=$1 AND id=$2", s.World, org).Scan(&o.ID, &o.Actor, &o.Region, &o.Type, &o.Scope, &o.Status, &o.Capacity)
	return o, err
}
func (s *Service) member(ctx context.Context, tx pgx.Tx, actor, org string) error {
	var ok bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM social.organization_memberships m JOIN social.organizations o ON o.id=m.organization_id WHERE o.world_id=$1 AND o.id=$2 AND m.member_actor_id=$3 AND m.status='active' AND o.status IN ('registration','active'))", s.World, org, actor).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return nil
}
func (s *Service) role(ctx context.Context, tx pgx.Tx, actor, org string, now time.Time, roles ...string) error {
	if err := s.member(ctx, tx, actor, org); err != nil {
		return err
	}
	var role string
	var ends *time.Time
	if err := tx.QueryRow(ctx, "SELECT member_role,role_ends_at FROM social.organization_memberships WHERE organization_id=$1 AND member_actor_id=$2 AND status='active'", org, actor).Scan(&role, &ends); err != nil {
		return err
	}
	if ends == nil || !now.Before(*ends) {
		return ErrForbidden
	}
	for _, r := range roles {
		if role == r {
			return nil
		}
	}
	return ErrForbidden
}
func (s *Service) CreateOrganization(ctx context.Context, actor, key string, r OrganizationRequest, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "organization.create", r, func(tx pgx.Tx) (any, error) {
		if !safeText(r.Name, 80) || len([]rune(r.Name)) < 3 || len([]rune(r.Description)) > 1000 {
			return nil, ErrInvalid
		}
		switch r.Type {
		case "community", "cooperative", "professional", "education_culture":
		default:
			return nil, ErrInvalid
		}
		if r.Scope != "region" && r.Scope != "world" {
			return nil, ErrInvalid
		}
		if r.Type == "community" && r.Scope != "region" {
			return nil, ErrInvalid
		}
		if r.Capacity < 3 || r.Capacity > 50 {
			return nil, ErrInvalid
		}
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM social.organization_memberships WHERE member_actor_id=$1 AND status IN ('pending','active')", actor).Scan(&count); err != nil {
			return nil, err
		}
		if count >= s.Rules.MaxOrganizations {
			return nil, ErrState
		}
		if err := s.rate(ctx, tx, actor, "organization-create", 2, now); err != nil {
			return nil, err
		}
		var region string
		if err := tx.QueryRow(ctx, "SELECT region_id::text FROM social.residencies WHERE actor_id=$1 AND ended_at IS NULL", actor).Scan(&region); err != nil {
			return nil, err
		}
		org := id(actor + ":organization:" + key)
		economic := id(org + ":economic-actor")
		if err := s.Economy.CreateSocialActor(ctx, tx, economic, "organization", r.Name, region); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO social.organizations(id,world_id,home_region_id,economic_actor_id,founder_actor_id,name,description,organization_type,scope,status,capacity,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'registration',$10,$11)", org, s.World, region, economic, actor, r.Name, r.Description, r.Type, r.Scope, r.Capacity, now.UTC()); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO social.organization_memberships(id,organization_id,member_actor_id,member_role,status,joined_at,role_ends_at) VALUES($1,$2,$3,'chairperson','active',$4,$5)", id(org+":founder"), org, actor, now.UTC(), now.Add(time.Duration(s.Rules.OfficerDays)*24*time.Hour)); err != nil {
			return nil, err
		}
		if err := s.space(ctx, tx, id(org+":chat"), "organization", region, "", org, "", now); err != nil {
			return nil, err
		}
		return map[string]string{"id": org, "status": "registration", "economic_actor_id": economic}, s.audit(ctx, tx, "org-created:"+org, "social.organization.created", actor, org, "public", map[string]any{"organization_id": org, "name": r.Name, "region_id": region}, now)
	})
}
func (s *Service) Join(ctx context.Context, actor, key, org string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "organization.join", org, func(tx pgx.Tx) (any, error) {
		o, err := s.organization(ctx, tx, org)
		if err != nil {
			return nil, err
		}
		if o.Status != "registration" && o.Status != "active" {
			return nil, ErrState
		}
		var region string
		var count int
		if err = tx.QueryRow(ctx, "SELECT region_id::text FROM social.residencies WHERE actor_id=$1 AND ended_at IS NULL", actor).Scan(&region); err != nil {
			return nil, err
		}
		if o.Scope == "region" && o.Region != region {
			return nil, ErrForbidden
		}
		var existing, status string
		err = tx.QueryRow(ctx, "SELECT id::text,status FROM social.organization_memberships WHERE organization_id=$1 AND member_actor_id=$2 AND status IN ('pending','active')", org, actor).Scan(&existing, &status)
		if err == nil {
			return map[string]string{"id": existing, "status": status}, nil
		}
		if err != pgx.ErrNoRows {
			return nil, err
		}
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM social.organization_memberships WHERE member_actor_id=$1 AND status IN ('pending','active')", actor).Scan(&count); err != nil {
			return nil, err
		}
		if count >= s.Rules.MaxOrganizations {
			return nil, ErrState
		}
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM social.organization_memberships WHERE organization_id=$1 AND status IN ('pending','active')", org).Scan(&count); err != nil {
			return nil, err
		}
		if count >= o.Capacity {
			return nil, ErrState
		}
		if err = s.rate(ctx, tx, actor, "join", 5, now); err != nil {
			return nil, err
		}
		mid := id(actor + ":join:" + key)
		_, err = tx.Exec(ctx, "INSERT INTO social.organization_memberships(id,organization_id,member_actor_id,member_role,status) VALUES($1,$2,$3,'member','pending')", mid, org, actor)
		return map[string]string{"id": mid, "status": "pending"}, err
	})
}
func (s *Service) Membership(ctx context.Context, actor, key, org, member, action string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "membership."+action, struct{ Org, Member string }{org, member}, func(tx pgx.Tx) (any, error) {
		o, err := s.organization(ctx, tx, org)
		if err != nil {
			return nil, err
		}
		if action == "leave" {
			if actor != member {
				return nil, ErrForbidden
			}
		} else if err = s.role(ctx, tx, actor, org, now, "chairperson", "moderator"); err != nil {
			return nil, err
		}
		if actor != member {
			bad, err := s.blocked(ctx, tx, actor, member)
			if err != nil {
				return nil, err
			}
			if bad && action == "approve" {
				return nil, ErrForbidden
			}
		}
		var state, role string
		if err = tx.QueryRow(ctx, "SELECT status,member_role FROM social.organization_memberships WHERE organization_id=$1 AND member_actor_id=$2 AND status IN ('pending','active')", org, member).Scan(&state, &role); err != nil {
			return nil, err
		}
		next := "removed"
		switch action {
		case "approve":
			if state != "pending" {
				return nil, ErrState
			}
			next = "active"
		case "remove":
			if actor == member || role == "chairperson" {
				return nil, ErrForbidden
			}
		case "leave":
			next = "left"
		default:
			return nil, ErrInvalid
		}
		if _, err = tx.Exec(ctx, "UPDATE social.organization_memberships SET status=$3,joined_at=CASE WHEN $3='active' THEN $4 ELSE joined_at END,ended_at=CASE WHEN $3='active' THEN NULL ELSE $4 END WHERE organization_id=$1 AND member_actor_id=$2 AND status IN ('pending','active')", org, member, next, now.UTC()); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, "UPDATE social.organizations SET version=version+1 WHERE id=$1", org); err != nil {
			return nil, err
		}
		if o.Status == "registration" {
			if _, err = tx.Exec(ctx, `UPDATE social.organizations SET status='active' WHERE id=$1 AND (SELECT count(*) FROM social.organization_memberships m JOIN governance.citizens c ON c.actor_id=m.member_actor_id WHERE m.organization_id=$1 AND m.status='active' AND NOT c.suspended)>=$2`, org, s.Rules.MinimumMembers); err != nil {
				return nil, err
			}
		}
		if next == "active" {
			if _, err = tx.Exec(ctx, `INSERT INTO social.relationships(world_id,source_id,target_id,kind,status,created_at) SELECT $1,LEAST($2::uuid,m.member_actor_id),GREATEST($2::uuid,m.member_actor_id),'professional','active',$4 FROM social.organization_memberships m WHERE m.organization_id=$3 AND m.status='active' AND m.member_actor_id<>$2 AND NOT EXISTS(SELECT 1 FROM social.relationships b WHERE b.world_id=$1 AND b.kind='block' AND b.status='active' AND ((b.source_id=$2 AND b.target_id=m.member_actor_id) OR (b.target_id=$2 AND b.source_id=m.member_actor_id))) ON CONFLICT(world_id,source_id,target_id,kind) DO UPDATE SET status='active'`, s.World, member, org, now.UTC()); err != nil {
				return nil, err
			}
		}
		return map[string]string{"status": next}, s.audit(ctx, tx, actor+":membership:"+key, "social.organization.membership_changed", actor, org, "organization", map[string]string{"member_id": member, "status": next}, now)
	})
}
func (s *Service) Deposit(ctx context.Context, actor, key, org, source, commodity string, quantity int64, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "organization.deposit", struct {
		Org, Source, Commodity string
		Quantity               int64
	}{org, source, commodity, quantity}, func(tx pgx.Tx) (any, error) {
		o, err := s.organization(ctx, tx, org)
		if err != nil {
			return nil, err
		}
		if err = s.member(ctx, tx, actor, org); err != nil {
			return nil, err
		}
		if o.Status != "active" || quantity < 1 || quantity > 1000000 {
			return nil, ErrState
		}
		ref := id(actor + ":deposit:" + key)
		journal := ""
		var movement int64
		if commodity == "" {
			if source != "" && source != actor {
				return nil, ErrForbidden
			}
			journal, err = s.Economy.SocialTransfer(ctx, tx, ref, "ORGANIZATION_CAPITAL", actor, o.Actor, quantity)
		} else {
			if o.Type != "cooperative" || quantity > 1000 {
				return nil, ErrForbidden
			}
			if source == "" {
				source = actor
			}
			var owned bool
			if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM economy.actors WHERE world_id=$1 AND id=$2 AND (id=$3 OR owner_id=$3))", s.World, source, actor).Scan(&owned); err != nil {
				return nil, err
			}
			if !owned {
				return nil, ErrForbidden
			}
			if _, valid := s.Economy.Rules.Recipe(commodity); !valid {
				return nil, ErrInvalid
			}
			movement, err = s.Economy.SocialMoveGoods(ctx, tx, ref, source, o.Actor, o.Region, commodity, quantity)
		}
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO social.organization_deposits VALUES($1,$2,$3,$4,NULLIF($5,''),NULLIF($6,'')::uuid,NULLIF($7,0),$8)", ref, org, actor, quantity, commodity, journal, movement, now.UTC()); err != nil {
			return nil, err
		}
		return map[string]any{"id": ref, "ledger_journal_id": journal, "inventory_movement_id": movement}, s.audit(ctx, tx, "deposit:"+ref, "social.organization.contribution", actor, org, "organization", map[string]any{"quantity": quantity, "commodity": commodity, "ledger_journal_id": journal, "inventory_movement_id": movement}, now)
	})
}
func (s *Service) Decision(ctx context.Context, actor, key, org string, r DecisionRequest, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "decision.create", struct {
		Org     string
		Request DecisionRequest
	}{org, r}, func(tx pgx.Tx) (any, error) {
		o, err := s.organization(ctx, tx, org)
		if err != nil {
			return nil, err
		}
		if err = s.member(ctx, tx, actor, org); err != nil {
			return nil, err
		}
		if o.Status != "active" {
			return nil, ErrState
		}
		p := r.Parameters
		beneficiary := ""
		switch r.Kind {
		case "SPEND":
			if p.Amount < 1 || p.Amount > 1000000 || p.Payee == "" || p.Payee == actor {
				return nil, ErrInvalid
			}
			var kind, owner string
			if err = tx.QueryRow(ctx, "SELECT kind,COALESCE(owner_id::text,id::text) FROM economy.actors WHERE world_id=$1 AND id=$2", s.World, p.Payee).Scan(&kind, &owner); err != nil {
				return nil, err
			}
			if kind != "player" && kind != "business" {
				return nil, ErrForbidden
			}
			if owner == actor {
				return nil, ErrForbidden
			}
			beneficiary = owner
		case "APPOINT":
			if p.Role != "chairperson" && p.Role != "treasurer" && p.Role != "moderator" {
				return nil, ErrInvalid
			}
			if err = s.member(ctx, tx, p.Member, org); err != nil {
				return nil, err
			}
		case "MARKET_ORDER":
			if o.Type != "cooperative" || (p.Side != "buy" && p.Side != "sell") || p.Quantity < 1 || p.Quantity > 1000 || p.Price < 1 || p.Price > s.Economy.Rules.MaxPrice || p.Region != o.Region {
				return nil, ErrInvalid
			}
			if _, ok := s.Economy.Rules.Recipe(p.Commodity); !ok {
				return nil, ErrInvalid
			}
		case "SHIPMENT":
			if o.Type != "cooperative" || p.Quantity < 1 || p.Quantity > 1000 {
				return nil, ErrInvalid
			}
			if _, ok := s.Economy.Rules.Recipe(p.Commodity); !ok {
				return nil, ErrInvalid
			}
			if _, err = s.Economy.SocialShippingCost(ctx, tx, economy.ShipmentRequest{Actor: o.Actor, Route: p.Route, Commodity: p.Commodity, Quantity: p.Quantity, RouteVersion: p.RouteVersion}); err != nil {
				return nil, err
			}
		case "GOVERNANCE_PROPOSAL":
			if _, ok := s.Governance.Rules.Project(p.Template); !ok {
				return nil, ErrInvalid
			}
			var home bool
			if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM social.residencies WHERE actor_id=$1 AND region_id=$2 AND ended_at IS NULL)", actor, o.Region).Scan(&home); err != nil {
				return nil, err
			}
			if !home {
				return nil, ErrForbidden
			}
		default:
			return nil, ErrInvalid
		}
		if err = s.rate(ctx, tx, actor, "decision-create", 5, now); err != nil {
			return nil, err
		}
		did := id(actor + ":decision:" + key)
		b, _ := json.Marshal(p)
		if _, err = tx.Exec(ctx, "INSERT INTO social.organization_decisions(id,organization_id,proposer_id,kind,parameters,status,created_at,closes_at,expires_at) VALUES($1,$2,$3,$4,$5,'voting',$6,$7,$8)", did, org, actor, r.Kind, b, now.UTC(), now.Add(time.Duration(s.Rules.DecisionSeconds)*time.Second), now.Add(time.Duration(s.Rules.MandateSeconds)*time.Second)); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO social.decision_voters SELECT $1,member_actor_id FROM social.organization_memberships WHERE organization_id=$2 AND status='active' AND member_actor_id<>NULLIF($3,'')::uuid OR (organization_id=$2 AND status='active' AND $3='')", did, org, beneficiary); err != nil {
			return nil, err
		}
		return map[string]string{"id": did, "status": "voting"}, s.audit(ctx, tx, "decision:"+did, "social.organization.decision_proposed", actor, org, "organization", map[string]string{"decision_id": did, "kind": r.Kind}, now)
	})
}
