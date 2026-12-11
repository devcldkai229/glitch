-- Prepended to every extras script (local glitch-postgres only, run by `worldseed extras`).
SET synchronous_commit = off;
SET work_mem = '128MB';
SELECT setseed(0.2611);
CREATE FUNCTION pg_temp.u7(ts timestamptz) RETURNS uuid LANGUAGE sql VOLATILE AS $$
  SELECT (lpad(to_hex((extract(epoch FROM ts) * 1000)::bigint), 12, '0') || '7' || substr(md5(random()::text), 1, 3)
       || substr('89ab', 1 + floor(random() * 4)::int, 1) || substr(md5(random()::text), 1, 15))::uuid $$;
-- A moment after `lo`, denser toward now.
CREATE FUNCTION pg_temp.after(lo timestamptz) RETURNS timestamptz LANGUAGE sql VOLATILE AS $$
  SELECT lo + greatest(interval '1 minute', (now() - interval '1 hour' - lo)) * (0.02 + 0.95 * sqrt(random())) $$;
-- Note: a set-returning function in FROM must use a column of the row beside it, or PostgreSQL
-- evaluates its random() once for the whole query.
