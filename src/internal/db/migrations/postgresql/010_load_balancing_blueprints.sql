-- +goose Up

ALTER TABLE load_balancing_group_members
    ADD COLUMN canvas_x INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN canvas_y INTEGER NOT NULL DEFAULT 0;

CREATE TABLE load_balancing_fallback_edges
(
    id               BIGSERIAL PRIMARY KEY,
    group_id         BIGINT NOT NULL REFERENCES load_balancing_groups (id) ON DELETE CASCADE,
    from_provider_id BIGINT REFERENCES providers (id) ON DELETE CASCADE,
    to_provider_id   BIGINT NOT NULL REFERENCES providers (id) ON DELETE CASCADE,
    condition        VARCHAR(24) NOT NULL DEFAULT 'on_error'
        CHECK (condition IN ('on_error', 'on_timeout', 'on_rate_limit', 'always')),
    created_at       TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (group_id, from_provider_id, to_provider_id)
);

CREATE INDEX load_balancing_fallback_edges_source_idx
    ON load_balancing_fallback_edges (group_id, from_provider_id);
CREATE UNIQUE INDEX load_balancing_fallback_edges_root_target_idx
    ON load_balancing_fallback_edges (group_id, to_provider_id)
    WHERE from_provider_id IS NULL;

ALTER TABLE delivery_attempts
    ADD COLUMN consumer_id VARCHAR(255) NOT NULL DEFAULT 'api';

-- +goose Down

ALTER TABLE delivery_attempts DROP COLUMN consumer_id;
DROP TABLE load_balancing_fallback_edges;
ALTER TABLE load_balancing_group_members
    DROP COLUMN canvas_x,
    DROP COLUMN canvas_y;
