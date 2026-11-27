-- +goose Up
-- Friendships (GL-ADR-031). Identity owns the social graph next to user_blocks
-- and user_preferences.allow_dm. One row per unordered pair: the pair is stored
-- as (user_low_id < user_high_id) so A→B and B→A can never both exist and the
-- pair lookup is a single unique-index probe.
--
-- Lifecycle: PENDING (requester asked) -> ACCEPTED. Decline, cancel and
-- unfriend DELETE the row (an outbox event records it), so a later request
-- starts clean and the table only holds live relationships.

CREATE TABLE identity.friendships (
    id                 uuid PRIMARY KEY,
    user_low_id        uuid NOT NULL REFERENCES identity.user_profiles (id) ON DELETE RESTRICT,
    user_high_id       uuid NOT NULL REFERENCES identity.user_profiles (id) ON DELETE RESTRICT,
    requester_user_id  uuid NOT NULL,
    status             text NOT NULL DEFAULT 'PENDING',
    requested_at       timestamptz NOT NULL,
    accepted_at        timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    version            bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_friendships_pair UNIQUE (user_low_id, user_high_id),
    CONSTRAINT chk_friendships_pair_order CHECK (user_low_id < user_high_id),
    CONSTRAINT chk_friendships_requester CHECK (requester_user_id IN (user_low_id, user_high_id)),
    CONSTRAINT chk_friendships_status CHECK (status IN ('PENDING', 'ACCEPTED')),
    CONSTRAINT chk_friendships_accepted_at CHECK ((status = 'ACCEPTED') = (accepted_at IS NOT NULL))
);

-- "My friends", "requests sent to me", "requests I sent": a user can sit on
-- either side of the pair, so each side has its own index; the query is a
-- UNION ALL of both, keyset-paged on (updated_at, id). uq_friendships_pair
-- serves the pair lookup only (it cannot order by status/updated_at).
CREATE INDEX idx_friendships_low_status ON identity.friendships (user_low_id, status, updated_at DESC, id DESC);
CREATE INDEX idx_friendships_high_status ON identity.friendships (user_high_id, status, updated_at DESC, id DESC);

-- Strangers may send direct messages (GL-ADR-031): new accounts allow DMs by
-- default. Existing rows keep their value; a user can always turn it off.
ALTER TABLE identity.user_preferences ALTER COLUMN allow_dm SET DEFAULT true;

-- +goose Down
ALTER TABLE identity.user_preferences ALTER COLUMN allow_dm SET DEFAULT false;
DROP TABLE IF EXISTS identity.friendships;
