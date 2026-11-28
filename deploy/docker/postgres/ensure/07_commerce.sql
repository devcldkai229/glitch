-- Idempotent: adds the `commerce` schema (GL-ADR-042) and roles to an EXISTING local
-- database (init/ scripts only run on a fresh volume). Creates and grants
-- only; never drops or alters other schemas. Run by tools/db-ensure.ps1,
-- which passes the local role password (the one every <svc>_app/_migrate
-- role uses, taken from Identity's DATABASE_URL) as psql variable rolepw.

\set ON_ERROR_STOP on

CREATE SCHEMA IF NOT EXISTS commerce;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'commerce_migrate') THEN
    CREATE ROLE commerce_migrate LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'commerce_app') THEN
    CREATE ROLE commerce_app LOGIN;
  END IF;
END
$$;

\if :{?rolepw}
ALTER ROLE commerce_migrate PASSWORD :'rolepw';
ALTER ROLE commerce_app PASSWORD :'rolepw';
\else
-- Same default as init/01_schemas_and_roles.sql.
ALTER ROLE commerce_migrate PASSWORD 'glitch_local_dev';
ALTER ROLE commerce_app PASSWORD 'glitch_local_dev';
\endif

GRANT CREATE ON DATABASE glitch TO commerce_migrate;
GRANT USAGE, CREATE ON SCHEMA commerce TO commerce_migrate;
GRANT USAGE ON SCHEMA commerce TO commerce_app;
ALTER SCHEMA commerce OWNER TO commerce_migrate;

ALTER DEFAULT PRIVILEGES FOR ROLE commerce_migrate IN SCHEMA commerce
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO commerce_app;
ALTER DEFAULT PRIVILEGES FOR ROLE commerce_migrate IN SCHEMA commerce
  GRANT USAGE, SELECT ON SEQUENCES TO commerce_app;
