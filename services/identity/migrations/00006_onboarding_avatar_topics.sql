-- +goose Up
ALTER TABLE identity.user_profiles
    ADD COLUMN avatar_kind text NOT NULL DEFAULT 'NONE',
    ADD COLUMN avatar_style text,
    ADD COLUMN avatar_seed text,
    ADD COLUMN onboarding_completed_at timestamptz;

ALTER TABLE identity.user_profiles
    ADD CONSTRAINT chk_user_profiles_avatar_kind CHECK (
        avatar_kind IN ('NONE', 'DICEBEAR', 'OBJECT')
    );

CREATE TABLE identity.topic_catalog (
    topic_key  varchar(100) PRIMARY KEY,
    label      varchar(120) NOT NULL,
    sort_order int NOT NULL DEFAULT 0,
    active     boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO identity.topic_catalog (topic_key, label, sort_order) VALUES
    ('tech', 'Technology', 1),
    ('gaming', 'Gaming', 2),
    ('tech.ai', 'Artificial Intelligence', 3),
    ('tech.programming', 'Programming', 4),
    ('tech.cybersecurity', 'Cybersecurity', 5),
    ('tech.robotics', 'Robotics', 6),
    ('tech.cloud-devops', 'Cloud & DevOps', 7),
    ('tech.opensource', 'Open Source', 8),
    ('tech.gadgets', 'Gadgets', 9),
    ('gaming.pc', 'PC Gaming', 10),
    ('gaming.console', 'Console Gaming', 11),
    ('gaming.indie', 'Indie Games', 12),
    ('gaming.esports', 'Esports', 13),
    ('gaming.gamedev', 'Game Development', 14),
    ('gaming.rpg', 'RPG & Fantasy', 15),
    ('design.uiux', 'UI/UX Design', 16),
    ('design.graphic', 'Graphic Design', 17),
    ('design.digital-art', 'Digital Art', 18),
    ('design.photography', 'Photography', 19),
    ('design.3d', '3D Art', 20),
    ('design.animation', 'Animation', 21),
    ('design.architecture', 'Architecture', 22),
    ('entertainment.music', 'Music', 23),
    ('entertainment.movies', 'Movies', 24),
    ('entertainment.anime', 'Anime & Manga', 25),
    ('entertainment.tv', 'TV Series', 26),
    ('entertainment.kpop', 'K-Pop', 27),
    ('entertainment.books', 'Books & Literature', 28),
    ('entertainment.podcasts', 'Podcasts', 29),
    ('learning.science', 'Science', 30),
    ('learning.astronomy', 'Space & Astronomy', 31),
    ('learning.mathematics', 'Mathematics', 32),
    ('learning.physics', 'Physics', 33),
    ('learning.history', 'History', 34),
    ('learning.languages', 'Languages', 35),
    ('learning.education', 'Education', 36),
    ('lifestyle.travel', 'Travel', 37),
    ('lifestyle.food', 'Food & Cooking', 38),
    ('lifestyle.fashion', 'Fashion', 39),
    ('lifestyle.sports', 'Sports', 40),
    ('lifestyle.fitness', 'Fitness', 41),
    ('lifestyle.pets', 'Pets & Animals', 42),
    ('lifestyle.outdoors', 'Nature & Outdoors', 43),
    ('building.startups', 'Startups', 44),
    ('building.entrepreneurship', 'Entrepreneurship', 45),
    ('building.content', 'Content Creation', 46),
    ('building.products', 'Product Building', 47),
    ('building.marketing', 'Marketing', 48),
    ('building.finance', 'Personal Finance', 49);

-- +goose Down
DROP TABLE IF EXISTS identity.topic_catalog;
ALTER TABLE identity.user_profiles DROP CONSTRAINT IF EXISTS chk_user_profiles_avatar_kind;
ALTER TABLE identity.user_profiles
    DROP COLUMN IF EXISTS onboarding_completed_at,
    DROP COLUMN IF EXISTS avatar_seed,
    DROP COLUMN IF EXISTS avatar_style,
    DROP COLUMN IF EXISTS avatar_kind;
