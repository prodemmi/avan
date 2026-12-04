package notifiers

import (
	"avan/internal/db/sqlc"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand"
	"sort"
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
	ctx := context.Background()
	targets, policy := n.routeFor(ctx, primary)
	if !retry {
		policy.maxRetries = 0
	}
	started := time.Now()
	attemptNumber := int64(0)
	var lastErr error
	fallbacks := 0

	for index, target := range targets {
		if index > 0 {
			if fallbacks >= policy.maxFallbacks {
				break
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

		attempts := policy.maxRetries + 1
		for attempt := 0; attempt < attempts; attempt++ {
			if time.Since(started) > policy.overallTimout {
				lastErr = errors.New("overall delivery timeout exceeded")
				return n.fail(message, targets, lastErr)
			}
			isRetry := attempt > 0
			isFallback := index > 0
			attemptNumber++
			attemptID, err := n.DeliveryAttemptRepo.Start(ctx, message.ID, target.provider.ID, attemptNumber, isRetry, isFallback)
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
			if attempt+1 < attempts {
				time.Sleep(policy.delay(attempt))
			}
		}
	}
	return n.fail(message, targets, lastErr)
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

func (n Notifier) routeFor(ctx context.Context, primary sqlc.Provider) ([]routeTarget, retryPolicy) {
	policy := defaultRetryPolicy
	group, err := n.LoadBalancingRepo.GetByType(ctx, primary.WorkspaceID, primary.AppID, int32(primary.ConfigType))
	if err != nil {
		errlog.Error(err)
		if !errors.Is(err, sql.ErrNoRows) {
			n.Logger.Warn("failed to load load-balancing group", zap.Int64("provider_id", primary.ID), zap.Error(err))
		}
		return []routeTarget{{provider: primary}}, policy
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

	var members []routeTarget
	for _, member := range group.Members {
		if !member.Enabled || !member.ProviderEnabled {
			continue
		}
		if member.ProviderConfigType != primary.ConfigType {
			continue
		}
		if unhealthy(health[member.ProviderID]) {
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
		})
	}
	if len(members) == 0 {
		return []routeTarget{{provider: primary}}, policy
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
	return targets, policy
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
