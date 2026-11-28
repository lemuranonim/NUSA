-- Run as the migration owner after migrations, on staging first. No passwords
-- or LOGIN roles are created here; assign login credentials via secret manager.
DO $$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_roles WHERE rolname='nusa_api_runtime') THEN CREATE ROLE nusa_api_runtime NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE; END IF;
 IF NOT EXISTS(SELECT 1 FROM pg_roles WHERE rolname='nusa_worker_runtime') THEN CREATE ROLE nusa_worker_runtime NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE; END IF;
END $$;
DO $$ DECLARE s text; t text; role_name text; BEGIN
 FOREACH role_name IN ARRAY ARRAY['nusa_api_runtime','nusa_worker_runtime'] LOOP
  FOREACH s IN ARRAY ARRAY['world','core','game','economy','governance','governance_private','social','life','communication','localization','ops'] LOOP
   EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I',s,role_name);
   EXECUTE format('REVOKE CREATE ON SCHEMA %I FROM %I',s,role_name);
   EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA %I TO %I',s,role_name);
   EXECUTE format('GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA %I TO %I',s,role_name);
   EXECUTE format('GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA %I TO %I',s,role_name);
   FOR t IN SELECT tablename FROM pg_tables WHERE schemaname=s LOOP
    IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname=s AND tablename=t AND policyname=role_name) THEN
     EXECUTE format('CREATE POLICY %I ON %I.%I TO %I USING(true) WITH CHECK(true)',role_name,s,t,role_name);
    END IF;
   END LOOP;
  END LOOP;
 END LOOP;
END $$;
-- Grant one group to a separately provisioned LOGIN role. Never use an owner,
-- superuser, service-role key, or migration credential as the runtime password.
