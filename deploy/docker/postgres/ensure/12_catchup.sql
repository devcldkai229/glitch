-- Idempotent: adds the `catchup` schema (AI-5 Catch-up) and roles to an EXISTING local
-- database (init/ scripts only run on a fresh volume). Creates and grants
-- only; never drops or alters other schemas. Run by tools/db-ensure.ps1,
-- which passes the local role password (the one every <svc>_app/_migrate
-- role uses, taken from Identity's DATABASE_URL) as psql variable rolepw.

\set ON_ERROR_STOP on

CREATE SCHEMA IF NOT EXISTS catchup;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'catchup_migrate') THEN
    CREATE ROLE catchup_migrate LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'catchup_app') THEN
    CREATE ROLE catchup_app LOGIN;
  END IF;
END
$$;

\if :{?rolepw}
ALTER ROLE catchup_migrate PASSWORD :'rolepw';
ALTER ROLE catchup_app PASSWORD :'rolepw';
\else
-- Same default as init/01_schemas_and_roles.sql.
ALTER ROLE catchup_migrate PASSWORD 'glitch_local_dev';
ALTER ROLE catchup_app PASSWORD 'glitch_local_dev';
\endif

GRANT CREATE ON DATABASE glitch TO catchup_migrate;
GRANT USAGE, CREATE ON SCHEMA catchup TO catchup_migrate;
GRANT USAGE ON SCHEMA catchup TO catchup_app;
ALTER SCHEMA catchup OWNER TO catchup_migrate;

ALTER DEFAULT PRIVILEGES FOR ROLE catchup_migrate IN SCHEMA catchup
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO catchup_app;
ALTER DEFAULT PRIVILEGES FOR ROLE catchup_migrate IN SCHEMA catchup
  GRANT USAGE, SELECT ON SEQUENCES TO catchup_app;
