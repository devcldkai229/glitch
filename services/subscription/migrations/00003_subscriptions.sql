-- +goose Up
CREATE TABLE subscription.subscriptions (
    id                         uuid PRIMARY KEY,
    subscriber_type            text NOT NULL,
    subscriber_id              uuid NOT NULL,
    plan_version_id            uuid NOT NULL REFERENCES subscription.plan_versions (id),
    status                     text NOT NULL,
    grace_until                timestamptz,
    started_at                 timestamptz NOT NULL,
    current_period_start       timestamptz NOT NULL,
    current_period_end         timestamptz NOT NULL,
    cancel_at_period_end       boolean NOT NULL DEFAULT false,
    canceled_at                timestamptz,
    trial_end                  timestamptz,
    provider_customer_ref      text,
    provider_subscription_ref  text,
    billing_epoch              bigint NOT NULL DEFAULT 0,
    created_at                 timestamptz NOT NULL DEFAULT now(),
    updated_at                 timestamptz NOT NULL DEFAULT now(),
    version                    bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_subscriptions_subscriber_type CHECK (
        subscriber_type IN ('USER', 'COMMUNITY')
    ),
    CONSTRAINT chk_subscriptions_status CHECK (
        status IN ('TRIALING', 'ACTIVE', 'PAST_DUE', 'GRACE', 'CANCELED', 'EXPIRED')
    )
);

CREATE INDEX idx_subscriptions_subscriber_status
    ON subscription.subscriptions (subscriber_type, subscriber_id, status);

CREATE UNIQUE INDEX uq_subscriptions_provider_subscription_ref
    ON subscription.subscriptions (provider_subscription_ref)
    WHERE provider_subscription_ref IS NOT NULL;

CREATE INDEX idx_subscriptions_active_subscriber
    ON subscription.subscriptions (subscriber_type, subscriber_id)
    WHERE status IN ('TRIALING', 'ACTIVE', 'GRACE');

CREATE TABLE subscription.subscription_transitions (
    id              uuid PRIMARY KEY,
    subscription_id uuid NOT NULL REFERENCES subscription.subscriptions (id),
    from_status     text NOT NULL,
    to_status       text NOT NULL,
    effective_at    timestamptz NOT NULL,
    cause           text NOT NULL,
    event_id        uuid NOT NULL,
    actor_user_id   uuid,
    metadata        jsonb,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uq_subscription_transitions_event_id UNIQUE (event_id),
    CONSTRAINT chk_subscription_transitions_from_status CHECK (
        from_status IN ('TRIALING', 'ACTIVE', 'PAST_DUE', 'GRACE', 'CANCELED', 'EXPIRED')
    ),
    CONSTRAINT chk_subscription_transitions_to_status CHECK (
        to_status IN ('TRIALING', 'ACTIVE', 'PAST_DUE', 'GRACE', 'CANCELED', 'EXPIRED')
    ),
    CONSTRAINT chk_subscription_transitions_cause CHECK (
        cause IN ('RENEWAL', 'CANCEL', 'PAYMENT', 'UPGRADE', 'DOWNGRADE', 'TRIAL_END')
    )
);

CREATE INDEX idx_subscription_transitions_subscription_effective
    ON subscription.subscription_transitions (subscription_id, effective_at DESC);

CREATE TABLE subscription.entitlement_snapshots (
    id                     uuid PRIMARY KEY,
    subscriber_type        text NOT NULL,
    subscriber_id          uuid NOT NULL,
    feature_key            varchar(100) NOT NULL,
    allowed                boolean NOT NULL,
    hard_limit             bigint,
    effective_from         timestamptz NOT NULL,
    expires_at             timestamptz,
    policy_version         bigint NOT NULL,
    source_subscription_id uuid REFERENCES subscription.subscriptions (id),
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now(),
    version                bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_entitlement_snapshots_subscriber_type CHECK (
        subscriber_type IN ('USER', 'COMMUNITY')
    ),
    CONSTRAINT uq_entitlement_snapshots_subscriber_feature UNIQUE (
        subscriber_type, subscriber_id, feature_key
    )
);

CREATE INDEX idx_entitlement_snapshots_expires_at
    ON subscription.entitlement_snapshots (expires_at);

-- +goose Down
DROP TABLE IF EXISTS subscription.entitlement_snapshots;
DROP TABLE IF EXISTS subscription.subscription_transitions;
DROP TABLE IF EXISTS subscription.subscriptions;
