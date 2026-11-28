package postgres

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
)

// ApplyPublicEffect is the World boundary used by approved, verified projects.
// Callers coordinate this with ledger/project/audit in one transaction.
func (r *Repository) ApplyPublicEffect(ctx context.Context, tx pgx.Tx, world, region, template string) error {
	infrastructure, services := 0, 0
	switch template {
	case "ROAD_UPGRADE":
		infrastructure = 2
	case "IRRIGATION":
		infrastructure = 1
		tag, err := tx.Exec(ctx, "UPDATE world.region_resources SET max_quantity=max_quantity+100,regeneration_per_tick=regeneration_per_tick+5 WHERE region_id=$1 AND resource_code='WATER' AND EXISTS(SELECT 1 FROM world.regions WHERE id=$1 AND world_id=$2)", region, world)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return fmt.Errorf("water resource missing")
		}
	case "MARKET_FACILITY":
		infrastructure = 1
		services = 5
	case "PUBLIC_WORK":
		services = 1
	default:
		return fmt.Errorf("unknown public effect")
	}
	tag, err := tx.Exec(ctx, "UPDATE world.region_states SET infrastructure=LEAST(100,infrastructure+$3),public_services=LEAST(100,public_services+$4),version=version+1 WHERE region_id=$1 AND EXISTS(SELECT 1 FROM world.regions WHERE id=$1 AND world_id=$2)", region, world, infrastructure, services)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("invalid effect region")
	}
	_, err = tx.Exec(ctx, "UPDATE world.worlds SET state_version=state_version+1 WHERE id=$1", world)
	return err
}
