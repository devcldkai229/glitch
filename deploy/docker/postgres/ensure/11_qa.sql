-- Idempotent: adds the `qa` schema (AI-3 Q&A) and roles to an EXISTING local
-- database (init/ scripts only run on a fresh volume). Creates and grants
-- only; never drops or alters other schemas. Run by tools/db-ensure.ps1,
-- which passes the local role password (the one every <svc>_app/_migrate
-- role uses, taken from Identity's DATABASE_URL) as psql variable rolepw.

\set ON_ERROR_STOP on

CREATE SCHEMA IF NOT EXISTS qa;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'qa_migrate') THEN
    CREATE ROLE qa_migrate LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'qa_app') THEN
    CREATE ROLE qa_app LOGIN;
  END IF;
END
$$;

\if :{?rolepw}
ALTER ROLE qa_migrate PASSWORD :'rolepw';
ALTER ROLE qa_app PASSWORD :'rolepw';
\else
-- Same default as init/01_schemas_and_roles.sql.
ALTER ROLE qa_migrate PASSWORD 'glitch_local_dev';
ALTER ROLE qa_app PASSWORD 'glitch_local_dev';
\endif

GRANT CREATE ON DATABASE glitch TO qa_migrate;
GRANT USAGE, CREATE ON SCHEMA qa TO qa_migrate;
GRANT USAGE ON SCHEMA qa TO qa_app;
ALTER SCHEMA qa OWNER TO qa_migrate;

ALTER DEFAULT PRIVILEGES FOR ROLE qa_migrate IN SCHEMA qa
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO qa_app;
ALTER DEFAULT PRIVILEGES FOR ROLE qa_migrate IN SCHEMA qa
  GRANT USAGE, SELECT ON SEQUENCES TO qa_app;
