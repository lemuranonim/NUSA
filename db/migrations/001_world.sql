-- Apply using a PostgreSQL owner/migration role. The backend uses DATABASE_URL.
-- Aggregate storage deliberately serializes this small prototype's shared world.
BEGIN;
CREATE TABLE IF NOT EXISTS public.nusa_world_state (
  id text PRIMARY KEY CHECK (id = 'main'),
  version bigint NOT NULL DEFAULT 1,
  data jsonb NOT NULL CHECK (jsonb_typeof(data) = 'object'),
  updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE public.nusa_world_state ENABLE ROW LEVEL SECURITY;
-- No client RLS policies: only the server's dedicated database role may read/write.
REVOKE ALL ON public.nusa_world_state FROM PUBLIC;
DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'anon') THEN
    REVOKE ALL ON public.nusa_world_state FROM anon;
  END IF;
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'authenticated') THEN
    REVOKE ALL ON public.nusa_world_state FROM authenticated;
  END IF;
END $$;
COMMIT;
