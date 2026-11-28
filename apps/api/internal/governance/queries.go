package governance

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"time"
)

// The read model deliberately omits the electoral register and ballot choices.
func (s *Service) View(ctx context.Context, actor, region string, now time.Time) (map[string]any, error) {
	tx, err := s.Economy.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if region == "" {
		if err = tx.QueryRow(ctx, "SELECT region_id::text FROM economy.actors WHERE world_id=$1 AND id=$2", s.World, actor).Scan(&region); err != nil {
			return nil, err
		}
	}
	var valid bool
	if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM world.regions WHERE world_id=$1 AND id=$2 AND region_type IN ('village','urban_village'))", s.World, region).Scan(&valid); err != nil {
		return nil, err
	}
	if !valid {
		return nil, ErrInvalid
	}
	out := map[string]any{"world_id": s.World, "region_id": region, "rules": s.Rules, "server_now": now.UTC(), "actor_id": actor, "denied_actions": s.Denied.Load()}
	queries := []struct {
		key, sql string
		args     []any
	}{
		{"regions", `SELECT id,code,name,region_type FROM world.regions WHERE world_id=$1 AND region_type IN ('village','urban_village') ORDER BY code`, []any{s.World}},
		{"citizen", `SELECT a.name,a.region_id,COALESCE((SELECT 1+p.xp/100 FROM life.profiles p WHERE p.actor_id=a.id),c.level) level,c.reputation,c.governance_record,c.community,c.resident_since FROM governance.citizens c JOIN economy.actors a ON a.id=c.actor_id WHERE c.world_id=$1 AND c.actor_id=$2`, []any{s.World, actor}},
		{"offices", `SELECT o.code,s.id seat_id,s.seat_no,t.id term_id,t.holder_id,a.name,a.kind,t.starts_at,t.ends_at,t.status,t.caretaker,t.warning_at,t.delegated_at FROM governance.offices o JOIN governance.office_seats s ON s.office_id=o.id LEFT JOIN governance.office_terms t ON t.seat_id=s.id AND t.status='active' LEFT JOIN economy.actors a ON a.id=t.holder_id WHERE o.world_id=$1 AND o.region_id=$2 ORDER BY o.code,s.seat_no`, []any{s.World, region}},
		{"proposals", `SELECT p.*,a.name author_name,(SELECT count(*) FROM governance.deliberation_votes v WHERE v.proposal_id=p.id AND v.approve) votes_yes,(SELECT count(*) FROM governance.deliberation_votes v WHERE v.proposal_id=p.id) votes_total,EXISTS(SELECT 1 FROM governance.deliberation_votes v WHERE v.proposal_id=p.id AND v.actor_id=$3) my_vote_cast,COALESCE((SELECT jsonb_agg(jsonb_build_object('body',c.body,'author_name',a.name,'created_at',c.created_at) ORDER BY c.created_at) FROM governance.proposal_comments c JOIN economy.actors a ON a.id=c.actor_id WHERE c.proposal_id=p.id),'[]') comments FROM governance.proposals p JOIN economy.actors a ON a.id=p.author_id WHERE p.world_id=$1 AND p.region_id=$2 ORDER BY p.created_at DESC,p.id LIMIT 30`, []any{s.World, region, actor}},
		{"budgets", `SELECT b.id,b.revision,b.status,b.proposal_id,b.created_at,COALESCE((SELECT jsonb_agg(jsonb_build_object('category',l.category,'authorized_minor',l.authorized_minor,'spent_minor',l.spent_minor,'committed_minor',l.committed_minor) ORDER BY l.category) FROM governance.budget_lines l WHERE l.budget_id=b.id),'[]') lines FROM governance.budgets b JOIN governance.fiscal_periods f ON f.id=b.fiscal_id WHERE b.world_id=$1 AND f.region_id=$2 ORDER BY b.revision DESC LIMIT 12`, []any{s.World, region}},
		{"projects", `SELECT p.*,COALESCE((SELECT jsonb_agg(jsonb_build_object('commodity',r.commodity,'quantity',r.quantity) ORDER BY r.commodity) FROM governance.project_requirements r WHERE r.project_id=p.id),'[]') requirements,COALESCE((SELECT jsonb_agg(jsonb_build_object('id',b.id,'business_id',b.business_id,'business_name',a.name,'commodity',b.commodity,'quantity',b.quantity,'unit_price_minor',b.unit_price_minor,'status',b.status,'contract_id',c.id,'received_at',c.received_at,'paid_at',c.paid_at) ORDER BY b.commodity,b.unit_price_minor,b.sequence) FROM governance.procurement_bids b JOIN economy.actors a ON a.id=b.business_id LEFT JOIN governance.public_contracts c ON c.bid_id=b.id WHERE b.project_id=p.id),'[]') bids FROM governance.projects p WHERE p.world_id=$1 AND p.region_id=$2 ORDER BY p.authorized_at DESC NULLS FIRST,p.id LIMIT 30`, []any{s.World, region}},
		{"policies", `SELECT p.*,COALESCE((SELECT count(*) FROM governance.public_work w WHERE w.policy_id=p.id),0) jobs_taken,EXISTS(SELECT 1 FROM governance.public_work w WHERE w.policy_id=p.id AND w.actor_id=$3) my_job_taken FROM governance.active_policies p WHERE p.world_id=$1 AND p.region_id=$2 ORDER BY p.effective_tick DESC LIMIT 20`, []any{s.World, region, actor}},
		{"public_work", `SELECT w.* FROM governance.public_work w JOIN governance.active_policies p ON p.id=w.policy_id WHERE p.world_id=$1 AND w.actor_id=$2 ORDER BY w.starts_at DESC LIMIT 10`, []any{s.World, actor}},
		{"performance", `SELECT * FROM governance.performance WHERE region_id=$1`, []any{region}},
		{"audit", `SELECT id,event_key,aggregate_id,payload,created_at FROM governance.audit_events WHERE world_id=$1 AND (region_id=$2 OR region_id IS NULL) AND visibility='public' ORDER BY created_at DESC,id LIMIT 40`, []any{s.World, region}},
		{"routes", `SELECT id,destination_id,infrastructure,duration_seconds FROM economy.routes WHERE world_id=$1 AND source_id=$2 ORDER BY id`, []any{s.World, region}},
		{"businesses", `SELECT a.id,a.name,b.recipe FROM economy.actors a JOIN economy.businesses b ON b.actor_id=a.id WHERE a.world_id=$1 AND a.owner_id=$2 AND a.region_id=$3 ORDER BY a.name`, []any{s.World, actor, region}},
	}
	for _, q := range queries {
		var raw []byte
		if err = tx.QueryRow(ctx, "SELECT COALESCE(jsonb_agg(row_to_json(v)),'[]'::jsonb) FROM ("+q.sql+") v", q.args...).Scan(&raw); err != nil {
			return nil, err
		}
		out[q.key] = json.RawMessage(raw)
	}
	var cash, escrow int64
	if err = tx.QueryRow(ctx, `SELECT COALESCE(sum(m.balance_minor) FILTER(WHERE m.purpose='cash'),0),COALESCE(sum(m.balance_minor) FILTER(WHERE m.purpose LIKE 'escrow:%'),0) FROM economy.money_accounts m JOIN economy.actors a ON a.id=m.actor_id WHERE a.world_id=$1 AND a.region_id=$2 AND a.kind='treasury'`, s.World, region).Scan(&cash, &escrow); err != nil {
		return nil, err
	}
	out["treasury"] = map[string]int64{"cash_minor": cash, "escrow_minor": escrow}
	permissions := []string{}
	for _, p := range []string{"budget.draft", "project.authorize", "policy.enact", "proposal.review", "payment.execute", "audit.verify", "office.suspend"} {
		if s.check(ctx, tx, actor, region, p, now) == nil {
			permissions = append(permissions, p)
		}
	}
	out["permissions"] = permissions
	var pending, inactive, completed, projects int64
	if err = tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM governance.proposals WHERE world_id=$1 AND status='deliberation'),(SELECT count(*) FROM governance.office_terms WHERE world_id=$1 AND status='active' AND delegated_at IS NOT NULL),(SELECT count(*) FROM governance.projects WHERE world_id=$1 AND status='completed'),(SELECT count(*) FROM governance.projects WHERE world_id=$1)`, s.World).Scan(&pending, &inactive, &completed, &projects); err != nil {
		return nil, err
	}
	out["metrics"] = map[string]any{"governance_actions_denied_total": s.Denied.Load(), "unresolved_proposals_total": pending, "inactive_offices_total": inactive, "completed_projects_total": completed, "projects_total": projects}
	if err = tx.QueryRow(ctx, "SELECT version FROM governance.states WHERE world_id=$1", s.World).Scan(new(int64)); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, "SELECT "+electionColumns+" FROM governance.elections e JOIN governance.office_seats s ON s.id=e.seat_id JOIN governance.offices o ON o.id=s.office_id WHERE e.world_id=$1 AND o.region_id=$2 ORDER BY e.nomination_at DESC LIMIT 5", s.World, region)
	if err != nil {
		return nil, err
	}
	elections := []Election{}
	for rows.Next() {
		e, err := scanElection(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		elections = append(elections, e)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	views := []map[string]any{}
	for _, e := range elections {
		v := map[string]any{"election": e}
		var raw []byte
		if err = tx.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(jsonb_build_object('actor_id',c.actor_id,'name',a.name,'kind',a.kind,'manifesto',c.manifesto,'verified_at',c.verified_at) ORDER BY c.actor_id),'[]') FROM governance.election_candidates c JOIN economy.actors a ON a.id=c.actor_id WHERE c.election_id=$1`, e.ID).Scan(&raw); err != nil {
			return nil, err
		}
		v["candidates"] = json.RawMessage(raw)
		ok, reasons, err := s.eligible(ctx, tx, actor, e.Region, now, true)
		if err != nil {
			return nil, err
		}
		v["can_nominate"] = ok && (!now.Before(e.Nomination) && now.Before(e.Campaign))
		v["eligibility_reasons"] = reasons
		var registered bool
		var receipt string
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM governance.eligible_voters v JOIN governance.citizens c ON c.actor_id=v.actor_id WHERE v.election_id=$1 AND v.actor_id=$2 AND NOT c.suspended),COALESCE((SELECT receipt FROM governance_private.ballots WHERE election_id=$1 AND voter_id=$2),'')`, e.ID, actor).Scan(&registered, &receipt); err != nil {
			return nil, err
		}
		v["can_vote"] = registered && receipt == "" && !now.Before(e.Voting) && now.Before(e.Closes)
		v["my_receipt"] = receipt
		if e.Status == "certified" || e.Status == "runoff" || e.Status == "cancelled" {
			if err = tx.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(jsonb_build_object('actor_id',candidate_id,'player_votes',player_votes,'npc_votes',npc_votes,'score_ppm',score_ppm) ORDER BY score_numerator DESC,candidate_id),'[]') FROM governance.election_results WHERE election_id=$1`, e.ID).Scan(&raw); err != nil {
				return nil, err
			}
			v["results"] = json.RawMessage(raw)
		}
		views = append(views, v)
	}
	out["elections"] = views
	return out, tx.Commit(ctx)
}
