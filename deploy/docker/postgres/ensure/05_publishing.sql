-- Idempotent: adds the `publishing` schema (GL-ADR-038) and roles to an EXISTING local
-- database (init/ scripts only run on a fresh volume). Creates and grants
-- only; never drops or alters other schemas. Run by tools/db-ensure.ps1,
-- which passes the local role password (the one every <svc>_app/_migrate
-- role uses, taken from Identity's DATABASE_URL) as psql variable rolepw.

\set ON_ERROR_STOP on

CREATE SCHEMA IF NOT EXISTS publishing;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'publishing_migrate') THEN
    CREATE ROLE publishing_migrate LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'publishing_app') THEN
    CREATE ROLE publishing_app LOGIN;
  END IF;
END
$$;

\if :{?rolepw}
ALTER ROLE publishing_migrate PASSWORD :'rolepw';
ALTER ROLE publishing_app PASSWORD :'rolepw';
\else
-- Same default as init/01_schemas_and_roles.sql.
ALTER ROLE publishing_migrate PASSWORD 'glitch_local_dev';
ALTER ROLE publishing_app PASSWORD 'glitch_local_dev';
\endif

GRANT CREATE ON DATABASE glitch TO publishing_migrate;
GRANT USAGE, CREATE ON SCHEMA publishing TO publishing_migrate;
GRANT USAGE ON SCHEMA publishing TO publishing_app;
ALTER SCHEMA publishing OWNER TO publishing_migrate;

ALTER DEFAULT PRIVILEGES FOR ROLE publishing_migrate IN SCHEMA publishing
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO publishing_app;
ALTER DEFAULT PRIVILEGES FOR ROLE publishing_migrate IN SCHEMA publishing
  GRANT USAGE, SELECT ON SEQUENCES TO publishing_app;
