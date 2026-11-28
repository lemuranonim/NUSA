CREATE TABLE life.farm_rulesets (
 version text PRIMARY KEY,
 parameters jsonb NOT NULL
);
INSERT INTO life.farm_rulesets VALUES ('0.8.0-agriculture.1',
 '{"version":"0.8.0-agriculture.1","commodity":"GRAIN","max_plots":3,"lease_seconds":604800,"lease_minor":30,"renew_window_seconds":86400,"growth_seconds":300,"seed_quantity":1,"water":2,"plant_energy":5,"harvest_energy":5,"harvest_xp":15}');
CREATE TRIGGER immutable_farm_rules BEFORE UPDATE OR DELETE ON life.farm_rulesets
 FOR EACH ROW EXECUTE FUNCTION world.reject_version_edit();

CREATE TABLE life.farm_plots (
 id uuid PRIMARY KEY,
 world_id uuid NOT NULL,
 actor_id uuid NOT NULL,
 region_id uuid NOT NULL,
 plot_no integer NOT NULL CHECK(plot_no>0),
 lease_ends_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL,
 UNIQUE(world_id,actor_id,plot_no),
 UNIQUE(world_id,actor_id,region_id,id),
 FOREIGN KEY(world_id,actor_id) REFERENCES core.actors(world_id,id),
 FOREIGN KEY(world_id,region_id) REFERENCES world.regions(world_id,id)
);
CREATE INDEX farm_plot_capacity ON life.farm_plots(world_id,region_id,lease_ends_at);
CREATE TABLE life.farm_leases (
 id uuid PRIMARY KEY,
 world_id uuid NOT NULL,
 actor_id uuid NOT NULL,
 region_id uuid NOT NULL,
 plot_id uuid NOT NULL,
 starts_at timestamptz NOT NULL,
 ends_at timestamptz NOT NULL CHECK(ends_at>starts_at),
 paid_minor bigint NOT NULL CHECK(paid_minor=30),
 journal_id uuid NOT NULL UNIQUE REFERENCES economy.journals(id),
 ruleset_version text NOT NULL REFERENCES life.farm_rulesets(version),
 created_at timestamptz NOT NULL,
 FOREIGN KEY(world_id,actor_id,region_id,plot_id) REFERENCES life.farm_plots(world_id,actor_id,region_id,id)
);
CREATE TRIGGER immutable_farm_lease BEFORE UPDATE OR DELETE ON life.farm_leases
 FOR EACH ROW EXECUTE FUNCTION economy.append_only();
CREATE FUNCTION life.apply_farm_lease() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM economy.journals j WHERE j.id=NEW.journal_id AND j.world_id=NEW.world_id AND j.reason='FARM_LAND_LEASE') THEN
  RAISE EXCEPTION 'Farm lease requires its payment journal';
 END IF;
 UPDATE life.farm_plots SET lease_ends_at=NEW.ends_at
 WHERE id=NEW.plot_id AND lease_ends_at<=NEW.starts_at;
 IF NOT FOUND THEN RAISE EXCEPTION 'Farm leases cannot overlap'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER apply_farm_lease AFTER INSERT ON life.farm_leases
 FOR EACH ROW EXECUTE FUNCTION life.apply_farm_lease();
CREATE FUNCTION life.guard_farm_plot() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Farm plot history is retained'; END IF;
 IF TG_OP='INSERT' THEN
  IF NEW.lease_ends_at<>NEW.created_at THEN RAISE EXCEPTION 'Farm plot starts without a lease'; END IF;
 ELSIF ROW(NEW.id,NEW.world_id,NEW.actor_id,NEW.region_id,NEW.plot_no,NEW.created_at)
  IS DISTINCT FROM ROW(OLD.id,OLD.world_id,OLD.actor_id,OLD.region_id,OLD.plot_no,OLD.created_at)
  OR (NEW.lease_ends_at<>OLD.lease_ends_at AND pg_trigger_depth()<2) THEN
  RAISE EXCEPTION 'Farm plot identity and lease projection are protected';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_farm_plot BEFORE INSERT OR UPDATE OR DELETE ON life.farm_plots
 FOR EACH ROW EXECUTE FUNCTION life.guard_farm_plot();

CREATE TABLE life.crop_cycles (
 id uuid PRIMARY KEY,
 world_id uuid NOT NULL,
 actor_id uuid NOT NULL,
 region_id uuid NOT NULL,
 plot_id uuid NOT NULL,
 ruleset_version text NOT NULL REFERENCES life.farm_rulesets(version),
 commodity text NOT NULL CHECK(commodity='GRAIN'),
 status text NOT NULL CHECK(status IN ('planted','harvested')),
 planted_at timestamptz NOT NULL,
 ready_at timestamptz NOT NULL CHECK(ready_at>planted_at),
 output_quantity bigint NOT NULL CHECK(output_quantity BETWEEN 2 AND 20),
 seed_cost_minor bigint NOT NULL CHECK(seed_cost_minor>=0),
 seed_movement_id bigint NOT NULL UNIQUE REFERENCES economy.inventory_movements(id),
 harvest_movement_id bigint UNIQUE REFERENCES economy.inventory_movements(id),
 harvested_at timestamptz,
 FOREIGN KEY(world_id,actor_id,region_id,plot_id) REFERENCES life.farm_plots(world_id,actor_id,region_id,id),
 CHECK((status='planted' AND harvest_movement_id IS NULL AND harvested_at IS NULL) OR
       (status='harvested' AND harvest_movement_id IS NOT NULL AND harvested_at>=ready_at))
);
CREATE UNIQUE INDEX one_crop_per_plot ON life.crop_cycles(plot_id) WHERE status='planted';
CREATE INDEX actor_crop_history ON life.crop_cycles(actor_id,planted_at DESC);
CREATE FUNCTION life.guard_crop_cycle() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Crop history is retained'; END IF;
 IF TG_OP='UPDATE' AND (OLD.status<>'planted' OR NEW.status<>'harvested' OR
  (to_jsonb(NEW)-'status'-'harvest_movement_id'-'harvested_at') IS DISTINCT FROM
  (to_jsonb(OLD)-'status'-'harvest_movement_id'-'harvested_at')) THEN
  RAISE EXCEPTION 'Crop inputs and yield are immutable';
 END IF;
 IF NOT EXISTS(SELECT 1 FROM economy.inventory_movements m WHERE m.id=NEW.seed_movement_id
  AND m.world_id=NEW.world_id AND m.actor_id=NEW.actor_id AND m.region_id=NEW.region_id
  AND m.commodity='GRAIN' AND m.quantity_delta=-1 AND m.reason='FARM_SEED_USE' AND m.reference=NEW.id::text) THEN
  RAISE EXCEPTION 'Crop requires its seed movement';
 END IF;
 IF NEW.status='harvested' AND NOT EXISTS(SELECT 1 FROM economy.inventory_movements m WHERE m.id=NEW.harvest_movement_id
  AND m.world_id=NEW.world_id AND m.actor_id=NEW.actor_id AND m.region_id=NEW.region_id
  AND m.commodity='GRAIN' AND m.quantity_delta=NEW.output_quantity AND m.reason='FARM_HARVEST' AND m.reference=NEW.id::text) THEN
  RAISE EXCEPTION 'Harvest requires its inventory movement';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_crop_cycle BEFORE INSERT OR UPDATE OR DELETE ON life.crop_cycles
 FOR EACH ROW EXECUTE FUNCTION life.guard_crop_cycle();
CREATE UNIQUE INDEX one_farm_inventory_proof ON economy.inventory_movements(world_id,actor_id,reason,reference)
 WHERE reason IN ('FARM_SEED_USE','FARM_HARVEST');

DO $$ DECLARE t text; r text; BEGIN
 FOREACH t IN ARRAY ARRAY['farm_rulesets','farm_plots','farm_leases','crop_cycles'] LOOP
  EXECUTE format('ALTER TABLE life.%I ENABLE ROW LEVEL SECURITY',t);
  EXECUTE format('REVOKE ALL ON life.%I FROM PUBLIC',t);
  FOR r IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon','authenticated') LOOP
   EXECUTE format('REVOKE ALL ON life.%I FROM %I',t,r);
  END LOOP;
  FOR r IN SELECT rolname FROM pg_roles WHERE rolname IN ('nusa_api_runtime','nusa_worker_runtime') LOOP
   EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON life.%I TO %I',t,r);
   EXECUTE format('CREATE POLICY %I ON life.%I TO %I USING(true) WITH CHECK(true)',r,t,r);
  END LOOP;
 END LOOP;
END $$;
