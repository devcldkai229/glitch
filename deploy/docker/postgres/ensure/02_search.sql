-- Idempotent: adds the `search` schema and roles to an EXISTING local
-- database (init/ scripts only run on a fresh volume). Creates and grants
-- only; never drops or alters other schemas. Run by tools/db-ensure.ps1,
-- which passes the local role password (the one every <svc>_app/_migrate
-- role uses, taken from Identity's DATABASE_URL) as psql variable rolepw.

\set ON_ERROR_STOP on

CREATE SCHEMA IF NOT EXISTS search;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'search_migrate') THEN
    CREATE ROLE search_migrate LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'search_app') THEN
    CREATE ROLE search_app LOGIN;
  END IF;
END
$$;

\if :{?rolepw}
ALTER ROLE search_migrate PASSWORD :'rolepw';
ALTER ROLE search_app PASSWORD :'rolepw';
\else
-- Same default as init/01_schemas_and_roles.sql.
ALTER ROLE search_migrate PASSWORD 'glitch_local_dev';
ALTER ROLE search_app PASSWORD 'glitch_local_dev';
\endif

GRANT CREATE ON DATABASE glitch TO search_migrate;
GRANT USAGE, CREATE ON SCHEMA search TO search_migrate;
GRANT USAGE ON SCHEMA search TO search_app;
ALTER SCHEMA search OWNER TO search_migrate;

ALTER DEFAULT PRIVILEGES FOR ROLE search_migrate IN SCHEMA search
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO search_app;
ALTER DEFAULT PRIVILEGES FOR ROLE search_migrate IN SCHEMA search
  GRANT USAGE, SELECT ON SEQUENCES TO search_app;
