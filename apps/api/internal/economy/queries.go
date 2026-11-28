package economy

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
)

func data(ctx context.Context, tx pgx.Tx, sql string, args ...any) (json.RawMessage, error) {
	var raw json.RawMessage
	err := tx.QueryRow(ctx, sql, args...).Scan(&raw)
	return raw, err
}
func list(ctx context.Context, tx pgx.Tx, sql string, args ...any) (json.RawMessage, error) {
	return data(ctx, tx, "SELECT COALESCE(jsonb_agg(to_jsonb(t)),'[]'::jsonb) FROM ("+sql+") t", args...)
}
func (s *Store) View(ctx context.Context, player, region, commodity string) (map[string]any, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	out := map[string]any{"rules": s.Rules, "currency": "NUS", "authenticated": player != "", "governance_enabled": s.GovernanceEnabled, "social_enabled": s.SocialEnabled}
	inspector, err := s.inspectorTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	out["inspector"] = inspector
	// Keep one read-only repeatable-read snapshot, but pipeline its independent
	// read models together instead of paying a network round trip per field.
	batch := &pgx.Batch{}
	fields := []string{}
	queue := func(name, sql string, args ...any) {
		fields = append(fields, name)
		batch.Queue(sql, args...)
	}
	queueList := func(name, sql string, args ...any) {
		queue(name, "SELECT COALESCE(jsonb_agg(to_jsonb(t)),'[]'::jsonb) FROM ("+sql+") t", args...)
	}
	queries := []struct {
		name, sql string
		args      []any
	}{
		{"summary", `SELECT jsonb_build_object(
 'world_id',s.world_id,'ruleset_version',s.ruleset_version,'activation_tick',s.activation_tick,'last_tick',s.last_tick,'state_version',s.version,
 'money_supply_minor',(SELECT COALESCE(sum(balance_minor),0) FROM economy.money_accounts WHERE world_id=s.world_id AND NOT monetary_control),
 'reserve_minor',(SELECT balance_minor FROM economy.money_accounts WHERE id=$2),
 'journal_count',(SELECT count(*) FROM economy.journals WHERE world_id=s.world_id),
 'trade_count',(SELECT count(*) FROM economy.market_trades WHERE world_id=s.world_id),
 'volume_minor',(SELECT COALESCE(sum(quantity*price_minor),0) FROM economy.market_trades WHERE world_id=s.world_id),
 'shipment_count',(SELECT count(*) FROM economy.shipments WHERE world_id=s.world_id),
 'in_transit_count',(SELECT count(*) FROM economy.shipments WHERE world_id=s.world_id AND status='in_transit')
 ) FROM economy.states s WHERE world_id=$1`, []any{s.World, account(reserve(s.World))}},
		{"regions", `SELECT COALESCE(jsonb_agg(to_jsonb(t)),'[]'::jsonb) FROM (SELECT r.id,r.code,r.name,st.population,m.tick_no,m.food_demand,m.food_consumed,m.food_coverage_bp,m.wages_minor,a.balance_minor AS treasury_minor
 FROM world.regions r JOIN world.region_states st ON st.region_id=r.id JOIN economy.region_metrics m ON m.region_id=r.id
 JOIN economy.actors t ON t.region_id=r.id AND t.kind='treasury' JOIN economy.money_accounts a ON a.actor_id=t.id AND a.purpose='cash'
 WHERE r.world_id=$1 ORDER BY r.code) t`, []any{s.World}},
		{"businesses", `SELECT COALESCE(jsonb_agg(to_jsonb(t)),'[]'::jsonb) FROM (SELECT a.id,a.name,a.region_id,a.owner_id,b.recipe,b.facility_capacity,b.employee_capacity,b.npc,b.status
 FROM economy.businesses b JOIN economy.actors a ON a.id=b.actor_id WHERE a.world_id=$1 ORDER BY a.name,a.id) t`, []any{s.World}},
		{"routes", `SELECT COALESCE(jsonb_agg(to_jsonb(t)),'[]'::jsonb) FROM (SELECT id,source_id,destination_id,distance,base_cost_minor,rate_minor,duration_seconds,infrastructure,version FROM economy.routes WHERE world_id=$1 ORDER BY source_id,destination_id) t`, []any{s.World}},
		{"ticks", `SELECT COALESCE(jsonb_agg(to_jsonb(t)),'[]'::jsonb) FROM (SELECT tick_no,state_hash,money_supply_minor,food_demand,food_consumed,produced,wages_minor,traded_minor FROM economy.tick_history WHERE world_id=$1 ORDER BY tick_no DESC LIMIT 20) t`, []any{s.World}},
		{"commodities", `SELECT COALESCE(jsonb_agg(to_jsonb(t)),'[]'::jsonb) FROM (SELECT commodity,sum(quantity) AS quantity,
 sum(quantity) FILTER(WHERE bucket='available') AS available,sum(quantity) FILTER(WHERE bucket='reserved') AS reserved,sum(quantity) FILTER(WHERE bucket='transit') AS transit
 FROM economy.inventory_balances WHERE world_id=$1 GROUP BY commodity ORDER BY commodity) t`, []any{s.World}},
	}
	for _, q := range queries {
		queue(q.name, q.sql, q.args...)
	}
	queueList("prices", `SELECT DISTINCT ON(region_id,commodity) region_id,commodity,price_minor,volume,stale,tick_no FROM economy.market_price_history WHERE world_id=$1 ORDER BY region_id,commodity,tick_no DESC`, s.World)
	queueList("public_projects", `SELECT id,region_id,route_id,status,ceiling_minor,spent_minor,labor_wage_minor,finish_at FROM economy.public_projects WHERE world_id=$1 ORDER BY started_at DESC,id LIMIT 20`, s.World)
	queueList("budgets", `SELECT region_id,allocated_minor,committed_minor,spent_minor FROM economy.government_budgets WHERE world_id=$1 ORDER BY region_id`, s.World)
	queueList("feed", `SELECT event_id,event_type,payload,published_at FROM economy.event_feed WHERE world_id=$1 AND event_type IN ('MARKET_TRADE','ECONOMY_TICK','PUBLIC_PROJECT_COMPLETED','ECONOMY_ACTIVATED') ORDER BY published_at DESC,event_id LIMIT 10`, s.World)
	queue("cpi", `SELECT jsonb_build_object('index_bp',COALESCE(sum(price_minor*10000/c.base_price_minor)/NULLIF(count(*),0),10000),'stale',COALESCE(bool_or(h.stale),true)) FROM (SELECT DISTINCT ON(region_id,commodity) commodity,price_minor,stale FROM economy.market_price_history WHERE world_id=$1 AND commodity IN ('FOOD','VEGETABLE') ORDER BY region_id,commodity,tick_no DESC) h JOIN economy.commodities c ON c.code=h.commodity`, s.World)
	if region != "" {
		queueList("orders", `SELECT id,actor_id,commodity,side,price_minor,quantity,remaining,sequence,status FROM economy.market_orders WHERE world_id=$1 AND region_id=$2 AND ($3='' OR commodity=$3) AND status='open' ORDER BY side,CASE WHEN side='buy' THEN -price_minor ELSE price_minor END,sequence LIMIT 200`, s.World, region, commodity)
		queueList("trades", `SELECT id,commodity,quantity,price_minor,fee_minor,created_at FROM economy.market_trades WHERE world_id=$1 AND region_id=$2 AND ($3='' OR commodity=$3) ORDER BY created_at DESC,id LIMIT 20`, s.World, region, commodity)
	}
	if player != "" {
		private := []struct{ name, sql string }{
			{"actors", `SELECT a.id,a.kind,a.name,a.region_id,a.owner_id,m.balance_minor,(SELECT COALESCE(sum(balance_minor),0) FROM economy.money_accounts e WHERE e.actor_id=a.id AND e.purpose<>'cash') AS escrow_minor FROM economy.actors a JOIN economy.money_accounts m ON m.actor_id=a.id AND m.purpose='cash' WHERE a.world_id=$1 AND (a.id=$2 OR a.owner_id=$2) ORDER BY a.kind DESC,a.name`},
			{"inventory", `SELECT actor_id,region_id,commodity,bucket,quantity,value_minor FROM economy.inventory_balances WHERE world_id=$1 AND actor_id IN (SELECT id FROM economy.actors WHERE id=$2 OR owner_id=$2) AND quantity>0 ORDER BY actor_id,region_id,commodity,bucket`},
			{"my_orders", `SELECT id,actor_id,region_id,commodity,side,price_minor,quantity,remaining,sequence,status,created_at FROM economy.market_orders WHERE world_id=$1 AND actor_id IN (SELECT id FROM economy.actors WHERE id=$2 OR owner_id=$2) ORDER BY sequence DESC LIMIT 30`},
			{"jobs", `SELECT id,business_id,recipe,batches,output_quantity,wage_minor,status,finish_at FROM economy.production_jobs WHERE world_id=$1 AND business_id IN (SELECT id FROM economy.actors WHERE owner_id=$2) ORDER BY started_at DESC,id LIMIT 30`},
			{"work", `SELECT id,employer_id,wage_minor,starts_at,ends_at,status FROM economy.employment_contracts WHERE world_id=$1 AND employee_id=$2 ORDER BY starts_at DESC LIMIT 10`},
			{"shipments", `SELECT s.id,s.actor_id,s.route_id,r.source_id,r.destination_id,s.commodity,s.quantity,s.cost_minor,s.route_version,s.road_factor_bp,s.status,s.arrives_at FROM economy.shipments s JOIN economy.routes r ON r.id=s.route_id WHERE s.world_id=$1 AND s.actor_id IN (SELECT id FROM economy.actors WHERE id=$2 OR owner_id=$2) ORDER BY s.departed_at DESC,s.id LIMIT 30`},
			{"ledger", `SELECT j.id,j.reason,j.created_at,m.actor_id,m.purpose,e.amount_minor FROM economy.ledger_entries e JOIN economy.journals j ON j.id=e.journal_id JOIN economy.money_accounts m ON m.id=e.account_id WHERE e.world_id=$1 AND m.actor_id IN (SELECT id FROM economy.actors WHERE id=$2 OR owner_id=$2) ORDER BY e.id DESC LIMIT 40`},
			{"reports", `SELECT a.id AS actor_id,
 (SELECT COALESCE(sum(t.quantity*t.price_minor-t.fee_minor),0) FROM economy.market_trades t JOIN economy.market_orders o ON o.id=t.sell_order WHERE o.actor_id=a.id) AS sales_net_minor,
 (SELECT COALESCE(sum(t.seller_cost_minor),0) FROM economy.market_trades t JOIN economy.market_orders o ON o.id=t.sell_order WHERE o.actor_id=a.id) AS cogs_minor,
 (SELECT COALESCE(sum(i.value_minor),0) FROM economy.inventory_balances i WHERE i.actor_id=a.id) AS inventory_value_minor,
 (SELECT COALESCE(sum(j.wage_minor),0) FROM economy.production_jobs j WHERE j.business_id=a.id AND j.status='completed') AS production_wages_minor,
 (SELECT COALESCE(sum(sh.cost_minor),0) FROM economy.shipments sh WHERE sh.actor_id=a.id) AS freight_paid_minor
 FROM economy.actors a WHERE a.world_id=$1 AND a.owner_id=$2 ORDER BY a.id`},
		}
		for _, q := range private {
			queueList(q.name, q.sql, s.World, player)
		}
	}
	results := tx.SendBatch(ctx, batch)
	defer results.Close()
	for _, name := range fields {
		var raw json.RawMessage
		if err = results.QueryRow().Scan(&raw); err != nil {
			return nil, err
		}
		out[name] = raw
	}
	if err = results.Close(); err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}
