CREATE TABLE world.rulesets (
  version text PRIMARY KEY,
  checksum text NOT NULL,
  config jsonb NOT NULL CHECK (jsonb_typeof(config) = 'object')
);
CREATE TABLE world.seed_versions (
  version text PRIMARY KEY,
  checksum text NOT NULL,
  config jsonb NOT NULL CHECK (jsonb_typeof(config) = 'object')
);
CREATE FUNCTION world.reject_version_edit() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Seed and ruleset versions are immutable; create a new version'; END $$;
CREATE TRIGGER immutable_ruleset BEFORE UPDATE OR DELETE ON world.rulesets FOR EACH ROW EXECUTE FUNCTION world.reject_version_edit();
CREATE TRIGGER immutable_seed BEFORE UPDATE OR DELETE ON world.seed_versions FOR EACH ROW EXECUTE FUNCTION world.reject_version_edit();

CREATE TABLE world.worlds (
  id uuid PRIMARY KEY,
  code text NOT NULL UNIQUE,
  name text NOT NULL,
  seed bigint NOT NULL,
  seed_version text NOT NULL REFERENCES world.seed_versions(version),
  ruleset_version text NOT NULL REFERENCES world.rulesets(version),
  epoch_at timestamptz NOT NULL,
  tick_seconds bigint NOT NULL CHECK (tick_seconds > 0),
  last_tick_no bigint NOT NULL DEFAULT 0 CHECK (last_tick_no >= 0),
  state_version bigint NOT NULL DEFAULT 0 CHECK (state_version >= 0),
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','paused'))
);
CREATE TABLE world.regions (
  id uuid PRIMARY KEY,
  world_id uuid NOT NULL REFERENCES world.worlds(id),
  parent_region_id uuid,
  code text NOT NULL,
  name text NOT NULL,
  region_type text NOT NULL CHECK (region_type IN ('country','province','regency','city','district','village','urban_village')),
  specialty text NOT NULL DEFAULT '',
  UNIQUE(world_id,code), UNIQUE(world_id,id),
  FOREIGN KEY(world_id,parent_region_id) REFERENCES world.regions(world_id,id) DEFERRABLE INITIALLY DEFERRED,
  CHECK (parent_region_id IS DISTINCT FROM id)
);
CREATE UNIQUE INDEX one_country_per_world ON world.regions(world_id) WHERE region_type='country';
CREATE INDEX regions_parent ON world.regions(world_id,parent_region_id);
CREATE TABLE world.region_states (
  region_id uuid PRIMARY KEY REFERENCES world.regions(id),
  population bigint NOT NULL DEFAULT 0 CHECK (population >= 0),
  infrastructure smallint NOT NULL CHECK (infrastructure BETWEEN 0 AND 100),
  public_services smallint NOT NULL CHECK (public_services BETWEEN 0 AND 100),
  trust smallint NOT NULL CHECK (trust BETWEEN 0 AND 100),
  welfare smallint NOT NULL CHECK (welfare BETWEEN 0 AND 100),
  weather smallint NOT NULL CHECK (weather BETWEEN 0 AND 100),
  version bigint NOT NULL DEFAULT 0 CHECK (version >= 0)
);
CREATE TABLE world.population_cohorts (
  region_id uuid NOT NULL REFERENCES world.region_states(region_id),
  group_code text NOT NULL,
  headcount bigint NOT NULL CHECK (headcount >= 0),
  working_age_count bigint NOT NULL CHECK (working_age_count BETWEEN 0 AND headcount),
  employed_count bigint NOT NULL CHECK (employed_count BETWEEN 0 AND working_age_count),
  skill_index smallint NOT NULL CHECK (skill_index BETWEEN 0 AND 100),
  income_index smallint NOT NULL CHECK (income_index BETWEEN 0 AND 100),
  PRIMARY KEY(region_id,group_code)
);
CREATE TABLE world.region_resources (
  region_id uuid NOT NULL REFERENCES world.regions(id),
  resource_code text NOT NULL,
  kind text NOT NULL CHECK (kind IN ('renewable','capacity','finite')),
  quantity bigint NOT NULL CHECK (quantity >= 0),
  max_quantity bigint NOT NULL CHECK (max_quantity >= 0),
  regeneration_per_tick bigint NOT NULL DEFAULT 0 CHECK (regeneration_per_tick >= 0),
  PRIMARY KEY(region_id,resource_code),
  CHECK(quantity <= max_quantity),
  CHECK(kind='renewable' OR regeneration_per_tick=0)
);
CREATE TABLE world.region_stocks (
  region_id uuid NOT NULL REFERENCES world.regions(id),
  owner_sector text NOT NULL,
  commodity_code text NOT NULL,
  quantity bigint NOT NULL DEFAULT 0 CHECK (quantity >= 0),
  PRIMARY KEY(region_id,owner_sector,commodity_code)
);
CREATE TABLE world.simulation_ticks (
  world_id uuid NOT NULL REFERENCES world.worlds(id),
  tick_no bigint NOT NULL CHECK (tick_no > 0),
  ruleset_version text NOT NULL REFERENCES world.rulesets(version),
  seed_version text NOT NULL REFERENCES world.seed_versions(version),
  input_state_version bigint NOT NULL CHECK (input_state_version >= 0),
  input_hash text NOT NULL,
  state_hash text NOT NULL,
  committed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  PRIMARY KEY(world_id,tick_no)
);
CREATE TABLE world.region_metric_history (
  region_id uuid NOT NULL REFERENCES world.regions(id),
  tick_no bigint NOT NULL CHECK (tick_no > 0),
  population bigint NOT NULL CHECK (population >= 0),
  infrastructure smallint NOT NULL CHECK (infrastructure BETWEEN 0 AND 100),
  public_services smallint NOT NULL CHECK (public_services BETWEEN 0 AND 100),
  trust smallint NOT NULL CHECK (trust BETWEEN 0 AND 100),
  welfare smallint NOT NULL CHECK (welfare BETWEEN 0 AND 100),
  weather smallint NOT NULL CHECK (weather BETWEEN 0 AND 100),
  state_version bigint NOT NULL CHECK (state_version >= 0),
  PRIMARY KEY(region_id,tick_no)
);
CREATE TABLE world.outbox_events (
  event_id text PRIMARY KEY,
  world_id uuid NOT NULL REFERENCES world.worlds(id),
  tick_no bigint NOT NULL,
  event_type text NOT NULL,
  payload jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  published_at timestamptz,
  FOREIGN KEY(world_id,tick_no) REFERENCES world.simulation_ticks(world_id,tick_no)
);

CREATE FUNCTION world.check_region_hierarchy() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE r record; p record;
BEGIN
  -- Validate all final rows in the touched world so reparenting a parent also
  -- validates its descendants. This is deliberately small-world P0 logic.
  FOR r IN SELECT * FROM world.regions WHERE world_id=NEW.world_id LOOP
    IF r.region_type='country' THEN
      IF r.parent_region_id IS NOT NULL THEN RAISE EXCEPTION 'Country cannot have a parent'; END IF;
    ELSE
      SELECT * INTO p FROM world.regions WHERE id=r.parent_region_id AND world_id=r.world_id;
      IF NOT FOUND OR NOT (
        (r.region_type='province' AND p.region_type='country') OR
        (r.region_type IN ('regency','city') AND p.region_type='province') OR
        (r.region_type='district' AND p.region_type IN ('regency','city')) OR
        (r.region_type IN ('village','urban_village') AND p.region_type='district')
      ) THEN RAISE EXCEPTION 'Invalid administrative hierarchy'; END IF;
    END IF;
    IF NOT EXISTS(SELECT 1 FROM world.region_states WHERE region_id=r.id) THEN RAISE EXCEPTION 'Region state is required'; END IF;
  END LOOP;
  IF (SELECT count(*) FROM world.regions WHERE world_id=NEW.world_id AND region_type='country') <> 1 THEN RAISE EXCEPTION 'World requires one country'; END IF;
  RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER region_hierarchy AFTER INSERT OR UPDATE ON world.regions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION world.check_region_hierarchy();

CREATE FUNCTION world.check_population_total() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE region uuid; expected bigint; actual bigint; kind text;
BEGIN
  FOR region IN SELECT DISTINCT value FROM unnest(ARRAY[NEW.region_id,OLD.region_id]) value WHERE value IS NOT NULL LOOP
    SELECT s.population,r.region_type INTO expected,kind FROM world.region_states s JOIN world.regions r ON r.id=s.region_id WHERE s.region_id=region;
    IF NOT FOUND THEN CONTINUE; END IF;
    SELECT COALESCE(sum(headcount),0) INTO actual FROM world.population_cohorts WHERE region_id=region;
    IF actual<>expected THEN RAISE EXCEPTION 'Population cohort total mismatch'; END IF;
    IF kind NOT IN ('village','urban_village') AND actual<>0 THEN RAISE EXCEPTION 'NPC cohorts belong to leaf regions'; END IF;
  END LOOP;
  RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER cohort_total AFTER INSERT OR UPDATE OR DELETE ON world.population_cohorts DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION world.check_population_total();
CREATE CONSTRAINT TRIGGER state_population AFTER INSERT OR UPDATE ON world.region_states DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION world.check_population_total();

-- These tables are server-owned. No direct anonymous/authenticated client access.
DO $$ DECLARE t text; role_name text; BEGIN
  FOR t IN SELECT tablename FROM pg_tables WHERE schemaname='world' LOOP
    EXECUTE format('ALTER TABLE world.%I ENABLE ROW LEVEL SECURITY',t);
    EXECUTE format('REVOKE ALL ON world.%I FROM PUBLIC',t);
    FOREACH role_name IN ARRAY ARRAY['anon','authenticated'] LOOP
      IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname=role_name) THEN EXECUTE format('REVOKE ALL ON world.%I FROM %I',t,role_name); END IF;
    END LOOP;
  END LOOP;
END $$;
