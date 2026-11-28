-- Supabase only, after migration and runtime role provisioning. The function
-- exposes a boolean decision, never rows from private schemas.
CREATE OR REPLACE FUNCTION public.nusa_can_receive(topic text) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM game.characters c JOIN core.actors a ON a.id=c.actor_id
 JOIN governance.citizens g ON g.actor_id=c.actor_id
 WHERE c.auth_user_id=auth.uid() AND c.status='active' AND a.status='active' AND NOT g.suspended
 AND topic IN ('user:'||c.auth_user_id::text,'world:'||c.world_id::text))
$$;
REVOKE ALL ON FUNCTION public.nusa_can_receive(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.nusa_can_receive(text) TO authenticated;
DROP POLICY IF EXISTS nusa_invalidation_read ON realtime.messages;
CREATE POLICY nusa_invalidation_read ON realtime.messages FOR SELECT TO authenticated
 USING(extension='broadcast' AND public.nusa_can_receive(realtime.topic()));
-- No client INSERT policy is granted. Server dispatch sends opaque
-- invalidations only; all private reads/mutations are re-authorized by Go.
