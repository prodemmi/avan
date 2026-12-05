-- name: ListLoadBalancingGroupsPostgresql :many
SELECT * FROM load_balancing_groups
WHERE workspace_id = $1
ORDER BY config_type, name;

-- name: GetLoadBalancingGroupPostgresql :one
SELECT * FROM load_balancing_groups
WHERE id = $1 AND workspace_id = $2;

-- name: GetLoadBalancingGroupByTypePostgresql :one
SELECT * FROM load_balancing_groups
WHERE workspace_id = $1 AND app_id = $2 AND config_type = $3 AND enabled = TRUE
LIMIT 1;

-- name: CreateLoadBalancingGroupPostgresql :one
INSERT INTO load_balancing_groups (workspace_id, app_id, config_type, name, max_retries, retry_delay_ms, backoff_multiplier, max_fallbacks, overall_timeout_seconds, enabled)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: UpdateLoadBalancingGroupPostgresql :exec
UPDATE load_balancing_groups
SET name                    = $3,
    max_retries             = $4,
    retry_delay_ms          = $5,
    backoff_multiplier      = $6,
    max_fallbacks           = $7,
    overall_timeout_seconds = $8,
    enabled                 = $9,
    updated_at              = CURRENT_TIMESTAMP
WHERE id = $1 AND workspace_id = $2;

-- name: DeleteLoadBalancingGroupPostgresql :exec
DELETE FROM load_balancing_groups WHERE id = $1 AND workspace_id = $2;

-- name: ListLoadBalancingGroupMembersPostgresql :many
SELECT m.group_id, m.provider_id, m.weight, m.fallback_order, m.enabled, m.canvas_x, m.canvas_y,
       p.name AS provider_name, p.config_type AS provider_config_type, p.enabled AS provider_enabled
FROM load_balancing_group_members m
         JOIN providers p ON p.id = m.provider_id
WHERE m.group_id = $1
ORDER BY m.fallback_order;

-- name: UpsertLoadBalancingGroupMemberPostgresql :exec
INSERT INTO load_balancing_group_members (group_id, provider_id, weight, fallback_order, enabled, canvas_x, canvas_y)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (group_id, provider_id)
    DO UPDATE SET weight = excluded.weight, fallback_order = excluded.fallback_order, enabled = excluded.enabled,
                  canvas_x = excluded.canvas_x, canvas_y = excluded.canvas_y, updated_at = CURRENT_TIMESTAMP;

-- name: DeleteLoadBalancingGroupMemberPostgresql :exec
DELETE FROM load_balancing_group_members WHERE group_id = $1 AND provider_id = $2;

-- name: DeleteLoadBalancingGroupMembersPostgresql :exec
DELETE FROM load_balancing_group_members WHERE group_id = $1;
