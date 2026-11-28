CREATE SCHEMA life;
CREATE TABLE life.rulesets (
 version text PRIMARY KEY, checksum text NOT NULL, parameters jsonb NOT NULL
);
CREATE TABLE life.states (
 world_id uuid PRIMARY KEY REFERENCES world.worlds(id),
 ruleset_version text NOT NULL REFERENCES life.rulesets(version), activated_at timestamptz NOT NULL
);
CREATE TABLE life.profiles (
 actor_id uuid PRIMARY KEY, world_id uuid NOT NULL,
 energy integer NOT NULL DEFAULT 100 CHECK(energy BETWEEN 0 AND 100),
 energy_at timestamptz NOT NULL, xp integer NOT NULL DEFAULT 0 CHECK(xp BETWEEN 0 AND 1000000),
 agriculture integer NOT NULL DEFAULT 1 CHECK(agriculture BETWEEN 1 AND 100),
 trade integer NOT NULL DEFAULT 1 CHECK(trade BETWEEN 1 AND 100),
 civic integer NOT NULL DEFAULT 1 CHECK(civic BETWEEN 1 AND 100),
 FOREIGN KEY(world_id,actor_id) REFERENCES economy.actors(world_id,id)
);
CREATE TABLE life.jobs (
 id uuid PRIMARY KEY, world_id uuid NOT NULL, actor_id uuid NOT NULL REFERENCES life.profiles(actor_id),
 region_id uuid NOT NULL, kind text NOT NULL CHECK(kind IN ('harvest','learn')),
 skill text NOT NULL CHECK(skill IN ('agriculture','trade','civic')),
 status text NOT NULL CHECK(status IN ('running','completed')),
 starts_at timestamptz NOT NULL, finish_at timestamptz NOT NULL, completed_at timestamptz,
 output_quantity bigint NOT NULL DEFAULT 0 CHECK(output_quantity BETWEEN 0 AND 20),
 water_used bigint NOT NULL DEFAULT 0 CHECK(water_used BETWEEN 0 AND 10),
 tuition_journal_id uuid REFERENCES economy.journals(id),
 inventory_movement_id bigint REFERENCES economy.inventory_movements(id),
 FOREIGN KEY(world_id,actor_id) REFERENCES economy.actors(world_id,id),
 FOREIGN KEY(world_id,region_id) REFERENCES world.regions(world_id,id),
 CHECK(finish_at>starts_at), CHECK((kind='harvest' AND water_used>0 AND output_quantity>0 AND tuition_journal_id IS NULL) OR (kind='learn' AND output_quantity=0 AND water_used=0 AND tuition_journal_id IS NOT NULL))
);
CREATE UNIQUE INDEX one_personal_job ON life.jobs(actor_id) WHERE status='running';
CREATE INDEX due_life_jobs ON life.jobs(world_id,finish_at) WHERE status='running';
CREATE TABLE life.activity_costs (
 actor_id uuid NOT NULL REFERENCES life.profiles(actor_id), source_type text NOT NULL,
 source_id uuid NOT NULL, energy integer NOT NULL CHECK(energy BETWEEN 1 AND 100), created_at timestamptz NOT NULL,
 PRIMARY KEY(actor_id,source_type,source_id)
);
CREATE TABLE life.experience_events (
 actor_id uuid NOT NULL REFERENCES life.profiles(actor_id), source_type text NOT NULL,
 source_id uuid NOT NULL, xp integer NOT NULL CHECK(xp BETWEEN 0 AND 1000000),
 skill text NOT NULL CHECK(skill IN ('agriculture','trade','civic')), skill_delta integer NOT NULL CHECK(skill_delta BETWEEN 0 AND 100),
 created_at timestamptz NOT NULL, PRIMARY KEY(actor_id,source_type,source_id)
);
CREATE TABLE life.legacy_links (
 world_id uuid NOT NULL REFERENCES world.worlds(id), legacy_id text NOT NULL,
 actor_id uuid NOT NULL UNIQUE REFERENCES life.profiles(actor_id), name text NOT NULL,
 archive_hash text NOT NULL, linked_at timestamptz NOT NULL,
 PRIMARY KEY(world_id,legacy_id)
);
CREATE FUNCTION life.immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 RAISE EXCEPTION 'life proof is immutable';
END $$;
CREATE FUNCTION life.player_guard() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM economy.actors WHERE world_id=NEW.world_id AND id=NEW.actor_id AND kind='player') THEN
  RAISE EXCEPTION 'life profile requires a player in this world';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER life_player BEFORE INSERT OR UPDATE OF actor_id,world_id ON life.profiles FOR EACH ROW EXECUTE FUNCTION life.player_guard();
CREATE FUNCTION life.job_guard() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF ROW(NEW.id,NEW.world_id,NEW.actor_id,NEW.region_id,NEW.kind,NEW.skill,NEW.starts_at,NEW.finish_at,NEW.output_quantity,NEW.water_used,NEW.tuition_journal_id)
 IS DISTINCT FROM ROW(OLD.id,OLD.world_id,OLD.actor_id,OLD.region_id,OLD.kind,OLD.skill,OLD.starts_at,OLD.finish_at,OLD.output_quantity,OLD.water_used,OLD.tuition_journal_id)
 OR OLD.status<>'running' OR NEW.status<>'completed' OR NEW.completed_at IS NULL THEN
  RAISE EXCEPTION 'invalid life job transition';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER life_job_transition BEFORE UPDATE ON life.jobs FOR EACH ROW EXECUTE FUNCTION life.job_guard();
CREATE TRIGGER life_job_delete BEFORE DELETE ON life.jobs FOR EACH ROW EXECUTE FUNCTION life.immutable();
DO $$ DECLARE n text; BEGIN
 FOREACH n IN ARRAY ARRAY['rulesets','activity_costs','experience_events','legacy_links'] LOOP
  EXECUTE format('CREATE TRIGGER immutable_proof BEFORE UPDATE OR DELETE ON life.%I FOR EACH ROW EXECUTE FUNCTION life.immutable()',n);
 END LOOP;
 FOR n IN SELECT tablename FROM pg_tables WHERE schemaname='life' LOOP
  EXECUTE format('ALTER TABLE life.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('REVOKE ALL ON life.%I FROM PUBLIC',n);
 END LOOP;
 FOR n IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon','authenticated') LOOP
  EXECUTE format('REVOKE ALL ON SCHEMA life FROM %I',n);
  EXECUTE format('REVOKE ALL ON ALL TABLES IN SCHEMA life FROM %I',n);
 END LOOP;
END $$;
REVOKE ALL ON SCHEMA life FROM PUBLIC;
