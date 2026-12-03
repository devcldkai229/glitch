-- Idempotent: adds the `voice_memory` schema (AI-11, GL-ADR-064) and roles to an EXISTING local
-- database (init/ scripts only run on a fresh volume). Creates and grants
-- only; never drops or alters other schemas. Run by tools/db-ensure.ps1,
-- which passes the local role password (the one every <svc>_app/_migrate
-- role uses, taken from Identity's DATABASE_URL) as psql variable rolepw.

\set ON_ERROR_STOP on

CREATE SCHEMA IF NOT EXISTS voice_memory;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'voice_memory_migrate') THEN
    CREATE ROLE voice_memory_migrate LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'voice_memory_app') THEN
    CREATE ROLE voice_memory_app LOGIN;
  END IF;
END
$$;

\if :{?rolepw}
ALTER ROLE voice_memory_migrate PASSWORD :'rolepw';
ALTER ROLE voice_memory_app PASSWORD :'rolepw';
\else
-- Same default as init/01_schemas_and_roles.sql.
ALTER ROLE voice_memory_migrate PASSWORD 'glitch_local_dev';
ALTER ROLE voice_memory_app PASSWORD 'glitch_local_dev';
\endif

GRANT CREATE ON DATABASE glitch TO voice_memory_migrate;
GRANT USAGE, CREATE ON SCHEMA voice_memory TO voice_memory_migrate;
GRANT USAGE ON SCHEMA voice_memory TO voice_memory_app;
ALTER SCHEMA voice_memory OWNER TO voice_memory_migrate;

ALTER DEFAULT PRIVILEGES FOR ROLE voice_memory_migrate IN SCHEMA voice_memory
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO voice_memory_app;
ALTER DEFAULT PRIVILEGES FOR ROLE voice_memory_migrate IN SCHEMA voice_memory
  GRANT USAGE, SELECT ON SEQUENCES TO voice_memory_app;
