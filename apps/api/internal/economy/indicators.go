package economy

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
)

func (s *Store) priceHistory(ctx context.Context, tx pgx.Tx, tick int64) error {
	_, err := tx.Exec(ctx, `INSERT INTO economy.market_price_history(world_id,region_id,commodity,tick_no,price_minor,volume,stale)
 SELECT $1,r.id,c.code,$2,
 COALESCE((SELECT sum(t.quantity*t.price_minor)/NULLIF(sum(t.quantity),0) FROM economy.market_trades t WHERE t.world_id=$1 AND t.region_id=r.id AND t.commodity=c.code AND t.economic_tick=$2),
 (SELECT h.price_minor FROM economy.market_price_history h WHERE h.world_id=$1 AND h.region_id=r.id AND h.commodity=c.code ORDER BY tick_no DESC LIMIT 1),c.base_price_minor),
 COALESCE((SELECT sum(t.quantity) FROM economy.market_trades t WHERE t.world_id=$1 AND t.region_id=r.id AND t.commodity=c.code AND t.economic_tick=$2),0),
 NOT EXISTS(SELECT 1 FROM economy.market_trades t WHERE t.world_id=$1 AND t.region_id=r.id AND t.commodity=c.code AND t.economic_tick=$2)
 FROM world.regions r CROSS JOIN economy.commodities c WHERE r.world_id=$1 AND r.region_type IN ('village','urban_village')`, s.World, tick)
	return err
}

// Inspector exposes aggregates, never session material or private player balances.
func (s *Store) Inspector(ctx context.Context) (json.RawMessage, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	out, err := s.inspectorTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}
func (s *Store) inspectorTx(ctx context.Context, tx pgx.Tx) (json.RawMessage, error) {
	out, err := data(ctx, tx, `SELECT jsonb_build_object(
 'unbalanced_journals',(SELECT count(*) FROM (SELECT journal_id FROM economy.ledger_entries WHERE world_id=$1 GROUP BY journal_id HAVING sum(amount_minor)<>0) t),
 'balance_mismatches',(SELECT count(*) FROM economy.money_accounts m WHERE m.world_id=$1 AND m.balance_minor<>(SELECT COALESCE(sum(amount_minor),0) FROM economy.ledger_entries e WHERE e.account_id=m.id)),
 'inventory_mismatches',(SELECT count(*) FROM economy.inventory_balances b WHERE b.world_id=$1 AND b.quantity<>(SELECT COALESCE(sum(quantity_delta),0) FROM economy.inventory_movements m WHERE m.actor_id=b.actor_id AND m.region_id=b.region_id AND m.commodity=b.commodity AND m.bucket=b.bucket)),
 'npc_liquidity_minor',(SELECT COALESCE(sum(m.balance_minor),0) FROM economy.money_accounts m JOIN economy.actors a ON a.id=m.actor_id WHERE m.world_id=$1 AND a.kind IN ('household','business') AND a.owner_id IS NULL AND m.purpose='cash'),
 'top_player_cash_share_bp',(SELECT COALESCE(max(balance_minor)*10000/NULLIF(sum(balance_minor),0),0) FROM economy.money_accounts m JOIN economy.actors a ON a.id=m.actor_id WHERE m.world_id=$1 AND a.kind='player' AND m.purpose='cash'),
 'trade_velocity_bp',(SELECT COALESCE(sum(quantity*price_minor),0)*10000/(SELECT GREATEST(1,sum(balance_minor)) FROM economy.money_accounts WHERE world_id=$1 AND NOT monetary_control) FROM economy.market_trades WHERE world_id=$1 AND economic_tick>(SELECT GREATEST(0,last_tick-4) FROM economy.states WHERE world_id=$1)),
 'employed_npcs',(SELECT COALESCE(sum(employed_count),0) FROM world.population_cohorts p JOIN world.regions r ON r.id=p.region_id WHERE r.world_id=$1),
 'working_age_npcs',(SELECT COALESCE(sum(working_age_count),0) FROM world.population_cohorts p JOIN world.regions r ON r.id=p.region_id WHERE r.world_id=$1),
 'public_committed_minor',(SELECT COALESCE(sum(committed_minor),0) FROM economy.government_budgets WHERE world_id=$1),
 'public_spent_minor',(SELECT COALESCE(sum(spent_minor),0) FROM economy.government_budgets WHERE world_id=$1),
 'pending_outbox',(SELECT count(*) FROM economy.outbox_events WHERE world_id=$1 AND published_at IS NULL)
 )`, s.World)
	if err != nil {
		return nil, err
	}
	return out, nil
}
