package social

import (
	"context"
	"github.com/jackc/pgx/v5"
	"sort"
	"time"
)

type communityEvent struct {
	ID, Region, Neighborhood, Organization, Creator, Fund, Template, Status string
	Starts, Closes                                                          time.Time
	Currency, Labor, Verified                                               int64
	Capacity, Minimum                                                       int
}

func (s *Service) event(ctx context.Context, tx pgx.Tx, eid string) (communityEvent, error) {
	var e communityEvent
	err := tx.QueryRow(ctx, "SELECT id::text,region_id::text,COALESCE(neighborhood_id::text,''),COALESCE(organization_id::text,''),creator_id::text,fund_actor_id::text,template,status,starts_at,closes_at,currency_required,labor_required,labor_verified,capacity,minimum_participants FROM social.community_events WHERE world_id=$1 AND id=$2", s.World, eid).Scan(&e.ID, &e.Region, &e.Neighborhood, &e.Organization, &e.Creator, &e.Fund, &e.Template, &e.Status, &e.Starts, &e.Closes, &e.Currency, &e.Labor, &e.Verified, &e.Capacity, &e.Minimum)
	return e, err
}
func (s *Service) eventAccess(ctx context.Context, tx pgx.Tx, actor string, e communityEvent) error {
	if e.Organization != "" {
		return s.member(ctx, tx, actor, e.Organization)
	}
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM social.residencies r JOIN social.neighborhoods n ON n.id=r.neighborhood_id WHERE r.actor_id=$1 AND r.ended_at IS NULL AND r.region_id=$2 AND ($3='' OR n.id=NULLIF($3,'')::uuid OR n.parent_id=NULLIF($3,'')::uuid))`, actor, e.Region, e.Neighborhood).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return nil
}
func (s *Service) CreateEvent(ctx context.Context, actor, key string, r EventRequest, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "event.create", r, func(tx pgx.Tx) (any, error) {
		spec, ok := eventSpec(r.Template)
		if !ok || !safeText(r.Title, 120) || len([]rune(r.Title)) < 3 || r.Capacity < spec.Participants || r.Capacity > 50 {
			return nil, ErrInvalid
		}
		start, err := time.Parse(time.RFC3339, r.Starts)
		if err != nil || start.Before(now.Add(30*time.Second)) || start.After(now.Add(7*24*time.Hour)) {
			return nil, ErrInvalid
		}
		var region string
		if err = tx.QueryRow(ctx, "SELECT region_id::text FROM social.residencies WHERE actor_id=$1 AND ended_at IS NULL", actor).Scan(&region); err != nil {
			return nil, err
		}
		if r.Organization != "" {
			if r.Neighborhood != "" {
				return nil, ErrInvalid
			}
			o, err := s.organization(ctx, tx, r.Organization)
			if err != nil {
				return nil, err
			}
			if o.Status != "active" {
				return nil, ErrState
			}
			if err = s.role(ctx, tx, actor, o.ID, now, "chairperson", "moderator"); err != nil {
				return nil, err
			}
			region = o.Region
		} else {
			e := communityEvent{Region: region, Neighborhood: r.Neighborhood}
			if err = s.eventAccess(ctx, tx, actor, e); err != nil {
				return nil, err
			}
		}
		var count int
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM social.community_events WHERE world_id=$1 AND creator_id=$2 AND status IN ('registration','contribution')", s.World, actor).Scan(&count); err != nil {
			return nil, err
		}
		if count >= 3 {
			return nil, ErrRate
		}
		eid := id(actor + ":event:" + key)
		fund := id(eid + ":fund")
		if err = s.Economy.CreateSocialActor(ctx, tx, fund, "community_fund", r.Title, region); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO social.community_events(id,world_id,region_id,neighborhood_id,organization_id,creator_id,template,title,fund_actor_id,capacity,minimum_participants,starts_at,closes_at,status,currency_required,labor_required) VALUES($1,$2,$3,NULLIF($4,'')::uuid,NULLIF($5,'')::uuid,$6,$7,$8,$9,$10,$11,$12,$13,'registration',$14,$15)", eid, s.World, region, r.Neighborhood, r.Organization, actor, r.Template, r.Title, fund, r.Capacity, spec.Participants, start.UTC(), start.Add(time.Duration(spec.Seconds)*time.Second).UTC(), spec.Currency, spec.Labor); err != nil {
			return nil, err
		}
		codes := []string{}
		for code := range spec.Goods {
			codes = append(codes, code)
		}
		sort.Strings(codes)
		for _, code := range codes {
			if _, err = tx.Exec(ctx, "INSERT INTO social.event_requirements VALUES($1,$2,$3)", eid, code, spec.Goods[code]); err != nil {
				return nil, err
			}
		}
		visibility := "private"
		if r.Organization != "" {
			visibility = "organization"
		}
		return map[string]string{"id": eid, "status": "registration"}, s.audit(ctx, tx, "event:"+eid, "social.event.scheduled", actor, eid, visibility, map[string]any{"template_key": r.Template, "region_id": region}, now)
	})
}
func (s *Service) Register(ctx context.Context, actor, key, eid string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "event.register", eid, func(tx pgx.Tx) (any, error) {
		e, err := s.event(ctx, tx, eid)
		if err != nil {
			return nil, err
		}
		if err = s.eventAccess(ctx, tx, actor, e); err != nil {
			return nil, err
		}
		if e.Status != "registration" && e.Status != "contribution" || !now.Before(e.Closes) {
			return nil, ErrState
		}
		var count int
		var existing bool
		if err = tx.QueryRow(ctx, "SELECT count(*),EXISTS(SELECT 1 FROM social.event_participants WHERE event_id=$1 AND actor_id=$2) FROM social.event_participants WHERE event_id=$1", eid, actor).Scan(&count, &existing); err != nil {
			return nil, err
		}
		if existing {
			return map[string]bool{"registered": true}, nil
		}
		if count >= e.Capacity {
			return nil, ErrState
		}
		_, err = tx.Exec(ctx, "INSERT INTO social.event_participants VALUES($1,$2,$3)", eid, actor, now.UTC())
		return map[string]bool{"registered": true}, err
	})
}
func (s *Service) Contribute(ctx context.Context, actor, key, eid string, r ContributionRequest, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "event.contribute", struct {
		Event        string
		Contribution ContributionRequest
	}{eid, r}, func(tx pgx.Tx) (any, error) {
		e, err := s.event(ctx, tx, eid)
		if err != nil {
			return nil, err
		}
		if err = s.eventAccess(ctx, tx, actor, e); err != nil {
			return nil, err
		}
		if e.Status != "contribution" || now.Before(e.Starts) || !now.Before(e.Closes) {
			return nil, ErrState
		}
		var registered bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM social.event_participants WHERE event_id=$1 AND actor_id=$2)", eid, actor).Scan(&registered); err != nil {
			return nil, err
		}
		if !registered {
			return nil, ErrForbidden
		}
		cid := id(actor + ":contribution:" + key)
		journal := ""
		movement := int64(0)
		quantity := r.Quantity
		var finish *time.Time
		status := "confirmed"
		switch r.Kind {
		case "currency":
			if r.Amount < 1 || r.Amount > 1000000 || r.Commodity != "" || r.Quantity != 0 {
				return nil, ErrInvalid
			}
			have, err := s.Economy.SocialCash(ctx, tx, e.Fund)
			if err != nil {
				return nil, err
			}
			if r.Amount > e.Currency-have {
				return nil, ErrState
			}
			quantity = r.Amount
			journal, err = s.Economy.SocialTransfer(ctx, tx, cid, "COMMUNITY_CONTRIBUTION", actor, e.Fund, r.Amount)
			if err != nil {
				return nil, err
			}
		case "commodity":
			if quantity < 1 || quantity > 1000 || r.Amount != 0 {
				return nil, ErrInvalid
			}
			var need, have int64
			if err = tx.QueryRow(ctx, "SELECT quantity FROM social.event_requirements WHERE event_id=$1 AND commodity=$2", eid, r.Commodity).Scan(&need); err != nil {
				return nil, err
			}
			have, err = s.Economy.SupplyAvailable(ctx, tx, e.Fund, e.Region, r.Commodity)
			if err != nil {
				return nil, err
			}
			if quantity > need-have {
				return nil, ErrState
			}
			movement, err = s.Economy.SocialMoveGoods(ctx, tx, cid, actor, e.Fund, e.Region, r.Commodity, quantity)
			if err != nil {
				return nil, err
			}
		case "labor":
			if r.Amount != 0 || r.Quantity != 0 || r.Commodity != "" {
				return nil, ErrInvalid
			}
			if s.Economy.PublicWorkBusy != nil {
				busy, err := s.Economy.PublicWorkBusy(ctx, tx, actor)
				if err != nil {
					return nil, err
				}
				if busy {
					return nil, ErrState
				}
			}
			var busy bool
			var reserved int64
			if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM economy.employment_contracts WHERE employee_id=$1 AND status='running'),COALESCE((SELECT sum(quantity) FROM social.contributions WHERE event_id=$2 AND kind='labor' AND status IN ('running','verified')),0)", actor, eid).Scan(&busy, &reserved); err != nil {
				return nil, err
			}
			if busy || reserved >= e.Labor {
				return nil, ErrState
			}
			quantity = min(int64(5), e.Labor-reserved)
			end := now.Add(time.Duration(s.Rules.LaborSeconds) * time.Second).UTC()
			if end.After(e.Closes) {
				return nil, ErrState
			}
			finish = &end
			status = "running"
			if s.Economy.PersonalAction != nil {
				if err = s.Economy.PersonalAction(ctx, tx, actor, "volunteer", cid, now); err != nil {
					return nil, err
				}
			}
		default:
			return nil, ErrInvalid
		}
		if _, err = tx.Exec(ctx, "INSERT INTO social.contributions VALUES($1,$2,$3,$4,$5,NULLIF($6,''),NULLIF($7,'')::uuid,NULLIF($8,0),$9,$10,$11)", cid, eid, actor, r.Kind, quantity, r.Commodity, journal, movement, finish, status, now.UTC()); err != nil {
			return nil, err
		}
		return map[string]any{"contribution_id": cid, "status": status, "quantity": quantity, "ledger_journal_id": journal, "inventory_movement_id": movement, "finish_at": finish, "reputation_reward_status": "pending_event_completion"}, s.audit(ctx, tx, "contribution:"+cid, "social.contribution.confirmed", actor, eid, "private", map[string]any{"contribution_id": cid, "kind": r.Kind, "quantity": quantity}, now)
	})
}
func (s *Service) completeEvent(ctx context.Context, tx pgx.Tx, e communityEvent, now time.Time) error {
	var contributors, registered int
	var funds int64
	if err := tx.QueryRow(ctx, "SELECT (SELECT count(DISTINCT actor_id) FROM social.contributions WHERE event_id=$1 AND status IN ('confirmed','verified')),(SELECT count(*) FROM social.event_participants WHERE event_id=$1)", e.ID).Scan(&contributors, &registered); err != nil {
		return err
	}
	funds, err := s.Economy.SocialCash(ctx, tx, e.Fund)
	if err != nil {
		return err
	}
	ready := contributors >= e.Minimum && registered >= e.Minimum && funds >= e.Currency && e.Verified >= e.Labor
	rows, err := tx.Query(ctx, "SELECT commodity,quantity FROM social.event_requirements WHERE event_id=$1 ORDER BY commodity", e.ID)
	if err != nil {
		return err
	}
	type requirement struct {
		code string
		q    int64
	}
	requirements := []requirement{}
	for rows.Next() {
		var r requirement
		if err = rows.Scan(&r.code, &r.q); err != nil {
			rows.Close()
			return err
		}
		requirements = append(requirements, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, r := range requirements {
		q, err := s.Economy.SupplyAvailable(ctx, tx, e.Fund, e.Region, r.code)
		if err != nil {
			return err
		}
		if q < r.q {
			ready = false
		}
	}
	if ready {
		if e.Currency > 0 {
			if _, err = s.Economy.SocialTransfer(ctx, tx, "event-cost:"+e.ID, "COMMUNITY_EVENT_COST", e.Fund, s.Economy.GovernmentHousehold(e.Region), e.Currency); err != nil {
				return err
			}
		}
		for _, r := range requirements {
			if err = s.Economy.SocialConsume(ctx, tx, e.ID, e.Fund, e.Region, r.code, r.q); err != nil {
				return err
			}
		}
		if e.Template == "GOTONG_ROYONG" {
			if err = s.WorldRepo.ApplyPublicEffect(ctx, tx, s.World, e.Region, "PUBLIC_WORK"); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, "UPDATE social.community_events SET status='completed',completed_at=$2 WHERE id=$1", e.ID, now.UTC()); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT DISTINCT actor_id::text FROM social.contributions WHERE event_id=$1 AND status IN ('confirmed','verified') ORDER BY actor_id", e.ID)
		if err != nil {
			return err
		}
		actors := []string{}
		for rows.Next() {
			var a string
			if err = rows.Scan(&a); err != nil {
				rows.Close()
				return err
			}
			actors = append(actors, a)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, a := range actors {
			if err = s.reward(ctx, tx, a, "civic_contribution", "community_event", e.ID, e.Creator, 2, now); err != nil {
				return err
			}
			if e.Organization != "" {
				if err = s.reward(ctx, tx, a, "social_trust", "community_event", e.ID, e.Creator, 1, now); err != nil {
					return err
				}
			}
			if err = s.notify(ctx, tx, "event-complete:"+e.ID, a, "social.event.completed", map[string]string{"event_id": e.ID}, now); err != nil {
				return err
			}
		}
		return s.audit(ctx, tx, "event-complete:"+e.ID, "social.event.completed", e.Creator, e.ID, "private", map[string]string{"template_key": e.Template}, now)
	}
	if now.Before(e.Closes) {
		return nil
	}
	return s.refundEvent(ctx, tx, e, "failed", now)
}
func (s *Service) refundEvent(ctx context.Context, tx pgx.Tx, e communityEvent, status string, now time.Time) error {
	rows, err := tx.Query(ctx, "SELECT id::text,actor_id::text,kind,quantity,COALESCE(commodity,'') FROM social.contributions WHERE event_id=$1 AND status='confirmed' ORDER BY created_at,id", e.ID)
	if err != nil {
		return err
	}
	type contribution struct {
		id, actor, kind, code string
		q                     int64
	}
	items := []contribution{}
	for rows.Next() {
		var c contribution
		if err = rows.Scan(&c.id, &c.actor, &c.kind, &c.q, &c.code); err != nil {
			rows.Close()
			return err
		}
		items = append(items, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, c := range items {
		if c.kind == "currency" {
			if _, err = s.Economy.SocialTransfer(ctx, tx, "event-refund:"+c.id, "COMMUNITY_EVENT_REFUND", e.Fund, c.actor, c.q); err != nil {
				return err
			}
		} else {
			if _, err = s.Economy.SocialMoveGoods(ctx, tx, "refund:"+c.id, e.Fund, c.actor, e.Region, c.code, c.q); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, "UPDATE social.contributions SET status='refunded' WHERE id=$1", c.id); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, "UPDATE social.community_events SET status=$2,completed_at=$3 WHERE id=$1", e.ID, status, now.UTC())
	return err
}
func (s *Service) CancelEvent(ctx context.Context, actor, key, eid string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "event.cancel", eid, func(tx pgx.Tx) (any, error) {
		e, err := s.event(ctx, tx, eid)
		if err != nil {
			return nil, err
		}
		if e.Creator != actor {
			return nil, ErrForbidden
		}
		if e.Status != "registration" || !now.Before(e.Starts) {
			return nil, ErrState
		}
		err = s.refundEvent(ctx, tx, e, "cancelled", now)
		return map[string]string{"status": "cancelled"}, err
	})
}
