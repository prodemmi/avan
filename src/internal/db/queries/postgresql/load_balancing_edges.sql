-- name: ListLoadBalancingFallbackEdgesPostgresql :many
SELECT id, group_id, from_provider_id, to_provider_id, condition
FROM load_balancing_fallback_edges
WHERE group_id = $1
ORDER BY id;

-- name: UpsertLoadBalancingFallbackEdgePostgresql :exec
INSERT INTO load_balancing_fallback_edges (group_id, from_provider_id, to_provider_id, condition)
VALUES ($1, $2, $3, $4)
ON CONFLICT (group_id, from_provider_id, to_provider_id)
DO UPDATE SET condition = EXCLUDED.condition;

-- name: DeleteLoadBalancingFallbackEdgesPostgresql :exec
DELETE FROM load_balancing_fallback_edges WHERE group_id = $1;
