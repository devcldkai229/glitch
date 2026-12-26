-- +goose Up
-- One-way follows (GL-ADR-039). Identity owns the social graph next to
-- friendships and user_blocks. A follow of a PUBLIC or UNLISTED account is
-- ACCEPTED at once; a PRIVATE account approves it (PENDING -> ACCEPTED).
-- Unfollow, decline and "remove follower" DELETE the row; a block in either
-- direction deletes both directions in the block's transaction, and every
-- read also filters active blocks (a block always wins).

CREATE TABLE identity.user_follows (
    follower_id  uuid NOT NULL REFERENCES identity.user_profiles (id) ON DELETE RESTRICT,
    followee_id  uuid NOT NULL REFERENCES identity.user_profiles (id) ON DELETE RESTRICT,
    state        text NOT NULL,
    created_at   timestamptz NOT NULL,
    accepted_at  timestamptz,
    updated_at   timestamptz NOT NULL,
    version      bigint NOT NULL DEFAULT 1,
    CONSTRAINT pk_user_follows PRIMARY KEY (follower_id, followee_id),
    CONSTRAINT chk_user_follows_self CHECK (follower_id <> followee_id),
    CONSTRAINT chk_user_follows_state CHECK (state IN ('PENDING', 'ACCEPTED')),
    CONSTRAINT chk_user_follows_accepted_at CHECK ((state = 'ACCEPTED') = (accepted_at IS NOT NULL))
);

-- "My followers" / "follow requests to me": keyset on (updated_at, follower_id).
-- "Who I follow" and the follows/check probe use the PK (follower_id, followee_id)
-- prefix; the following list pages on this second index.
CREATE INDEX idx_user_follows_followee ON identity.user_follows (followee_id, state, updated_at DESC, follower_id DESC);
CREATE INDEX idx_user_follows_follower ON identity.user_follows (follower_id, state, updated_at DESC, followee_id DESC);

-- Counters for profile headers: maintained by trigger on ACCEPTED rows so a
-- block, an erasure or a direct delete can never leave them drifting. One row
-- per user, created on first use.
CREATE TABLE identity.user_follow_stats (
    user_id          uuid PRIMARY KEY REFERENCES identity.user_profiles (id) ON DELETE CASCADE,
    followers_count  bigint NOT NULL DEFAULT 0,
    following_count  bigint NOT NULL DEFAULT 0,
    CONSTRAINT chk_user_follow_stats_nonneg CHECK (followers_count >= 0 AND following_count >= 0)
);

-- +goose StatementBegin
CREATE FUNCTION identity.user_follows_count() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    d_old int := CASE WHEN TG_OP IN ('UPDATE', 'DELETE') AND OLD.state = 'ACCEPTED' THEN 1 ELSE 0 END;
    d_new int := CASE WHEN TG_OP IN ('UPDATE', 'INSERT') AND NEW.state = 'ACCEPTED' THEN 1 ELSE 0 END;
BEGIN
    -- Rows are always taken in user_id order, so A->B and B->A committing
    -- together cannot deadlock on the two stats rows.
    IF d_new > d_old THEN
        INSERT INTO identity.user_follow_stats AS s (user_id, followers_count, following_count)
        SELECT u, f, g FROM (VALUES (NEW.followee_id, 1, 0), (NEW.follower_id, 0, 1)) v (u, f, g)
        ORDER BY u
        ON CONFLICT (user_id) DO UPDATE
            SET followers_count = s.followers_count + EXCLUDED.followers_count,
                following_count = s.following_count + EXCLUDED.following_count;
    ELSIF d_new < d_old THEN
        -- The rows exist (this edge was counted). Lock in order, then update.
        PERFORM 1 FROM identity.user_follow_stats
          WHERE user_id IN (OLD.followee_id, OLD.follower_id)
          ORDER BY user_id FOR UPDATE;
        UPDATE identity.user_follow_stats SET followers_count = followers_count - 1 WHERE user_id = OLD.followee_id;
        UPDATE identity.user_follow_stats SET following_count = following_count - 1 WHERE user_id = OLD.follower_id;
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER trg_user_follows_count
    AFTER INSERT OR UPDATE OF state OR DELETE ON identity.user_follows
    FOR EACH ROW EXECUTE FUNCTION identity.user_follows_count();

-- +goose Down
DROP TRIGGER IF EXISTS trg_user_follows_count ON identity.user_follows;
DROP FUNCTION IF EXISTS identity.user_follows_count();
DROP TABLE IF EXISTS identity.user_follow_stats;
DROP TABLE IF EXISTS identity.user_follows;
