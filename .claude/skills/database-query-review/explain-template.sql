-- GLITCH EXPLAIN template — local/test data only, never production.
-- Runs inside a transaction that is always rolled back, so ANALYZE of a
-- write statement leaves no rows behind. Still: ANALYZE executes the query.
--
-- Usage (local Compose, port from deploy/docker/.env.example):
--   psql "postgres://<svc>_app:<local-password>@localhost:5434/glitch" -f explain.sql
-- Replace every <...> before running.

BEGIN;
SET LOCAL statement_timeout = '5s';
SET LOCAL lock_timeout = '1s';
SET LOCAL search_path = <schema>;          -- identity | community | messaging | subscription | notification

-- Optional: show how much data the plan is based on.
SELECT relname, n_live_tup
FROM pg_stat_user_tables
WHERE schemaname = '<schema>' AND relname IN ('<table>');

-- Existing indexes on the table (check for a UNIQUE that already serves the query).
SELECT indexname, indexdef
FROM pg_indexes
WHERE schemaname = '<schema>' AND tablename = '<table>';

-- The query under review, with realistic literal parameters.
EXPLAIN (ANALYZE, BUFFERS, VERBOSE, SETTINGS)
<query>;

ROLLBACK;
