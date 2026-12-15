-- +goose Up
CREATE TABLE load_balancing_group_blueprints
(
    group_id   BIGINT PRIMARY KEY REFERENCES load_balancing_groups (id) ON DELETE CASCADE,
    blueprint  JSONB NOT NULL,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- +goose Down
DROP TABLE load_balancing_group_blueprints;
