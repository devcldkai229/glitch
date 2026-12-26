-- Idempotent: adds the `media` schema (GL-ADR-032) and roles to an EXISTING local
-- database (init/ scripts only run on a fresh volume). Creates and grants
-- only; never drops or alters other schemas. Run by tools/db-ensure.ps1,
-- which passes the local role password (the one every <svc>_app/_migrate
-- role uses, taken from Identity's DATABASE_URL) as psql variable rolepw.

\set ON_ERROR_STOP on

CREATE SCHEMA IF NOT EXISTS media;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'media_migrate') THEN
    CREATE ROLE media_migrate LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'media_app') THEN
    CREATE ROLE media_app LOGIN;
  END IF;
END
$$;

\if :{?rolepw}
ALTER ROLE media_migrate PASSWORD :'rolepw';
ALTER ROLE media_app PASSWORD :'rolepw';
\else
-- Same default as init/01_schemas_and_roles.sql.
ALTER ROLE media_migrate PASSWORD 'glitch_local_dev';
ALTER ROLE media_app PASSWORD 'glitch_local_dev';
\endif

GRANT CREATE ON DATABASE glitch TO media_migrate;
GRANT USAGE, CREATE ON SCHEMA media TO media_migrate;
GRANT USAGE ON SCHEMA media TO media_app;
ALTER SCHEMA media OWNER TO media_migrate;

ALTER DEFAULT PRIVILEGES FOR ROLE media_migrate IN SCHEMA media
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO media_app;
ALTER DEFAULT PRIVILEGES FOR ROLE media_migrate IN SCHEMA media
  GRANT USAGE, SELECT ON SEQUENCES TO media_app;
