-- Supabase-only addition, independent of game migrations 001-009.
-- Apply only after approval of docs/STAGING_AUTH_RECOVERY_REVIEW_V0.6.1.md.
-- The owner must already be able to read auth.users. No ownership/auth rows change.
BEGIN;

CREATE OR REPLACE FUNCTION core.auth_email_registered(p_email text)
RETURNS boolean
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $function$
  SELECT EXISTS (
    SELECT 1 FROM auth.users AS u
    WHERE lower(u.email) = lower(btrim(p_email))
      AND u.deleted_at IS NULL
      AND u.is_anonymous IS NOT TRUE
  );
$function$;

REVOKE ALL ON FUNCTION core.auth_email_registered(text) FROM PUBLIC;
REVOKE ALL ON FUNCTION core.auth_email_registered(text) FROM anon, authenticated, nusa_worker_staging;
GRANT EXECUTE ON FUNCTION core.auth_email_registered(text) TO nusa_api_staging;

COMMENT ON FUNCTION core.auth_email_registered(text) IS
  'NUSA recovery eligibility only; boolean email match, no identity listing or Auth writes. API applies shared global/email request limits.';

COMMIT;
