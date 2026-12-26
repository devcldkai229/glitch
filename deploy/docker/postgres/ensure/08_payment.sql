-- Idempotent: adds the `payment` schema (GL-ADR-053) and roles to an EXISTING local
-- database (init/ scripts only run on a fresh volume). Creates and grants
-- only; never drops or alters other schemas. Run by tools/db-ensure.ps1,
-- which passes the local role password (the one every <svc>_app/_migrate
-- role uses, taken from Identity's DATABASE_URL) as psql variable rolepw.

\set ON_ERROR_STOP on

CREATE SCHEMA IF NOT EXISTS payment;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'payment_migrate') THEN
    CREATE ROLE payment_migrate LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'payment_app') THEN
    CREATE ROLE payment_app LOGIN;
  END IF;
END
$$;

\if :{?rolepw}
ALTER ROLE payment_migrate PASSWORD :'rolepw';
ALTER ROLE payment_app PASSWORD :'rolepw';
\else
-- Same default as init/01_schemas_and_roles.sql.
ALTER ROLE payment_migrate PASSWORD 'glitch_local_dev';
ALTER ROLE payment_app PASSWORD 'glitch_local_dev';
\endif

GRANT CREATE ON DATABASE glitch TO payment_migrate;
GRANT USAGE, CREATE ON SCHEMA payment TO payment_migrate;
GRANT USAGE ON SCHEMA payment TO payment_app;
ALTER SCHEMA payment OWNER TO payment_migrate;

ALTER DEFAULT PRIVILEGES FOR ROLE payment_migrate IN SCHEMA payment
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO payment_app;
ALTER DEFAULT PRIVILEGES FOR ROLE payment_migrate IN SCHEMA payment
  GRANT USAGE, SELECT ON SEQUENCES TO payment_app;
