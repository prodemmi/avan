package services

import (
	"avan/internal/db/sqlc"
	errlog "avan/internal/errorlog"
	"avan/internal/model"
	"avan/internal/repositories"
	"context"
	"database/sql"
	"encoding/json"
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
	RouteBlueprint        model.LoadBalancingBlueprint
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
	var blueprint []byte
	if len(input.RouteBlueprint.Nodes) > 0 {
		encoded, err := json.Marshal(input.RouteBlueprint)
		if err != nil {
			return repositories.LoadBalancingGroupWithMembers{}, err
		}
		blueprint = encoded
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
	if err := w.Repo.ReplaceBlueprint(ctx, group.ID, memberParams(input.Members), edgeParams(input.Edges), blueprint); err != nil {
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
	var blueprint []byte
	if len(input.RouteBlueprint.Nodes) > 0 {
		encoded, err := json.Marshal(input.RouteBlueprint)
		if err != nil {
			return repositories.LoadBalancingGroupWithMembers{}, err
		}
		blueprint = encoded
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
	if err := w.Repo.ReplaceBlueprint(ctx, existing.Group.ID, memberParams(input.Members), edgeParams(input.Edges), blueprint); err != nil {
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
	if len(input.RouteBlueprint.Nodes) > 0 {
		return validateRouteBlueprint(input.RouteBlueprint, members)
	}
	return nil
}

func validateRouteBlueprint(blueprint model.LoadBalancingBlueprint, members map[int64]bool) error {
	if len(blueprint.Nodes) > 100 || len(blueprint.Edges) > 300 {
		return errors.New("route blueprint is too large")
	}
	nodes := make(map[string]model.LoadBalancingRouteNode, len(blueprint.Nodes))
	providerNodes := make(map[int64]bool)
	startCount := 0
	for _, node := range blueprint.Nodes {
		if node.ID == "" || len(node.ID) > 80 || nodes[node.ID].ID != "" {
			return errors.New("route node ID is missing or duplicated")
		}
		switch node.Kind {
		case "start":
			startCount++
		case "provider":
			if !members[node.ProviderID] || providerNodes[node.ProviderID] {
				return errors.New("route providers must be unique members of this group")
			}
			providerNodes[node.ProviderID] = true
		case "condition":
			switch node.Condition {
			case "failures_in_window":
				if !members[node.ProviderID] || node.Failures < 1 || node.Failures > 100 || node.WindowSeconds < 1 || node.WindowSeconds > 600 {
					return errors.New("failure conditions need a group provider, 1–100 failures, and a 1–600 second window")
				}
			case "on_error", "on_timeout", "on_rate_limit":
			default:
				return errors.New("route condition is invalid")
			}
		case "retry":
			if node.Retries < 0 || node.Retries > 10 {
				return errors.New("retry controls must be between 0 and 10")
			}
		default:
			return errors.New("route node type is invalid")
		}
		nodes[node.ID] = node
	}
	if startCount != 1 || len(providerNodes) == 0 {
		return errors.New("a route needs one start node and at least one provider")
	}
	adjacency := make(map[string][]string, len(nodes))
	seenEdges := make(map[string]bool, len(blueprint.Edges))
	conditionOutputs := make(map[string]map[string]bool)
	for _, edge := range blueprint.Edges {
		from, fromOK := nodes[edge.From]
		_, toOK := nodes[edge.To]
		if !fromOK || !toOK || edge.From == edge.To {
			return errors.New("route connections must join different nodes in this blueprint")
		}
		if from.Kind == "condition" && edge.Output != "output_1" && edge.Output != "output_2" {
			return errors.New("conditions need true and false outputs")
		}
		if from.Kind != "condition" && edge.Output != "" && edge.Output != "output_1" {
			return errors.New("route connection output is invalid")
		}
		if edge.Condition != "" && edge.Condition != "always" && edge.Condition != "on_error" && edge.Condition != "on_timeout" && edge.Condition != "on_rate_limit" {
			return errors.New("route connection condition is invalid")
		}
		if from.Kind == "condition" {
			if conditionOutputs[edge.From] == nil {
				conditionOutputs[edge.From] = make(map[string]bool)
			}
			conditionOutputs[edge.From][edge.Output] = true
		}
		key := edge.From + "\x00" + edge.To + "\x00" + edge.Output
		if seenEdges[key] {
			return errors.New("route connection is duplicated")
		}
		seenEdges[key] = true
		adjacency[edge.From] = append(adjacency[edge.From], edge.To)
	}
	for _, node := range blueprint.Nodes {
		if node.Kind == "condition" && (!conditionOutputs[node.ID]["output_1"] || !conditionOutputs[node.ID]["output_2"]) {
			return errors.New("each condition needs connected true and false routes")
		}
	}
	reachable := make(map[string]bool, len(nodes))
	var markReachable func(string)
	markReachable = func(id string) {
		if reachable[id] {
			return
		}
		reachable[id] = true
		for _, next := range adjacency[id] {
			markReachable(next)
		}
	}
	markReachable("start")
	if len(reachable) != len(nodes) {
		return errors.New("every route node must be connected to the start")
	}
	providerPaths := make(map[string]bool, len(nodes))
	providerPathState := make(map[string]uint8, len(nodes))
	var reachesProvider func(string) bool
	reachesProvider = func(id string) bool {
		if cached, ok := providerPaths[id]; ok {
			return cached
		}
		if providerPathState[id] == 1 {
			return false
		}
		if nodes[id].Kind == "provider" {
			providerPaths[id] = true
			return true
		}
		providerPathState[id] = 1
		for _, next := range adjacency[id] {
			if reachesProvider(next) {
				providerPaths[id] = true
				providerPathState[id] = 2
				return true
			}
		}
		providerPaths[id] = false
		providerPathState[id] = 2
		return false
	}
	for _, node := range blueprint.Nodes {
		if node.Kind != "provider" && !reachesProvider(node.ID) {
			return errors.New("every route branch must lead to a provider")
		}
	}
	state := make(map[string]uint8, len(nodes))
	var visit func(string) bool
	visit = func(id string) bool {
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
	for id := range nodes {
		if !visit(id) {
			return errors.New("route connections cannot contain a loop")
		}
	}
	return nil
}

var ErrLoadBalancingGroupNotFound = errors.New("load balancing group not found")

func NewLoadBalancingService(repo repositories.LoadBalancingRepository, attempts repositories.DeliveryAttemptRepository) LoadBalancingService {
	return LoadBalancingService{Repo: repo, Attempts: attempts}
}
