package economy

import (
	"context"
	"github.com/jackc/pgx/v5"
)

// Personal harvest is credited only by the internal life worker after the
// persisted job has consumed regional resources and reached its finish time.
func (s *Store) PersonalHarvest(ctx context.Context, tx pgx.Tx, actor, region, ref string, quantity int64) (int64, error) {
	if quantity < 1 || quantity > 20 {
		return 0, ErrInvalid
	}
	var valid bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM life.jobs WHERE id=$1 AND world_id=$2 AND actor_id=$3 AND region_id=$4 AND kind='harvest' AND status='running' AND output_quantity=$5 AND water_used>0)`, ref, s.World, actor, region, quantity).Scan(&valid); err != nil {
		return 0, err
	}
	if !valid {
		return 0, ErrForbidden
	}
	if err := s.movement(ctx, tx, actor, region, "GRAIN", "available", quantity, 0, "PERSONAL_HARVEST", ref); err != nil {
		return 0, err
	}
	var movement int64
	err := tx.QueryRow(ctx, "SELECT id FROM economy.inventory_movements WHERE world_id=$1 AND actor_id=$2 AND reference=$3 AND quantity_delta>0 ORDER BY id LIMIT 1", s.World, actor, ref).Scan(&movement)
	return movement, err
}
