package services

import (
	"avan/internal/db/sqlc"
	"avan/internal/dto"
	"avan/internal/redis"
	"avan/internal/repositories"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	errlog "avan/internal/errorlog"
	goredis "github.com/redis/go-redis/v9"
)

type MessageService struct {
	Repo                         repositories.MessageRepository
	DeliveryAttemptRepo          repositories.DeliveryAttemptRepository
	MessageCache                 redis.Cache[sqlc.Message]
	MessageSummaryCache          redis.Cache[sqlc.MessageSummaryPostgresqlRow]
	MessageProvidersStatsCache   redis.Cache[map[string]sqlc.GetProviderStatsPostgresqlRow]
	MessageTimeDistributionCache redis.Cache[map[string][]sqlc.GetTimeDistributionPostgresqlRow]
	ProviderService              ProviderService
}

var ErrIdempotencyKeyConflict = errors.New("idempotency key was already used with a different request")

func (w MessageService) GetMessages(filters dto.MessageListFilters) ([]sqlc.Message, error) {
	return w.Repo.ListMessages(context.Background(), filters)
}

func (w MessageService) MessageCount(filters dto.MessageListFilters) (int64, error) {
	return w.Repo.MessageCount(context.Background(), filters)
}

func (w MessageService) GetMessage(messageID int64) (sqlc.Message, error) {
	ctx := context.Background()
	key := w.MessageCache.GetKey("message", messageID)
	return w.MessageCache.GetOrSet(key, time.Second*5, func() (sqlc.Message, error) {
		return w.Repo.GetMessage(ctx, messageID)
	})
}

func (w MessageService) GetMessageDetail(messageID, workspaceID int64) (sqlc.GetMessageDetailPostgresqlRow, []sqlc.ListDeliveryAttemptsPostgresqlRow, error) {
	ctx := context.Background()
	message, err := w.Repo.GetMessageDetail(ctx, messageID, workspaceID)
	if err != nil {
		errlog.Error(err)
		return message, nil, err
	}
	attempts, err := w.DeliveryAttemptRepo.List(ctx, messageID)
	return message, attempts, err
}

func (w MessageService) GetMessageSummary(workspaceID int64) (sqlc.MessageSummaryPostgresqlRow, error) {
	ctx := context.Background()
	key := w.MessageSummaryCache.GetKey("messages", "summary", workspaceID)
	return w.MessageSummaryCache.GetOrSet(key, time.Second*5, func() (sqlc.MessageSummaryPostgresqlRow, error) {
		return w.Repo.GetMessageSummary(ctx, workspaceID)
	})
}

func (w MessageService) GetProvidersStats(workspaceID, ownerID int64) (map[string]sqlc.GetProviderStatsPostgresqlRow, error) {
	ctx := context.Background()
	key := w.MessageProvidersStatsCache.GetKey("messages", "provider-stats", workspaceID)
	return w.MessageProvidersStatsCache.GetOrSet(key, time.Second*5, func() (map[string]sqlc.GetProviderStatsPostgresqlRow, error) {
		providers, err := w.ProviderService.GetProviders(workspaceID, ownerID)
		if err != nil {
			errlog.Error(err)
			return nil, err
		}
		data := make(map[string]sqlc.GetProviderStatsPostgresqlRow)
		for _, provider := range providers {
			result, err := w.Repo.GetProviderStats(ctx, workspaceID, provider.ID)
			if err != nil {
				errlog.Error(err)
				return nil, err
			}
			data[provider.Name] = result
		}
		return data, nil
	})
}

func (w MessageService) GetTimeDistribution(workspaceID, ownerID int64, startDate, endDate *time.Time) (map[string][]sqlc.GetTimeDistributionPostgresqlRow, error) {
	ctx := context.Background()
	key := w.MessageTimeDistributionCache.GetKey("messages", "provider-distribution", workspaceID, startDate, endDate)
	return w.MessageTimeDistributionCache.GetOrSet(key, time.Second*5, func() (map[string][]sqlc.GetTimeDistributionPostgresqlRow, error) {
		providers, err := w.ProviderService.GetProviders(workspaceID, ownerID)
		if err != nil {
			errlog.Error(err)
			return nil, err
		}
		data := make(map[string][]sqlc.GetTimeDistributionPostgresqlRow)
		for _, provider := range providers {
			result, err := w.Repo.GetTimeDistribution(ctx, workspaceID, provider.ID, startDate, endDate)
			if err != nil {
				errlog.Error(err)
				return nil, err
			}
			data[provider.Name] = result
		}
		return data, nil
	})
}

func (w MessageService) CreateIdempotentMessage(input dto.CreateMessageInput) (sqlc.Message, bool, error) {
	params := sqlc.CreateIdempotentMessagePostgresqlParams{
		WorkspaceID:    input.WorkspaceID,
		ProviderID:     input.ProviderID,
		Recipient:      input.Recipient,
		Content:        input.Content,
		Title:          input.Title,
		Retry:          input.Retry,
		QuickSend:      input.QuickSend,
		ScheduleAt:     normalizeSchedule(input.ScheduleAt),
		IdempotencyKey: sql.NullString{String: input.IdempotencyKey, Valid: input.IdempotencyKey != ""},
		RequestHash:    sql.NullString{String: input.RequestHash, Valid: input.RequestHash != ""},
	}
	if input.ApiKeyID != nil {
		params.ApiKeyID = sql.NullInt64{Int64: *input.ApiKeyID, Valid: true}
	}
	if input.Payload != "" {
		params.Payload = sql.NullString{String: input.Payload, Valid: true}
	}

	message, created, err := w.Repo.CreateIdempotentMessage(context.Background(), params)
	if err != nil {
		errlog.Error(err)
		return sqlc.Message{}, false, err
	}
	if !created {
		if !message.RequestHash.Valid || message.RequestHash.String != input.RequestHash {
			return message, false, ErrIdempotencyKeyConflict
		}
		return message, false, nil
	}
	return message, true, nil
}

// ProduceMessage creates the message and enqueues it, unless it is scheduled
// for the future. Quick sends bypass the queue from the HTTP handler.
func (w MessageService) ProduceMessage(input dto.CreateMessageInput) (sqlc.Message, bool, error) {
	message, created, err := w.CreateIdempotentMessage(input)
	if err != nil {
		errlog.Error(err)
		return message, false, err
	}
	if !created || message.ScheduleAt != nil {
		return message, created, nil
	}
	if err := w.EnqueueMessage(message); err != nil {
		errlog.Error(err)
		_ = w.MarkMessageAsError(message.ID)
		return message, true, err
	}
	return message, true, nil
}

func (w MessageService) EnqueueDueScheduledMessages(ctx context.Context) error {
	tx, err := w.Repo.Base.DB.DB.BeginTx(ctx, nil)
	if err != nil {
		errlog.Error(err)
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `
		SELECT id, workspace_id, provider_id, recipient, content, status, error, payload,
		       schedule_at, sent_at, created_at, updated_at, retry, idempotency_key, request_hash,
		       title, quick_send, api_key_id, queued_at, delivered_at, failed_at, error_count, fallback_provider_count
		FROM messages
		WHERE status = 1 AND schedule_at IS NOT NULL AND schedule_at <= CURRENT_TIMESTAMP
		ORDER BY schedule_at
		LIMIT 10
		FOR UPDATE SKIP LOCKED`)
	if err != nil {
		errlog.Error(err)
		return err
	}
	var due []sqlc.Message
	for rows.Next() {
		var message sqlc.Message
		if err := rows.Scan(
			&message.ID, &message.WorkspaceID, &message.ProviderID, &message.Recipient, &message.Content,
			&message.Status, &message.Error, &message.Payload, &message.ScheduleAt, &message.SentAt,
			&message.CreatedAt, &message.UpdatedAt, &message.Retry, &message.IdempotencyKey, &message.RequestHash,
			&message.Title, &message.QuickSend, &message.ApiKeyID, &message.QueuedAt, &message.DeliveredAt,
			&message.FailedAt, &message.ErrorCount, &message.FallbackProviderCount,
		); err != nil {
			errlog.Error(err)
			rows.Close()
			return err
		}
		due = append(due, message)
	}
	if err := rows.Err(); err != nil {
		errlog.Error(err)
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		errlog.Error(err)
		return err
	}
	for _, message := range due {
		// ponytail: Postgres and Redis cannot commit atomically; a crash after XAdd can duplicate this send. Use an outbox if exactly-once delivery is required.
		if err := w.EnqueueMessage(message); err != nil {
			errlog.Error(err)
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE messages SET schedule_at = NULL, queued_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP WHERE id = $1`, message.ID); err != nil {
			errlog.Error(err)
			return err
		}
	}
	return tx.Commit()
}

func (w MessageService) ProduceMessageDirectly(messageID int64) error {
	message, err := w.GetMessage(messageID)
	if err != nil {
		errlog.Error(err)
		return err
	}
	return w.EnqueueMessage(message)
}

func (w MessageService) EnqueueMessage(message sqlc.Message) error {
	payload, err := json.Marshal(message)
	if err != nil {
		errlog.Error(err)
		return err
	}
	return w.Repo.Base.Redis.Client().XAdd(context.Background(), &goredis.XAddArgs{
		Stream: redis.MessageQueueStream,
		Values: map[string]interface{}{"payload": string(payload)},
	}).Err()
}

func (w MessageService) UpdateMessageProvider(messageID, providerID int64) error {
	return w.Repo.UpdateMessageProvider(context.Background(), messageID, providerID)
}

func (w MessageService) AddMessageError(messageID int64, message string) error {
	var value *string
	if message != "" {
		value = &message
	}
	return w.Repo.Base.DB.Queries.AddMessageErrorPostgresql(context.Background(), sqlc.AddMessageErrorPostgresqlParams{
		ID:    messageID,
		Error: value,
	})
}

func (w MessageService) AddMessageFallback(messageID int64) error {
	return w.Repo.Base.DB.Queries.AddMessageFallbackPostgresql(context.Background(), messageID)
}

func (w MessageService) MarkMessageAsSuccess(messageID int64) error {
	ctx := context.Background()
	w.invalidate(messageID)
	return w.Repo.FinishMessage(ctx, messageID, 0, nil)
}

func (w MessageService) MarkMessageAsPending(messageID int64) error {
	ctx := context.Background()
	w.invalidate(messageID)
	return w.Repo.UpdateMessageStatus(ctx, messageID, 1)
}

func (w MessageService) DeleteScheduledMessage(messageID, workspaceID int64) (bool, error) {
	deleted, err := w.Repo.DeleteScheduledMessage(context.Background(), messageID, workspaceID)
	if err != nil {
		return false, err
	}
	if deleted {
		w.invalidate(messageID)
	}
	return deleted, nil
}

func (w MessageService) MarkMessageAsError(messageID int64) error {
	ctx := context.Background()
	w.invalidate(messageID)
	return w.Repo.UpdateMessageStatus(ctx, messageID, 2)
}

func (w MessageService) MarkMessageAsFailed(messageID int64, reason string) error {
	ctx := context.Background()
	w.invalidate(messageID)
	return w.Repo.FinishMessage(ctx, messageID, 2, &reason)
}

func (w MessageService) invalidate(messageID int64) {
	key := w.MessageCache.GetStringKey("message", messageID)
	_ = w.MessageCache.Delete(key...)
}

func normalizeSchedule(scheduleAt *time.Time) *time.Time {
	if scheduleAt == nil || !scheduleAt.After(time.Now()) {
		return nil
	}
	return scheduleAt
}

func NewMessageService(repo repositories.MessageRepository, deliveryAttemptRepo repositories.DeliveryAttemptRepository, providerService ProviderService) MessageService {
	return MessageService{
		Repo:                         repo,
		DeliveryAttemptRepo:          deliveryAttemptRepo,
		MessageCache:                 redis.NewCache[sqlc.Message](repo.Base.Redis),
		MessageSummaryCache:          redis.NewCache[sqlc.MessageSummaryPostgresqlRow](repo.Base.Redis),
		MessageProvidersStatsCache:   redis.NewCache[map[string]sqlc.GetProviderStatsPostgresqlRow](repo.Base.Redis),
		MessageTimeDistributionCache: redis.NewCache[map[string][]sqlc.GetTimeDistributionPostgresqlRow](repo.Base.Redis),
		ProviderService:              providerService,
	}
}
