package economy

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"nusa/api/internal/world/domain"
	"time"
)

type ProductionInput struct {
	Recipe                                      Recipe
	Capacity, Labor, Cash, Input, Water, Forest int64
	Soil, Weather, Infrastructure               int
	ModifierBP                                  int64
}
type ProductionPlan struct{ Batches, Output, Wage, Input, Water, Forest int64 }

// PlanProduction is a pure integer calculation. Unfunded capacity never produces.
func PlanProduction(in ProductionInput) ProductionPlan {
	r := in.Recipe
	if r.Wage < 1 || in.ModifierBP < 0 || in.ModifierBP > 20000 {
		return ProductionPlan{}
	}
	n := min(in.Capacity, in.Labor, in.Cash/r.Wage)
	if r.InputQuantity > 0 {
		n = min(n, in.Input/r.InputQuantity)
	}
	if r.Water > 0 {
		n = min(n, in.Water/r.Water)
	}
	if r.Forest > 0 {
		n = min(n, in.Forest/r.Forest)
	}
	if n <= 0 {
		return ProductionPlan{}
	}
	q := Yield(r.Output, n, in.Soil, in.Weather, in.Infrastructure, r.Code == "GRAIN" || r.Code == "VEGETABLE") * in.ModifierBP / 10000
	if q == 0 {
		return ProductionPlan{}
	}
	return ProductionPlan{n, q, n * r.Wage, n * r.InputQuantity, n * r.Water, n * r.Forest}
}
func (s *Store) Tick(ctx context.Context, tx pgx.Tx, next *domain.Snapshot) error {
	if next.World.ID != s.World {
		return ErrInvalid
	}
	var last int64
	if err := tx.QueryRow(ctx, "SELECT last_tick FROM economy.states WHERE world_id=$1", s.World).Scan(&last); err != nil {
		return err
	}
	tick := next.World.LastTick
	if tick != last+1 {
		return fmt.Errorf("economic tick sequence mismatch: %d to %d", last, tick)
	}
	at := next.World.EpochAt.Add(time.Duration(tick*next.World.TickSeconds) * time.Second)
	// World-time advancement never completes real-time player jobs or shipments.
	// Those use the separate durable worker and its real UTC clock.
	produced, wages, totalDemand, totalConsumed := int64(0), int64(0), int64(0), int64(0)
	quantities := map[string]*domain.Resource{}
	states := map[string]*domain.RegionState{}
	for i := range next.Resources {
		r := &next.Resources[i]
		quantities[r.RegionID+":"+r.Code] = r
	}
	for i := range next.States {
		r := &next.States[i]
		states[r.RegionID] = r
	}
	resource := func(region, code string) int64 {
		if r := quantities[region+":"+code]; r != nil {
			return r.Quantity
		}
		return 0
	}
	basePrice := map[string]int64{"GRAIN": 12, "VEGETABLE": 16, "LUMBER": 20, "FOOD": 24, "TOOLS": 45}
	// Stable region/recipe order is part of this version's contract.
	for _, region := range next.Canonical().Regions {
		if !domain.Leaf(region.Type) {
			continue
		}
		st := states[region.ID]
		regionWages := int64(0)
		agriculture, industry := int64(0), int64(0)
		for _, c := range next.Cohorts {
			if c.RegionID != region.ID {
				continue
			}
			if c.Group == "AGRICULTURE" {
				agriculture += c.Employed
			}
			if c.Group == "INDUSTRY" {
				industry += c.Employed
			}
		}
		for _, recipe := range s.Rules.Recipes {
			actor := npc(s.World, region.ID, recipe.Code)
			a, err := s.actor(ctx, tx, actor)
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "UPDATE economy.businesses SET status=CASE WHEN $2::bigint<$3::bigint THEN 'insolvent' ELSE 'active' END WHERE actor_id=$1", actor, a.Balance, recipe.Wage); err != nil {
				return err
			}
			available, value, err := s.stock(ctx, tx, actor, region.ID, recipe.Code, "available")
			if err != nil {
				return err
			}
			var reserved int64
			if err = tx.QueryRow(ctx, "SELECT COALESCE(sum(remaining),0) FROM economy.market_orders WHERE actor_id=$1 AND commodity=$2 AND side='sell' AND status='open'", actor, recipe.Code).Scan(&reserved); err != nil {
				return err
			}
			// Target three world days; no unlimited production into a full warehouse.
			target := max(int64(60), (st.Population+99)/100*3)
			capacity := int64(12)
			if available+reserved >= target {
				capacity = 0
			}
			labor := agriculture / 3
			if recipe.Input != "" {
				labor = industry / 2
			}
			var playerPositions int64
			if err = tx.QueryRow(ctx, "SELECT count(*) FROM economy.employment_contracts WHERE employer_id=$1 AND status='running'", actor).Scan(&playerPositions); err != nil {
				return err
			}
			labor = max(int64(0), min(labor, 12)-playerPositions)
			input := int64(0)
			if recipe.Input != "" {
				input, _, err = s.stock(ctx, tx, actor, region.ID, recipe.Input, "available")
				if err != nil {
					return err
				}
			}
			capacity = min(capacity, resource(region.ID, recipe.Capacity))
			var activeCapacity int64
			if err = tx.QueryRow(ctx, "SELECT COALESCE(sum(capacity_units),0) FROM economy.production_jobs WHERE region_id=$1 AND capacity_code=$2 AND status='running'", region.ID, recipe.Capacity).Scan(&activeCapacity); err != nil {
				return err
			}
			capacity = min(capacity, max(int64(0), resource(region.ID, recipe.Capacity)-activeCapacity))
			modifier, err := s.modifier(ctx, tx, region.ID, recipe.Code, tick)
			if err != nil {
				return err
			}
			plan := PlanProduction(ProductionInput{recipe, capacity, labor, max(int64(0), a.Balance-5000), input, resource(region.ID, "WATER"), resource(region.ID, "FOREST"), int(resource(region.ID, "SOIL_QUALITY")), st.Weather, st.Infrastructure, modifier})
			ref := fmt.Sprintf("npc-production:%s:%d", actor, tick)
			if plan.Batches > 0 {
				inputCost := int64(0)
				if plan.Input > 0 {
					inputCost, err = s.take(ctx, tx, actor, region.ID, recipe.Input, "available", plan.Input, "PRODUCTION_INPUT", ref)
					if err != nil {
						return err
					}
				}
				if err = s.transfer(ctx, tx, ref, "NPC_WAGE", account(actor), account(household(s.World, region.ID)), plan.Wage); err != nil {
					return err
				}
				if err = s.movement(ctx, tx, actor, region.ID, recipe.Code, "available", plan.Output, inputCost+plan.Wage, "PRODUCTION_OUTPUT", ref); err != nil {
					return err
				}
				if plan.Water > 0 {
					quantities[region.ID+":WATER"].Quantity -= plan.Water
				}
				if plan.Forest > 0 {
					quantities[region.ID+":FOREST"].Quantity -= plan.Forest
				}
				produced += plan.Output
				wages += plan.Wage
				regionWages += plan.Wage
			}
			// Price responds to stock and actual executed prices, within bounded movement.
			price := basePrice[recipe.Code]
			var previous int64
			if err = tx.QueryRow(ctx, "SELECT COALESCE((SELECT price_minor FROM economy.market_orders WHERE actor_id=$1 AND side='sell' ORDER BY sequence DESC LIMIT 1),$2)", actor, price).Scan(&previous); err != nil {
				return err
			}
			q, cost, err := s.stock(ctx, tx, actor, region.ID, recipe.Code, "available")
			if err != nil {
				return err
			}
			available = q
			value = cost
			pressure := int64(0)
			if q+reserved < target {
				pressure = 1
			} else if q+reserved > target*2 {
				pressure = -1
			}
			price = max(int64(1), previous+pressure*max(int64(1), previous/10))
			if available > 0 {
				price = max(price, (value*105+available*100-1)/(available*100))
			}
			price = min(price, s.Rules.MaxPrice)
			if err = s.replaceNPCOffer(ctx, tx, actor, region.ID, recipe.Code, price, max(int64(10), target), tick, at); err != nil {
				return err
			}
		}
		// NPC businesses purchase real inputs through the same funded matching engine.
		for _, recipe := range s.Rules.Recipes {
			if recipe.Input == "" {
				continue
			}
			actor := npc(s.World, region.ID, recipe.Code)
			q, _, err := s.stock(ctx, tx, actor, region.ID, recipe.Input, "available")
			if err != nil {
				return err
			}
			need := max(int64(0), recipe.InputQuantity*36-q)
			if need == 0 {
				continue
			}
			limit, err := s.askLimit(ctx, tx, region.ID, recipe.Input)
			if err != nil {
				return err
			}
			a, err := s.actor(ctx, tx, actor)
			if err != nil {
				return err
			}
			need = min(need, max(int64(0), a.Balance-5000)/limit)
			if need > 0 {
				if _, err = s.placeOrder(ctx, tx, OrderRequest{Actor: actor, Region: region.ID, Commodity: recipe.Input, Side: "buy", Price: limit, Quantity: need, IOC: true}, fmt.Sprintf("npc-input:%s:%d", actor, tick), at); err != nil {
					return err
				}
			}
		}
		h := household(s.World, region.ID)
		demand := (st.Population + 99) / 100
		current, _, err := s.stock(ctx, tx, h, region.ID, "FOOD", "available")
		if err != nil {
			return err
		}
		need := max(int64(0), demand*3-current)
		if need > 0 {
			limit, err := s.askLimit(ctx, tx, region.ID, "FOOD")
			if err != nil {
				return err
			}
			a, err := s.actor(ctx, tx, h)
			if err != nil {
				return err
			}
			need = min(need, a.Balance/limit)
			if need > 0 {
				if _, err = s.placeOrder(ctx, tx, OrderRequest{Actor: h, Region: region.ID, Commodity: "FOOD", Side: "buy", Price: limit, Quantity: need, IOC: true}, fmt.Sprintf("npc-consumer:%s:%d", h, tick), at); err != nil {
					return err
				}
			}
		}
		q, _, err := s.stock(ctx, tx, h, region.ID, "FOOD", "available")
		if err != nil {
			return err
		}
		consumed := min(demand, q)
		if consumed > 0 {
			if _, err = s.take(ctx, tx, h, region.ID, "FOOD", "available", consumed, "CONSUMPTION", fmt.Sprintf("household:%s:%d", h, tick)); err != nil {
				return err
			}
		}
		coverage := int64(10000)
		if demand > 0 {
			coverage = consumed * 10000 / demand
		}
		targetWelfare := int(coverage / 100)
		st.Welfare = (st.Welfare*8 + targetWelfare*2) / 10
		if _, err = tx.Exec(ctx, "UPDATE economy.region_metrics SET tick_no=$2,food_demand=$3,food_consumed=$4,food_coverage_bp=$5,wages_minor=$6 WHERE region_id=$1", region.ID, tick, demand, consumed, coverage, regionWages); err != nil {
			return err
		}
		totalDemand += demand
		totalConsumed += consumed
		// Importing is a separate, paid shipment. Transit never counts as edible stock.
		if q-consumed < demand*2 {
			if err = s.importFood(ctx, tx, h, region.ID, demand*2-(q-consumed), tick, at); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec(ctx, "UPDATE economy.states SET last_tick=$2,version=version+1 WHERE world_id=$1", s.World, tick); err != nil {
		return err
	}
	if err := s.priceHistory(ctx, tx, tick); err != nil {
		return err
	}
	stateHash, err := s.StateHash(ctx, tx)
	if err != nil {
		return err
	}
	var supply, traded int64
	if err = tx.QueryRow(ctx, "SELECT COALESCE(sum(balance_minor),0) FROM economy.money_accounts WHERE world_id=$1 AND NOT monetary_control", s.World).Scan(&supply); err != nil {
		return err
	}
	if err = tx.QueryRow(ctx, "SELECT COALESCE(sum(quantity*price_minor),0) FROM economy.market_trades WHERE world_id=$1", s.World).Scan(&traded); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO economy.tick_history(world_id,tick_no,state_hash,money_supply_minor,food_demand,food_consumed,produced,wages_minor,traded_minor) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", s.World, tick, stateHash, supply, totalDemand, totalConsumed, produced, wages, traded); err != nil {
		return err
	}
	return s.event(ctx, tx, "ECONOMY_TICK", fmt.Sprint(tick), map[string]any{"state_hash": stateHash, "produced": produced, "food_consumed": totalConsumed})
}
func (s *Store) askLimit(ctx context.Context, tx pgx.Tx, region, code string) (int64, error) {
	var ask int64
	err := tx.QueryRow(ctx, "SELECT COALESCE(min(price_minor),100) FROM economy.market_orders WHERE world_id=$1 AND region_id=$2 AND commodity=$3 AND side='sell' AND status='open'", s.World, region, code).Scan(&ask)
	return min(s.Rules.MaxPrice, max(int64(1), (ask*110+99)/100)), err
}
func (s *Store) importFood(ctx context.Context, tx pgx.Tx, actor, dest string, need, tick int64, at time.Time) error {
	var transit int64
	if err := tx.QueryRow(ctx, "SELECT COALESCE(sum(s.quantity),0) FROM economy.shipments s JOIN economy.routes r ON r.id=s.route_id WHERE s.actor_id=$1 AND r.destination_id=$2 AND s.commodity='FOOD' AND s.status='in_transit'", actor, dest).Scan(&transit); err != nil {
		return err
	}
	need = max(int64(0), need-transit)
	if need == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, "SELECT r.id::text FROM economy.routes r WHERE r.world_id=$1 AND r.destination_id=$2 AND EXISTS(SELECT 1 FROM economy.market_orders o WHERE o.region_id=r.source_id AND o.commodity='FOOD' AND o.side='sell' AND o.status='open') ORDER BY r.distance,r.id", s.World, dest)
	if err != nil {
		return err
	}
	routes := []string{}
	for rows.Next() {
		var route string
		if err = rows.Scan(&route); err != nil {
			rows.Close()
			return err
		}
		routes = append(routes, route)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, routeID := range routes {
		if need == 0 {
			break
		}
		r, err := s.route(ctx, tx, routeID)
		if err != nil {
			return err
		}
		limit, err := s.askLimit(ctx, tx, r.Source, "FOOD")
		if err != nil {
			return err
		}
		a, err := s.actor(ctx, tx, actor)
		if err != nil {
			return err
		}
		perUnit := ShippingCost(0, r.Distance, 1, r.Rate, RoadFactor(r.Infrastructure))
		quantity := min(need, max(int64(0), a.Balance-r.Base)/(limit+perUnit))
		if quantity == 0 {
			continue
		}
		o, err := s.placeOrder(ctx, tx, OrderRequest{Actor: actor, Region: r.Source, Commodity: "FOOD", Side: "buy", Price: limit, Quantity: quantity, IOC: true}, fmt.Sprintf("npc-import:%s:%d:%s", actor, tick, routeID), at)
		if err != nil {
			return err
		}
		bought := o.Quantity - o.Remaining
		if bought == 0 {
			continue
		}
		if _, err = s.ship(ctx, tx, ShipmentRequest{actor, r.ID, "FOOD", bought, r.Version}, fmt.Sprintf("npc-import:%s:%d:%s", actor, tick, routeID), at); err != nil {
			return err
		}
		need -= bought
	}
	return nil
}

// Canonical relational state, excluding wall-clock metadata and outbox IDs.
// Real-time due dates remain included for replay when commands use the same clock.
func (s *Store) StateHash(ctx context.Context, tx pgx.Tx) (string, error) {
	tables := []struct{ name, columns, order string }{
		{"states", "world_id,ruleset_version,activation_tick,last_tick,sequence,version", "world_id"},
		{"actors", "id,kind,name,region_id,owner_id", "id"},
		{"money_accounts", "id,actor_id,purpose,balance_minor,monetary_control", "id"},
		{"inventory_balances", "actor_id,region_id,commodity,bucket,quantity,value_minor", "actor_id,region_id,commodity,bucket"},
		{"businesses", "actor_id,recipe,facility_capacity,employee_capacity,npc,status", "actor_id"},
		{"market_orders", "id,actor_id,region_id,commodity,side,price_minor,quantity,remaining,sequence,status", "sequence"},
		{"production_jobs", "id,business_id,recipe,batches,output_quantity,output_cost_minor,wage_minor,labor_units,capacity_code,capacity_units,status,started_at,finish_at", "id"},
		{"employment_contracts", "id,employer_id,employee_id,wage_minor,starts_at,ends_at,status", "id"},
		{"routes", "id,source_id,destination_id,distance,base_cost_minor,rate_minor,duration_seconds,infrastructure,version", "id"},
		{"shipments", "id,actor_id,route_id,commodity,quantity,inventory_value_minor,cost_minor,route_version,road_factor_bp,status,departed_at,arrives_at", "id"},
		{"region_metrics", "region_id,tick_no,food_demand,food_consumed,food_coverage_bp,wages_minor", "region_id"},
		{"inventory_reservations", "id,actor_id,region_id,commodity,kind,remaining", "id"},
		{"production_effects", "id,region_id,recipe,multiplier_bp,starts_tick,ends_tick,reason", "id"},
		{"market_price_history", "region_id,commodity,tick_no,price_minor,volume,stale", "region_id,commodity,tick_no"},
		{"government_budgets", "id,region_id,allocated_minor,committed_minor,spent_minor", "id"},
		{"public_projects", "id,region_id,proposer_id,route_id,budget_id,status,ceiling_minor,spent_minor,labor_wage_minor,labor_units,started_at,finish_at", "id"},
	}
	canonical := map[string]string{}
	for _, t := range tables {
		where := "world_id=$1"
		switch t.name {
		case "businesses":
			where = "actor_id IN (SELECT id FROM economy.actors WHERE world_id=$1)"
		case "region_metrics":
			where = "region_id IN (SELECT id FROM world.regions WHERE world_id=$1)"
		}
		var value string
		err := tx.QueryRow(ctx, "SELECT COALESCE(jsonb_agg(to_jsonb(t)),'[]'::jsonb)::text FROM (SELECT "+t.columns+" FROM economy."+t.name+" WHERE "+where+" ORDER BY "+t.order+") t", s.World).Scan(&value)
		if err != nil {
			return "", err
		}
		canonical[t.name] = value
	}
	return hash(canonical), nil
}
