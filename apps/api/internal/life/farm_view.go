package life

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *Service) FarmView(ctx context.Context, actor string, now time.Time) (map[string]any, error) {
	tx, err := s.Economy.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = s.active(ctx, tx, actor); err != nil {
		return nil, err
	}
	if err = checkFarmRules(ctx, tx); err != nil {
		return nil, err
	}
	region, err := s.farmHome(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	available, err := s.farmAvailable(ctx, tx, region, now)
	if err != nil {
		return nil, err
	}
	result := map[string]any{"actor_id": actor, "world_id": s.World, "home_region_id": region,
		"server_time": now.UTC(), "rules": FarmRuleset(), "available_plots": max(0, available)}
	queries := []struct {
		key, sql string
		args     []any
	}{
		{"home", `SELECT r.id region_id,r.name region_name,m.balance_minor wallet_minor,
 COALESCE((SELECT quantity FROM economy.inventory_balances WHERE actor_id=$2 AND region_id=$1 AND commodity='GRAIN' AND bucket='available'),0) grain_available,
 (SELECT quantity FROM world.region_resources WHERE region_id=$1 AND resource_code='WATER') water_available
 FROM world.regions r JOIN economy.money_accounts m ON m.actor_id=$2 AND m.purpose='cash' WHERE r.id=$1`, []any{region, actor}},
		{"quotes", `WITH book AS (SELECT side,price_minor,remaining,
 dense_rank() OVER(PARTITION BY side ORDER BY CASE WHEN side='buy' THEN -price_minor ELSE price_minor END) rank
 FROM economy.market_orders o WHERE world_id=$1 AND region_id=$3 AND commodity='GRAIN' AND status='open'
 AND COALESCE((SELECT owner_id FROM economy.actors WHERE id=o.actor_id),o.actor_id)<>$2)
 SELECT side,price_minor,sum(remaining) quantity FROM book WHERE rank=1 GROUP BY side,price_minor ORDER BY side`, []any{s.World, actor, region}},
		{"plots", `SELECT p.id,p.plot_no,p.region_id,r.name region_name,p.lease_ends_at,p.created_at,
 COALESCE(c.id::text,'') cycle_id,CASE WHEN c.id IS NULL THEN 'empty' WHEN c.ready_at<=$3 THEN 'ready' ELSE 'growing' END crop_status,
 c.planted_at,c.ready_at,COALESCE(c.output_quantity,0) output_quantity,
 COALESCE((SELECT quantity FROM economy.inventory_balances WHERE actor_id=$2 AND region_id=p.region_id AND commodity='GRAIN' AND bucket='available'),0) grain_available
 FROM life.farm_plots p JOIN world.regions r ON r.id=p.region_id
 LEFT JOIN life.crop_cycles c ON c.plot_id=p.id AND c.status='planted'
 WHERE p.world_id=$1 AND p.actor_id=$2 ORDER BY (p.lease_ends_at>$3 OR c.id IS NOT NULL) DESC,p.plot_no DESC LIMIT 30`, []any{s.World, actor, now.UTC()}},
		{"history", `SELECT c.id,c.plot_id,p.plot_no,c.region_id,r.name region_name,c.status,c.planted_at,c.ready_at,c.harvested_at,c.output_quantity
 FROM life.crop_cycles c JOIN life.farm_plots p ON p.id=c.plot_id JOIN world.regions r ON r.id=c.region_id
 WHERE c.world_id=$1 AND c.actor_id=$2 ORDER BY c.planted_at DESC,c.id LIMIT 15`, []any{s.World, actor}},
		{"leases", `SELECT l.id,p.plot_no,l.starts_at,l.ends_at,l.paid_minor,l.journal_id FROM life.farm_leases l
 JOIN life.farm_plots p ON p.id=l.plot_id WHERE l.world_id=$1 AND l.actor_id=$2 ORDER BY l.created_at DESC,l.id LIMIT 10`, []any{s.World, actor}},
	}
	batch := &pgx.Batch{}
	for _, query := range queries {
		batch.Queue("SELECT COALESCE(jsonb_agg(to_jsonb(v)),'[]') FROM ("+query.sql+") v", query.args...)
	}
	rows := tx.SendBatch(ctx, batch)
	for _, query := range queries {
		var raw json.RawMessage
		if err = rows.QueryRow().Scan(&raw); err != nil {
			_ = rows.Close()
			return nil, err
		}
		result[query.key] = raw
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	return result, tx.Commit(ctx)
}
