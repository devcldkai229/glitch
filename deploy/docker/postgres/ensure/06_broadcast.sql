-- Idempotent: adds the `broadcast` schema (GL-ADR-040) and roles to an EXISTING local
-- database (init/ scripts only run on a fresh volume). Creates and grants
-- only; never drops or alters other schemas. Run by tools/db-ensure.ps1,
-- which passes the local role password (the one every <svc>_app/_migrate
-- role uses, taken from Identity's DATABASE_URL) as psql variable rolepw.

\set ON_ERROR_STOP on

CREATE SCHEMA IF NOT EXISTS broadcast;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'broadcast_migrate') THEN
    CREATE ROLE broadcast_migrate LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'broadcast_app') THEN
    CREATE ROLE broadcast_app LOGIN;
  END IF;
END
$$;

\if :{?rolepw}
ALTER ROLE broadcast_migrate PASSWORD :'rolepw';
ALTER ROLE broadcast_app PASSWORD :'rolepw';
\else
-- Same default as init/01_schemas_and_roles.sql.
ALTER ROLE broadcast_migrate PASSWORD 'glitch_local_dev';
ALTER ROLE broadcast_app PASSWORD 'glitch_local_dev';
\endif

GRANT CREATE ON DATABASE glitch TO broadcast_migrate;
GRANT USAGE, CREATE ON SCHEMA broadcast TO broadcast_migrate;
GRANT USAGE ON SCHEMA broadcast TO broadcast_app;
ALTER SCHEMA broadcast OWNER TO broadcast_migrate;

ALTER DEFAULT PRIVILEGES FOR ROLE broadcast_migrate IN SCHEMA broadcast
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO broadcast_app;
ALTER DEFAULT PRIVILEGES FOR ROLE broadcast_migrate IN SCHEMA broadcast
  GRANT USAGE, SELECT ON SEQUENCES TO broadcast_app;
