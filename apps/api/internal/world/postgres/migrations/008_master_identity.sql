-- Expand the existing world: move the actual actor relation, keeping every ID,
-- foreign key and balance. The old name is an updatable compatibility view.
CREATE SCHEMA core;
CREATE SCHEMA game;
CREATE SCHEMA communication;
CREATE SCHEMA localization;
CREATE SCHEMA ops;
CREATE TYPE core.actor_kind AS ENUM ('player','company','organization','npc_household','npc_business','government','system');
ALTER TABLE economy.actors SET SCHEMA core;
ALTER TABLE core.actors RENAME COLUMN kind TO legacy_kind;
ALTER TABLE core.actors DROP CONSTRAINT actors_world_id_fkey;
ALTER TABLE core.actors ADD FOREIGN KEY(world_id) REFERENCES world.worlds(id);
ALTER TABLE core.actors ADD COLUMN kind core.actor_kind;
ALTER TABLE core.actors ADD COLUMN status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','suspended','closed'));
ALTER TABLE core.actors ADD COLUMN created_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE core.actors ADD COLUMN creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id();
UPDATE core.actors a SET kind=(CASE
 WHEN legacy_kind='player' THEN 'player'
 WHEN legacy_kind='organization' THEN 'organization'
 WHEN legacy_kind='household' THEN 'npc_household'
 WHEN legacy_kind='treasury' THEN 'government'
 WHEN legacy_kind='business' AND EXISTS(SELECT 1 FROM economy.businesses b WHERE b.actor_id=a.id AND b.npc) THEN 'npc_business'
 WHEN legacy_kind='business' AND owner_id IS NOT NULL THEN 'company'
 ELSE 'system' END)::core.actor_kind;
ALTER TABLE core.actors ALTER COLUMN kind SET NOT NULL;
CREATE VIEW economy.actors WITH(security_invoker=true) AS
 SELECT id,world_id,legacy_kind AS kind,name,region_id,owner_id FROM core.actors;
CREATE OR REPLACE FUNCTION governance.track_ownership() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NEW.legacy_kind='business' AND (TG_OP='INSERT' OR NEW.owner_id IS DISTINCT FROM OLD.owner_id) THEN
  UPDATE governance.ownership_history SET ends_at=clock_timestamp() WHERE business_id=NEW.id AND ends_at IS NULL;
  IF NEW.owner_id IS NOT NULL THEN INSERT INTO governance.ownership_history(world_id,business_id,owner_id,starts_at) VALUES(NEW.world_id,NEW.id,NEW.owner_id,clock_timestamp()); END IF;
 END IF; RETURN NEW;
END $$;

CREATE FUNCTION core.guard_actor() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Actor identities are permanent'; END IF;
 IF TG_OP='UPDATE' AND (ROW(NEW.id,NEW.world_id,NEW.legacy_kind,NEW.created_at,NEW.creation_xid)
   IS DISTINCT FROM ROW(OLD.id,OLD.world_id,OLD.legacy_kind,OLD.created_at,OLD.creation_xid)
   OR (NEW.kind IS DISTINCT FROM OLD.kind AND NOT (OLD.creation_xid=pg_current_xact_id() AND OLD.kind='system' AND NEW.kind='npc_business'))) THEN
   RAISE EXCEPTION 'Actor identity and kind are immutable';
 END IF;
 IF TG_OP='INSERT' THEN
  NEW.kind=(CASE NEW.legacy_kind WHEN 'player' THEN 'player' WHEN 'organization' THEN 'organization'
   WHEN 'household' THEN 'npc_household' WHEN 'treasury' THEN 'government'
   WHEN 'business' THEN CASE WHEN NEW.owner_id IS NULL THEN 'system' ELSE 'company' END ELSE 'system' END)::core.actor_kind;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER core_actor_identity BEFORE INSERT OR UPDATE OR DELETE ON core.actors FOR EACH ROW EXECUTE FUNCTION core.guard_actor();
CREATE FUNCTION core.classify_business() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NEW.npc THEN UPDATE core.actors SET kind='npc_business' WHERE id=NEW.actor_id AND kind='system'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER core_business_kind AFTER INSERT ON economy.businesses FOR EACH ROW EXECUTE FUNCTION core.classify_business();
CREATE VIEW core.actor_relations WITH(security_invoker=true) AS SELECT world_id,owner_id AS source_id,id AS target_id,'owns'::text AS relation FROM core.actors WHERE owner_id IS NOT NULL;

-- Supabase subjects are recorded only after server verification. Local actors
-- are retained without inventing auth.users or silently claiming an account.
CREATE TABLE core.auth_identities(id uuid PRIMARY KEY,issuer text NOT NULL,created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE game.characters(
 id uuid PRIMARY KEY,world_id uuid NOT NULL REFERENCES world.worlds(id),
 actor_id uuid NOT NULL UNIQUE,auth_user_id uuid REFERENCES core.auth_identities(id),
 identity_source text NOT NULL DEFAULT 'local' CHECK(identity_source IN ('local','supabase')),
 display_name text NOT NULL CHECK(char_length(display_name) BETWEEN 1 AND 50),
 name_key text GENERATED ALWAYS AS(lower(btrim(display_name))) STORED,
 status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','suspended','retired')),
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(world_id,auth_user_id),UNIQUE(world_id,id),
 FOREIGN KEY(world_id,actor_id) REFERENCES core.actors(world_id,id),
 CHECK((identity_source='local' AND auth_user_id IS NULL) OR (identity_source='supabase' AND auth_user_id IS NOT NULL))
);
-- Preserve existing local duplicates, while authenticated names are unique.
CREATE UNIQUE INDEX authenticated_character_names ON game.characters(world_id,name_key) WHERE identity_source='supabase';
INSERT INTO game.characters(id,world_id,actor_id,display_name) SELECT id,world_id,id,name FROM core.actors WHERE kind='player';
CREATE FUNCTION game.guard_character() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM core.actors WHERE id=NEW.actor_id AND world_id=NEW.world_id AND kind='player') THEN RAISE EXCEPTION 'Character requires a player actor in the same world'; END IF;
 IF TG_OP='UPDATE' AND (ROW(NEW.id,NEW.world_id,NEW.actor_id,NEW.created_at) IS DISTINCT FROM ROW(OLD.id,OLD.world_id,OLD.actor_id,OLD.created_at)
  OR (OLD.auth_user_id IS NOT NULL AND ROW(NEW.auth_user_id,NEW.identity_source) IS DISTINCT FROM ROW(OLD.auth_user_id,OLD.identity_source))) THEN RAISE EXCEPTION 'Character identity is immutable'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER game_character_guard BEFORE INSERT OR UPDATE ON game.characters FOR EACH ROW EXECUTE FUNCTION game.guard_character();
CREATE TRIGGER game_character_permanent BEFORE DELETE ON game.characters FOR EACH ROW EXECUTE FUNCTION economy.append_only();
CREATE FUNCTION game.local_character() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NEW.kind='player' THEN
  IF TG_OP='INSERT' THEN INSERT INTO game.characters(id,world_id,actor_id,display_name) VALUES(NEW.id,NEW.world_id,NEW.id,NEW.name);
  ELSIF NEW.name IS DISTINCT FROM OLD.name THEN UPDATE game.characters SET display_name=NEW.name WHERE actor_id=NEW.id; END IF;
 END IF; RETURN NEW;
END $$;
CREATE TRIGGER local_character_identity AFTER INSERT OR UPDATE OF name ON core.actors FOR EACH ROW EXECUTE FUNCTION game.local_character();
CREATE VIEW game.character_stats WITH(security_invoker=true) AS SELECT p.actor_id AS character_id,p.world_id,p.energy,p.energy_at,p.xp AS experience,1+p.xp/100 AS level FROM life.profiles p;
CREATE VIEW game.character_skills WITH(security_invoker=true) AS SELECT p.actor_id AS character_id,p.world_id,s.skill,s.value FROM life.profiles p CROSS JOIN LATERAL (VALUES('agriculture',p.agriculture),('trade',p.trade),('civic',p.civic)) s(skill,value);

-- Keep old results readable, and extend idempotency to the command namespace.
ALTER TABLE economy.commands SET SCHEMA core;
ALTER TABLE core.commands RENAME TO command_requests;
ALTER TABLE core.command_requests RENAME COLUMN command_key TO idempotency_key;
ALTER TABLE core.command_requests RENAME COLUMN fingerprint TO request_hash;
ALTER TABLE core.command_requests RENAME COLUMN response TO response_body;
ALTER TABLE core.command_requests DROP CONSTRAINT commands_pkey;
ALTER TABLE core.command_requests ADD COLUMN id uuid NOT NULL DEFAULT gen_random_uuid() PRIMARY KEY;
ALTER TABLE core.command_requests ADD COLUMN world_id uuid;
UPDATE core.command_requests c SET world_id=a.world_id FROM core.actors a WHERE a.id=c.actor_id;
ALTER TABLE core.command_requests ALTER COLUMN world_id SET NOT NULL;
ALTER TABLE core.command_requests ADD COLUMN command_type text NOT NULL DEFAULT 'legacy';
ALTER TABLE core.command_requests ADD COLUMN status text NOT NULL DEFAULT 'completed' CHECK(status='completed');
ALTER TABLE core.command_requests ADD COLUMN response_code integer NOT NULL DEFAULT 200;
ALTER TABLE core.command_requests ADD COLUMN created_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE core.command_requests ADD COLUMN completed_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE core.command_requests ADD FOREIGN KEY(world_id,actor_id) REFERENCES core.actors(world_id,id);
ALTER TABLE core.command_requests ADD UNIQUE(world_id,actor_id,command_type,idempotency_key);
CREATE FUNCTION core.command_world() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NEW.world_id IS NULL THEN SELECT world_id INTO NEW.world_id FROM core.actors WHERE id=NEW.actor_id; END IF; RETURN NEW;
END $$;
CREATE TRIGGER core_command_world BEFORE INSERT ON core.command_requests FOR EACH ROW EXECUTE FUNCTION core.command_world();
CREATE VIEW economy.commands WITH(security_invoker=true) AS SELECT actor_id,idempotency_key AS command_key,request_hash AS fingerprint,response_body AS response FROM core.command_requests WHERE command_type='legacy';

-- These are compatibility projections, not duplicate authorities.
CREATE VIEW communication.spaces WITH(security_invoker=true) AS SELECT * FROM social.communication_spaces;
CREATE VIEW communication.messages WITH(security_invoker=true) AS SELECT * FROM social.messages;
CREATE VIEW communication.space_memberships WITH(security_invoker=true) AS SELECT * FROM social.space_memberships;
CREATE VIEW communication.content_reports WITH(security_invoker=true) AS SELECT * FROM social.content_reports;
CREATE TABLE localization.content_keys(key text PRIMARY KEY,namespace text NOT NULL);
CREATE TABLE localization.content_translations(key text NOT NULL REFERENCES localization.content_keys(key),locale text NOT NULL CHECK(locale IN ('id-ID','en-US')),text text NOT NULL,PRIMARY KEY(key,locale));
CREATE TABLE core.operator_grants(auth_user_id uuid NOT NULL REFERENCES core.auth_identities(id),world_id uuid NOT NULL REFERENCES world.worlds(id),permission text NOT NULL CHECK(permission IN ('operations.read','moderation.review')),PRIMARY KEY(auth_user_id,world_id,permission));
-- Governance reads the canonical residence history. Pre-social change points
-- remain available for old electoral snapshots, without mirroring new moves.
ALTER TABLE governance.residencies RENAME TO residency_history_legacy;
CREATE VIEW governance.residencies WITH(security_invoker=true) AS
 SELECT id::text,world_id,actor_id,region_id,started_at AS starts_at FROM social.residencies
 UNION ALL
 SELECT h.id::text,h.world_id,h.actor_id,h.region_id,h.starts_at FROM governance.residency_history_legacy h
 WHERE NOT EXISTS(SELECT 1 FROM social.residencies r WHERE r.actor_id=h.actor_id AND r.started_at<=h.starts_at);
DO $$ DECLARE s text; n text; BEGIN
 FOREACH s IN ARRAY ARRAY['core','game','communication','localization','ops'] LOOP
  EXECUTE format('REVOKE ALL ON SCHEMA %I FROM PUBLIC',s);
  EXECUTE format('REVOKE ALL ON ALL TABLES IN SCHEMA %I FROM PUBLIC',s);
  FOR n IN SELECT tablename FROM pg_tables WHERE schemaname=s LOOP EXECUTE format('ALTER TABLE %I.%I ENABLE ROW LEVEL SECURITY',s,n); END LOOP;
  FOR n IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon','authenticated') LOOP
   EXECUTE format('REVOKE ALL ON SCHEMA %I FROM %I',s,n);
   EXECUTE format('REVOKE ALL ON ALL TABLES IN SCHEMA %I FROM %I',s,n);
  END LOOP;
 END LOOP;
END $$;
REVOKE ALL ON economy.actors,economy.commands FROM PUBLIC;
