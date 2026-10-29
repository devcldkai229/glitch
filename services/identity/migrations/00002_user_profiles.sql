-- +goose Up
CREATE TABLE identity.user_profiles (
    id                uuid PRIMARY KEY,
    oidc_issuer       text NOT NULL,
    oidc_subject      text NOT NULL,
    handle            text NOT NULL,
    handle_normalized text NOT NULL,
    display_name      varchar(100) NOT NULL,
    bio               text,
    avatar_object_key text,
    locale            varchar(16),
    timezone          varchar(64),
    status            text NOT NULL,
    status_reason     text,
    status_changed_at timestamptz,
    last_seen_at      timestamptz,
    profile_visibility text NOT NULL,
    deleted_at        timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    version           bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_user_profiles_status CHECK (
        status IN ('ACTIVE', 'SUSPENDED', 'DEACTIVATED', 'DELETION_PENDING', 'DELETED')
    ),
    CONSTRAINT chk_user_profiles_visibility CHECK (
        profile_visibility IN ('PUBLIC', 'PRIVATE', 'UNLISTED')
    ),
    CONSTRAINT uq_user_profiles_oidc UNIQUE (oidc_issuer, oidc_subject)
);

CREATE UNIQUE INDEX uq_user_profiles_handle_active
    ON identity.user_profiles (handle_normalized)
    WHERE deleted_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS identity.user_profiles;
