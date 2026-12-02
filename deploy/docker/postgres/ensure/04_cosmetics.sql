-- Idempotent: adds the `cosmetics` schema (GL-ADR-034) and roles to an EXISTING local
-- database (init/ scripts only run on a fresh volume). Creates and grants
-- only; never drops or alters other schemas. Run by tools/db-ensure.ps1,
-- which passes the local role password (the one every <svc>_app/_migrate
-- role uses, taken from Identity's DATABASE_URL) as psql variable rolepw.

\set ON_ERROR_STOP on

CREATE SCHEMA IF NOT EXISTS cosmetics;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cosmetics_migrate') THEN
    CREATE ROLE cosmetics_migrate LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cosmetics_app') THEN
    CREATE ROLE cosmetics_app LOGIN;
  END IF;
END
$$;

\if :{?rolepw}
ALTER ROLE cosmetics_migrate PASSWORD :'rolepw';
ALTER ROLE cosmetics_app PASSWORD :'rolepw';
\else
-- Same default as init/01_schemas_and_roles.sql.
ALTER ROLE cosmetics_migrate PASSWORD 'glitch_local_dev';
ALTER ROLE cosmetics_app PASSWORD 'glitch_local_dev';
\endif

GRANT CREATE ON DATABASE glitch TO cosmetics_migrate;
GRANT USAGE, CREATE ON SCHEMA cosmetics TO cosmetics_migrate;
GRANT USAGE ON SCHEMA cosmetics TO cosmetics_app;
ALTER SCHEMA cosmetics OWNER TO cosmetics_migrate;

ALTER DEFAULT PRIVILEGES FOR ROLE cosmetics_migrate IN SCHEMA cosmetics
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO cosmetics_app;
ALTER DEFAULT PRIVILEGES FOR ROLE cosmetics_migrate IN SCHEMA cosmetics
  GRANT USAGE, SELECT ON SEQUENCES TO cosmetics_app;
