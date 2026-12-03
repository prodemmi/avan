-- name: GetApiKeysPostgresql :many
SELECT *
from api_keys
WHERE provider_id = $1
ORDER BY created_at DESC;

-- name: GetApiKeyPostgresql :one
SELECT *
from api_keys
WHERE id = $1 AND provider_id = $2;

-- name: CreateAPIKeyPostgresql :exec
INSERT INTO api_keys (provider_id, owner_id, name, key_hash, key_prefix, key_last4, expire_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: FindAPIKeyPostgresql :one
SELECT *
from api_keys
WHERE key_hash = $1
LIMIT 1;

-- name: DeleteAPIKeyPostgresql :exec
DELETE FROM api_keys WHERE id = $1 AND provider_id = $2;
