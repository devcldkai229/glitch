-- Idempotent: adds the `interpreter` schema (AI-10, GL-ADR-062) and roles to an EXISTING local
-- database (init/ scripts only run on a fresh volume). Creates and grants
-- only; never drops or alters other schemas. Run by tools/db-ensure.ps1,
-- which passes the local role password (the one every <svc>_app/_migrate
-- role uses, taken from Identity's DATABASE_URL) as psql variable rolepw.

\set ON_ERROR_STOP on

CREATE SCHEMA IF NOT EXISTS interpreter;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'interpreter_migrate') THEN
    CREATE ROLE interpreter_migrate LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'interpreter_app') THEN
    CREATE ROLE interpreter_app LOGIN;
  END IF;
END
$$;

\if :{?rolepw}
ALTER ROLE interpreter_migrate PASSWORD :'rolepw';
ALTER ROLE interpreter_app PASSWORD :'rolepw';
\else
-- Same default as init/01_schemas_and_roles.sql.
ALTER ROLE interpreter_migrate PASSWORD 'glitch_local_dev';
ALTER ROLE interpreter_app PASSWORD 'glitch_local_dev';
\endif

GRANT CREATE ON DATABASE glitch TO interpreter_migrate;
GRANT USAGE, CREATE ON SCHEMA interpreter TO interpreter_migrate;
GRANT USAGE ON SCHEMA interpreter TO interpreter_app;
ALTER SCHEMA interpreter OWNER TO interpreter_migrate;

ALTER DEFAULT PRIVILEGES FOR ROLE interpreter_migrate IN SCHEMA interpreter
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO interpreter_app;
ALTER DEFAULT PRIVILEGES FOR ROLE interpreter_migrate IN SCHEMA interpreter
  GRANT USAGE, SELECT ON SEQUENCES TO interpreter_app;
