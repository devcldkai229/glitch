-- Idempotent: adds the `search` schema and roles to an EXISTING local
-- database (init/ scripts only run on a fresh volume). Creates only; never
-- drops or alters other schemas. Run by tools/db-ensure.ps1.
-- Local-only password, same as init/01_schemas_and_roles.sql.

\set ON_ERROR_STOP on

CREATE SCHEMA IF NOT EXISTS search;

DO $$
DECLARE
  local_pw text := 'glitch_local_dev';
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'search_migrate') THEN
    EXECUTE format('CREATE ROLE search_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'search_app') THEN
    EXECUTE format('CREATE ROLE search_app LOGIN PASSWORD %L', local_pw);
  END IF;
END
$$;

GRANT CREATE ON DATABASE glitch TO search_migrate;
GRANT USAGE, CREATE ON SCHEMA search TO search_migrate;
GRANT USAGE ON SCHEMA search TO search_app;
ALTER SCHEMA search OWNER TO search_migrate;

ALTER DEFAULT PRIVILEGES FOR ROLE search_migrate IN SCHEMA search
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO search_app;
ALTER DEFAULT PRIVILEGES FOR ROLE search_migrate IN SCHEMA search
  GRANT USAGE, SELECT ON SEQUENCES TO search_app;
