-- Local-only bootstrap: schemas + roles for Go services (GORM + pgx / goose).
-- Passwords match deploy/docker/.env.example defaults. Never reuse in cloud.
-- Runs once on first volume init.

\set ON_ERROR_STOP on

-- Bounded-context schemas (GL-ADR-007 / GL-ADR-020)
CREATE SCHEMA IF NOT EXISTS identity;
CREATE SCHEMA IF NOT EXISTS community;
CREATE SCHEMA IF NOT EXISTS messaging;
CREATE SCHEMA IF NOT EXISTS subscription;
CREATE SCHEMA IF NOT EXISTS notification;
CREATE SCHEMA IF NOT EXISTS realtime;
CREATE SCHEMA IF NOT EXISTS search;
CREATE SCHEMA IF NOT EXISTS media;
CREATE SCHEMA IF NOT EXISTS cosmetics;
CREATE SCHEMA IF NOT EXISTS publishing;
CREATE SCHEMA IF NOT EXISTS broadcast;
CREATE SCHEMA IF NOT EXISTS commerce;
CREATE SCHEMA IF NOT EXISTS payment;
CREATE SCHEMA IF NOT EXISTS interpreter;
CREATE SCHEMA IF NOT EXISTS voice_memory;
CREATE SCHEMA IF NOT EXISTS qa;
CREATE SCHEMA IF NOT EXISTS catchup;
CREATE SCHEMA IF NOT EXISTS lens;
CREATE SCHEMA IF NOT EXISTS moderation;

-- Migration owners (DDL) and runtime app roles (DML) per context
DO $$
DECLARE
  local_pw text := 'glitch_local_dev';
BEGIN
  -- identity
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'identity_migrate') THEN
    EXECUTE format('CREATE ROLE identity_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'identity_app') THEN
    EXECUTE format('CREATE ROLE identity_app LOGIN PASSWORD %L', local_pw);
  END IF;

  -- community
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'community_migrate') THEN
    EXECUTE format('CREATE ROLE community_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'community_app') THEN
    EXECUTE format('CREATE ROLE community_app LOGIN PASSWORD %L', local_pw);
  END IF;

  -- messaging
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'messaging_migrate') THEN
    EXECUTE format('CREATE ROLE messaging_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'messaging_app') THEN
    EXECUTE format('CREATE ROLE messaging_app LOGIN PASSWORD %L', local_pw);
  END IF;

  -- subscription
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'subscription_migrate') THEN
    EXECUTE format('CREATE ROLE subscription_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'subscription_app') THEN
    EXECUTE format('CREATE ROLE subscription_app LOGIN PASSWORD %L', local_pw);
  END IF;

  -- notification
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'notification_migrate') THEN
    EXECUTE format('CREATE ROLE notification_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'notification_app') THEN
    EXECUTE format('CREATE ROLE notification_app LOGIN PASSWORD %L', local_pw);
  END IF;

  -- realtime (schema reserved; few durable tables today)
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'realtime_migrate') THEN
    EXECUTE format('CREATE ROLE realtime_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'realtime_app') THEN
    EXECUTE format('CREATE ROLE realtime_app LOGIN PASSWORD %L', local_pw);
  END IF;

  -- search (Python AI service, GL-ADR-029)
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'search_migrate') THEN
    EXECUTE format('CREATE ROLE search_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'search_app') THEN
    EXECUTE format('CREATE ROLE search_app LOGIN PASSWORD %L', local_pw);
  END IF;

  -- media (Media Control, GL-ADR-032)
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'media_migrate') THEN
    EXECUTE format('CREATE ROLE media_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'media_app') THEN
    EXECUTE format('CREATE ROLE media_app LOGIN PASSWORD %L', local_pw);
  END IF;

  -- cosmetics (profile decorations, GL-ADR-034)
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cosmetics_migrate') THEN
    EXECUTE format('CREATE ROLE cosmetics_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cosmetics_app') THEN
    EXECUTE format('CREATE ROLE cosmetics_app LOGIN PASSWORD %L', local_pw);
  END IF;

  -- publishing (GL-ADR-038)
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'publishing_migrate') THEN
    EXECUTE format('CREATE ROLE publishing_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'publishing_app') THEN
    EXECUTE format('CREATE ROLE publishing_app LOGIN PASSWORD %L', local_pw);
  END IF;

  -- broadcast (GL-ADR-040)
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'broadcast_migrate') THEN
    EXECUTE format('CREATE ROLE broadcast_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'broadcast_app') THEN
    EXECUTE format('CREATE ROLE broadcast_app LOGIN PASSWORD %L', local_pw);
  END IF;

  -- commerce (GL-ADR-042)
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'commerce_migrate') THEN
    EXECUTE format('CREATE ROLE commerce_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'commerce_app') THEN
    EXECUTE format('CREATE ROLE commerce_app LOGIN PASSWORD %L', local_pw);
  END IF;

  -- payment (GL-ADR-053)
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'payment_migrate') THEN
    EXECUTE format('CREATE ROLE payment_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'payment_app') THEN
    EXECUTE format('CREATE ROLE payment_app LOGIN PASSWORD %L', local_pw);
  END IF;
  -- interpreter (Python AI service, AI-10, GL-ADR-062)
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'interpreter_migrate') THEN
    EXECUTE format('CREATE ROLE interpreter_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'interpreter_app') THEN
    EXECUTE format('CREATE ROLE interpreter_app LOGIN PASSWORD %L', local_pw);
  END IF;
  -- voice_memory (Python AI service, AI-11, GL-ADR-064)
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'voice_memory_migrate') THEN
    EXECUTE format('CREATE ROLE voice_memory_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'voice_memory_app') THEN
    EXECUTE format('CREATE ROLE voice_memory_app LOGIN PASSWORD %L', local_pw);
  END IF;
  -- qa (Python AI service, AI-3 Q&A)
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'qa_migrate') THEN
    EXECUTE format('CREATE ROLE qa_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'qa_app') THEN
    EXECUTE format('CREATE ROLE qa_app LOGIN PASSWORD %L', local_pw);
  END IF;
  -- catchup (Python AI service, AI-5 Catch-up)
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'catchup_migrate') THEN
    EXECUTE format('CREATE ROLE catchup_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'catchup_app') THEN
    EXECUTE format('CREATE ROLE catchup_app LOGIN PASSWORD %L', local_pw);
  END IF;
  -- lens (Python AI service, AI-9 Lens, GL-ADR-066)
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'lens_migrate') THEN
    EXECUTE format('CREATE ROLE lens_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'lens_app') THEN
    EXECUTE format('CREATE ROLE lens_app LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'moderation_migrate') THEN
    EXECUTE format('CREATE ROLE moderation_migrate LOGIN PASSWORD %L', local_pw);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'moderation_app') THEN
    EXECUTE format('CREATE ROLE moderation_app LOGIN PASSWORD %L', local_pw);
  END IF;
END
$$;

-- migrate CLIs may run CREATE SCHEMA IF NOT EXISTS (needs DB CREATE)
GRANT CREATE ON DATABASE glitch TO identity_migrate, community_migrate, messaging_migrate, subscription_migrate, notification_migrate, realtime_migrate, search_migrate, media_migrate, cosmetics_migrate, publishing_migrate, broadcast_migrate, commerce_migrate, payment_migrate, interpreter_migrate, voice_memory_migrate, qa_migrate, catchup_migrate, lens_migrate, moderation_migrate;

-- Ownership + grants: migrate owns schema; app has DML only after migrations
GRANT USAGE, CREATE ON SCHEMA identity TO identity_migrate;
GRANT USAGE ON SCHEMA identity TO identity_app;
ALTER SCHEMA identity OWNER TO identity_migrate;

GRANT USAGE, CREATE ON SCHEMA community TO community_migrate;
GRANT USAGE ON SCHEMA community TO community_app;
ALTER SCHEMA community OWNER TO community_migrate;

GRANT USAGE, CREATE ON SCHEMA messaging TO messaging_migrate;
GRANT USAGE ON SCHEMA messaging TO messaging_app;
ALTER SCHEMA messaging OWNER TO messaging_migrate;

GRANT USAGE, CREATE ON SCHEMA subscription TO subscription_migrate;
GRANT USAGE ON SCHEMA subscription TO subscription_app;
ALTER SCHEMA subscription OWNER TO subscription_migrate;

GRANT USAGE, CREATE ON SCHEMA notification TO notification_migrate;
GRANT USAGE ON SCHEMA notification TO notification_app;
ALTER SCHEMA notification OWNER TO notification_migrate;

GRANT USAGE, CREATE ON SCHEMA realtime TO realtime_migrate;
GRANT USAGE ON SCHEMA realtime TO realtime_app;
ALTER SCHEMA realtime OWNER TO realtime_migrate;

GRANT USAGE, CREATE ON SCHEMA search TO search_migrate;
GRANT USAGE ON SCHEMA search TO search_app;
ALTER SCHEMA search OWNER TO search_migrate;
GRANT USAGE, CREATE ON SCHEMA media TO media_migrate;
GRANT USAGE ON SCHEMA media TO media_app;
ALTER SCHEMA media OWNER TO media_migrate;
GRANT USAGE, CREATE ON SCHEMA cosmetics TO cosmetics_migrate;
GRANT USAGE ON SCHEMA cosmetics TO cosmetics_app;
ALTER SCHEMA cosmetics OWNER TO cosmetics_migrate;
GRANT USAGE, CREATE ON SCHEMA publishing TO publishing_migrate;
GRANT USAGE ON SCHEMA publishing TO publishing_app;
ALTER SCHEMA publishing OWNER TO publishing_migrate;
GRANT USAGE, CREATE ON SCHEMA broadcast TO broadcast_migrate;
GRANT USAGE ON SCHEMA broadcast TO broadcast_app;
ALTER SCHEMA broadcast OWNER TO broadcast_migrate;
GRANT USAGE, CREATE ON SCHEMA commerce TO commerce_migrate;
GRANT USAGE ON SCHEMA commerce TO commerce_app;
ALTER SCHEMA commerce OWNER TO commerce_migrate;
GRANT USAGE, CREATE ON SCHEMA payment TO payment_migrate;
GRANT USAGE ON SCHEMA payment TO payment_app;
ALTER SCHEMA payment OWNER TO payment_migrate;
GRANT USAGE, CREATE ON SCHEMA interpreter TO interpreter_migrate;
GRANT USAGE ON SCHEMA interpreter TO interpreter_app;
ALTER SCHEMA interpreter OWNER TO interpreter_migrate;
GRANT USAGE, CREATE ON SCHEMA voice_memory TO voice_memory_migrate;
GRANT USAGE ON SCHEMA voice_memory TO voice_memory_app;
ALTER SCHEMA voice_memory OWNER TO voice_memory_migrate;
GRANT USAGE, CREATE ON SCHEMA qa TO qa_migrate;
GRANT USAGE ON SCHEMA qa TO qa_app;
ALTER SCHEMA qa OWNER TO qa_migrate;
GRANT USAGE, CREATE ON SCHEMA catchup TO catchup_migrate;
GRANT USAGE ON SCHEMA catchup TO catchup_app;
ALTER SCHEMA catchup OWNER TO catchup_migrate;
GRANT USAGE, CREATE ON SCHEMA lens TO lens_migrate;
GRANT USAGE ON SCHEMA lens TO lens_app;
ALTER SCHEMA lens OWNER TO lens_migrate;
GRANT USAGE, CREATE ON SCHEMA moderation TO moderation_migrate;
GRANT USAGE ON SCHEMA moderation TO moderation_app;
ALTER SCHEMA moderation OWNER TO moderation_migrate;

-- Default privileges so future tables created by migrate are usable by app
ALTER DEFAULT PRIVILEGES FOR ROLE identity_migrate IN SCHEMA identity
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO identity_app;
ALTER DEFAULT PRIVILEGES FOR ROLE identity_migrate IN SCHEMA identity
  GRANT USAGE, SELECT ON SEQUENCES TO identity_app;

ALTER DEFAULT PRIVILEGES FOR ROLE community_migrate IN SCHEMA community
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO community_app;
ALTER DEFAULT PRIVILEGES FOR ROLE community_migrate IN SCHEMA community
  GRANT USAGE, SELECT ON SEQUENCES TO community_app;

ALTER DEFAULT PRIVILEGES FOR ROLE messaging_migrate IN SCHEMA messaging
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO messaging_app;
ALTER DEFAULT PRIVILEGES FOR ROLE messaging_migrate IN SCHEMA messaging
  GRANT USAGE, SELECT ON SEQUENCES TO messaging_app;

ALTER DEFAULT PRIVILEGES FOR ROLE subscription_migrate IN SCHEMA subscription
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO subscription_app;
ALTER DEFAULT PRIVILEGES FOR ROLE subscription_migrate IN SCHEMA subscription
  GRANT USAGE, SELECT ON SEQUENCES TO subscription_app;

ALTER DEFAULT PRIVILEGES FOR ROLE notification_migrate IN SCHEMA notification
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO notification_app;
ALTER DEFAULT PRIVILEGES FOR ROLE notification_migrate IN SCHEMA notification
  GRANT USAGE, SELECT ON SEQUENCES TO notification_app;

ALTER DEFAULT PRIVILEGES FOR ROLE realtime_migrate IN SCHEMA realtime
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO realtime_app;
ALTER DEFAULT PRIVILEGES FOR ROLE realtime_migrate IN SCHEMA realtime
  GRANT USAGE, SELECT ON SEQUENCES TO realtime_app;

ALTER DEFAULT PRIVILEGES FOR ROLE search_migrate IN SCHEMA search
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO search_app;
ALTER DEFAULT PRIVILEGES FOR ROLE search_migrate IN SCHEMA search
  GRANT USAGE, SELECT ON SEQUENCES TO search_app;
ALTER DEFAULT PRIVILEGES FOR ROLE media_migrate IN SCHEMA media
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO media_app;
ALTER DEFAULT PRIVILEGES FOR ROLE media_migrate IN SCHEMA media
  GRANT USAGE, SELECT ON SEQUENCES TO media_app;
ALTER DEFAULT PRIVILEGES FOR ROLE cosmetics_migrate IN SCHEMA cosmetics
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO cosmetics_app;
ALTER DEFAULT PRIVILEGES FOR ROLE cosmetics_migrate IN SCHEMA cosmetics
  GRANT USAGE, SELECT ON SEQUENCES TO cosmetics_app;
ALTER DEFAULT PRIVILEGES FOR ROLE publishing_migrate IN SCHEMA publishing
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO publishing_app;
ALTER DEFAULT PRIVILEGES FOR ROLE publishing_migrate IN SCHEMA publishing
  GRANT USAGE, SELECT ON SEQUENCES TO publishing_app;
ALTER DEFAULT PRIVILEGES FOR ROLE broadcast_migrate IN SCHEMA broadcast
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO broadcast_app;
ALTER DEFAULT PRIVILEGES FOR ROLE broadcast_migrate IN SCHEMA broadcast
  GRANT USAGE, SELECT ON SEQUENCES TO broadcast_app;
ALTER DEFAULT PRIVILEGES FOR ROLE commerce_migrate IN SCHEMA commerce
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO commerce_app;
ALTER DEFAULT PRIVILEGES FOR ROLE commerce_migrate IN SCHEMA commerce
  GRANT USAGE, SELECT ON SEQUENCES TO commerce_app;
ALTER DEFAULT PRIVILEGES FOR ROLE payment_migrate IN SCHEMA payment
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO payment_app;
ALTER DEFAULT PRIVILEGES FOR ROLE payment_migrate IN SCHEMA payment
  GRANT USAGE, SELECT ON SEQUENCES TO payment_app;
ALTER DEFAULT PRIVILEGES FOR ROLE interpreter_migrate IN SCHEMA interpreter
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO interpreter_app;
ALTER DEFAULT PRIVILEGES FOR ROLE interpreter_migrate IN SCHEMA interpreter
  GRANT USAGE, SELECT ON SEQUENCES TO interpreter_app;
ALTER DEFAULT PRIVILEGES FOR ROLE voice_memory_migrate IN SCHEMA voice_memory
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO voice_memory_app;
ALTER DEFAULT PRIVILEGES FOR ROLE voice_memory_migrate IN SCHEMA voice_memory
  GRANT USAGE, SELECT ON SEQUENCES TO voice_memory_app;
ALTER DEFAULT PRIVILEGES FOR ROLE qa_migrate IN SCHEMA qa
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO qa_app;
ALTER DEFAULT PRIVILEGES FOR ROLE qa_migrate IN SCHEMA qa
  GRANT USAGE, SELECT ON SEQUENCES TO qa_app;
ALTER DEFAULT PRIVILEGES FOR ROLE catchup_migrate IN SCHEMA catchup
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO catchup_app;
ALTER DEFAULT PRIVILEGES FOR ROLE catchup_migrate IN SCHEMA catchup
  GRANT USAGE, SELECT ON SEQUENCES TO catchup_app;
ALTER DEFAULT PRIVILEGES FOR ROLE lens_migrate IN SCHEMA lens
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO lens_app;
ALTER DEFAULT PRIVILEGES FOR ROLE lens_migrate IN SCHEMA lens
  GRANT USAGE, SELECT ON SEQUENCES TO lens_app;
ALTER DEFAULT PRIVILEGES FOR ROLE moderation_migrate IN SCHEMA moderation
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO moderation_app;
ALTER DEFAULT PRIVILEGES FOR ROLE moderation_migrate IN SCHEMA moderation
  GRANT USAGE, SELECT ON SEQUENCES TO moderation_app;
