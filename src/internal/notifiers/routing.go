package notifiers

import (
	"avan/internal/db/sqlc"
	"avan/internal/model"
	"avan/internal/repositories"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"sort"
	"strings"
	"time"

	errlog "avan/internal/errorlog"
	"go.uber.org/zap"
)

type retryPolicy struct {
	maxRetries    int
	retryDelay    time.Duration
	backoff       float64
	maxFallbacks  int
	overallTimout time.Duration
}

type routeTarget struct {
	provider      sqlc.Provider
	weight        int64
	fallbackOrder int64
	unhealthy     bool
}

type routeEdge struct {
	to        int64
	condition string
}

var defaultRetryPolicy = retryPolicy{
	maxRetries:    3,
	retryDelay:    500 * time.Millisecond,
	backoff:       2,
	maxFallbacks:  10,
	overallTimout: 60 * time.Second,
}

// SendWithFailover routes a message through the provider's load-balancing
// group: retries the primary, then falls back in weighted order. Every attempt
// is persisted for the message timeline.
func (n Notifier) SendWithFailover(primary sqlc.Provider, message sqlc.Message, retry bool) error {
	return n.SendWithFailoverFrom(primary, message, retry, "api")
}

func (n Notifier) SendWithFailoverFrom(primary sqlc.Provider, message sqlc.Message, retry bool, consumerID string) error {
	ctx := context.Background()
	targets, policy, edges, blueprint, recentFailures := n.routeFor(ctx, primary)
	if recentFailures == nil {
		recentFailures = make(map[int64][]repositories.ProviderFailureEvent)
	}
	if !retry {
		policy.maxRetries = 0
	}
	if consumerID == "" {
		consumerID = "api"
	}
	targetByID := make(map[int64]routeTarget, len(targets))
	for _, target := range targets {
		targetByID[target.provider.ID] = target
	}
	if _, ok := targetByID[primary.ID]; !ok {
		targetByID[primary.ID] = routeTarget{provider: primary, weight: 1}
		targets = append([]routeTarget{{provider: primary, weight: 1}}, targets...)
	}
	started := time.Now()
	attemptNumber := int64(0)
	fallbacks := 0
	visited := make(map[int64]bool, len(targetByID))
	blueprintNodes := make(map[string]model.LoadBalancingRouteNode, len(blueprint.Nodes))
	providerRouteIDs := make(map[int64]string)
	for _, node := range blueprint.Nodes {
		blueprintNodes[node.ID] = node
		if node.Kind == "provider" {
			providerRouteIDs[node.ProviderID] = node.ID
		}
	}
	var routeFrom func(string, *int, error) error
	var attemptProvider func(int64, bool, *int) error
	routeChildren := func(nodeID, output string, retries *int, lastErr error) error {
		if output == "" {
			output = "output_1"
		}
		var routed bool
		for _, edge := range blueprint.Edges {
			if edge.From != nodeID || (edge.Output != "" && edge.Output != output) {
				continue
			}
			if edge.Condition != "" && edge.Condition != "always" && !conditionMatches(edge.Condition, lastErr) {
				continue
			}
			routed = true
			if err := routeFrom(edge.To, retries, lastErr); err == nil {
				return nil
			} else {
				lastErr = err
			}
		}
		if !routed && lastErr == nil {
			return errors.New("route has no matching connection")
		}
		return lastErr
	}
	routeFrom = func(nodeID string, retries *int, lastErr error) error {
		node, ok := blueprintNodes[nodeID]
		if !ok {
			return errors.New("route references an unknown node")
		}
		switch node.Kind {
		case "start":
			return routeChildren(node.ID, "output_1", retries, lastErr)
		case "retry":
			count := int(node.Retries)
			return routeChildren(node.ID, "output_1", &count, lastErr)
		case "condition":
			matched := false
			if node.Condition == "failures_in_window" {
				cutoff := time.Now().Add(-time.Duration(node.WindowSeconds) * time.Second)
				seen := make(map[int64]bool)
				for _, failure := range recentFailures[node.ProviderID] {
					if failure.At.After(cutoff) || failure.At.Equal(cutoff) {
						seen[failure.MessageID] = true
					}
				}
				matched = int64(len(seen)) >= node.Failures
			} else {
				matched = conditionMatches(node.Condition, lastErr)
			}
			output := "output_2"
			if matched {
				output = "output_1"
			}
			return routeChildren(node.ID, output, retries, lastErr)
		case "provider":
			return attemptProvider(node.ProviderID, node.ProviderID != primary.ID, retries)
		default:
			return errors.New("route node type is invalid")
		}
	}
	attemptProvider = func(providerID int64, isFallback bool, retryOverride *int) error {
		if visited[providerID] {
			return errors.New("fallback route reached a provider more than once")
		}
		target, ok := targetByID[providerID]
		if !ok {
			nodeID := providerRouteIDs[providerID]
			if nodeID == "" {
				return errors.New("fallback route references an unavailable provider")
			}
			return routeChildren(nodeID, "output_1", nil, errors.New("fallback route references an unavailable provider"))
		}
		if isFallback {
			if fallbacks >= policy.maxFallbacks {
				return errors.New("maximum number of fallbacks reached")
			}
			fallbacks++
			if err := n.MessageService.AddMessageFallback(message.ID); err != nil {
				errlog.Error(err)
				n.Logger.Warn("failed to record fallback counter", zap.Int64("message_id", message.ID), zap.Error(err))
			}
			if err := n.MessageService.UpdateMessageProvider(message.ID, target.provider.ID); err != nil {
				errlog.Error(err)
				n.Logger.Warn("failed to record fallback provider", zap.Int64("message_id", message.ID), zap.Error(err))
			}
		}
		visited[providerID] = true
		var lastErr error
		if target.unhealthy {
			lastErr = errors.New("provider circuit breaker is open")
		} else {
			retries := policy.maxRetries
			if retryOverride != nil {
				retries = *retryOverride
			}
			if !retry {
				retries = 0
			}
			attempts := retries + 1
			for attempt := 0; attempt < attempts; attempt++ {
				if time.Since(started) > policy.overallTimout {
					lastErr = errors.New("overall delivery timeout exceeded")
					break
				}
				isRetry := attempt > 0
				attemptNumber++
				attemptID, err := n.DeliveryAttemptRepo.Start(ctx, message.ID, target.provider.ID, attemptNumber, isRetry, isFallback, consumerID)
				if err != nil {
					errlog.Error(err)
					n.Logger.Warn("failed to record delivery attempt", zap.Int64("message_id", message.ID), zap.Error(err))
				}

				message.ProviderID = target.provider.ID
				sendErr := n.SendMessage(target.provider, message)
				if sendErr == nil {
					n.finishAttempt(attemptID, "success", nil, "", "")
					return nil
				}
				lastErr = sendErr
				errorCode := sendErr.Error()
				n.finishAttempt(attemptID, "error", &errorCode, sendErr.Error(), "")
				if err := n.MessageService.AddMessageError(message.ID, sendErr.Error()); err != nil {
					errlog.Error(err)
					n.Logger.Warn("failed to record message error", zap.Int64("message_id", message.ID), zap.Error(err))
				}
				failures := recentFailures[providerID]
				foundMessage := false
				for _, failure := range failures {
					if failure.MessageID == message.ID {
						foundMessage = true
						break
					}
				}
				if !foundMessage {
					recentFailures[providerID] = append(failures, repositories.ProviderFailureEvent{MessageID: message.ID, At: time.Now()})
				}
				if attempt+1 < attempts {
					time.Sleep(policy.delay(attempt))
				}
			}
		}
		if len(blueprint.Nodes) > 0 {
			return routeChildren(providerRouteIDs[providerID], "output_1", nil, lastErr)
		}
		children := make([]routeTarget, 0, len(edges[providerID]))
		for _, edge := range edges[providerID] {
			if conditionMatches(edge.condition, lastErr) {
				if child, ok := targetByID[edge.to]; ok && !visited[edge.to] {
					child.fallbackOrder = 0
					children = append(children, child)
				}
			}
		}
		for _, child := range orderTargets(children, rand.Int63n) {
			if err := attemptProvider(child.provider.ID, true, nil); err == nil {
				return nil
			} else {
				lastErr = err
			}
		}
		return lastErr
	}
	var routeErr error
	if len(blueprint.Nodes) > 0 && blueprintNodes["start"].ID != "" {
		routeErr = routeFrom("start", nil, nil)
	} else {
		routeErr = attemptProvider(primary.ID, false, nil)
	}
	if routeErr != nil {
		return n.fail(message, targets, routeErr)
	}
	return nil
}

func conditionMatches(condition string, err error) bool {
	if err == nil {
		return false
	}
	if condition == "always" {
		return true
	}
	message := strings.ToLower(err.Error())
	var networkError net.Error
	timedOut := errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &networkError) && networkError.Timeout()) || strings.Contains(message, "timeout") || strings.Contains(message, "timed out")
	rateLimited := strings.Contains(message, "429") || strings.Contains(message, "rate limit") || strings.Contains(message, "too many requests")
	switch condition {
	case "on_timeout":
		return timedOut
	case "on_rate_limit":
		return rateLimited
	case "on_error":
		return !timedOut && !rateLimited
	default:
		return false
	}
}

func (n Notifier) fail(message sqlc.Message, targets []routeTarget, err error) error {
	if err == nil {
		err = errors.New("no eligible provider was available")
	}
	if len(targets) == 0 {
		return fmt.Errorf("message %d has no eligible provider: %w", message.ID, err)
	}
	return fmt.Errorf("all %d provider(s) failed for message %d: %w", len(targets), message.ID, err)
}

func (n Notifier) finishAttempt(attemptID int64, outcome string, errCode *string, errMessage, response string) {
	if attemptID == 0 {
		return
	}
	var message, payload sql.NullString
	if errMessage != "" {
		message = sql.NullString{String: errMessage, Valid: true}
	}
	if response != "" {
		payload = sql.NullString{String: response, Valid: true}
	}
	if err := n.DeliveryAttemptRepo.Finish(context.Background(), attemptID, outcome, errCode, &message.String, &payload.String); err != nil {
		errlog.Error(err)
		n.Logger.Warn("failed to finish delivery attempt", zap.Int64("attempt_id", attemptID), zap.Error(err))
	}
}

func label(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (p retryPolicy) delay(attempt int) time.Duration {
	delay := float64(p.retryDelay)
	for i := 0; i < attempt; i++ {
		delay *= p.backoff
	}
	return time.Duration(delay)
}

func (n Notifier) routeFor(ctx context.Context, primary sqlc.Provider) ([]routeTarget, retryPolicy, map[int64][]routeEdge, model.LoadBalancingBlueprint, map[int64][]repositories.ProviderFailureEvent) {
	policy := defaultRetryPolicy
	group, err := n.LoadBalancingRepo.GetByType(ctx, primary.WorkspaceID, primary.AppID, int32(primary.ConfigType))
	if err != nil {
		errlog.Error(err)
		if !errors.Is(err, sql.ErrNoRows) {
			n.Logger.Warn("failed to load load-balancing group", zap.Int64("provider_id", primary.ID), zap.Error(err))
		}
		return []routeTarget{{provider: primary}}, policy, nil, model.LoadBalancingBlueprint{}, nil
	}
	var blueprint model.LoadBalancingBlueprint
	if len(group.Blueprint) > 0 {
		if err := json.Unmarshal(group.Blueprint, &blueprint); err != nil {
			n.Logger.Warn("failed to parse load-balancing route blueprint", zap.Int64("group_id", group.Group.ID), zap.Error(err))
			blueprint = model.LoadBalancingBlueprint{}
		}
	}
	policy.maxRetries = int(group.Group.MaxRetries)
	policy.retryDelay = time.Duration(group.Group.RetryDelayMs) * time.Millisecond
	if multiplier, parseErr := parseFloat(group.Group.BackoffMultiplier); parseErr == nil && multiplier >= 1 {
		policy.backoff = multiplier
	}
	policy.maxFallbacks = int(group.Group.MaxFallbacks)
	policy.overallTimout = time.Duration(group.Group.OverallTimeoutSeconds) * time.Second

	health, err := n.DeliveryAttemptRepo.ProviderHealth(ctx, time.Now().Add(-5*time.Minute))
	if err != nil {
		errlog.Error(err)
		n.Logger.Warn("failed to load provider health", zap.Error(err))
	}
	primaryTarget := routeTarget{provider: primary, weight: 1, unhealthy: len(blueprint.Nodes) == 0 && unhealthy(health[primary.ID])}

	var members []routeTarget
	for _, member := range group.Members {
		if !member.Enabled || !member.ProviderEnabled {
			continue
		}
		if member.ProviderConfigType != primary.ConfigType {
			continue
		}
		members = append(members, routeTarget{
			provider: sqlc.Provider{
				ID:          member.ProviderID,
				WorkspaceID: group.Group.WorkspaceID,
				AppID:       group.Group.AppID,
				ConfigType:  member.ProviderConfigType,
				Name:        member.ProviderName,
				Enabled:     member.ProviderEnabled,
			},
			weight:        member.Weight,
			fallbackOrder: member.FallbackOrder,
			unhealthy:     len(blueprint.Nodes) == 0 && unhealthy(health[member.ProviderID]),
		})
	}
	if len(members) == 0 {
		return []routeTarget{primaryTarget}, policy, nil, blueprint, nil
	}

	targets := orderTargets(members, rand.Int63n)
	// The API key belongs to this provider, so it is always tried first; the
	// group controls retries and fallbacks around it.
	for index, target := range targets {
		if target.provider.ID == primary.ID {
			targets = append([]routeTarget{targets[index]}, append(targets[:index], targets[index+1:]...)...)
			break
		}
	}
	if !containsTarget(targets, primary.ID) {
		targets = append([]routeTarget{primaryTarget}, targets...)
	}
	edges := make(map[int64][]routeEdge)
	for _, edge := range group.Edges {
		if edge.FromProviderID.Valid {
			edges[edge.FromProviderID.Int64] = append(edges[edge.FromProviderID.Int64], routeEdge{to: edge.ToProviderID, condition: edge.Condition})
		}
	}
	if len(group.Edges) == 0 {
		for index := 0; index+1 < len(targets); index++ {
			edges[targets[index].provider.ID] = append(edges[targets[index].provider.ID], routeEdge{to: targets[index+1].provider.ID, condition: "always"})
		}
	}
	var recentFailures map[int64][]repositories.ProviderFailureEvent
	maxWindow := int64(0)
	for _, node := range blueprint.Nodes {
		if node.Kind == "condition" && node.Condition == "failures_in_window" && node.WindowSeconds > maxWindow {
			maxWindow = node.WindowSeconds
		}
	}
	if maxWindow > 0 {
		recentFailures, err = n.DeliveryAttemptRepo.RecentProviderFailures(ctx, group.Group.ID, time.Now().Add(-time.Duration(maxWindow)*time.Second))
		if err != nil {
			n.Logger.Warn("failed to load recent provider failures", zap.Int64("group_id", group.Group.ID), zap.Error(err))
			recentFailures = nil
		}
	}
	return targets, policy, edges, blueprint, recentFailures
}

func containsTarget(targets []routeTarget, providerID int64) bool {
	for _, target := range targets {
		if target.provider.ID == providerID {
			return true
		}
	}
	return false
}

func unhealthy(row sqlc.ProviderHealthPostgresqlRow) bool {
	return row.Total >= 5 && float64(row.Errors)/float64(row.Total) >= 0.5
}

func orderTargets(members []routeTarget, draw func(int64) int64) []routeTarget {
	byOrder := make(map[int64][]routeTarget)
	for _, member := range members {
		byOrder[member.fallbackOrder] = append(byOrder[member.fallbackOrder], member)
	}
	orders := make([]int64, 0, len(byOrder))
	for order := range byOrder {
		orders = append(orders, order)
	}
	sort.Slice(orders, func(i, j int) bool { return orders[i] < orders[j] })

	var ordered []routeTarget
	for _, order := range orders {
		group := byOrder[order]
		for len(group) > 0 {
			total := int64(0)
			for _, member := range group {
				weight := member.weight
				if weight < 1 {
					weight = 1
				}
				total += weight
			}
			choice := draw(total)
			selected := 0
			for index, member := range group {
				weight := member.weight
				if weight < 1 {
					weight = 1
				}
				if choice < weight {
					selected = index
					break
				}
				choice -= weight
			}
			ordered = append(ordered, group[selected])
			group = append(group[:selected], group[selected+1:]...)
		}
	}
	return ordered
}

func parseFloat(value string) (float64, error) {
	var result float64
	_, err := fmt.Sscanf(value, "%f", &result)
	return result, err
}
