package repositories

import (
	"avan/internal/db/sqlc"
	errlog "avan/internal/errorlog"
	"context"
	"database/sql"
	"encoding/json"
)

type LoadBalancingGroupWithMembers struct {
	Group     sqlc.LoadBalancingGroup
	Members   []sqlc.ListLoadBalancingGroupMembersPostgresqlRow
	Edges     []sqlc.ListLoadBalancingFallbackEdgesPostgresqlRow
	Blueprint json.RawMessage
}

type LoadBalancingRepository struct {
	Base Repository
}

func (w LoadBalancingRepository) List(ctx context.Context, workspaceID int64) ([]LoadBalancingGroupWithMembers, error) {
	groups, err := w.Base.DB.Queries.ListLoadBalancingGroupsPostgresql(ctx, workspaceID)
	if err != nil {
		errlog.Error(err)
		return nil, err
	}
	result := make([]LoadBalancingGroupWithMembers, 0, len(groups))
	for _, group := range groups {
		members, err := w.Base.DB.Queries.ListLoadBalancingGroupMembersPostgresql(ctx, group.ID)
		if err != nil {
			errlog.Error(err)
			return nil, err
		}
		edges, err := w.Base.DB.Queries.ListLoadBalancingFallbackEdgesPostgresql(ctx, group.ID)
		if err != nil {
			errlog.Error(err)
			return nil, err
		}
		blueprint, err := w.getBlueprint(ctx, group.ID)
		if err != nil {
			return nil, err
		}
		result = append(result, LoadBalancingGroupWithMembers{Group: group, Members: members, Edges: edges, Blueprint: blueprint})
	}
	return result, nil
}

func (w LoadBalancingRepository) Get(ctx context.Context, workspaceID, id int64) (LoadBalancingGroupWithMembers, error) {
	group, err := w.Base.DB.Queries.GetLoadBalancingGroupPostgresql(ctx, sqlc.GetLoadBalancingGroupPostgresqlParams{
		ID:          id,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		errlog.Error(err)
		return LoadBalancingGroupWithMembers{}, err
	}
	members, err := w.Base.DB.Queries.ListLoadBalancingGroupMembersPostgresql(ctx, group.ID)
	if err != nil {
		errlog.Error(err)
		return LoadBalancingGroupWithMembers{}, err
	}
	edges, err := w.Base.DB.Queries.ListLoadBalancingFallbackEdgesPostgresql(ctx, group.ID)
	if err != nil {
		errlog.Error(err)
		return LoadBalancingGroupWithMembers{}, err
	}
	blueprint, err := w.getBlueprint(ctx, group.ID)
	if err != nil {
		return LoadBalancingGroupWithMembers{}, err
	}
	return LoadBalancingGroupWithMembers{Group: group, Members: members, Edges: edges, Blueprint: blueprint}, nil
}

func (w LoadBalancingRepository) GetByType(ctx context.Context, workspaceID, appID int64, configType int32) (LoadBalancingGroupWithMembers, error) {
	group, err := w.Base.DB.Queries.GetLoadBalancingGroupByTypePostgresql(ctx, sqlc.GetLoadBalancingGroupByTypePostgresqlParams{
		WorkspaceID: workspaceID,
		AppID:       appID,
		ConfigType:  int64(configType),
	})
	if err != nil {
		errlog.Error(err)
		return LoadBalancingGroupWithMembers{}, err
	}
	members, err := w.Base.DB.Queries.ListLoadBalancingGroupMembersPostgresql(ctx, group.ID)
	if err != nil {
		errlog.Error(err)
		return LoadBalancingGroupWithMembers{}, err
	}
	edges, err := w.Base.DB.Queries.ListLoadBalancingFallbackEdgesPostgresql(ctx, group.ID)
	if err != nil {
		errlog.Error(err)
		return LoadBalancingGroupWithMembers{}, err
	}
	blueprint, err := w.getBlueprint(ctx, group.ID)
	if err != nil {
		return LoadBalancingGroupWithMembers{}, err
	}
	return LoadBalancingGroupWithMembers{Group: group, Members: members, Edges: edges, Blueprint: blueprint}, nil
}

func (w LoadBalancingRepository) getBlueprint(ctx context.Context, groupID int64) (json.RawMessage, error) {
	var blueprint []byte
	err := w.Base.DB.DB.QueryRowContext(ctx, `SELECT blueprint FROM load_balancing_group_blueprints WHERE group_id = $1`, groupID).Scan(&blueprint)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return json.RawMessage(blueprint), err
}

func (w LoadBalancingRepository) Create(ctx context.Context, params sqlc.CreateLoadBalancingGroupPostgresqlParams) (sqlc.LoadBalancingGroup, error) {
	return w.Base.DB.Queries.CreateLoadBalancingGroupPostgresql(ctx, params)
}

func (w LoadBalancingRepository) Update(ctx context.Context, params sqlc.UpdateLoadBalancingGroupPostgresqlParams) error {
	return w.Base.DB.Queries.UpdateLoadBalancingGroupPostgresql(ctx, params)
}

func (w LoadBalancingRepository) Delete(ctx context.Context, workspaceID, id int64) error {
	return w.Base.DB.Queries.DeleteLoadBalancingGroupPostgresql(ctx, sqlc.DeleteLoadBalancingGroupPostgresqlParams{
		ID:          id,
		WorkspaceID: workspaceID,
	})
}

func (w LoadBalancingRepository) ReplaceMembers(ctx context.Context, groupID int64, members []sqlc.UpsertLoadBalancingGroupMemberPostgresqlParams) error {
	return w.ReplaceBlueprint(ctx, groupID, members, nil, nil)
}

func (w LoadBalancingRepository) ReplaceBlueprint(ctx context.Context, groupID int64, members []sqlc.UpsertLoadBalancingGroupMemberPostgresqlParams, edges []sqlc.UpsertLoadBalancingFallbackEdgePostgresqlParams, blueprint []byte) error {
	tx, err := w.Base.DB.DB.BeginTx(ctx, nil)
	if err != nil {
		errlog.Error(err)
		return err
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, `SELECT id FROM load_balancing_groups WHERE id = $1 FOR UPDATE`, groupID).Scan(&groupID); err != nil {
		errlog.Error(err)
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM load_balancing_fallback_edges WHERE group_id = $1`, groupID); err != nil {
		errlog.Error(err)
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM load_balancing_group_members WHERE group_id = $1`, groupID); err != nil {
		errlog.Error(err)
		return err
	}
	queries := w.Base.DB.Queries.WithTx(tx)
	for _, member := range members {
		member.GroupID = groupID
		if err := queries.UpsertLoadBalancingGroupMemberPostgresql(ctx, member); err != nil {
			errlog.Error(err)
			return err
		}
	}
	for _, edge := range edges {
		edge.GroupID = groupID
		if err := queries.UpsertLoadBalancingFallbackEdgePostgresql(ctx, edge); err != nil {
			errlog.Error(err)
			return err
		}
	}
	if len(blueprint) > 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO load_balancing_group_blueprints (group_id, blueprint) VALUES ($1, $2::jsonb) ON CONFLICT (group_id) DO UPDATE SET blueprint = EXCLUDED.blueprint, updated_at = CURRENT_TIMESTAMP`, groupID, string(blueprint)); err != nil {
			errlog.Error(err)
			return err
		}
	} else if _, err := tx.ExecContext(ctx, `DELETE FROM load_balancing_group_blueprints WHERE group_id = $1`, groupID); err != nil {
		errlog.Error(err)
		return err
	}
	return tx.Commit()
}

func NewLoadBalancingRepository(base Repository) LoadBalancingRepository {
	return LoadBalancingRepository{Base: base}
}
