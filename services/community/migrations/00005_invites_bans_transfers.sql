-- +goose Up
CREATE TABLE community.community_invites (
    id                  uuid PRIMARY KEY,
    community_id        uuid NOT NULL REFERENCES community.communities (id),
    code_hash           bytea NOT NULL,
    created_by_user_id  uuid NOT NULL,
    channel_id          uuid,
    expires_at          timestamptz,
    max_uses            integer,
    used_count          integer NOT NULL DEFAULT 0,
    state               text NOT NULL,
    revoked_at          timestamptz,
    require_approval    boolean NOT NULL DEFAULT false,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    version             bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_community_invites_code_hash UNIQUE (code_hash),
    CONSTRAINT chk_community_invites_state CHECK (
        state IN ('ACTIVE', 'REVOKED', 'EXPIRED')
    ),
    CONSTRAINT chk_community_invites_used_count CHECK (
        used_count >= 0 AND (max_uses IS NULL OR used_count <= max_uses)
    ),
    CONSTRAINT fk_community_invites_channel FOREIGN KEY (community_id, channel_id)
        REFERENCES community.channels (community_id, id)
);

CREATE INDEX idx_community_invites_community_state_expires
    ON community.community_invites (community_id, state, expires_at);

CREATE TABLE community.invite_redemptions (
    id               uuid PRIMARY KEY,
    invite_id        uuid NOT NULL REFERENCES community.community_invites (id),
    redeemer_user_id uuid NOT NULL,
    membership_id    uuid,
    redeemed_at      timestamptz NOT NULL DEFAULT now(),
    idempotency_key  uuid NOT NULL,
    result           text NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uq_invite_redemptions_idempotency_key UNIQUE (idempotency_key),
    CONSTRAINT uq_invite_redemptions_invite_redeemer UNIQUE (invite_id, redeemer_user_id),
    CONSTRAINT chk_invite_redemptions_result CHECK (
        result IN ('ACCEPTED', 'DENIED')
    )
);

CREATE TABLE community.member_ban_records (
    id             uuid PRIMARY KEY,
    community_id   uuid NOT NULL REFERENCES community.communities (id),
    user_id        uuid NOT NULL,
    actor_user_id  uuid NOT NULL,
    reason         text,
    starts_at      timestamptz NOT NULL DEFAULT now(),
    ends_at        timestamptz,
    revoked_at     timestamptz,
    status         text NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    version        bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_member_ban_records_status CHECK (
        status IN ('ACTIVE', 'REVOKED', 'EXPIRED')
    )
);

CREATE INDEX idx_member_ban_records_community_user_status
    ON community.member_ban_records (community_id, user_id, status);

CREATE UNIQUE INDEX uq_member_ban_records_active
    ON community.member_ban_records (community_id, user_id)
    WHERE status = 'ACTIVE';

CREATE TABLE community.ownership_transfers (
    id                 uuid PRIMARY KEY,
    community_id       uuid NOT NULL REFERENCES community.communities (id),
    from_user_id       uuid NOT NULL,
    to_user_id         uuid NOT NULL,
    state              text NOT NULL,
    expires_at         timestamptz NOT NULL,
    accepted_at        timestamptz,
    reauth_proof_hash  bytea,
    request_id         uuid NOT NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    version            bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_ownership_transfers_request_id UNIQUE (request_id),
    CONSTRAINT chk_ownership_transfers_state CHECK (
        state IN ('PENDING', 'ACCEPTED', 'EXPIRED', 'CANCELLED')
    )
);

CREATE UNIQUE INDEX uq_ownership_transfers_pending
    ON community.ownership_transfers (community_id)
    WHERE state = 'PENDING';

CREATE TABLE community.access_policy_audit (
    id             uuid PRIMARY KEY,
    community_id   uuid NOT NULL REFERENCES community.communities (id),
    resource_type  text NOT NULL,
    resource_id    uuid NOT NULL,
    actor_user_id  uuid NOT NULL,
    action         text NOT NULL,
    before_hash    bytea,
    after_hash     bytea,
    policy_version bigint NOT NULL,
    reason         text,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_access_policy_audit_community_created
    ON community.access_policy_audit (community_id, created_at DESC);

CREATE INDEX idx_access_policy_audit_resource_created
    ON community.access_policy_audit (resource_type, resource_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS community.access_policy_audit;
DROP TABLE IF EXISTS community.ownership_transfers;
DROP TABLE IF EXISTS community.member_ban_records;
DROP TABLE IF EXISTS community.invite_redemptions;
DROP TABLE IF EXISTS community.community_invites;
