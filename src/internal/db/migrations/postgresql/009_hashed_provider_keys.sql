-- +goose Up
-- The application hashes legacy api_keys.api_key values between migrations
-- 008 and 009, after mapping each key to the workspace's primary provider.
ALTER TABLE api_keys
    DROP COLUMN api_key,
    ALTER COLUMN key_hash SET NOT NULL,
    ALTER COLUMN key_prefix SET NOT NULL,
    ALTER COLUMN key_last4 SET NOT NULL;

CREATE UNIQUE INDEX api_keys_provider_hash_uq ON api_keys (provider_id, key_hash);
CREATE INDEX api_keys_provider_created_idx ON api_keys (provider_id, created_at DESC);

-- +goose Down
DROP INDEX api_keys_provider_created_idx;
DROP INDEX api_keys_provider_hash_uq;
ALTER TABLE api_keys
    ADD COLUMN api_key VARCHAR(255) NOT NULL DEFAULT '',
    ALTER COLUMN key_hash DROP NOT NULL,
    ALTER COLUMN key_prefix DROP NOT NULL,
    ALTER COLUMN key_last4 DROP NOT NULL;
