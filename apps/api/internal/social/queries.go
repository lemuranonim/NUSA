package social

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"time"
)

func data(ctx context.Context, tx pgx.Tx, q string, args ...any) (json.RawMessage, error) {
	var raw json.RawMessage
	err := tx.QueryRow(ctx, "SELECT COALESCE(jsonb_agg(to_jsonb(v)),'[]') FROM ("+q+") v", args...).Scan(&raw)
	return raw, err
}

// Evaluate the same access rules as CanRead as a set, rather than issuing a
// player, space and membership query separately for every communication space.
const readableSpaces = `SELECT sp.id,sp.kind,
 COALESCE(r.name,n.name,o.name,(SELECT a.name FROM social.space_memberships m JOIN economy.actors a ON a.id=m.actor_id WHERE m.space_id=sp.id AND m.actor_id<>$2 LIMIT 1),'') name
 FROM social.communication_spaces sp
 LEFT JOIN world.regions r ON r.id=sp.region_id AND sp.kind='region'
 LEFT JOIN social.neighborhoods n ON n.id=sp.neighborhood_id
 LEFT JOIN social.organizations o ON o.id=sp.organization_id
 WHERE sp.world_id=$1 AND CASE sp.kind
 WHEN 'region' THEN true
 WHEN 'neighborhood' THEN EXISTS(SELECT 1 FROM social.residencies h JOIN social.neighborhoods u ON u.id=h.neighborhood_id WHERE h.actor_id=$2 AND h.ended_at IS NULL AND (h.neighborhood_id=sp.neighborhood_id OR u.parent_id=sp.neighborhood_id))
 WHEN 'organization' THEN EXISTS(SELECT 1 FROM social.organization_memberships m JOIN social.organizations g ON g.id=m.organization_id WHERE g.world_id=$1 AND g.id=sp.organization_id AND m.member_actor_id=$2 AND m.status='active' AND g.status IN ('registration','active'))
 WHEN 'dm' THEN EXISTS(SELECT 1 FROM social.space_memberships WHERE space_id=sp.id AND actor_id=$2 AND status='active') AND NOT EXISTS(SELECT 1 FROM social.space_memberships m JOIN social.relationships b ON b.world_id=$1 AND b.kind='block' AND b.status='active' AND ((b.source_id=$2 AND b.target_id=m.actor_id) OR (b.target_id=$2 AND b.source_id=m.actor_id)) WHERE m.space_id=sp.id AND m.actor_id<>$2)
 ELSE false END
 ORDER BY sp.kind,sp.id`

func (s *Service) View(ctx context.Context, actor string, now time.Time) (map[string]any, error) {
	tx, err := s.Economy.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = s.player(ctx, tx, actor); err != nil {
		return nil, err
	}
	out := map[string]any{"actor_id": actor, "rules": s.Rules, "templates": Templates(), "server_now": now.UTC(), "translation_mode": "author_supplied", "realtime": "authorized_sse"}
	wallet, err := s.Economy.SocialCash(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	out["wallet_minor"] = wallet
	queries := []struct {
		key, sql string
		args     []any
	}{
		{"profile", `SELECT p.actor_id,a.name,p.bio,p.allow_dm,r.region_id,w.name region_name,r.neighborhood_id,n.name rt_name,n.parent_id rw_id,rw.name rw_name,r.started_at,EXISTS(SELECT 1 FROM governance.office_terms t WHERE t.holder_id=p.actor_id AND t.status='active' AND t.ends_at>$3) holds_office FROM social.profiles p JOIN economy.actors a ON a.id=p.actor_id JOIN social.residencies r ON r.actor_id=p.actor_id AND r.ended_at IS NULL JOIN world.regions w ON w.id=r.region_id JOIN social.neighborhoods n ON n.id=r.neighborhood_id JOIN social.neighborhoods rw ON rw.id=n.parent_id WHERE p.world_id=$1 AND p.actor_id=$2`, []any{s.World, actor, now.UTC()}},
		{"regions", `SELECT id,name,code FROM world.regions WHERE world_id=$1 AND region_type IN ('village','urban_village') ORDER BY code`, []any{s.World}},
		{"neighborhoods", `SELECT id,region_id,parent_id,name,unit_type FROM social.neighborhoods WHERE world_id=$1 ORDER BY region_id,code`, []any{s.World}},
		{"reputation", `SELECT dimension,score FROM social.reputation_scores WHERE actor_id=$1 ORDER BY dimension`, []any{actor}},
		{"reputation_sources", `SELECT dimension,source_type,delta,applied_delta,reason_key,created_at FROM social.reputation_events WHERE actor_id=$1 ORDER BY created_at DESC,id LIMIT 20`, []any{actor}},
		{"relationships", `SELECT r.source_id,r.target_id,r.kind,a.name source_name,b.name target_name FROM social.relationships r JOIN economy.actors a ON a.id=r.source_id JOIN economy.actors b ON b.id=r.target_id WHERE r.world_id=$1 AND (r.source_id=$2 OR r.target_id=$2) AND r.status='active' AND (r.kind<>'block' OR r.source_id=$2) ORDER BY r.kind,a.name,b.name`, []any{s.World, actor}},
		{"friend_requests", `SELECT f.id,f.source_id,f.target_id,f.status,a.name source_name,b.name target_name FROM social.friend_requests f JOIN economy.actors a ON a.id=f.source_id JOIN economy.actors b ON b.id=f.target_id WHERE f.world_id=$1 AND (f.source_id=$2 OR f.target_id=$2) AND f.status='pending' ORDER BY f.created_at DESC`, []any{s.World, actor}},
		{"people", `SELECT a.id,a.name,r.name region_name,p.bio FROM social.profiles p JOIN economy.actors a ON a.id=p.actor_id JOIN world.regions r ON r.id=a.region_id JOIN governance.citizens c ON c.actor_id=a.id WHERE p.world_id=$1 AND a.id<>$2 AND NOT c.suspended AND NOT EXISTS(SELECT 1 FROM social.relationships b WHERE b.world_id=$1 AND b.kind='block' AND b.status='active' AND ((b.source_id=$2 AND b.target_id=a.id) OR (b.target_id=$2 AND b.source_id=a.id))) ORDER BY a.name LIMIT 50`, []any{s.World, actor}},
		{"organizations", `SELECT o.id,o.name,o.description,o.organization_type,o.scope,o.status,o.capacity,o.home_region_id,r.name region_name,(SELECT count(*) FROM social.organization_memberships m WHERE m.organization_id=o.id AND m.status='active') member_count,(SELECT m.status FROM social.organization_memberships m WHERE m.organization_id=o.id AND m.member_actor_id=$2 AND m.status IN ('active','pending') LIMIT 1) my_status,(SELECT m.member_role FROM social.organization_memberships m WHERE m.organization_id=o.id AND m.member_actor_id=$2 AND m.status='active' LIMIT 1) my_role FROM social.organizations o JOIN world.regions r ON r.id=o.home_region_id WHERE o.world_id=$1 AND o.status IN ('registration','active') ORDER BY o.created_at DESC,o.id LIMIT 50`, []any{s.World, actor}},
		{"events", `SELECT e.id,e.title,e.template,e.region_id,e.neighborhood_id,e.organization_id,e.creator_id,e.status,e.capacity,e.starts_at,e.closes_at,e.currency_required,e.labor_required,e.labor_verified,e.minimum_participants,(SELECT count(*) FROM social.event_participants p WHERE p.event_id=e.id) participant_count,EXISTS(SELECT 1 FROM social.event_participants p WHERE p.event_id=e.id AND p.actor_id=$2) registered,COALESCE((SELECT sum(c.quantity) FROM social.contributions c WHERE c.event_id=e.id AND c.kind='currency' AND c.status<>'refunded'),0) currency_contributed,COALESCE((SELECT jsonb_agg(jsonb_build_object('commodity',r.commodity,'quantity',r.quantity,'contributed',COALESCE((SELECT sum(c.quantity) FROM social.contributions c WHERE c.event_id=e.id AND c.commodity=r.commodity AND c.status<>'refunded'),0)) ORDER BY r.commodity) FROM social.event_requirements r WHERE r.event_id=e.id),'[]') requirements,EXISTS(SELECT 1 FROM social.contributions c WHERE c.event_id=e.id AND c.actor_id=$2 AND c.kind='labor') labor_taken,CASE WHEN e.organization_id IS NOT NULL THEN EXISTS(SELECT 1 FROM social.organization_memberships m WHERE m.organization_id=e.organization_id AND m.member_actor_id=$2 AND m.status='active') ELSE EXISTS(SELECT 1 FROM social.residencies h JOIN social.neighborhoods n ON n.id=h.neighborhood_id WHERE h.actor_id=$2 AND h.ended_at IS NULL AND h.region_id=e.region_id AND (e.neighborhood_id IS NULL OR h.neighborhood_id=e.neighborhood_id OR n.parent_id=e.neighborhood_id)) END can_participate FROM social.community_events e WHERE e.world_id=$1 AND (e.organization_id IS NULL OR EXISTS(SELECT 1 FROM social.organization_memberships m WHERE m.organization_id=e.organization_id AND m.member_actor_id=$2 AND m.status='active')) ORDER BY e.starts_at DESC,e.id LIMIT 30`, []any{s.World, actor}},
		{"labor_jobs", `SELECT c.id,c.event_id,c.quantity,c.finish_at,c.status FROM social.contributions c JOIN social.community_events e ON e.id=c.event_id WHERE e.world_id=$1 AND c.actor_id=$2 AND c.kind='labor' AND c.status='running' ORDER BY c.finish_at`, []any{s.World, actor}},
		{"contributions", `SELECT c.id,c.event_id,c.kind,c.quantity,c.commodity,c.ledger_journal_id,c.inventory_movement_id,c.status FROM social.contributions c JOIN social.community_events e ON e.id=c.event_id WHERE e.world_id=$1 AND c.actor_id=$2 ORDER BY c.created_at DESC LIMIT 20`, []any{s.World, actor}},
		{"indicators", `SELECT i.*,r.name region_name FROM social.region_indicators i JOIN world.regions r ON r.id=i.region_id WHERE r.world_id=$1 ORDER BY r.code`, []any{s.World}},
		{"cohorts", `SELECT c.region_id,c.group_code,c.headcount,c.working_age_count,c.employed_count FROM world.population_cohorts c JOIN world.regions r ON r.id=c.region_id WHERE r.world_id=$1 ORDER BY r.code,c.group_code`, []any{s.World}},
		{"notifications", `SELECT id,event_key,parameters,created_at,read_at FROM social.notifications WHERE actor_id=$1 ORDER BY created_at DESC,id LIMIT 20`, []any{actor}},
		{"news", `SELECT event_id,event_type,payload,published_at FROM economy.event_feed WHERE world_id=$1 ORDER BY published_at DESC,event_id LIMIT 15`, []any{s.World}},
		{"reports", `SELECT r.id,r.message_id,r.reason,r.status,r.created_at,sp.organization_id,(EXISTS(SELECT 1 FROM social.moderators g WHERE g.world_id=$1 AND g.actor_id=$2 AND (sp.kind<>'dm' OR g.review_private)) OR (sp.kind='organization' AND EXISTS(SELECT 1 FROM social.organization_memberships x WHERE x.organization_id=sp.organization_id AND x.member_actor_id=$2 AND x.status='active' AND x.member_role IN ('chairperson','moderator') AND x.role_ends_at>$3))) can_review FROM social.content_reports r JOIN social.messages m ON m.id=r.message_id JOIN social.communication_spaces sp ON sp.id=m.space_id WHERE r.world_id=$1 AND (r.reporter_id=$2 OR EXISTS(SELECT 1 FROM social.moderators g WHERE g.world_id=$1 AND g.actor_id=$2 AND (sp.kind<>'dm' OR g.review_private)) OR (sp.kind='organization' AND EXISTS(SELECT 1 FROM social.organization_memberships x WHERE x.organization_id=sp.organization_id AND x.member_actor_id=$2 AND x.status='active' AND x.member_role IN ('chairperson','moderator') AND x.role_ends_at>$3))) ORDER BY r.created_at DESC LIMIT 20`, []any{s.World, actor, now.UTC()}},
		{"inventory", `SELECT commodity,quantity,region_id FROM economy.inventory_balances WHERE actor_id=$1 AND bucket='available' AND quantity>0 ORDER BY region_id,commodity`, []any{actor}},
		{"owned_businesses", `SELECT id,name,region_id FROM economy.actors WHERE world_id=$1 AND owner_id=$2 AND kind='business' ORDER BY name`, []any{s.World, actor}},
		{"spaces", readableSpaces, []any{s.World, actor}},
	}
	batch := &pgx.Batch{}
	for _, q := range queries {
		batch.Queue("SELECT COALESCE(jsonb_agg(to_jsonb(v)),'[]') FROM ("+q.sql+") v", q.args...)
	}
	results := tx.SendBatch(ctx, batch)
	for _, q := range queries {
		var raw json.RawMessage
		if err = results.QueryRow().Scan(&raw); err != nil {
			_ = results.Close()
			return nil, err
		}
		if q.key == "spaces" {
			allowed := []map[string]string{}
			if err = json.Unmarshal(raw, &allowed); err != nil {
				_ = results.Close()
				return nil, err
			}
			out[q.key] = allowed
		} else {
			out[q.key] = raw
		}
	}
	if err = results.Close(); err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}
func (s *Service) OrganizationView(ctx context.Context, actor, org string, now time.Time) (map[string]any, error) {
	tx, err := s.Economy.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = s.player(ctx, tx, actor); err != nil {
		return nil, err
	}
	o, err := s.organization(ctx, tx, org)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"id": org, "member": false}
	pub, err := data(ctx, tx, "SELECT id,name,description,organization_type,status,home_region_id,capacity FROM social.organizations WHERE id=$1", org)
	if err != nil {
		return nil, err
	}
	out["organization"] = pub
	if s.member(ctx, tx, actor, org) != nil {
		return out, tx.Commit(ctx)
	}
	out["member"] = true
	out["space_id"] = id(org + ":chat")
	out["economic_actor_id"] = o.Actor
	cash, err := s.Economy.SocialCash(ctx, tx, o.Actor)
	if err != nil {
		return nil, err
	}
	out["cash_minor"] = cash
	var escrow int64
	if err = tx.QueryRow(ctx, "SELECT COALESCE(sum(balance_minor),0) FROM economy.money_accounts WHERE actor_id=$1 AND purpose LIKE 'escrow:%'", o.Actor).Scan(&escrow); err != nil {
		return nil, err
	}
	out["escrow_minor"] = escrow
	out["can_manage"] = s.role(ctx, tx, actor, org, now, "chairperson", "moderator") == nil
	out["can_pay"] = s.role(ctx, tx, actor, org, now, "treasurer") == nil
	queries := []struct {
		key, sql string
		args     []any
	}{
		{"members", `SELECT m.member_actor_id,a.name,m.member_role,m.status,m.role_ends_at FROM social.organization_memberships m JOIN economy.actors a ON a.id=m.member_actor_id WHERE m.organization_id=$1 AND m.status IN ('active','pending') ORDER BY m.status,a.name`, []any{org}},
		{"decisions", `SELECT d.*,EXISTS(SELECT 1 FROM social.organization_votes v WHERE v.decision_id=d.id AND v.actor_id=$2) voted,EXISTS(SELECT 1 FROM social.decision_voters v WHERE v.decision_id=d.id AND v.actor_id=$2) eligible,(SELECT count(*) FROM social.organization_votes v WHERE v.decision_id=d.id AND v.approve) yes_votes,(SELECT count(*) FROM social.decision_voters v WHERE v.decision_id=d.id) eligible_voters FROM social.organization_decisions d WHERE d.organization_id=$1 ORDER BY d.created_at DESC,d.id LIMIT 20`, []any{org, actor}},
		{"warehouse", `SELECT region_id,commodity,bucket,quantity FROM economy.inventory_balances WHERE actor_id=$1 AND quantity>0 ORDER BY region_id,commodity,bucket`, []any{o.Actor}},
		{"orders", `SELECT id,region_id,commodity,side,price_minor,remaining,status FROM economy.market_orders WHERE world_id=$1 AND actor_id=$2 ORDER BY created_at DESC LIMIT 20`, []any{s.World, o.Actor}},
		{"shipments", `SELECT id,commodity,quantity,cost_minor,status,arrives_at FROM economy.shipments WHERE world_id=$1 AND actor_id=$2 ORDER BY departed_at DESC LIMIT 10`, []any{s.World, o.Actor}},
		{"ledger", `SELECT j.id,j.reason,j.created_at,e.amount_minor,m.purpose FROM economy.ledger_entries e JOIN economy.journals j ON j.id=e.journal_id JOIN economy.money_accounts m ON m.id=e.account_id WHERE m.actor_id=$1 ORDER BY e.id DESC LIMIT 20`, []any{o.Actor}},
		{"routes", `SELECT id,destination_id,version,duration_seconds,base_cost_minor,rate_minor,distance,infrastructure FROM economy.routes WHERE world_id=$1 AND source_id=$2 ORDER BY id`, []any{s.World, o.Region}},
		{"audit", `SELECT event_key,parameters,created_at FROM social.audit_events WHERE world_id=$1 AND aggregate_id=$2 AND visibility='organization' ORDER BY created_at DESC LIMIT 20`, []any{s.World, org}},
	}
	for _, q := range queries {
		raw, err := data(ctx, tx, q.sql, q.args...)
		if err != nil {
			return nil, err
		}
		out[q.key] = raw
	}
	return out, tx.Commit(ctx)
}
