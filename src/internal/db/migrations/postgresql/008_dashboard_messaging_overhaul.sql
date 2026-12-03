-- +goose Up

-- Existing workspace keys are assigned to the first configured provider in
-- that workspace. Keys without a provider cannot send safely and are revoked.
ALTER TABLE api_keys
    ADD COLUMN provider_id BIGINT,
    ADD COLUMN key_hash VARCHAR(64),
    ADD COLUMN key_prefix VARCHAR(24),
    ADD COLUMN key_last4 VARCHAR(4);

UPDATE api_keys AS k
SET provider_id = (
    SELECT p.id
    FROM providers AS p
    WHERE p.workspace_id = k.workspace_id
    ORDER BY p.priority ASC, p.created_at ASC, p.id ASC
    LIMIT 1
);

DELETE FROM api_keys WHERE provider_id IS NULL;

ALTER TABLE api_keys
    ALTER COLUMN provider_id SET NOT NULL,
    DROP CONSTRAINT api_keys_workspace_id_fkey,
    ADD CONSTRAINT api_keys_provider_fkey FOREIGN KEY (provider_id) REFERENCES providers (id) ON DELETE CASCADE;
ALTER TABLE api_keys DROP COLUMN workspace_id;

-- Message payloads now hold the complete provider-specific request. The
-- application backfills API key hashes before migration 009 drops api_key.
ALTER TABLE messages
    ALTER COLUMN payload TYPE TEXT,
    ADD COLUMN title TEXT NOT NULL DEFAULT '',
    ADD COLUMN quick_send BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN api_key_id BIGINT,
    ADD COLUMN queued_at TIMESTAMP,
    ADD COLUMN delivered_at TIMESTAMP,
    ADD COLUMN failed_at TIMESTAMP,
    ADD COLUMN error_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN fallback_provider_count INTEGER NOT NULL DEFAULT 0,
    ADD CONSTRAINT messages_api_key_fkey FOREIGN KEY (api_key_id) REFERENCES api_keys (id) ON DELETE SET NULL;

UPDATE messages SET queued_at = created_at WHERE status = 1;

CREATE TABLE delivery_attempts
(
    id                 BIGSERIAL PRIMARY KEY,
    message_id         BIGINT NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
    provider_id        BIGINT NOT NULL REFERENCES providers (id) ON DELETE RESTRICT,
    attempt_number     INTEGER NOT NULL CHECK (attempt_number > 0),
    started_at         TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    finished_at        TIMESTAMP,
    outcome            VARCHAR(16) NOT NULL DEFAULT 'started' CHECK (outcome IN ('started', 'success', 'error')),
    error_code         VARCHAR(128),
    error_message      TEXT,
    provider_response  TEXT,
    is_retry           BOOLEAN NOT NULL DEFAULT FALSE,
    is_fallback        BOOLEAN NOT NULL DEFAULT FALSE,
    UNIQUE (message_id, attempt_number)
);

CREATE INDEX delivery_attempts_message_timeline_idx
    ON delivery_attempts (message_id, attempt_number);
CREATE INDEX messages_api_key_idx ON messages (api_key_id);
CREATE INDEX messages_quick_send_idx ON messages (quick_send);

CREATE TABLE load_balancing_groups
(
    id                      BIGSERIAL PRIMARY KEY,
    workspace_id            BIGINT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    app_id                  BIGINT NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    config_type             INTEGER NOT NULL,
    name                    VARCHAR(100) NOT NULL,
    max_retries             INTEGER NOT NULL DEFAULT 3 CHECK (max_retries >= 0 AND max_retries <= 10),
    retry_delay_ms          INTEGER NOT NULL DEFAULT 500 CHECK (retry_delay_ms >= 0 AND retry_delay_ms <= 60000),
    backoff_multiplier      NUMERIC(4,2) NOT NULL DEFAULT 2 CHECK (backoff_multiplier >= 1 AND backoff_multiplier <= 10),
    max_fallbacks           INTEGER NOT NULL DEFAULT 10 CHECK (max_fallbacks >= 0 AND max_fallbacks <= 50),
    overall_timeout_seconds INTEGER NOT NULL DEFAULT 60 CHECK (overall_timeout_seconds BETWEEN 1 AND 600),
    enabled                 BOOLEAN NOT NULL DEFAULT TRUE,
    created_at              TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at              TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (workspace_id, app_id, config_type),
    UNIQUE (id, workspace_id)
);

CREATE TABLE load_balancing_group_members
(
    group_id       BIGINT NOT NULL REFERENCES load_balancing_groups (id) ON DELETE CASCADE,
    provider_id    BIGINT NOT NULL REFERENCES providers (id) ON DELETE CASCADE,
    weight         INTEGER NOT NULL DEFAULT 1 CHECK (weight BETWEEN 1 AND 1000),
    fallback_order INTEGER NOT NULL DEFAULT 0 CHECK (fallback_order >= 0),
    enabled        BOOLEAN NOT NULL DEFAULT TRUE,
    created_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (group_id, provider_id),
    UNIQUE (group_id, fallback_order)
);

-- Preserve existing weighted priority behavior for provider types that
-- already have at least two configured providers.
INSERT INTO load_balancing_groups (workspace_id, app_id, config_type, name)
SELECT workspace_id, app_id, config_type,
       CASE config_type
           WHEN 0 THEN 'پیامک'
           WHEN 1 THEN 'ایمیل'
           WHEN 2 THEN 'تلگرام'
           WHEN 3 THEN 'اسلک'
           ELSE 'وب‌هوک'
       END
FROM providers
GROUP BY workspace_id, app_id, config_type
HAVING COUNT(*) >= 2;

INSERT INTO load_balancing_group_members (group_id, provider_id, weight, fallback_order)
SELECT g.id, p.id, p.weight,
       ROW_NUMBER() OVER (PARTITION BY g.id ORDER BY p.priority ASC, p.created_at ASC, p.id ASC) - 1
FROM load_balancing_groups AS g
JOIN providers AS p
  ON p.workspace_id = g.workspace_id
 AND p.app_id = g.app_id
 AND p.config_type = g.config_type;

ALTER TABLE providers ADD COLUMN enabled BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE providers DROP COLUMN priority, DROP COLUMN weight;

ALTER TABLE messages DROP COLUMN template_id;
DROP TABLE templates;

DELETE FROM settings WHERE key IN ('timezone', 'log-dir');

ALTER TABLE sms_configs
    ALTER COLUMN url TYPE TEXT,
    ALTER COLUMN auth_token_value TYPE TEXT,
    ALTER COLUMN auth_username TYPE TEXT,
    ALTER COLUMN account_sid TYPE TEXT;
ALTER TABLE email_configs
    ALTER COLUMN username TYPE TEXT,
    ALTER COLUMN password TYPE TEXT;
ALTER TABLE telegram_configs ALTER COLUMN bot_token TYPE TEXT;
ALTER TABLE slack_configs ALTER COLUMN webhook_url TYPE TEXT;
ALTER TABLE webhook_configs ALTER COLUMN url TYPE TEXT;

-- +goose Down
ALTER TABLE webhook_configs ALTER COLUMN url TYPE VARCHAR(512);
ALTER TABLE slack_configs ALTER COLUMN webhook_url TYPE VARCHAR(255);
ALTER TABLE telegram_configs ALTER COLUMN bot_token TYPE VARCHAR(255);
ALTER TABLE email_configs ALTER COLUMN username TYPE VARCHAR(255), ALTER COLUMN password TYPE VARCHAR(255);
ALTER TABLE sms_configs
    ALTER COLUMN url TYPE VARCHAR(512),
    ALTER COLUMN auth_token_value TYPE VARCHAR(255),
    ALTER COLUMN auth_username TYPE VARCHAR(255),
    ALTER COLUMN account_sid TYPE VARCHAR(255);

CREATE TABLE templates
(
    id BIGSERIAL PRIMARY KEY,
    owner_id BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    workspace_id BIGINT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    name VARCHAR(64) NOT NULL,
    content TEXT NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
ALTER TABLE messages ADD COLUMN template_id BIGINT;
ALTER TABLE providers ADD COLUMN priority INTEGER NOT NULL DEFAULT 0 CHECK (priority >= 0),
    ADD COLUMN weight INTEGER NOT NULL DEFAULT 1 CHECK (weight BETWEEN 1 AND 1000);
ALTER TABLE providers DROP COLUMN enabled;
DROP TABLE load_balancing_group_members;
DROP TABLE load_balancing_groups;
DROP INDEX messages_quick_send_idx;
DROP INDEX messages_api_key_idx;
DROP TABLE delivery_attempts;
ALTER TABLE messages
    DROP CONSTRAINT messages_api_key_fkey,
    DROP COLUMN error_count,
    DROP COLUMN fallback_provider_count,
    DROP COLUMN failed_at,
    DROP COLUMN delivered_at,
    DROP COLUMN queued_at,
    DROP COLUMN api_key_id,
    DROP COLUMN quick_send,
    DROP COLUMN title,
    ALTER COLUMN payload TYPE VARCHAR(255);
ALTER TABLE api_keys ADD COLUMN workspace_id BIGINT;
UPDATE api_keys AS k SET workspace_id = p.workspace_id FROM providers AS p WHERE p.id = k.provider_id;
ALTER TABLE api_keys
    ALTER COLUMN workspace_id SET NOT NULL,
    ADD CONSTRAINT api_keys_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces (id) ON DELETE CASCADE,
    DROP CONSTRAINT api_keys_provider_fkey,
    DROP COLUMN key_last4,
    DROP COLUMN key_prefix,
    DROP COLUMN key_hash,
    DROP COLUMN provider_id;
