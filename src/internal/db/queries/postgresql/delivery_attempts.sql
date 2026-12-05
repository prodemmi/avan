-- name: CreateDeliveryAttemptPostgresql :one
INSERT INTO delivery_attempts (message_id, provider_id, attempt_number, is_retry, is_fallback, consumer_id)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id;

-- name: FinishDeliveryAttemptPostgresql :exec
UPDATE delivery_attempts
SET finished_at       = CURRENT_TIMESTAMP,
    outcome           = $2,
    error_code        = $3,
    error_message     = $4,
    provider_response = $5
WHERE id = $1;

-- name: ListDeliveryAttemptsPostgresql :many
SELECT a.*, p.name AS provider_name, p.config_type AS provider_config_type
FROM delivery_attempts a
         JOIN providers p ON p.id = a.provider_id
WHERE a.message_id = $1
ORDER BY a.attempt_number;

-- name: ProviderHealthPostgresql :many
SELECT provider_id,
       COUNT(*)                                       AS total,
       COUNT(*) FILTER (WHERE outcome = 'error')      AS errors
FROM delivery_attempts
WHERE started_at >= $1
GROUP BY provider_id;
