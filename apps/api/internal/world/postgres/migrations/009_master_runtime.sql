CREATE TABLE core.outbox_events(
 event_id uuid PRIMARY KEY,world_id uuid NOT NULL REFERENCES world.worlds(id),
 event_type text NOT NULL CHECK(position('.' IN event_type)>0),event_version integer NOT NULL DEFAULT 1 CHECK(event_version>0),
 aggregate_type text NOT NULL,aggregate_id text NOT NULL,aggregate_version bigint NOT NULL DEFAULT 1,
 actor_id uuid,correlation_id uuid,causation_id uuid,occurred_at timestamptz NOT NULL,
 payload jsonb NOT NULL,visibility text NOT NULL CHECK(visibility IN ('public','private','organization')),
 source_namespace text NOT NULL,source_id text NOT NULL,published_at timestamptz,
 attempt_count integer NOT NULL DEFAULT 0,next_attempt_at timestamptz NOT NULL DEFAULT now(),last_error_code text,
 UNIQUE(source_namespace,source_id),FOREIGN KEY(world_id,actor_id) REFERENCES core.actors(world_id,id)
);
CREATE INDEX core_outbox_pending ON core.outbox_events(next_attempt_at,occurred_at,event_id) WHERE published_at IS NULL;
CREATE TABLE core.processed_events(event_id uuid NOT NULL REFERENCES core.outbox_events(event_id),consumer text NOT NULL,processed_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(event_id,consumer));
CREATE TRIGGER core_processed_immutable BEFORE UPDATE OR DELETE ON core.processed_events FOR EACH ROW EXECUTE FUNCTION economy.append_only();
CREATE FUNCTION core.outbox_guard() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Domain event history is permanent'; END IF;
 IF ROW(NEW.event_id,NEW.world_id,NEW.event_type,NEW.event_version,NEW.aggregate_type,NEW.aggregate_id,NEW.aggregate_version,NEW.actor_id,NEW.correlation_id,NEW.causation_id,NEW.occurred_at,NEW.payload,NEW.visibility,NEW.source_namespace,NEW.source_id)
 IS DISTINCT FROM ROW(OLD.event_id,OLD.world_id,OLD.event_type,OLD.event_version,OLD.aggregate_type,OLD.aggregate_id,OLD.aggregate_version,OLD.actor_id,OLD.correlation_id,OLD.causation_id,OLD.occurred_at,OLD.payload,OLD.visibility,OLD.source_namespace,OLD.source_id) THEN RAISE EXCEPTION 'Domain event envelope is immutable'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER core_outbox_history BEFORE UPDATE OR DELETE ON core.outbox_events FOR EACH ROW EXECUTE FUNCTION core.outbox_guard();
CREATE FUNCTION core.capture_event() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE v jsonb; sid text; typ text; agg text; aid uuid; vis text; occurred timestamptz; BEGIN
 v=to_jsonb(NEW);sid=COALESCE(v->>'id',v->>'event_id');
 typ=COALESCE(v->>'event_key',v->>'event_type');
 IF TG_TABLE_SCHEMA='world' THEN typ='world.tick.committed';
 ELSIF TG_TABLE_SCHEMA='economy' THEN
  typ=CASE typ WHEN 'MARKET_TRADE' THEN 'economy.trade.settled' WHEN 'PRODUCTION_COMPLETED' THEN 'economy.production.completed' WHEN 'SHIPMENT_DELIVERED' THEN 'economy.shipment.delivered' ELSE 'economy.'||replace(lower(typ),'_','.') END;
 END IF;
 IF position('.' IN typ)=0 THEN typ=TG_TABLE_SCHEMA||'.'||lower(typ); END IF;
 aid=NULLIF(v->>'actor_id','')::uuid;vis=COALESCE(v->>'visibility','public');
 IF vis NOT IN ('public','organization') THEN vis='private'; END IF;
 agg=COALESCE(v->>'aggregate_id',v->>'reference',v->>'tick_no',sid);
 occurred=(v->>'created_at')::timestamptz;
 INSERT INTO core.outbox_events(event_id,world_id,event_type,aggregate_type,aggregate_id,aggregate_version,actor_id,correlation_id,occurred_at,payload,visibility,source_namespace,source_id)
 VALUES(md5(TG_TABLE_SCHEMA||':'||sid)::uuid,(v->>'world_id')::uuid,typ,TG_TABLE_SCHEMA,agg,COALESCE(v->>'tick_no','1')::bigint,aid,NULLIF(current_setting('nusa.request_id',true),'')::uuid,occurred,COALESCE(v->'payload',v->'parameters','{}'::jsonb),vis,TG_TABLE_SCHEMA,sid) ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;
CREATE TRIGGER core_economy_event AFTER INSERT ON economy.outbox_events FOR EACH ROW EXECUTE FUNCTION core.capture_event();
CREATE TRIGGER core_world_event AFTER INSERT ON world.outbox_events FOR EACH ROW EXECUTE FUNCTION core.capture_event();
CREATE TRIGGER core_social_event AFTER INSERT ON social.audit_events FOR EACH ROW EXECUTE FUNCTION core.capture_event();
CREATE TRIGGER core_governance_event AFTER INSERT ON governance.audit_events FOR EACH ROW EXECUTE FUNCTION core.capture_event();
CREATE FUNCTION game.character_event() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 INSERT INTO core.outbox_events(event_id,world_id,event_type,aggregate_type,aggregate_id,actor_id,occurred_at,payload,visibility,source_namespace,source_id)
 VALUES(md5('character:'||NEW.id::text)::uuid,NEW.world_id,'character.created','character',NEW.id::text,NEW.actor_id,NEW.created_at,jsonb_build_object('character_id',NEW.id),'private','character',NEW.id::text) ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;
CREATE TRIGGER canonical_character_event AFTER INSERT ON game.characters FOR EACH ROW EXECUTE FUNCTION game.character_event();

CREATE TABLE ops.scheduled_jobs(
 id uuid PRIMARY KEY,world_id uuid NOT NULL REFERENCES world.worlds(id),job_type text NOT NULL CHECK(job_type IN ('world_tick','scheduled_actions','outbox')),
 aggregate_id uuid NOT NULL,due_at timestamptz NOT NULL,status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','leased','completed','retryable_failed','terminal_failed','cancelled')),
 attempt_count integer NOT NULL DEFAULT 0,lease_owner uuid,lease_expires_at timestamptz,idempotency_key text NOT NULL,last_error_code text,completed_at timestamptz,
 UNIQUE(world_id,job_type,idempotency_key),CHECK((status='leased')=(lease_owner IS NOT NULL AND lease_expires_at IS NOT NULL))
);
CREATE INDEX ops_due_jobs ON ops.scheduled_jobs(job_type,due_at,id) WHERE status IN ('pending','retryable_failed','leased');
CREATE FUNCTION ops.schedule_action() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE v jsonb; due timestamptz; wid uuid; sid text; key text; BEGIN
 v=to_jsonb(NEW);due=COALESCE(v->>'finish_at',v->>'ends_at',v->>'arrives_at')::timestamptz;
 IF due IS NULL THEN RETURN NEW; END IF;
 wid=NULLIF(v->>'world_id','')::uuid;
 IF wid IS NULL THEN SELECT world_id INTO wid FROM core.actors WHERE id=NULLIF(v->>'actor_id','')::uuid; END IF;
 IF wid IS NULL THEN RAISE EXCEPTION 'Scheduled action requires a world'; END IF;
 sid=v->>'id';key=TG_TABLE_SCHEMA||'.'||TG_TABLE_NAME||':'||sid||':'||extract(epoch FROM due)::text;
 INSERT INTO ops.scheduled_jobs(id,world_id,job_type,aggregate_id,due_at,idempotency_key)
 VALUES(md5(key)::uuid,wid,'scheduled_actions',sid::uuid,due,key) ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;
CREATE TRIGGER ops_employment_due AFTER INSERT ON economy.employment_contracts FOR EACH ROW EXECUTE FUNCTION ops.schedule_action();
CREATE TRIGGER ops_production_due AFTER INSERT ON economy.production_jobs FOR EACH ROW EXECUTE FUNCTION ops.schedule_action();
CREATE TRIGGER ops_shipment_due AFTER INSERT ON economy.shipments FOR EACH ROW EXECUTE FUNCTION ops.schedule_action();
CREATE TRIGGER ops_personal_due AFTER INSERT ON life.jobs FOR EACH ROW EXECUTE FUNCTION ops.schedule_action();
CREATE TRIGGER ops_contribution_due AFTER INSERT ON social.contributions FOR EACH ROW EXECUTE FUNCTION ops.schedule_action();
CREATE TRIGGER ops_public_work_due AFTER INSERT ON governance.public_work FOR EACH ROW EXECUTE FUNCTION ops.schedule_action();
CREATE TRIGGER ops_construction_due AFTER INSERT OR UPDATE OF finish_at ON governance.projects FOR EACH ROW EXECUTE FUNCTION ops.schedule_action();
CREATE TABLE ops.worker_leases(world_id uuid NOT NULL REFERENCES world.worlds(id),worker_type text NOT NULL,owner_id uuid NOT NULL,expires_at timestamptz NOT NULL,heartbeat_at timestamptz NOT NULL,PRIMARY KEY(world_id,worker_type));
CREATE TABLE ops.audit_events(id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,world_id uuid NOT NULL REFERENCES world.worlds(id),actor_id uuid REFERENCES core.actors(id),event_type text NOT NULL,request_id uuid,payload jsonb NOT NULL DEFAULT '{}',created_at timestamptz NOT NULL DEFAULT now());
CREATE TRIGGER ops_audit_immutable BEFORE UPDATE OR DELETE ON ops.audit_events FOR EACH ROW EXECUTE FUNCTION economy.append_only();
CREATE TABLE ops.simulation_snapshots(world_id uuid NOT NULL REFERENCES world.worlds(id),tick_no bigint NOT NULL,state_hash text NOT NULL,snapshot jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(world_id,tick_no));
CREATE TRIGGER ops_snapshot_immutable BEFORE UPDATE OR DELETE ON ops.simulation_snapshots FOR EACH ROW EXECUTE FUNCTION economy.append_only();
CREATE TABLE ops.request_limits(bucket text NOT NULL,window_at timestamptz NOT NULL,count integer NOT NULL CHECK(count>0),PRIMARY KEY(bucket,window_at));
DO $$ DECLARE s text; n text; BEGIN
 FOREACH s IN ARRAY ARRAY['core','ops'] LOOP
  EXECUTE format('REVOKE ALL ON ALL TABLES IN SCHEMA %I FROM PUBLIC',s);
  FOR n IN SELECT tablename FROM pg_tables WHERE schemaname=s LOOP EXECUTE format('ALTER TABLE %I.%I ENABLE ROW LEVEL SECURITY',s,n); END LOOP;
  FOR n IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon','authenticated') LOOP EXECUTE format('REVOKE ALL ON ALL TABLES IN SCHEMA %I FROM %I',s,n); END LOOP;
 END LOOP;
END $$;
