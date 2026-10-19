-- +goose Up
CREATE TABLE subscription.plans (
    id              uuid PRIMARY KEY,
    code            varchar(40) NOT NULL,
    name            varchar(100) NOT NULL,
    scope           text NOT NULL,
    tier_rank       integer NOT NULL,
    state           text NOT NULL,
    billing_period  text NOT NULL,
    price_minor     bigint NOT NULL,
    currency        char(3) NOT NULL,
    trial_days      integer,
    effective_from  timestamptz NOT NULL,
    effective_to    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_plans_scope CHECK (scope IN ('USER', 'COMMUNITY')),
    CONSTRAINT chk_plans_state CHECK (state IN ('DRAFT', 'ACTIVE', 'RETIRED')),
    CONSTRAINT chk_plans_billing_period CHECK (billing_period IN ('MONTHLY', 'YEARLY')),
    CONSTRAINT chk_plans_price_minor CHECK (price_minor >= 0)
);

CREATE UNIQUE INDEX uq_plans_code ON subscription.plans (code);

CREATE TABLE subscription.plan_versions (
    id             uuid PRIMARY KEY,
    plan_id        uuid NOT NULL REFERENCES subscription.plans (id),
    revision       integer NOT NULL,
    valid_from     timestamptz NOT NULL,
    valid_to       timestamptz,
    features_json  jsonb,
    checksum       bytea,
    created_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uq_plan_versions_plan_revision UNIQUE (plan_id, revision)
);

CREATE INDEX idx_plan_versions_plan_id ON subscription.plan_versions (plan_id);

CREATE TABLE subscription.plan_entitlements (
    id               uuid PRIMARY KEY,
    plan_version_id  uuid NOT NULL REFERENCES subscription.plan_versions (id),
    feature_key      varchar(100) NOT NULL,
    is_enabled       boolean NOT NULL,
    quota_limit      bigint,
    quota_period     text,
    dimension        text,
    overage_policy   text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    version          bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_plan_entitlements_version_feature UNIQUE (plan_version_id, feature_key),
    CONSTRAINT chk_plan_entitlements_quota_limit CHECK (
        quota_limit IS NULL OR quota_limit >= 0
    ),
    CONSTRAINT chk_plan_entitlements_quota_period CHECK (
        quota_period IS NULL OR quota_period IN ('DAY', 'MONTH', 'CONCURRENT')
    ),
    CONSTRAINT chk_plan_entitlements_overage_policy CHECK (
        overage_policy IS NULL OR overage_policy IN ('REJECT', 'THROTTLE', 'BILL')
    )
);

CREATE INDEX idx_plan_entitlements_plan_version_id
    ON subscription.plan_entitlements (plan_version_id);

-- +goose Down
DROP TABLE IF EXISTS subscription.plan_entitlements;
DROP TABLE IF EXISTS subscription.plan_versions;
DROP TABLE IF EXISTS subscription.plans;
