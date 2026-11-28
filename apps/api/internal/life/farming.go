package life

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"nusa/api/internal/economy"
)

var ErrCropNotReady = errors.New("crop_not_ready")

type FarmRules struct {
	Version       string `json:"version"`
	Commodity     string `json:"commodity"`
	MaxPlots      int    `json:"max_plots"`
	LeaseSeconds  int64  `json:"lease_seconds"`
	LeaseMinor    int64  `json:"lease_minor"`
	RenewWindow   int64  `json:"renew_window_seconds"`
	GrowthSeconds int64  `json:"growth_seconds"`
	SeedQuantity  int64  `json:"seed_quantity"`
	Water         int64  `json:"water"`
	PlantEnergy   int    `json:"plant_energy"`
	HarvestEnergy int    `json:"harvest_energy"`
	HarvestXP     int    `json:"harvest_xp"`
}

func FarmRuleset() FarmRules {
	return FarmRules{"0.8.0-agriculture.1", "GRAIN", 3, 7 * 86400, 30, 86400, 300, 1, 2, 5, 5, 15}
}

func checkFarmRules(ctx context.Context, tx pgx.Tx) error {
	raw, err := json.Marshal(FarmRuleset())
	if err != nil {
		return err
	}
	var match bool
	err = tx.QueryRow(ctx, "SELECT parameters=$2::jsonb FROM life.farm_rulesets WHERE version=$1", FarmRuleset().Version, raw).Scan(&match)
	if err != nil {
		return err
	}
	if !match {
		return economy.ErrConflict
	}
	return nil
}

func (s *Service) farmHome(ctx context.Context, tx pgx.Tx, actor string) (string, error) {
	var region string
	err := tx.QueryRow(ctx, "SELECT region_id::text FROM social.residencies WHERE actor_id=$1 AND ended_at IS NULL", actor).Scan(&region)
	return region, err
}

func (s *Service) farmAvailable(ctx context.Context, tx pgx.Tx, region string, now time.Time) (int64, error) {
	var available int64
	err := tx.QueryRow(ctx, `SELECT quantity
 - (SELECT count(*) FROM life.farm_plots p WHERE p.world_id=$1 AND p.region_id=$2 AND
    (p.lease_ends_at>$3 OR EXISTS(SELECT 1 FROM life.crop_cycles c WHERE c.plot_id=p.id AND c.status='planted')))
 - COALESCE((SELECT sum(capacity_units) FROM economy.production_jobs WHERE world_id=$1 AND region_id=$2 AND capacity_code='FARM_LAND' AND status='running'),0)
 FROM world.region_resources WHERE region_id=$2 AND resource_code='FARM_LAND'`, s.World, region, now.UTC()).Scan(&available)
	return available, err
}

// Empty plotID acquires a new plot. Renewal is available during the final day.
func (s *Service) LeaseFarmPlot(ctx context.Context, actor, key, plotID string, now time.Time) ([]byte, error) {
	return s.Economy.Command(ctx, actor, key, "farm.lease", plotID, func(tx pgx.Tx) (any, error) {
		if err := s.ensure(ctx, tx, actor, now); err != nil {
			return nil, err
		}
		if err := checkFarmRules(ctx, tx); err != nil {
			return nil, err
		}
		region, err := s.farmHome(ctx, tx, actor)
		if err != nil {
			return nil, err
		}
		rules := FarmRuleset()
		starts := now.UTC()
		plot := plotID
		needsCapacity := true
		if plot != "" {
			var plotRegion string
			var ends time.Time
			var growing bool
			err = tx.QueryRow(ctx, `SELECT region_id::text,lease_ends_at,
 EXISTS(SELECT 1 FROM life.crop_cycles WHERE plot_id=p.id AND status='planted')
 FROM life.farm_plots p WHERE world_id=$1 AND actor_id=$2 AND id=$3`, s.World, actor, plot).Scan(&plotRegion, &ends, &growing)
			if err != nil {
				return nil, err
			}
			if plotRegion != region || ends.After(now.Add(time.Duration(rules.RenewWindow)*time.Second)) {
				return nil, economy.ErrConflict
			}
			needsCapacity = !ends.After(now) && !growing
			if ends.After(starts) {
				starts = ends
			}
		}
		if needsCapacity {
			var active int
			err = tx.QueryRow(ctx, `SELECT count(*) FROM life.farm_plots p WHERE world_id=$1 AND actor_id=$2 AND
 (lease_ends_at>$3 OR EXISTS(SELECT 1 FROM life.crop_cycles c WHERE c.plot_id=p.id AND c.status='planted'))`, s.World, actor, now.UTC()).Scan(&active)
			if err != nil {
				return nil, err
			}
			available, err := s.farmAvailable(ctx, tx, region, now)
			if err != nil {
				return nil, err
			}
			if active >= rules.MaxPlots || available < 1 {
				return nil, economy.ErrCapacity
			}
		}
		if plot == "" {
			plot = id(actor + ":farm-plot:" + key)
			_, err = tx.Exec(ctx, `INSERT INTO life.farm_plots(id,world_id,actor_id,region_id,plot_no,lease_ends_at,created_at)
 SELECT $1,$2,$3,$4,COALESCE(max(plot_no),0)+1,$5,$5 FROM life.farm_plots WHERE actor_id=$3`, plot, s.World, actor, region, now.UTC())
			if err != nil {
				return nil, err
			}
		}
		lease := id(actor + ":farm-lease:" + key)
		journal, err := s.Economy.PayFarmLease(ctx, tx, actor, region, lease, rules.LeaseMinor)
		if err != nil {
			return nil, err
		}
		ends := starts.Add(time.Duration(rules.LeaseSeconds) * time.Second)
		_, err = tx.Exec(ctx, `INSERT INTO life.farm_leases(id,world_id,actor_id,region_id,plot_id,starts_at,ends_at,paid_minor,journal_id,ruleset_version,created_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, lease, s.World, actor, region, plot, starts, ends, rules.LeaseMinor, journal, rules.Version, now.UTC())
		return map[string]any{"plot_id": plot, "lease_ends_at": ends, "paid_minor": rules.LeaseMinor}, err
	})
}

func (s *Service) farmLabor(ctx context.Context, tx pgx.Tx, actor, kind, ref string, now time.Time) error {
	if s.Economy.PublicWorkBusy != nil {
		busy, err := s.Economy.PublicWorkBusy(ctx, tx, actor)
		if err != nil {
			return err
		}
		if busy {
			return economy.ErrCapacity
		}
	}
	return s.spend(ctx, tx, actor, kind, ref, now)
}

func (s *Service) PlantFarm(ctx context.Context, actor, key, plot string, now time.Time) ([]byte, error) {
	return s.Economy.Command(ctx, actor, key, "farm.plant", plot, func(tx pgx.Tx) (any, error) {
		if err := s.ensure(ctx, tx, actor, now); err != nil {
			return nil, err
		}
		if err := checkFarmRules(ctx, tx); err != nil {
			return nil, err
		}
		rules := FarmRuleset()
		ready := now.UTC().Add(time.Duration(rules.GrowthSeconds) * time.Second)
		var region string
		var ends time.Time
		var planted bool
		err := tx.QueryRow(ctx, `SELECT region_id::text,lease_ends_at,
 EXISTS(SELECT 1 FROM life.crop_cycles WHERE plot_id=p.id AND status='planted')
 FROM life.farm_plots p WHERE world_id=$1 AND actor_id=$2 AND id=$3`, s.World, actor, plot).Scan(&region, &ends, &planted)
		if err != nil {
			return nil, err
		}
		home, err := s.farmHome(ctx, tx, actor)
		if err != nil {
			return nil, err
		}
		if region != home || ends.Before(ready) || planted {
			return nil, economy.ErrConflict
		}
		cycle := id(actor + ":farm-cycle:" + key)
		if err = s.farmLabor(ctx, tx, actor, "farm_plant", cycle, now); err != nil {
			return nil, err
		}
		cost, movement, err := s.Economy.ConsumeFarmSeed(ctx, tx, actor, region, cycle)
		if err != nil {
			return nil, err
		}
		var soil, weather, infrastructure, skill int
		err = tx.QueryRow(ctx, `SELECT (SELECT quantity FROM world.region_resources WHERE region_id=$1 AND resource_code='SOIL_QUALITY'),
 weather,infrastructure,(SELECT agriculture FROM life.profiles WHERE actor_id=$2)
 FROM world.region_states WHERE region_id=$1`, region, actor).Scan(&soil, &weather, &infrastructure, &skill)
		if err != nil {
			return nil, err
		}
		quantity := max(2, min(20, economy.Yield(5, 1, soil, weather, infrastructure, true)+int64(min(2, skill/10))))
		water, err := tx.Exec(ctx, "UPDATE world.region_resources SET quantity=quantity-$2 WHERE region_id=$1 AND resource_code='WATER' AND quantity>=$2", region, rules.Water)
		if err != nil {
			return nil, err
		}
		if water.RowsAffected() != 1 {
			return nil, economy.ErrCapacity
		}
		_, err = tx.Exec(ctx, `INSERT INTO life.crop_cycles(id,world_id,actor_id,region_id,plot_id,ruleset_version,commodity,status,planted_at,ready_at,output_quantity,seed_cost_minor,seed_movement_id)
 VALUES($1,$2,$3,$4,$5,$6,'GRAIN','planted',$7,$8,$9,$10,$11)`, cycle, s.World, actor, region, plot, rules.Version, now.UTC(), ready, quantity, cost, movement)
		if err != nil {
			return nil, err
		}
		_, err = tx.Exec(ctx, "UPDATE world.worlds SET state_version=state_version+1 WHERE id=$1", s.World)
		if err != nil {
			return nil, err
		}
		_, err = tx.Exec(ctx, "UPDATE world.region_states SET version=version+1 WHERE region_id=$1", region)
		return map[string]any{"cycle_id": cycle, "plot_id": plot, "ready_at": ready, "output_quantity": quantity}, err
	})
}

func (s *Service) HarvestFarm(ctx context.Context, actor, key, cycle string, now time.Time) ([]byte, error) {
	return s.Economy.Command(ctx, actor, key, "farm.harvest", cycle, func(tx pgx.Tx) (any, error) {
		if err := s.ensure(ctx, tx, actor, now); err != nil {
			return nil, err
		}
		if err := checkFarmRules(ctx, tx); err != nil {
			return nil, err
		}
		var region, status string
		var ready time.Time
		var quantity int64
		err := tx.QueryRow(ctx, `SELECT region_id::text,status,ready_at,output_quantity FROM life.crop_cycles
 WHERE world_id=$1 AND actor_id=$2 AND id=$3`, s.World, actor, cycle).Scan(&region, &status, &ready, &quantity)
		if err != nil {
			return nil, err
		}
		if status != "planted" {
			return nil, economy.ErrConflict
		}
		if now.Before(ready) {
			return nil, ErrCropNotReady
		}
		if err = s.farmLabor(ctx, tx, actor, "farm_harvest", cycle, now); err != nil {
			return nil, err
		}
		movement, err := s.Economy.CreditFarmHarvest(ctx, tx, actor, region, cycle, quantity, now)
		if err != nil {
			return nil, err
		}
		_, err = tx.Exec(ctx, "UPDATE life.crop_cycles SET status='harvested',harvested_at=$2,harvest_movement_id=$3 WHERE id=$1", cycle, now.UTC(), movement)
		if err != nil {
			return nil, err
		}
		if err = s.award(ctx, tx, actor, "farm_harvest", cycle, "agriculture", FarmRuleset().HarvestXP, 1, now); err != nil {
			return nil, err
		}
		return map[string]any{"cycle_id": cycle, "status": "harvested", "quantity": quantity, "xp": FarmRuleset().HarvestXP}, nil
	})
}
