-- +goose Up
-- subscription-api-plan §1 (SX-1…SX-5), §2 seed, §4 lifecycle support.
-- Tables are empty or tiny before this API ships; lock_timeout still keeps a
-- re-run from queueing behind traffic.
SET LOCAL lock_timeout = '5s';

-- SX-1: at most one "current" subscription per subscriber. Invariant + the
-- hot lookup of #2/#4/#13. PAST_DUE is current too (entitlements keep working
-- through dunning).
DROP INDEX subscription.idx_subscriptions_active_subscriber;
CREATE UNIQUE INDEX uq_subscriptions_current
    ON subscription.subscriptions (subscriber_type, subscriber_id)
    WHERE status IN ('TRIALING', 'ACTIVE', 'PAST_DUE', 'GRACE');

-- SX-2: subscription history in time order.
DROP INDEX subscription.idx_subscriptions_subscriber_status;
CREATE INDEX idx_subscriptions_subscriber_history
    ON subscription.subscriptions (subscriber_type, subscriber_id, started_at DESC);

-- SX-3: left prefixes of UNIQUE constraints on the same columns.
DROP INDEX subscription.idx_plan_versions_plan_id;
DROP INDEX subscription.idx_plan_entitlements_plan_version_id;

-- SX-4: only expiring snapshots are swept.
DROP INDEX subscription.idx_entitlement_snapshots_expires_at;
CREATE INDEX idx_entitlement_snapshots_expiring
    ON subscription.entitlement_snapshots (expires_at) WHERE expires_at IS NOT NULL;

-- SX-5: one lifecycle sweeper. next_transition_at = the next instant the
-- current state must change (trial end, period end, dunning step, grace end);
-- the application recomputes it in every transition.
ALTER TABLE subscription.subscriptions
    ADD COLUMN next_transition_at timestamptz,
    ADD COLUMN scheduled_plan_version_id uuid REFERENCES subscription.plan_versions (id);
CREATE INDEX idx_subscriptions_due
    ON subscription.subscriptions (next_transition_at)
    WHERE status IN ('TRIALING', 'ACTIVE', 'PAST_DUE', 'GRACE');

-- Transitions: creation has no from_status; the extra causes name the
-- lifecycle steps the original enum lacked (subscribe, resume, dunning, expiry).
ALTER TABLE subscription.subscription_transitions ALTER COLUMN from_status DROP NOT NULL;
ALTER TABLE subscription.subscription_transitions DROP CONSTRAINT chk_subscription_transitions_cause;
ALTER TABLE subscription.subscription_transitions ADD CONSTRAINT chk_subscription_transitions_cause CHECK (
    cause IN ('SUBSCRIBE', 'RENEWAL', 'CANCEL', 'RESUME', 'PAYMENT', 'UPGRADE', 'DOWNGRADE',
              'TRIAL_END', 'DUNNING', 'EXPIRY')
);

-- Invoices: numbers come from a sequence (gap-tolerant, never reused), and a
-- subscription has at most one open (ISSUED) invoice, so a payment event always
-- names an unambiguous debt and renewals cannot stack unpaid invoices.
CREATE SEQUENCE subscription.invoice_number_seq;
-- Entitlement policy version: monotonic per database, so it keeps increasing for
-- a subscriber across cancel/resubscribe (billing_epoch restarts per subscription).
CREATE SEQUENCE subscription.policy_version_seq;
CREATE UNIQUE INDEX uq_invoices_open_subscription
    ON subscription.invoices (subscription_id) WHERE status = 'ISSUED';
-- #9 keyset (issued_at DESC, id DESC) per subscriber.
DROP INDEX subscription.idx_invoices_subscriber_issued;
CREATE INDEX idx_invoices_subscriber_issued
    ON subscription.invoices (subscriber_id, issued_at DESC, id DESC);

-- Outbox (event-backbone §2.1, §2.4): next_attempt_at always set so the relay
-- walks idx_subscription_outbox_due in order; BRIN for the cleanup sweep.
UPDATE subscription.outbox_events SET next_attempt_at = created_at WHERE next_attempt_at IS NULL;
ALTER TABLE subscription.outbox_events
    ALTER COLUMN next_attempt_at SET DEFAULT now(),
    ALTER COLUMN next_attempt_at SET NOT NULL;
CREATE INDEX idx_subscription_outbox_created_brin ON subscription.outbox_events USING brin (created_at);

-- §2 catalogue seed (placeholder numbers, D-S1: product decides). FREE plans
-- exist for display; FREE never gets a subscription row (S1: free = no row).
INSERT INTO subscription.plans (id, code, name, scope, tier_rank, state, billing_period, price_minor, currency, trial_days, effective_from) VALUES
    ('01a1f000-0000-7000-8000-000000000001', 'FREE',           'Free',          'USER',      0,  'ACTIVE', 'MONTHLY', 0,    'USD', NULL, '2026-01-01'),
    ('01a1f000-0000-7000-8000-000000000002', 'PLUS',           'Plus',          'USER',      10, 'ACTIVE', 'MONTHLY', 499,  'USD', 7,    '2026-01-01'),
    ('01a1f000-0000-7000-8000-000000000003', 'COMMUNITY_FREE', 'Community Free','COMMUNITY', 0,  'ACTIVE', 'MONTHLY', 0,    'USD', NULL, '2026-01-01'),
    ('01a1f000-0000-7000-8000-000000000004', 'COMMUNITY_PRO',  'Community Pro', 'COMMUNITY', 10, 'ACTIVE', 'MONTHLY', 1999, 'USD', 14,   '2026-01-01');

INSERT INTO subscription.plan_versions (id, plan_id, revision, valid_from) VALUES
    ('01a1f000-0000-7000-8001-000000000001', '01a1f000-0000-7000-8000-000000000001', 1, '2026-01-01'),
    ('01a1f000-0000-7000-8001-000000000002', '01a1f000-0000-7000-8000-000000000002', 1, '2026-01-01'),
    ('01a1f000-0000-7000-8001-000000000003', '01a1f000-0000-7000-8000-000000000003', 1, '2026-01-01'),
    ('01a1f000-0000-7000-8001-000000000004', '01a1f000-0000-7000-8000-000000000004', 1, '2026-01-01');

INSERT INTO subscription.plan_entitlements (id, plan_version_id, feature_key, is_enabled, quota_limit, quota_period, overage_policy) VALUES
    -- FREE (USER)
    ('01a1f000-0000-7000-8002-000000000101', '01a1f000-0000-7000-8001-000000000001', 'community.owned_max', true, 5, NULL, 'REJECT'),
    ('01a1f000-0000-7000-8002-000000000102', '01a1f000-0000-7000-8001-000000000001', 'ai.tokens_month', false, 0, 'MONTH', 'REJECT'),
    -- PLUS (USER)
    ('01a1f000-0000-7000-8002-000000000201', '01a1f000-0000-7000-8001-000000000002', 'community.owned_max', true, 50, NULL, 'REJECT'),
    ('01a1f000-0000-7000-8002-000000000202', '01a1f000-0000-7000-8001-000000000002', 'ai.tokens_month', true, 200000, 'MONTH', 'REJECT'),
    -- COMMUNITY_FREE
    ('01a1f000-0000-7000-8002-000000000301', '01a1f000-0000-7000-8001-000000000003', 'community.member_limit', true, 500, NULL, 'REJECT'),
    ('01a1f000-0000-7000-8002-000000000302', '01a1f000-0000-7000-8001-000000000003', 'community.channel_max', true, 100, NULL, 'REJECT'),
    ('01a1f000-0000-7000-8002-000000000303', '01a1f000-0000-7000-8001-000000000003', 'message.attachment_max_mb', true, 10, NULL, 'REJECT'),
    ('01a1f000-0000-7000-8002-000000000304', '01a1f000-0000-7000-8001-000000000003', 'upload.storage_mb_month', true, 1024, 'MONTH', 'REJECT'),
    ('01a1f000-0000-7000-8002-000000000305', '01a1f000-0000-7000-8001-000000000003', 'ai.tokens_month', false, 0, 'MONTH', 'REJECT'),
    ('01a1f000-0000-7000-8002-000000000306', '01a1f000-0000-7000-8001-000000000003', 'media.live_minutes_month', false, 0, 'MONTH', 'REJECT'),
    -- COMMUNITY_PRO
    ('01a1f000-0000-7000-8002-000000000401', '01a1f000-0000-7000-8001-000000000004', 'community.member_limit', true, 50000, NULL, 'REJECT'),
    ('01a1f000-0000-7000-8002-000000000402', '01a1f000-0000-7000-8001-000000000004', 'community.channel_max', true, 500, NULL, 'REJECT'),
    ('01a1f000-0000-7000-8002-000000000403', '01a1f000-0000-7000-8001-000000000004', 'message.attachment_max_mb', true, 100, NULL, 'REJECT'),
    ('01a1f000-0000-7000-8002-000000000404', '01a1f000-0000-7000-8001-000000000004', 'upload.storage_mb_month', true, 51200, 'MONTH', 'REJECT'),
    ('01a1f000-0000-7000-8002-000000000405', '01a1f000-0000-7000-8001-000000000004', 'ai.tokens_month', true, 2000000, 'MONTH', 'REJECT'),
    ('01a1f000-0000-7000-8002-000000000406', '01a1f000-0000-7000-8001-000000000004', 'media.live_minutes_month', true, 3000, 'MONTH', 'REJECT');

-- +goose Down
DELETE FROM subscription.plan_entitlements WHERE plan_version_id IN (
    '01a1f000-0000-7000-8001-000000000001', '01a1f000-0000-7000-8001-000000000002',
    '01a1f000-0000-7000-8001-000000000003', '01a1f000-0000-7000-8001-000000000004');
DELETE FROM subscription.plan_versions WHERE plan_id IN (
    '01a1f000-0000-7000-8000-000000000001', '01a1f000-0000-7000-8000-000000000002',
    '01a1f000-0000-7000-8000-000000000003', '01a1f000-0000-7000-8000-000000000004');
DELETE FROM subscription.plans WHERE code IN ('FREE', 'PLUS', 'COMMUNITY_FREE', 'COMMUNITY_PRO');
DROP INDEX IF EXISTS subscription.idx_subscription_outbox_created_brin;
ALTER TABLE subscription.outbox_events ALTER COLUMN next_attempt_at DROP NOT NULL, ALTER COLUMN next_attempt_at DROP DEFAULT;
DROP INDEX IF EXISTS subscription.idx_invoices_subscriber_issued;
CREATE INDEX idx_invoices_subscriber_issued ON subscription.invoices (subscriber_id, issued_at DESC);
DROP INDEX IF EXISTS subscription.uq_invoices_open_subscription;
DROP SEQUENCE IF EXISTS subscription.policy_version_seq;
DROP SEQUENCE IF EXISTS subscription.invoice_number_seq;
ALTER TABLE subscription.subscription_transitions DROP CONSTRAINT chk_subscription_transitions_cause;
ALTER TABLE subscription.subscription_transitions ADD CONSTRAINT chk_subscription_transitions_cause CHECK (
    cause IN ('RENEWAL', 'CANCEL', 'PAYMENT', 'UPGRADE', 'DOWNGRADE', 'TRIAL_END')
);
ALTER TABLE subscription.subscription_transitions ALTER COLUMN from_status SET NOT NULL;
DROP INDEX IF EXISTS subscription.idx_subscriptions_due;
ALTER TABLE subscription.subscriptions DROP COLUMN scheduled_plan_version_id, DROP COLUMN next_transition_at;
DROP INDEX IF EXISTS subscription.idx_entitlement_snapshots_expiring;
CREATE INDEX idx_entitlement_snapshots_expires_at ON subscription.entitlement_snapshots (expires_at);
CREATE INDEX idx_plan_entitlements_plan_version_id ON subscription.plan_entitlements (plan_version_id);
CREATE INDEX idx_plan_versions_plan_id ON subscription.plan_versions (plan_id);
DROP INDEX IF EXISTS subscription.idx_subscriptions_subscriber_history;
CREATE INDEX idx_subscriptions_subscriber_status ON subscription.subscriptions (subscriber_type, subscriber_id, status);
DROP INDEX IF EXISTS subscription.uq_subscriptions_current;
CREATE INDEX idx_subscriptions_active_subscriber ON subscription.subscriptions (subscriber_type, subscriber_id)
    WHERE status IN ('TRIALING', 'ACTIVE', 'GRACE');
