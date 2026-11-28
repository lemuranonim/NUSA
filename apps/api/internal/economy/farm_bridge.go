package economy

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Farm operations share the command's transaction and the existing asset ledger.
func (s *Store) PayFarmLease(ctx context.Context, tx pgx.Tx, actor, region, reference string, amount int64) (string, error) {
	if amount != 30 {
		return "", ErrInvalid
	}
	key := "farm-lease:" + reference
	err := s.transfer(ctx, tx, key, "FARM_LAND_LEASE", account(actor), account(treasury(s.World, region)), amount)
	return id(s.World + ":journal:" + key), err
}

func (s *Store) ConsumeFarmSeed(ctx context.Context, tx pgx.Tx, actor, region, cycle string) (int64, int64, error) {
	cost, err := s.take(ctx, tx, actor, region, "GRAIN", "available", 1, "FARM_SEED_USE", cycle)
	if err != nil {
		return 0, 0, err
	}
	var movement int64
	err = tx.QueryRow(ctx, "SELECT id FROM economy.inventory_movements WHERE world_id=$1 AND actor_id=$2 AND reason='FARM_SEED_USE' AND reference=$3", s.World, actor, cycle).Scan(&movement)
	return cost, movement, err
}

func (s *Store) CreditFarmHarvest(ctx context.Context, tx pgx.Tx, actor, region, cycle string, quantity int64, now time.Time) (int64, error) {
	var cost int64
	err := tx.QueryRow(ctx, `SELECT seed_cost_minor FROM life.crop_cycles
 WHERE world_id=$1 AND actor_id=$2 AND region_id=$3 AND id=$4 AND status='planted'
 AND output_quantity=$5 AND ready_at<=$6`, s.World, actor, region, cycle, quantity, now.UTC()).Scan(&cost)
	if err != nil {
		return 0, err
	}
	if err = s.movement(ctx, tx, actor, region, "GRAIN", "available", quantity, cost, "FARM_HARVEST", cycle); err != nil {
		return 0, err
	}
	var movement int64
	err = tx.QueryRow(ctx, "SELECT id FROM economy.inventory_movements WHERE world_id=$1 AND actor_id=$2 AND reason='FARM_HARVEST' AND reference=$3", s.World, actor, cycle).Scan(&movement)
	return movement, err
}
