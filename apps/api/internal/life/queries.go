package life

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"time"
)

func records(ctx context.Context, tx pgx.Tx, q string, args ...any) (json.RawMessage, error) {
	var raw json.RawMessage
	err := tx.QueryRow(ctx, "SELECT COALESCE(jsonb_agg(to_jsonb(v)),'[]') FROM ("+q+") v", args...).Scan(&raw)
	return raw, err
}

func readProfile(ctx context.Context, tx pgx.Tx, actor string, now time.Time) (json.RawMessage, error) {
	var raw json.RawMessage
	err := tx.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(
 (to_jsonb(v)-'projected_energy') || jsonb_build_object('energy',v.projected_energy,'energy_as_of',$2::timestamptz)),'[]') FROM (
 SELECT p.*,`+ProjectedEnergySQL(2)+` AS projected_energy,1+p.xp/100 level,a.name,r.region_id,w.code region_code,w.name region_name,n.name rt_name,rw.name rw_name,m.balance_minor wallet_minor
 FROM life.profiles p JOIN economy.actors a ON a.id=p.actor_id JOIN social.residencies r ON r.actor_id=a.id AND r.ended_at IS NULL JOIN world.regions w ON w.id=r.region_id JOIN social.neighborhoods n ON n.id=r.neighborhood_id JOIN social.neighborhoods rw ON rw.id=n.parent_id JOIN economy.money_accounts m ON m.actor_id=a.id AND m.purpose='cash' WHERE p.actor_id=$1
 ) v`, actor, now.UTC()).Scan(&raw)
	return raw, err
}

// Dashboard reads only the profile/reputation fields its API response needs.
// It preserves the same ownership checks, snapshot isolation and JSON shape as
// View without loading inventory, events, organizations and regional models.
func (s *Service) Dashboard(ctx context.Context, actor string, now time.Time) (map[string]any, error) {
	tx, err := s.Economy.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = s.active(ctx, tx, actor); err != nil {
		return nil, err
	}
	profile, err := readProfile(ctx, tx, actor, now)
	if err != nil {
		return nil, err
	}
	reputation, err := records(ctx, tx, "SELECT dimension,score FROM social.reputation_scores WHERE actor_id=$1 ORDER BY dimension", actor)
	if err != nil {
		return nil, err
	}
	return map[string]any{"profile": profile, "reputation": reputation}, tx.Commit(ctx)
}
func (s *Service) View(ctx context.Context, a string, now time.Time) (map[string]any, error) {
	tx, err := s.Economy.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = s.active(ctx, tx, a); err != nil {
		return nil, err
	}
	out := map[string]any{"rules": Ruleset(), "server_time": now.UTC(), "world_id": s.World}
	profile, err := readProfile(ctx, tx, a, now)
	if err != nil {
		return nil, err
	}
	out["profile"] = profile
	queries := []struct {
		key, q string
		args   []any
	}{
		{"regions", `SELECT id,code,name FROM world.regions WHERE world_id=$1 AND region_type IN ('village','urban_village') ORDER BY code`, []any{s.World}},
		{"inventory", `SELECT region_id,commodity,bucket,quantity FROM economy.inventory_balances WHERE actor_id=$1 AND quantity>0 ORDER BY region_id,commodity,bucket`, []any{a}},
		{"jobs", `SELECT id,kind,skill,status,finish_at,output_quantity,region_id FROM life.jobs WHERE actor_id=$1 ORDER BY starts_at DESC,id LIMIT 12`, []any{a}},
		{"work", `SELECT e.id,e.status,e.ends_at finish_at,e.wage_minor,a.name employer FROM economy.employment_contracts e JOIN economy.actors a ON a.id=e.employer_id WHERE e.employee_id=$1 ORDER BY e.starts_at DESC LIMIT 5`, []any{a}},
		{"volunteering", `SELECT c.id,e.title,c.finish_at,c.status,c.quantity,e.status event_status FROM social.contributions c JOIN social.community_events e ON e.id=c.event_id WHERE c.actor_id=$1 AND c.kind='labor' ORDER BY c.created_at DESC LIMIT 5`, []any{a}},
		{"public_work", `SELECT w.id,w.status,w.finish_at,w.wage_minor FROM governance.public_work w WHERE w.actor_id=$1 ORDER BY w.starts_at DESC LIMIT 5`, []any{a}},
		{"experience", `SELECT source_type,xp,skill,skill_delta,created_at FROM life.experience_events WHERE actor_id=$1 ORDER BY created_at DESC,source_id LIMIT 15`, []any{a}},
		{"reputation", `SELECT dimension,score FROM social.reputation_scores WHERE actor_id=$1 ORDER BY dimension`, []any{a}},
		{"organizations", `SELECT o.id,o.name,o.organization_type,o.status,m.member_role FROM social.organizations o JOIN social.organization_memberships m ON m.organization_id=o.id WHERE o.world_id=$1 AND m.member_actor_id=$2 AND m.status='active' ORDER BY o.name`, []any{s.World, a}},
		{"offices", `SELECT o.code,t.ends_at FROM governance.office_terms t JOIN governance.office_seats seat ON seat.id=t.seat_id JOIN governance.offices o ON o.id=seat.office_id WHERE t.world_id=$1 AND t.holder_id=$2 AND t.status='active' AND t.ends_at>$3`, []any{s.World, a, now.UTC()}},
		{"events", `SELECT e.id,e.title,e.template,e.starts_at,e.closes_at,e.status,e.region_id,e.organization_id,EXISTS(SELECT 1 FROM social.event_participants p WHERE p.event_id=e.id AND p.actor_id=$2) registered FROM social.community_events e WHERE e.world_id=$1 AND e.status IN ('registration','contribution') AND ((e.organization_id IS NOT NULL AND EXISTS(SELECT 1 FROM social.organization_memberships m WHERE m.organization_id=e.organization_id AND m.member_actor_id=$2 AND m.status='active')) OR (e.organization_id IS NULL AND EXISTS(SELECT 1 FROM social.residencies r JOIN social.neighborhoods n ON n.id=r.neighborhood_id WHERE r.actor_id=$2 AND r.ended_at IS NULL AND r.region_id=e.region_id AND (e.neighborhood_id IS NULL OR r.neighborhood_id=e.neighborhood_id OR n.parent_id=e.neighborhood_id)))) ORDER BY e.starts_at LIMIT 6`, []any{s.World, a}},
		{"regional_state", `SELECT s.*,i.social_cohesion,i.civic_participation,i.community_satisfaction,i.local_trust FROM world.region_states s JOIN social.region_indicators i ON i.region_id=s.region_id JOIN social.residencies r ON r.region_id=s.region_id AND r.ended_at IS NULL WHERE r.actor_id=$1`, []any{a}},
		{"legacy_history", `SELECT name,linked_at FROM life.legacy_links WHERE actor_id=$1`, []any{a}},
	}
	for _, q := range queries {
		raw, err := records(ctx, tx, q.q, q.args...)
		if err != nil {
			return nil, err
		}
		out[q.key] = raw
	}
	var busy bool
	if s.Economy.PublicWorkBusy != nil {
		busy, err = s.Economy.PublicWorkBusy(ctx, tx, a)
		if err != nil {
			return nil, err
		}
	}
	out["busy"] = busy
	return out, tx.Commit(ctx)
}
