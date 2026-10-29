-- +goose Up
CREATE TABLE community.community_memberships (
    id                  uuid PRIMARY KEY,
    community_id        uuid NOT NULL REFERENCES community.communities (id),
    user_id             uuid NOT NULL,
    status              text NOT NULL,
    joined_at           timestamptz,
    left_at             timestamptz,
    banned_until        timestamptz,
    ban_reason          text,
    invited_by_user_id  uuid,
    nickname            varchar(100),
    roles_version       bigint NOT NULL DEFAULT 1,
    last_read_at        timestamptz,
    last_active_at      timestamptz,
    muted_until         timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    version             bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_community_memberships_status CHECK (
        status IN ('INVITED', 'PENDING', 'ACTIVE', 'LEFT', 'KICKED', 'BANNED')
    ),
    CONSTRAINT uq_community_memberships_community_user UNIQUE (community_id, user_id),
    CONSTRAINT uq_community_memberships_community_id UNIQUE (community_id, id)
);

CREATE INDEX idx_community_memberships_user_status_joined
    ON community.community_memberships (user_id, status, joined_at DESC);

CREATE INDEX idx_community_memberships_community_status
    ON community.community_memberships (community_id, status);

CREATE TABLE community.community_roles (
    id            uuid PRIMARY KEY,
    community_id  uuid NOT NULL REFERENCES community.communities (id),
    name          varchar(80) NOT NULL,
    priority      integer NOT NULL,
    allow_bits    bit(128) NOT NULL,
    deny_bits     bit(128) NOT NULL,
    is_default    boolean NOT NULL DEFAULT false,
    is_managed    boolean NOT NULL DEFAULT false,
    color_hex     char(7),
    position      integer,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    version       bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_community_roles_community_name UNIQUE (community_id, name),
    CONSTRAINT uq_community_roles_community_id UNIQUE (community_id, id),
    CONSTRAINT chk_community_roles_bits_disjoint CHECK (
        (allow_bits & deny_bits) = B'0'::bit(128)
    )
);

CREATE INDEX idx_community_roles_community_priority
    ON community.community_roles (community_id, priority DESC);

CREATE TABLE community.membership_role_grants (
    id                 uuid PRIMARY KEY,
    community_id       uuid NOT NULL,
    membership_id      uuid NOT NULL,
    role_id            uuid NOT NULL,
    granted_by_user_id uuid,
    granted_at         timestamptz NOT NULL DEFAULT now(),
    expires_at         timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    version            bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_membership_role_grants_membership_role UNIQUE (membership_id, role_id),
    CONSTRAINT fk_membership_role_grants_membership FOREIGN KEY (community_id, membership_id)
        REFERENCES community.community_memberships (community_id, id),
    CONSTRAINT fk_membership_role_grants_role FOREIGN KEY (community_id, role_id)
        REFERENCES community.community_roles (community_id, id)
);

CREATE INDEX idx_membership_role_grants_role_membership
    ON community.membership_role_grants (role_id, membership_id);

-- +goose Down
DROP TABLE IF EXISTS community.membership_role_grants;
DROP TABLE IF EXISTS community.community_roles;
DROP TABLE IF EXISTS community.community_memberships;
