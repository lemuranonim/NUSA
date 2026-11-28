package economy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"nusa/api/internal/core"
	"nusa/api/internal/platform/security"
	"nusa/api/internal/world/domain"
	"time"
)

type Store struct {
	Pool                 *pgxpool.Pool
	World                string
	Rules                Rules
	GovernanceEnabled    bool
	SocialEnabled        bool
	Activity             func(context.Context, string, time.Time) error
	ReadActivity         func(context.Context, string, time.Time) error
	FeePolicy            func(context.Context, pgx.Tx, string) (int64, error)
	PublicLabor          func(context.Context, pgx.Tx, string) (int64, error)
	PublicWorkBusy       func(context.Context, pgx.Tx, string) (bool, error)
	LegacyProjectSettled func(context.Context, pgx.Tx, string, int64, int64) error
	PersonalAction       func(context.Context, pgx.Tx, string, string, string, time.Time) error
	CharacterLevel       func(context.Context, pgx.Tx, string) (int, error)
	Security             *security.Policy
	CharacterCreated     func(context.Context, pgx.Tx, string, time.Time) error
}
type Entry struct {
	Account string
	Amount  int64
}

// Every writer locks world first. World ticks, player commands and durable jobs
// share this boundary; process-local mutexes are never relied upon for correctness.
func (s *Store) transaction(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var w string
	if err = tx.QueryRow(ctx, "SELECT id::text FROM world.worlds WHERE id=$1 FOR UPDATE", s.World).Scan(&w); err != nil {
		return err
	}
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (s *Store) Command(ctx context.Context, actor, key, op string, request any, fn func(pgx.Tx) (any, error)) (json.RawMessage, error) {
	if validateText(key, 100) != nil {
		return nil, ErrInvalid
	}
	fingerprint := hash(struct {
		Op      string
		Request any
	}{op, request})
	var response json.RawMessage
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		active, err := core.Active(ctx, tx, s.World, actor)
		if err != nil {
			return err
		}
		if !active {
			return ErrForbidden
		}
		if trace := security.Trace(ctx); trace != "" {
			if _, err := tx.Exec(ctx, "SELECT set_config('nusa.request_id',$1,true)", trace); err != nil {
				return err
			}
		}
		var existing string
		err = tx.QueryRow(ctx, "SELECT request_hash,response_body FROM core.command_requests WHERE world_id=$1 AND actor_id=$2 AND idempotency_key=$3 AND command_type IN ($4,'legacy') ORDER BY (command_type=$4) DESC LIMIT 1", s.World, actor, key, op).Scan(&existing, &response)
		if err == nil {
			if existing != fingerprint {
				return ErrConflict
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		value, err := fn(tx)
		if err != nil {
			return err
		}
		response, err = json.Marshal(value)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE economy.states SET version=version+1 WHERE world_id=$1", s.World); err != nil {
			return err
		}
		err = tx.QueryRow(ctx, "INSERT INTO core.command_requests(world_id,actor_id,command_type,idempotency_key,request_hash,response_body) VALUES($1,$2,$3,$4,$5,$6) RETURNING response_body", s.World, actor, op, key, fingerprint, response).Scan(&response)
		return err
	})
	return response, err
}
func (s *Store) owned(ctx context.Context, tx pgx.Tx, player, actor string) error {
	var ok bool
	err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM economy.actors WHERE world_id=$1 AND id=$2 AND (id=$3 OR owner_id=$3))", s.World, actor, player).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return nil
}
func (s *Store) leaf(ctx context.Context, tx pgx.Tx, region string) error {
	var ok bool
	err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM world.regions WHERE world_id=$1 AND id=$2 AND region_type IN ('village','urban_village'))", s.World, region).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrInvalid
	}
	return nil
}
func (s *Store) actor(ctx context.Context, tx pgx.Tx, actor string) (Actor, error) {
	var a Actor
	err := tx.QueryRow(ctx, "SELECT a.id::text,a.kind,a.name,COALESCE(a.region_id::text,''),COALESCE(a.owner_id::text,''),m.balance_minor FROM economy.actors a JOIN economy.money_accounts m ON m.actor_id=a.id AND m.purpose='cash' WHERE a.world_id=$1 AND a.id=$2", s.World, actor).Scan(&a.ID, &a.Kind, &a.Name, &a.Region, &a.Owner, &a.Balance)
	return a, err
}
func (s *Store) createActor(ctx context.Context, tx pgx.Tx, a Actor) error {
	_, err := tx.Exec(ctx, "INSERT INTO economy.actors(id,world_id,kind,name,region_id,owner_id) VALUES($1,$2,$3,$4,NULLIF($5,'')::uuid,NULLIF($6,'')::uuid)", a.ID, s.World, a.Kind, a.Name, a.Region, a.Owner)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO economy.money_accounts(id,world_id,actor_id,monetary_control) VALUES($1,$2,$3,$4)", account(a.ID), s.World, a.ID, a.Kind == "control")
	return err
}
func (s *Store) ensureEscrow(ctx context.Context, tx pgx.Tx, actor, ref string) (string, error) {
	a := escrow(actor, ref)
	_, err := tx.Exec(ctx, "INSERT INTO economy.money_accounts(id,world_id,actor_id,purpose) VALUES($1,$2,$3,$4) ON CONFLICT(id) DO NOTHING", a, s.World, actor, "escrow:"+ref)
	return a, err
}
func (s *Store) journal(ctx context.Context, tx pgx.Tx, key, reason string, entries ...Entry) error {
	var total int64
	filtered := []Entry{}
	for _, e := range entries {
		total += e.Amount
		if e.Amount != 0 {
			filtered = append(filtered, e)
		}
	}
	if total != 0 || len(filtered) < 2 {
		return fmt.Errorf("unbalanced journal: %s", key)
	}
	// Check funds before INSERT so rejected commands return a stable domain error.
	deltas := map[string]int64{}
	for _, e := range filtered {
		deltas[e.Account] += e.Amount
	}
	for a, delta := range deltas {
		if delta >= 0 {
			continue
		}
		var b int64
		var control bool
		if err := tx.QueryRow(ctx, "SELECT balance_minor,monetary_control FROM economy.money_accounts WHERE world_id=$1 AND id=$2", s.World, a).Scan(&b, &control); err != nil {
			return err
		}
		if !control && b+delta < 0 {
			return ErrFunds
		}
	}
	j := id(s.World + ":journal:" + key)
	if _, err := tx.Exec(ctx, "INSERT INTO economy.journals(id,world_id,journal_key,reason) VALUES($1,$2,$3,$4)", j, s.World, key, reason); err != nil {
		return err
	}
	// Debits precede credits; no account in these journals has offsetting duplicate entries.
	for _, e := range filtered {
		if _, err := tx.Exec(ctx, "INSERT INTO economy.ledger_entries(world_id,journal_id,account_id,amount_minor) VALUES($1,$2,$3,$4)", s.World, j, e.Account, e.Amount); err != nil {
			return err
		}
	}
	return nil
}
func (s *Store) transfer(ctx context.Context, tx pgx.Tx, key, reason, from, to string, amount int64) error {
	if amount <= 0 {
		return ErrInvalid
	}
	return s.journal(ctx, tx, key, reason, Entry{from, -amount}, Entry{to, amount})
}
func (s *Store) stock(ctx context.Context, tx pgx.Tx, actor, region, code, bucket string) (int64, int64, error) {
	var q, v int64
	err := tx.QueryRow(ctx, "SELECT quantity,value_minor FROM economy.inventory_balances WHERE actor_id=$1 AND region_id=$2 AND commodity=$3 AND bucket=$4", actor, region, code, bucket).Scan(&q, &v)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, nil
	}
	return q, v, err
}
func (s *Store) movement(ctx context.Context, tx pgx.Tx, actor, region, code, bucket string, q, v int64, reason, ref string) error {
	if q == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, "INSERT INTO economy.inventory_movements(world_id,actor_id,region_id,commodity,bucket,quantity_delta,value_delta_minor,reason,reference) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", s.World, actor, region, code, bucket, q, v, reason, ref)
	return err
}
func (s *Store) take(ctx context.Context, tx pgx.Tx, actor, region, code, bucket string, q int64, reason, ref string) (int64, error) {
	available, value, err := s.stock(ctx, tx, actor, region, code, bucket)
	if err != nil {
		return 0, err
	}
	if q <= 0 || available < q {
		return 0, ErrStock
	}
	cost := value
	if q < available {
		cost = value * q / available
	}
	return cost, s.movement(ctx, tx, actor, region, code, bucket, -q, -cost, reason, ref)
}
func (s *Store) move(ctx context.Context, tx pgx.Tx, from, to, origin, dest, code, fromBucket, toBucket string, q int64, reason, ref string) (int64, error) {
	cost, err := s.take(ctx, tx, from, origin, code, fromBucket, q, reason, ref)
	if err != nil {
		return 0, err
	}
	return cost, s.movement(ctx, tx, to, dest, code, toBucket, q, cost, reason, ref)
}
func (s *Store) event(ctx context.Context, tx pgx.Tx, kind, ref string, payload any) error {
	b, _ := json.Marshal(payload)
	_, err := tx.Exec(ctx, "INSERT INTO economy.outbox_events(id,world_id,event_type,reference,payload) VALUES($1,$2,$3,$4,$5)", id(s.World+":"+kind+":"+ref), s.World, kind, ref, b)
	return err
}
func (s *Store) nextSequence(ctx context.Context, tx pgx.Tx) (int64, error) {
	var n int64
	err := tx.QueryRow(ctx, "UPDATE economy.states SET sequence=sequence+1,version=version+1 WHERE world_id=$1 RETURNING sequence", s.World).Scan(&n)
	return n, err
}
func (s *Store) Initialize(ctx context.Context, snapshot domain.Snapshot) error {
	s.World = snapshot.World.ID
	if s.Rules.Version == "" {
		s.Rules = DefaultRules()
	}
	return s.transaction(ctx, func(tx pgx.Tx) error {
		b, _ := json.Marshal(s.Rules)
		checksum := hash(s.Rules)
		if _, err := tx.Exec(ctx, "INSERT INTO economy.rulesets VALUES($1,$2,$3) ON CONFLICT(version) DO NOTHING", s.Rules.Version, checksum, b); err != nil {
			return err
		}
		var saved string
		if err := tx.QueryRow(ctx, "SELECT checksum FROM economy.rulesets WHERE version=$1", s.Rules.Version).Scan(&saved); err != nil {
			return err
		}
		if saved != checksum {
			return ErrConflict
		}
		var version string
		err := tx.QueryRow(ctx, "SELECT ruleset_version FROM economy.states WHERE world_id=$1", s.World).Scan(&version)
		if err == nil {
			if version != s.Rules.Version {
				// Only this explicit successor is allowed. Old rules and existing
				// contracts remain immutable; activating it never reseeds assets.
				var previousChecksum string
				if err := tx.QueryRow(ctx, "SELECT checksum FROM economy.rulesets WHERE version=$1", version).Scan(&previousChecksum); err != nil {
					return err
				}
				if version != dailyWorkRules().Version || previousChecksum != hash(dailyWorkRules()) || checksum != hash(DefaultRules()) {
					return ErrConflict
				}
				if _, err := tx.Exec(ctx, "UPDATE economy.states SET ruleset_version=$2,version=version+1 WHERE world_id=$1", s.World, s.Rules.Version); err != nil {
					return err
				}
				return s.event(ctx, tx, "RULESET_ACTIVATED", s.Rules.Version, map[string]string{"from": version, "to": s.Rules.Version})
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO economy.states(world_id,ruleset_version,activation_tick,last_tick) VALUES($1,$2,$3,$3)", s.World, s.Rules.Version, snapshot.World.LastTick); err != nil {
			return err
		}
		for _, c := range []struct {
			code, category string
			price          int64
		}{{"GRAIN", "raw", 12}, {"VEGETABLE", "consumable", 16}, {"LUMBER", "raw", 20}, {"FOOD", "consumable", 24}, {"TOOLS", "equipment", 45}} {
			if _, err = tx.Exec(ctx, "INSERT INTO economy.commodities(code,category,base_price_minor) VALUES($1,$2,$3) ON CONFLICT(code) DO NOTHING", c.code, c.category, c.price); err != nil {
				return err
			}
		}
		for _, a := range []Actor{{ID: control(s.World), Kind: "control", Name: "Monetary control"}, {ID: reserve(s.World), Kind: "reserve", Name: "NUSA Reserve"}, {ID: logistics(s.World), Kind: "business", Name: "NUSA Logistics"}} {
			if err = s.createActor(ctx, tx, a); err != nil {
				return err
			}
		}
		entries := []Entry{{account(control(s.World)), -10000000}, {account(reserve(s.World)), 1000000}, {account(logistics(s.World)), 100000}}
		leaves := []domain.Region{}
		pop := map[string]int64{}
		for _, st := range snapshot.States {
			pop[st.RegionID] = st.Population
		}
		for _, r := range snapshot.Canonical().Regions {
			if domain.Leaf(r.Type) {
				leaves = append(leaves, r)
			}
		}
		if len(leaves) != 4 {
			return fmt.Errorf("alpha economic seed expects four settlements")
		}
		remaining := int64(4000000)
		for i, r := range leaves {
			h, t := household(s.World, r.ID), treasury(s.World, r.ID)
			for _, a := range []Actor{{ID: h, Kind: "household", Name: r.Name + " households", Region: r.ID}, {ID: t, Kind: "treasury", Name: r.Name + " public allocation", Region: r.ID}} {
				if err = s.createActor(ctx, tx, a); err != nil {
					return err
				}
			}
			allocation := 4000000 * pop[r.ID] / 10100
			if i == len(leaves)-1 {
				allocation = remaining
			}
			remaining -= allocation
			entries = append(entries, Entry{account(h), allocation}, Entry{account(t), 500000})
			if _, err = tx.Exec(ctx, "INSERT INTO economy.government_budgets(id,world_id,region_id,allocated_minor) VALUES($1,$2,$3,500000)", id(s.World+":budget:"+r.ID), s.World, r.ID); err != nil {
				return err
			}
			for _, recipe := range s.Rules.Recipes {
				a := npc(s.World, r.ID, recipe.Code)
				if err = s.createActor(ctx, tx, Actor{ID: a, Kind: "business", Name: r.Name + " · " + recipe.Code, Region: r.ID}); err != nil {
					return err
				}
				if _, err = tx.Exec(ctx, "INSERT INTO economy.businesses(actor_id,recipe,facility_capacity,employee_capacity,npc) VALUES($1,$2,12,12,true)", a, recipe.Code); err != nil {
					return err
				}
				entries = append(entries, Entry{account(a), 145000})
				q := int64(300)
				price := int64(20)
				switch recipe.Code {
				case "GRAIN":
					q = 1000
					price = 12
				case "VEGETABLE":
					q = 400
					price = 16
				case "FOOD":
					q = 600
					price = 24
				case "TOOLS":
					q = 100
					price = 45
				}
				if err = s.movement(ctx, tx, a, r.ID, recipe.Code, "available", q, q*price, "BOOTSTRAP", s.Rules.Version); err != nil {
					return err
				}
				if recipe.Input != "" {
					if err = s.movement(ctx, tx, a, r.ID, recipe.Input, "available", 600, 600*12, "BOOTSTRAP", s.Rules.Version); err != nil {
						return err
					}
				}
			}
			if _, err = tx.Exec(ctx, "INSERT INTO economy.region_metrics(region_id,tick_no) VALUES($1,$2)", r.ID, snapshot.World.LastTick); err != nil {
				return err
			}
		}
		if err = s.journal(ctx, tx, "bootstrap:"+s.Rules.Version, "MINT_BOOTSTRAP", entries...); err != nil {
			return err
		}
		for i, a := range leaves {
			for j, b := range leaves {
				if i == j {
					continue
				}
				distance := int64(10 + 5*(i+j))
				if _, err = tx.Exec(ctx, "INSERT INTO economy.routes(id,world_id,source_id,destination_id,distance,base_cost_minor,rate_minor,duration_seconds,infrastructure) VALUES($1,$2,$3,$4,$5,5,1,$6,60)", id(s.World+":route:"+a.ID+":"+b.ID), s.World, a.ID, b.ID, distance, distance*60); err != nil {
					return err
				}
			}
		}
		// Initial offers are funded from explicitly bootstrapped goods, not virtual shop supply.
		now := snapshot.World.EpochAt.Add(time.Duration(snapshot.World.LastTick*snapshot.World.TickSeconds) * time.Second)
		prices := map[string]int64{"GRAIN": 12, "VEGETABLE": 16, "LUMBER": 20, "FOOD": 24, "TOOLS": 45}
		for _, r := range leaves {
			for _, recipe := range s.Rules.Recipes {
				_, err = s.placeOrder(ctx, tx, OrderRequest{Actor: npc(s.World, r.ID, recipe.Code), Region: r.ID, Commodity: recipe.Code, Side: "sell", Price: prices[recipe.Code], Quantity: 100}, "bootstrap:"+r.ID+":"+recipe.Code, now)
				if err != nil {
					return err
				}
			}
		}
		return s.event(ctx, tx, "ECONOMY_ACTIVATED", s.Rules.Version, map[string]any{"activation_tick": snapshot.World.LastTick, "money_supply_minor": 10000000})
	})
}
