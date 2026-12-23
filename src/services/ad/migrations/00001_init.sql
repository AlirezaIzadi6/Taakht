-- +goose Up
CREATE TABLE ads (
    id                UUID        PRIMARY KEY,
    owner_id          TEXT        NOT NULL,
    state             TEXT        NOT NULL CHECK (state IN ('published', 'hidden', 'locked', 'suspended', 'closed')),
    previous_state    TEXT        NULL CHECK (previous_state IS NULL OR previous_state IN ('published', 'hidden', 'locked', 'suspended', 'closed')),
    current_version   INTEGER     NOT NULL CHECK (current_version >= 1),
    locked_by_swap_id UUID        NULL,
    created_at        TIMESTAMPTZ NOT NULL,
    updated_at        TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_ads_owner_created_id
    ON ads (owner_id, created_at DESC, id DESC);

CREATE TABLE ad_versions (
    ad_id                    UUID        NOT NULL REFERENCES ads (id) ON DELETE CASCADE,
    version                  INTEGER     NOT NULL CHECK (version >= 1),
    category_id              TEXT        NOT NULL,
    city_id                  TEXT        NOT NULL,
    neighbourhood_id         TEXT        NOT NULL,
    description              TEXT        NOT NULL DEFAULT '',
    photo_urls               TEXT[]      NOT NULL DEFAULT '{}',
    target_category_ids      TEXT[]      NOT NULL DEFAULT '{}',
    target_neighbourhood_ids TEXT[]      NOT NULL DEFAULT '{}',
    max_distance_km          INTEGER     NULL CHECK (max_distance_km IS NULL OR max_distance_km IN (2, 5, 10)),
    created_at               TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (ad_id, version)
);

-- +goose Down
DROP TABLE IF EXISTS ad_versions;
DROP INDEX IF EXISTS idx_ads_owner_created_id;
DROP TABLE IF EXISTS ads;
