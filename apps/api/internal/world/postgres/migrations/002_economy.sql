CREATE SCHEMA economy;
CREATE TABLE economy.rulesets(version text PRIMARY KEY, checksum text NOT NULL, config jsonb NOT NULL);
CREATE TRIGGER immutable_economy_rules BEFORE UPDATE OR DELETE ON economy.rulesets FOR EACH ROW EXECUTE FUNCTION world.reject_version_edit();
CREATE TABLE economy.states(
 world_id uuid PRIMARY KEY REFERENCES world.worlds(id), ruleset_version text NOT NULL REFERENCES economy.rulesets(version),
 activation_tick bigint NOT NULL, last_tick bigint NOT NULL, sequence bigint NOT NULL DEFAULT 0, version bigint NOT NULL DEFAULT 0
);
CREATE TABLE economy.actors(
 id uuid PRIMARY KEY, world_id uuid NOT NULL REFERENCES economy.states(world_id), kind text NOT NULL CHECK(kind IN ('player','business','household','treasury','reserve','control')),
 name text NOT NULL, region_id uuid REFERENCES world.regions(id), owner_id uuid REFERENCES economy.actors(id), UNIQUE(world_id,id)
);
CREATE TABLE economy.money_accounts(
 id uuid PRIMARY KEY, world_id uuid NOT NULL, actor_id uuid NOT NULL, purpose text NOT NULL DEFAULT 'cash',
 balance_minor bigint NOT NULL DEFAULT 0, monetary_control boolean NOT NULL DEFAULT false,
 FOREIGN KEY(world_id,actor_id) REFERENCES economy.actors(world_id,id), UNIQUE(actor_id,purpose), UNIQUE(world_id,id),
 CHECK(monetary_control OR balance_minor>=0), CHECK(NOT monetary_control OR purpose='cash')
);
CREATE TABLE economy.journals(
 id uuid PRIMARY KEY, world_id uuid NOT NULL REFERENCES economy.states(world_id), journal_key text NOT NULL, reason text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(), UNIQUE(world_id,journal_key), UNIQUE(world_id,id)
);
ALTER TABLE economy.journals ADD posting_xid xid8 NOT NULL DEFAULT pg_current_xact_id();
CREATE TABLE economy.ledger_entries(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, world_id uuid NOT NULL, journal_id uuid NOT NULL, account_id uuid NOT NULL, amount_minor bigint NOT NULL CHECK(amount_minor<>0),
 FOREIGN KEY(world_id,journal_id) REFERENCES economy.journals(world_id,id), FOREIGN KEY(world_id,account_id) REFERENCES economy.money_accounts(world_id,id)
);
CREATE INDEX ledger_account ON economy.ledger_entries(account_id,id);
CREATE FUNCTION economy.append_only() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'Audit records are append only'; END $$;
CREATE TRIGGER immutable_journal BEFORE UPDATE OR DELETE ON economy.journals FOR EACH ROW EXECUTE FUNCTION economy.append_only();
CREATE TRIGGER immutable_entries BEFORE UPDATE OR DELETE ON economy.ledger_entries FOR EACH ROW EXECUTE FUNCTION economy.append_only();
CREATE FUNCTION economy.guard_posting() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM economy.journals WHERE id=NEW.journal_id AND posting_xid=pg_current_xact_id()) THEN RAISE EXCEPTION 'Posted journals cannot gain entries'; END IF; RETURN NEW;
END $$;
CREATE TRIGGER guard_posting BEFORE INSERT ON economy.ledger_entries FOR EACH ROW EXECUTE FUNCTION economy.guard_posting();
CREATE FUNCTION economy.balance_journal() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE j uuid; total numeric; n bigint;
BEGIN
 IF TG_TABLE_NAME='journals' THEN j:=NEW.id; ELSE j:=NEW.journal_id; END IF;
 SELECT COALESCE(sum(amount_minor),0),count(*) INTO total,n FROM economy.ledger_entries WHERE journal_id=j;
 IF total<>0 OR n<2 THEN RAISE EXCEPTION 'Journal must contain at least two entries summing to zero'; END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER balanced_journal AFTER INSERT ON economy.journals DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION economy.balance_journal();
CREATE CONSTRAINT TRIGGER balanced_entry AFTER INSERT ON economy.ledger_entries DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION economy.balance_journal();
CREATE FUNCTION economy.apply_entry() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 UPDATE economy.money_accounts SET balance_minor=balance_minor+NEW.amount_minor WHERE id=NEW.account_id;
 RETURN NEW;
END $$;
CREATE TRIGGER apply_entry AFTER INSERT ON economy.ledger_entries FOR EACH ROW EXECUTE FUNCTION economy.apply_entry();
CREATE FUNCTION economy.guard_balance() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF (TG_OP='INSERT' AND NEW.balance_minor<>0) OR (TG_OP='UPDATE' AND NEW.balance_minor<>OLD.balance_minor AND pg_trigger_depth()<2) THEN RAISE EXCEPTION 'Balance changes require ledger entries'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_balance BEFORE INSERT OR UPDATE ON economy.money_accounts FOR EACH ROW EXECUTE FUNCTION economy.guard_balance();
CREATE TABLE economy.inventory_balances(
 world_id uuid NOT NULL, actor_id uuid NOT NULL, region_id uuid NOT NULL REFERENCES world.regions(id), commodity text NOT NULL CHECK(commodity IN ('GRAIN','VEGETABLE','LUMBER','FOOD','TOOLS')),
 bucket text NOT NULL CHECK(bucket IN ('available','reserved','transit')), quantity bigint NOT NULL DEFAULT 0 CHECK(quantity>=0), value_minor bigint NOT NULL DEFAULT 0 CHECK(value_minor>=0),
 PRIMARY KEY(actor_id,region_id,commodity,bucket), FOREIGN KEY(world_id,actor_id) REFERENCES economy.actors(world_id,id), CHECK(quantity<>0 OR value_minor=0)
);
CREATE TABLE economy.inventory_movements(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, world_id uuid NOT NULL, actor_id uuid NOT NULL, region_id uuid NOT NULL REFERENCES world.regions(id),
 commodity text NOT NULL CHECK(commodity IN ('GRAIN','VEGETABLE','LUMBER','FOOD','TOOLS')), bucket text NOT NULL CHECK(bucket IN ('available','reserved','transit')),
 quantity_delta bigint NOT NULL CHECK(quantity_delta<>0), value_delta_minor bigint NOT NULL, reason text NOT NULL, reference text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(), FOREIGN KEY(world_id,actor_id) REFERENCES economy.actors(world_id,id)
);
CREATE INDEX inventory_audit ON economy.inventory_movements(world_id,id);
CREATE FUNCTION economy.apply_inventory() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 UPDATE economy.inventory_balances SET quantity=quantity+NEW.quantity_delta,value_minor=value_minor+NEW.value_delta_minor
 WHERE actor_id=NEW.actor_id AND region_id=NEW.region_id AND commodity=NEW.commodity AND bucket=NEW.bucket;
 IF NOT FOUND THEN
  INSERT INTO economy.inventory_balances(world_id,actor_id,region_id,commodity,bucket,quantity,value_minor)
  VALUES(NEW.world_id,NEW.actor_id,NEW.region_id,NEW.commodity,NEW.bucket,NEW.quantity_delta,NEW.value_delta_minor);
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER apply_inventory AFTER INSERT ON economy.inventory_movements FOR EACH ROW EXECUTE FUNCTION economy.apply_inventory();
CREATE TRIGGER immutable_movements BEFORE UPDATE OR DELETE ON economy.inventory_movements FOR EACH ROW EXECUTE FUNCTION economy.append_only();
CREATE FUNCTION economy.guard_inventory() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF pg_trigger_depth()<2 THEN RAISE EXCEPTION 'Inventory changes require movements'; END IF; RETURN NEW;
END $$;
CREATE TRIGGER guard_inventory BEFORE INSERT OR UPDATE OR DELETE ON economy.inventory_balances FOR EACH ROW EXECUTE FUNCTION economy.guard_inventory();
CREATE TABLE economy.businesses(
 actor_id uuid PRIMARY KEY REFERENCES economy.actors(id), recipe text NOT NULL, facility_capacity bigint NOT NULL CHECK(facility_capacity>0),
 employee_capacity bigint NOT NULL CHECK(employee_capacity>0), npc boolean NOT NULL, status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','suspended','insolvent','closed'))
);
CREATE TABLE economy.commands(
 actor_id uuid NOT NULL REFERENCES economy.actors(id), command_key text NOT NULL, fingerprint text NOT NULL, response jsonb NOT NULL,
 PRIMARY KEY(actor_id,command_key)
);
CREATE TABLE economy.sessions(token_hash text PRIMARY KEY, actor_id uuid NOT NULL REFERENCES economy.actors(id), expires_at timestamptz NOT NULL);
CREATE TABLE economy.production_jobs(
 id uuid PRIMARY KEY, world_id uuid NOT NULL REFERENCES economy.states(world_id), business_id uuid NOT NULL REFERENCES economy.businesses(actor_id), region_id uuid NOT NULL REFERENCES world.regions(id),
 recipe text NOT NULL, batches bigint NOT NULL CHECK(batches>0), output_quantity bigint NOT NULL CHECK(output_quantity>=0), output_cost_minor bigint NOT NULL CHECK(output_cost_minor>=0),
 wage_minor bigint NOT NULL CHECK(wage_minor>0), labor_units bigint NOT NULL CHECK(labor_units>0), capacity_code text NOT NULL, capacity_units bigint NOT NULL CHECK(capacity_units>0),
 status text NOT NULL CHECK(status IN ('running','completed','cancelled')), started_at timestamptz NOT NULL, finish_at timestamptz NOT NULL CHECK(finish_at>started_at), completed_at timestamptz
);
CREATE INDEX production_due ON economy.production_jobs(finish_at,id) WHERE status='running';
CREATE TABLE economy.employment_contracts(
 id uuid PRIMARY KEY, world_id uuid NOT NULL REFERENCES economy.states(world_id), employer_id uuid NOT NULL REFERENCES economy.businesses(actor_id), employee_id uuid NOT NULL REFERENCES economy.actors(id),
 wage_minor bigint NOT NULL CHECK(wage_minor>0), starts_at timestamptz NOT NULL, ends_at timestamptz NOT NULL CHECK(ends_at>starts_at),
 status text NOT NULL CHECK(status IN ('running','completed')), completed_at timestamptz
);
CREATE UNIQUE INDEX one_active_work ON economy.employment_contracts(employee_id) WHERE status='running';
CREATE INDEX employment_due ON economy.employment_contracts(ends_at,id) WHERE status='running';
CREATE TABLE economy.market_orders(
 id uuid PRIMARY KEY, world_id uuid NOT NULL REFERENCES economy.states(world_id), actor_id uuid NOT NULL REFERENCES economy.actors(id), region_id uuid NOT NULL REFERENCES world.regions(id),
 commodity text NOT NULL CHECK(commodity IN ('GRAIN','VEGETABLE','LUMBER','FOOD','TOOLS')), side text NOT NULL CHECK(side IN ('buy','sell')), price_minor bigint NOT NULL CHECK(price_minor>0),
 quantity bigint NOT NULL CHECK(quantity>0), remaining bigint NOT NULL CHECK(remaining>=0 AND remaining<=quantity), sequence bigint NOT NULL,
 status text NOT NULL CHECK(status IN ('open','filled','cancelled')), created_at timestamptz NOT NULL, UNIQUE(world_id,sequence), CHECK(status<>'filled' OR remaining=0)
);
CREATE INDEX order_book ON economy.market_orders(world_id,region_id,commodity,side,price_minor,sequence) WHERE status='open';
CREATE TABLE economy.market_trades(
 id uuid PRIMARY KEY, world_id uuid NOT NULL REFERENCES economy.states(world_id), buy_order uuid NOT NULL REFERENCES economy.market_orders(id), sell_order uuid NOT NULL REFERENCES economy.market_orders(id),
 region_id uuid NOT NULL REFERENCES world.regions(id), commodity text NOT NULL, quantity bigint NOT NULL CHECK(quantity>0), price_minor bigint NOT NULL CHECK(price_minor>0),
 fee_minor bigint NOT NULL CHECK(fee_minor>=0), seller_cost_minor bigint NOT NULL CHECK(seller_cost_minor>=0), created_at timestamptz NOT NULL
);
CREATE TRIGGER immutable_trades BEFORE UPDATE OR DELETE ON economy.market_trades FOR EACH ROW EXECUTE FUNCTION economy.append_only();
CREATE TABLE economy.routes(
 id uuid PRIMARY KEY, world_id uuid NOT NULL REFERENCES economy.states(world_id), source_id uuid NOT NULL REFERENCES world.regions(id), destination_id uuid NOT NULL REFERENCES world.regions(id),
 distance bigint NOT NULL CHECK(distance>0), base_cost_minor bigint NOT NULL CHECK(base_cost_minor>=0), rate_minor bigint NOT NULL CHECK(rate_minor>0), duration_seconds bigint NOT NULL CHECK(duration_seconds>0),
 infrastructure smallint NOT NULL CHECK(infrastructure BETWEEN 0 AND 100), version bigint NOT NULL DEFAULT 1, UNIQUE(world_id,source_id,destination_id), CHECK(source_id<>destination_id)
);
CREATE TABLE economy.shipments(
 id uuid PRIMARY KEY, world_id uuid NOT NULL REFERENCES economy.states(world_id), actor_id uuid NOT NULL REFERENCES economy.actors(id), route_id uuid NOT NULL REFERENCES economy.routes(id),
 commodity text NOT NULL, quantity bigint NOT NULL CHECK(quantity>0), inventory_value_minor bigint NOT NULL CHECK(inventory_value_minor>=0), cost_minor bigint NOT NULL CHECK(cost_minor>=0),
 route_version bigint NOT NULL, road_factor_bp bigint NOT NULL, status text NOT NULL CHECK(status IN ('in_transit','delivered')), departed_at timestamptz NOT NULL, arrives_at timestamptz NOT NULL, delivered_at timestamptz
);
CREATE INDEX shipment_due ON economy.shipments(arrives_at,id) WHERE status='in_transit';
CREATE TABLE economy.tick_history(
 world_id uuid NOT NULL REFERENCES economy.states(world_id), tick_no bigint NOT NULL, state_hash text NOT NULL,
 money_supply_minor bigint NOT NULL CHECK(money_supply_minor>=0), food_demand bigint NOT NULL, food_consumed bigint NOT NULL,
 produced bigint NOT NULL, wages_minor bigint NOT NULL, traded_minor bigint NOT NULL, PRIMARY KEY(world_id,tick_no)
);
CREATE TABLE economy.region_metrics(
 region_id uuid PRIMARY KEY REFERENCES world.regions(id), tick_no bigint NOT NULL, food_demand bigint NOT NULL DEFAULT 0, food_consumed bigint NOT NULL DEFAULT 0,
 food_coverage_bp bigint NOT NULL DEFAULT 0 CHECK(food_coverage_bp BETWEEN 0 AND 10000), wages_minor bigint NOT NULL DEFAULT 0
);
CREATE TABLE economy.outbox_events(
 id uuid PRIMARY KEY, world_id uuid NOT NULL REFERENCES economy.states(world_id), event_type text NOT NULL, reference text NOT NULL, payload jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(), UNIQUE(world_id,event_type,reference)
);
ALTER TABLE economy.outbox_events ADD published_at timestamptz;
CREATE TABLE economy.event_feed(event_id text PRIMARY KEY, world_id uuid NOT NULL REFERENCES economy.states(world_id), event_type text NOT NULL, payload jsonb NOT NULL, published_at timestamptz NOT NULL DEFAULT clock_timestamp());
CREATE TRIGGER immutable_feed BEFORE UPDATE OR DELETE ON economy.event_feed FOR EACH ROW EXECUTE FUNCTION economy.append_only();
CREATE TABLE economy.commodities(code text PRIMARY KEY, category text NOT NULL, unit_code text NOT NULL DEFAULT 'unit', base_price_minor bigint NOT NULL CHECK(base_price_minor>0));
CREATE TRIGGER immutable_commodity BEFORE UPDATE OR DELETE ON economy.commodities FOR EACH ROW EXECUTE FUNCTION economy.append_only();
CREATE TABLE economy.inventory_reservations(
 id uuid PRIMARY KEY, world_id uuid NOT NULL, actor_id uuid NOT NULL, region_id uuid NOT NULL, commodity text NOT NULL REFERENCES economy.commodities(code),
 kind text NOT NULL CHECK(kind IN ('order','production')), remaining bigint NOT NULL CHECK(remaining>=0),
 FOREIGN KEY(world_id,actor_id) REFERENCES economy.actors(world_id,id), FOREIGN KEY(world_id,region_id) REFERENCES world.regions(world_id,id)
);
CREATE TABLE economy.production_effects(
 id uuid PRIMARY KEY, world_id uuid NOT NULL REFERENCES economy.states(world_id), region_id uuid NOT NULL,
 recipe text NOT NULL REFERENCES economy.commodities(code), multiplier_bp bigint NOT NULL CHECK(multiplier_bp BETWEEN 0 AND 20000),
 starts_tick bigint NOT NULL, ends_tick bigint NOT NULL CHECK(ends_tick>=starts_tick), reason text NOT NULL,
 FOREIGN KEY(world_id,region_id) REFERENCES world.regions(world_id,id)
);
CREATE TABLE economy.market_price_history(
 world_id uuid NOT NULL REFERENCES economy.states(world_id), region_id uuid NOT NULL, commodity text NOT NULL REFERENCES economy.commodities(code),
 tick_no bigint NOT NULL, price_minor bigint NOT NULL CHECK(price_minor>0), volume bigint NOT NULL CHECK(volume>=0), stale boolean NOT NULL,
 PRIMARY KEY(world_id,region_id,commodity,tick_no), FOREIGN KEY(world_id,region_id) REFERENCES world.regions(world_id,id)
);
ALTER TABLE economy.market_trades ADD economic_tick bigint NOT NULL;
ALTER TABLE economy.market_orders ADD funding_account_id uuid NOT NULL REFERENCES economy.money_accounts(id);
CREATE TABLE economy.government_budgets(
 id uuid PRIMARY KEY, world_id uuid NOT NULL REFERENCES economy.states(world_id), region_id uuid NOT NULL,
 allocated_minor bigint NOT NULL CHECK(allocated_minor>=0), committed_minor bigint NOT NULL DEFAULT 0 CHECK(committed_minor>=0), spent_minor bigint NOT NULL DEFAULT 0 CHECK(spent_minor>=0),
 CHECK(committed_minor+spent_minor<=allocated_minor), UNIQUE(world_id,region_id), FOREIGN KEY(world_id,region_id) REFERENCES world.regions(world_id,id)
);
ALTER TABLE economy.government_budgets ADD UNIQUE(world_id,id);
CREATE TABLE economy.public_projects(
 id uuid PRIMARY KEY, world_id uuid NOT NULL REFERENCES economy.states(world_id), region_id uuid NOT NULL, proposer_id uuid NOT NULL, route_id uuid NOT NULL REFERENCES economy.routes(id),
 budget_id uuid NOT NULL REFERENCES economy.government_budgets(id), status text NOT NULL CHECK(status IN ('proposed','funded','construction','completed','cancelled')),
 ceiling_minor bigint NOT NULL CHECK(ceiling_minor>0), spent_minor bigint NOT NULL DEFAULT 0 CHECK(spent_minor>=0),
 labor_wage_minor bigint NOT NULL CHECK(labor_wage_minor>0), labor_units bigint NOT NULL DEFAULT 80 CHECK(labor_units>0), started_at timestamptz NOT NULL, finish_at timestamptz NOT NULL, completed_at timestamptz,
 FOREIGN KEY(world_id,region_id) REFERENCES world.regions(world_id,id), FOREIGN KEY(world_id,proposer_id) REFERENCES economy.actors(world_id,id)
);
CREATE UNIQUE INDEX one_route_construction ON economy.public_projects(route_id) WHERE status='construction';
ALTER TABLE economy.actors ADD FOREIGN KEY(world_id,region_id) REFERENCES world.regions(world_id,id);
ALTER TABLE economy.actors ADD FOREIGN KEY(world_id,owner_id) REFERENCES economy.actors(world_id,id);
ALTER TABLE economy.inventory_balances ADD FOREIGN KEY(world_id,region_id) REFERENCES world.regions(world_id,id);
ALTER TABLE economy.inventory_movements ADD FOREIGN KEY(world_id,region_id) REFERENCES world.regions(world_id,id);
ALTER TABLE economy.inventory_balances ADD FOREIGN KEY(commodity) REFERENCES economy.commodities(code);
ALTER TABLE economy.inventory_movements ADD FOREIGN KEY(commodity) REFERENCES economy.commodities(code);
ALTER TABLE economy.market_orders ADD UNIQUE(world_id,id), ADD FOREIGN KEY(world_id,actor_id) REFERENCES economy.actors(world_id,id), ADD FOREIGN KEY(world_id,region_id) REFERENCES world.regions(world_id,id);
ALTER TABLE economy.market_trades ADD FOREIGN KEY(world_id,buy_order) REFERENCES economy.market_orders(world_id,id), ADD FOREIGN KEY(world_id,sell_order) REFERENCES economy.market_orders(world_id,id), ADD FOREIGN KEY(world_id,region_id) REFERENCES world.regions(world_id,id);
ALTER TABLE economy.production_jobs ADD FOREIGN KEY(world_id,business_id) REFERENCES economy.actors(world_id,id), ADD FOREIGN KEY(world_id,region_id) REFERENCES world.regions(world_id,id);
ALTER TABLE economy.employment_contracts ADD FOREIGN KEY(world_id,employer_id) REFERENCES economy.actors(world_id,id), ADD FOREIGN KEY(world_id,employee_id) REFERENCES economy.actors(world_id,id);
ALTER TABLE economy.routes ADD UNIQUE(world_id,id), ADD FOREIGN KEY(world_id,source_id) REFERENCES world.regions(world_id,id), ADD FOREIGN KEY(world_id,destination_id) REFERENCES world.regions(world_id,id);
ALTER TABLE economy.shipments ADD FOREIGN KEY(world_id,actor_id) REFERENCES economy.actors(world_id,id), ADD FOREIGN KEY(world_id,route_id) REFERENCES economy.routes(world_id,id);
ALTER TABLE economy.public_projects ADD FOREIGN KEY(world_id,route_id) REFERENCES economy.routes(world_id,id);
ALTER TABLE economy.public_projects ADD FOREIGN KEY(world_id,budget_id) REFERENCES economy.government_budgets(world_id,id);
CREATE FUNCTION economy.route_contract() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NEW.world_id<>OLD.world_id OR NEW.source_id<>OLD.source_id OR NEW.destination_id<>OLD.destination_id THEN RAISE EXCEPTION 'Route endpoints are immutable'; END IF;
 IF (NEW.infrastructure<>OLD.infrastructure OR NEW.distance<>OLD.distance OR NEW.base_cost_minor<>OLD.base_cost_minor OR NEW.rate_minor<>OLD.rate_minor OR NEW.duration_seconds<>OLD.duration_seconds) AND NEW.version<>OLD.version+1 THEN RAISE EXCEPTION 'Route changes require a new version'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER route_contract BEFORE UPDATE ON economy.routes FOR EACH ROW EXECUTE FUNCTION economy.route_contract();
DO $$ DECLARE t text; role_name text; BEGIN
 REVOKE ALL ON SCHEMA economy FROM PUBLIC;
 FOR t IN SELECT tablename FROM pg_tables WHERE schemaname='economy' LOOP
  EXECUTE format('ALTER TABLE economy.%I ENABLE ROW LEVEL SECURITY',t);
  EXECUTE format('REVOKE ALL ON economy.%I FROM PUBLIC',t);
  FOREACH role_name IN ARRAY ARRAY['anon','authenticated'] LOOP
   IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname=role_name) THEN EXECUTE format('REVOKE ALL ON economy.%I FROM %I',t,role_name); END IF;
  END LOOP;
 END LOOP;
END $$;
