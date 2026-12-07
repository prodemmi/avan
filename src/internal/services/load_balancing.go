package services

import (
	"avan/internal/db/sqlc"
	errlog "avan/internal/errorlog"
	"avan/internal/repositories"
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

type LoadBalancingService struct {
	Repo     repositories.LoadBalancingRepository
	Attempts repositories.DeliveryAttemptRepository
}

type LoadBalancingMemberInput struct {
	ProviderID    int64
	Weight        int64
	FallbackOrder int64
	Enabled       bool
	CanvasX       int64
	CanvasY       int64
}

type LoadBalancingFallbackEdgeInput struct {
	FromProviderID int64
	ToProviderID   int64
	Condition      string
}

type LoadBalancingGroupInput struct {
	Name                  string
	ConfigType            int32
	AppID                 int64
	MaxRetries            int64
	RetryDelayMs          int64
	BackoffMultiplier     string
	MaxFallbacks          int64
	OverallTimeoutSeconds int64
	Enabled               bool
	Members               []LoadBalancingMemberInput
	Edges                 []LoadBalancingFallbackEdgeInput
}

func (w LoadBalancingService) List(workspaceID int64) ([]repositories.LoadBalancingGroupWithMembers, error) {
	return w.Repo.List(context.Background(), workspaceID)
}

func (w LoadBalancingService) Get(workspaceID, id int64) (repositories.LoadBalancingGroupWithMembers, error) {
	return w.Repo.Get(context.Background(), workspaceID, id)
}

func (w LoadBalancingService) Create(workspaceID, appID int64, input LoadBalancingGroupInput) (repositories.LoadBalancingGroupWithMembers, error) {
	ctx := context.Background()
	input = normalizeGroupInput(input)
	if err := validateBlueprint(input); err != nil {
		return repositories.LoadBalancingGroupWithMembers{}, err
	}
	group, err := w.Repo.Create(ctx, sqlc.CreateLoadBalancingGroupPostgresqlParams{
		WorkspaceID:           workspaceID,
		AppID:                 appID,
		ConfigType:            int64(input.ConfigType),
		Name:                  input.Name,
		MaxRetries:            input.MaxRetries,
		RetryDelayMs:          input.RetryDelayMs,
		BackoffMultiplier:     input.BackoffMultiplier,
		MaxFallbacks:          input.MaxFallbacks,
		OverallTimeoutSeconds: input.OverallTimeoutSeconds,
		Enabled:               input.Enabled,
	})
	if err != nil {
		errlog.Error(err)
		return repositories.LoadBalancingGroupWithMembers{}, err
	}
	if err := w.Repo.ReplaceBlueprint(ctx, group.ID, memberParams(input.Members), edgeParams(input.Edges)); err != nil {
		errlog.Error(err)
		_ = w.Repo.Delete(ctx, workspaceID, group.ID)
		return repositories.LoadBalancingGroupWithMembers{}, err
	}
	return w.Repo.Get(ctx, workspaceID, group.ID)
}

func (w LoadBalancingService) Update(workspaceID, id int64, input LoadBalancingGroupInput) (repositories.LoadBalancingGroupWithMembers, error) {
	ctx := context.Background()
	input = normalizeGroupInput(input)
	if err := validateBlueprint(input); err != nil {
		return repositories.LoadBalancingGroupWithMembers{}, err
	}
	existing, err := w.Repo.Get(ctx, workspaceID, id)
	if err != nil {
		errlog.Error(err)
		return repositories.LoadBalancingGroupWithMembers{}, err
	}
	err = w.Repo.Update(ctx, sqlc.UpdateLoadBalancingGroupPostgresqlParams{
		ID:                    id,
		WorkspaceID:           workspaceID,
		Name:                  input.Name,
		MaxRetries:            input.MaxRetries,
		RetryDelayMs:          input.RetryDelayMs,
		BackoffMultiplier:     input.BackoffMultiplier,
		MaxFallbacks:          input.MaxFallbacks,
		OverallTimeoutSeconds: input.OverallTimeoutSeconds,
		Enabled:               input.Enabled,
	})
	if err != nil {
		errlog.Error(err)
		return repositories.LoadBalancingGroupWithMembers{}, err
	}
	if err := w.Repo.ReplaceBlueprint(ctx, existing.Group.ID, memberParams(input.Members), edgeParams(input.Edges)); err != nil {
		errlog.Error(err)
		return repositories.LoadBalancingGroupWithMembers{}, err
	}
	return w.Repo.Get(ctx, workspaceID, id)
}

func (w LoadBalancingService) Delete(workspaceID, id int64) error {
	return w.Repo.Delete(context.Background(), workspaceID, id)
}

func (w LoadBalancingService) Health() (map[int64]sqlc.ProviderHealthPostgresqlRow, error) {
	rows, err := w.Attempts.ProviderHealth(context.Background(), time.Now().Add(-24*time.Hour))
	if err != nil {
		errlog.Error(err)
		return nil, err
	}
	health := make(map[int64]sqlc.ProviderHealthPostgresqlRow, len(rows))
	for _, row := range rows {
		health[row.ProviderID] = row
	}
	return health, nil
}

func (w LoadBalancingService) LiveEvents(workspaceID int64) ([]repositories.LiveDeliveryAttempt, error) {
	return w.Attempts.Recent(context.Background(), workspaceID)
}

func (w LoadBalancingService) LiveStats(workspaceID int64) ([]repositories.ProviderAttemptStats, error) {
	return w.Attempts.WorkspaceStats(context.Background(), workspaceID)
}

func normalizeGroupInput(input LoadBalancingGroupInput) LoadBalancingGroupInput {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		input.Name = ProviderTypeName(input.ConfigType)
	}
	if input.MaxRetries < 0 || input.MaxRetries > 10 {
		input.MaxRetries = 3
	}
	if input.RetryDelayMs < 0 || input.RetryDelayMs > 60000 {
		input.RetryDelayMs = 500
	}
	if input.BackoffMultiplier == "" {
		input.BackoffMultiplier = "2"
	}
	if input.MaxFallbacks < 0 || input.MaxFallbacks > 50 {
		input.MaxFallbacks = 10
	}
	if input.OverallTimeoutSeconds < 1 || input.OverallTimeoutSeconds > 600 {
		input.OverallTimeoutSeconds = 60
	}
	return input
}

func memberParams(members []LoadBalancingMemberInput) []sqlc.UpsertLoadBalancingGroupMemberPostgresqlParams {
	params := make([]sqlc.UpsertLoadBalancingGroupMemberPostgresqlParams, 0, len(members))
	for index, member := range members {
		if member.ProviderID <= 0 {
			continue
		}
		weight := member.Weight
		if weight < 1 {
			weight = 1
		}
		order := member.FallbackOrder
		if order <= 0 {
			order = int64(index)
		}
		params = append(params, sqlc.UpsertLoadBalancingGroupMemberPostgresqlParams{
			ProviderID:    member.ProviderID,
			Weight:        weight,
			FallbackOrder: order,
			Enabled:       member.Enabled,
			CanvasX:       member.CanvasX,
			CanvasY:       member.CanvasY,
		})
	}
	return params
}

func edgeParams(edges []LoadBalancingFallbackEdgeInput) []sqlc.UpsertLoadBalancingFallbackEdgePostgresqlParams {
	params := make([]sqlc.UpsertLoadBalancingFallbackEdgePostgresqlParams, 0, len(edges))
	for _, edge := range edges {
		from := sql.NullInt64{}
		if edge.FromProviderID > 0 {
			from = sql.NullInt64{Int64: edge.FromProviderID, Valid: true}
		}
		params = append(params, sqlc.UpsertLoadBalancingFallbackEdgePostgresqlParams{
			FromProviderID: from,
			ToProviderID:   edge.ToProviderID,
			Condition:      edge.Condition,
		})
	}
	return params
}

func validateBlueprint(input LoadBalancingGroupInput) error {
	members := make(map[int64]bool, len(input.Members))
	for _, member := range input.Members {
		if member.ProviderID > 0 {
			members[member.ProviderID] = true
		}
	}
	adjacency := make(map[int64][]int64)
	incoming := make(map[int64]bool, len(input.Edges))
	validConditions := map[string]bool{"on_error": true, "on_timeout": true, "on_rate_limit": true, "always": true}
	for _, edge := range input.Edges {
		if edge.FromProviderID < 0 || !members[edge.ToProviderID] || (edge.FromProviderID > 0 && !members[edge.FromProviderID]) {
			return errors.New("fallback edges must connect providers in this blueprint")
		}
		if edge.FromProviderID == edge.ToProviderID || !validConditions[edge.Condition] {
			return errors.New("fallback edge is invalid")
		}
		if incoming[edge.ToProviderID] {
			return errors.New("a provider node can have only one incoming connection")
		}
		incoming[edge.ToProviderID] = true
		if edge.FromProviderID > 0 {
			adjacency[edge.FromProviderID] = append(adjacency[edge.FromProviderID], edge.ToProviderID)
		}
	}
	state := make(map[int64]uint8, len(members))
	var visit func(int64) bool
	visit = func(id int64) bool {
		if state[id] == 1 {
			return false
		}
		if state[id] == 2 {
			return true
		}
		state[id] = 1
		for _, next := range adjacency[id] {
			if !visit(next) {
				return false
			}
		}
		state[id] = 2
		return true
	}
	for id := range members {
		if !visit(id) {
			return errors.New("fallback connections cannot contain a loop")
		}
	}
	return nil
}

var ErrLoadBalancingGroupNotFound = errors.New("load balancing group not found")

func NewLoadBalancingService(repo repositories.LoadBalancingRepository, attempts repositories.DeliveryAttemptRepository) LoadBalancingService {
	return LoadBalancingService{Repo: repo, Attempts: attempts}
}
