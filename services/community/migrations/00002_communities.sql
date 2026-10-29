-- +goose Up
CREATE TABLE community.communities (
    id                    uuid PRIMARY KEY,
    owner_user_id         uuid NOT NULL,
    slug                  varchar(80) NOT NULL,
    slug_normalized       varchar(80) NOT NULL,
    name                  varchar(140) NOT NULL,
    description           text,
    icon_object_key       text,
    banner_object_key     text,
    visibility            text NOT NULL,
    join_policy           text NOT NULL,
    member_limit          integer,
    max_members_reserved  integer,
    member_count          integer NOT NULL DEFAULT 0,
    state                 text NOT NULL,
    rules_version         integer NOT NULL DEFAULT 1,
    policy_version        bigint NOT NULL DEFAULT 1,
    settings              jsonb,
    archived_at           timestamptz,
    deleted_at            timestamptz,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    version               bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_communities_visibility CHECK (
        visibility IN ('PUBLIC', 'PRIVATE', 'UNLISTED')
    ),
    CONSTRAINT chk_communities_join_policy CHECK (
        join_policy IN ('OPEN', 'APPROVAL', 'INVITE_ONLY')
    ),
    CONSTRAINT chk_communities_state CHECK (
        state IN ('ACTIVE', 'ARCHIVED', 'DELETING', 'DELETED')
    ),
    CONSTRAINT chk_communities_member_count CHECK (
        member_count >= 0
        AND (member_limit IS NULL OR member_count <= member_limit)
    )
);

CREATE UNIQUE INDEX uq_communities_slug_active
    ON community.communities (slug_normalized)
    WHERE deleted_at IS NULL;

CREATE INDEX idx_communities_visibility_state_created
    ON community.communities (visibility, state, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS community.communities;
