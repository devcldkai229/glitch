-- Idempotent: adds the `moderation` schema (AI-1, GL-ADR-070) and roles to an EXISTING local
-- database (init/ scripts only run on a fresh volume). Creates and grants
-- only; never drops or alters other schemas. Run by tools/db-ensure.ps1,
-- which passes the local role password (the one every <svc>_app/_migrate
-- role uses, taken from Identity's DATABASE_URL) as psql variable rolepw.

\set ON_ERROR_STOP on

CREATE SCHEMA IF NOT EXISTS moderation;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'moderation_migrate') THEN
    CREATE ROLE moderation_migrate LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'moderation_app') THEN
    CREATE ROLE moderation_app LOGIN;
  END IF;
END
$$;

\if :{?rolepw}
ALTER ROLE moderation_migrate PASSWORD :'rolepw';
ALTER ROLE moderation_app PASSWORD :'rolepw';
\else
-- Same default as init/01_schemas_and_roles.sql.
ALTER ROLE moderation_migrate PASSWORD 'glitch_local_dev';
ALTER ROLE moderation_app PASSWORD 'glitch_local_dev';
\endif

GRANT CREATE ON DATABASE glitch TO moderation_migrate;
GRANT USAGE, CREATE ON SCHEMA moderation TO moderation_migrate;
GRANT USAGE ON SCHEMA moderation TO moderation_app;
ALTER SCHEMA moderation OWNER TO moderation_migrate;

ALTER DEFAULT PRIVILEGES FOR ROLE moderation_migrate IN SCHEMA moderation
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO moderation_app;
ALTER DEFAULT PRIVILEGES FOR ROLE moderation_migrate IN SCHEMA moderation
  GRANT USAGE, SELECT ON SEQUENCES TO moderation_app;
