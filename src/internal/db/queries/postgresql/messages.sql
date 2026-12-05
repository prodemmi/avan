-- name: ListMessagesPostgresql :many
SELECT *
FROM messages
WHERE workspace_id = sqlc.arg('workspace_id')
  AND (sqlc.narg('recipient')::varchar IS NULL OR recipient = sqlc.narg('recipient')::varchar)
  AND (sqlc.narg('content')::text IS NULL OR content ILIKE '%' || sqlc.narg('content')::text || '%')
  AND (sqlc.narg('status')::integer IS NULL OR status = sqlc.narg('status')::integer)
  AND (sqlc.narg('provider_id')::bigint IS NULL OR provider_id = sqlc.narg('provider_id')::bigint)
  AND (sqlc.narg('has_errors')::boolean IS NULL OR (sqlc.narg('has_errors')::boolean = true AND error_count > 0) OR (sqlc.narg('has_errors')::boolean = false AND error_count = 0))
  AND (sqlc.narg('used_fallback')::boolean IS NULL OR (sqlc.narg('used_fallback')::boolean = true AND fallback_provider_count > 0) OR (sqlc.narg('used_fallback')::boolean = false AND fallback_provider_count = 0))
  AND (sqlc.narg('from_time')::timestamp IS NULL OR created_at >= sqlc.narg('from_time')::timestamp)
  AND (sqlc.narg('to_time')::timestamp IS NULL OR created_at <= sqlc.narg('to_time')::timestamp)
ORDER BY created_at DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: MessageCountPostgresql :one
SELECT COUNT(*)
FROM messages
WHERE workspace_id = sqlc.arg('workspace_id')
  AND (sqlc.narg('recipient')::varchar IS NULL OR recipient = sqlc.narg('recipient')::varchar)
  AND (sqlc.narg('content')::text IS NULL OR content ILIKE '%' || sqlc.narg('content')::text || '%')
  AND (sqlc.narg('status')::integer IS NULL OR status = sqlc.narg('status')::integer)
  AND (sqlc.narg('provider_id')::bigint IS NULL OR provider_id = sqlc.narg('provider_id')::bigint)
  AND (sqlc.narg('has_errors')::boolean IS NULL OR (sqlc.narg('has_errors')::boolean = true AND error_count > 0) OR (sqlc.narg('has_errors')::boolean = false AND error_count = 0))
  AND (sqlc.narg('used_fallback')::boolean IS NULL OR (sqlc.narg('used_fallback')::boolean = true AND fallback_provider_count > 0) OR (sqlc.narg('used_fallback')::boolean = false AND fallback_provider_count = 0))
  AND (sqlc.narg('from_time')::timestamp IS NULL OR created_at >= sqlc.narg('from_time')::timestamp)
  AND (sqlc.narg('to_time')::timestamp IS NULL OR created_at <= sqlc.narg('to_time')::timestamp);

-- name: CreateIdempotentMessagePostgresql :one
INSERT INTO messages (workspace_id, provider_id, api_key_id, recipient, content, title, status, retry, quick_send, schedule_at, queued_at, payload, idempotency_key, request_hash)
VALUES ($1, $2, $3, $4, $5, $6, 1, $7, $8, $9, CASE WHEN $9::timestamp IS NULL THEN CURRENT_TIMESTAMP ELSE NULL END, $10, $11, $12)
ON CONFLICT (workspace_id, idempotency_key) DO NOTHING
RETURNING *;

-- name: GetMessageByIdempotencyKeyPostgresql :one
SELECT * FROM messages
WHERE workspace_id = $1 AND idempotency_key = $2
LIMIT 1;

-- name: GetMessagePostgresql :one
SELECT * FROM messages WHERE id = $1 LIMIT 1;

-- name: GetMessageDetailPostgresql :one
SELECT m.*,
       p.name        AS provider_name,
       p.config_type AS provider_config_type,
       k.key_prefix  AS api_key_prefix,
       k.key_last4   AS api_key_last4
FROM messages m
         JOIN providers p ON p.id = m.provider_id
         LEFT JOIN api_keys k ON k.id = m.api_key_id
WHERE m.id = $1 AND m.workspace_id = $2
LIMIT 1;

-- name: UpdateMessageStatusPostgresql :exec
UPDATE messages
SET status = $2,
    sent_at = CASE WHEN $2 = 0 AND sent_at IS NULL THEN CURRENT_TIMESTAMP ELSE sent_at END,
    delivered_at = CASE WHEN $2 = 3 AND delivered_at IS NULL THEN CURRENT_TIMESTAMP ELSE delivered_at END,
    failed_at = CASE WHEN $2 = 2 AND failed_at IS NULL THEN CURRENT_TIMESTAMP ELSE failed_at END,
    schedule_at = CASE WHEN $2 IN (0, 2, 3, 4) THEN NULL ELSE schedule_at END,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1;

-- name: UpdateMessageProviderPostgresql :exec
UPDATE messages
SET provider_id = $2,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1;

-- name: UpdateMessageSentAtPostgresql :exec
UPDATE messages SET sent_at = $2 WHERE id = $1;

-- name: AddMessageErrorPostgresql :exec
UPDATE messages
SET error_count = error_count + 1,
    error = $2,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1;

-- name: AddMessageFallbackPostgresql :exec
UPDATE messages
SET fallback_provider_count = fallback_provider_count + 1,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1;

-- name: FinishMessagePostgresql :exec
UPDATE messages
SET status = $2,
    error = $3,
    sent_at = CASE WHEN $2 = 0 AND sent_at IS NULL THEN CURRENT_TIMESTAMP ELSE sent_at END,
    delivered_at = CASE WHEN $2 = 3 AND delivered_at IS NULL THEN CURRENT_TIMESTAMP ELSE delivered_at END,
    failed_at = CASE WHEN $2 = 2 AND failed_at IS NULL THEN CURRENT_TIMESTAMP ELSE failed_at END,
    schedule_at = CASE WHEN $2 IN (0, 2, 3, 4) THEN NULL ELSE schedule_at END,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1;
