package repositories

import (
	"avan/internal/db/sqlc"
	"avan/internal/dto"
	"context"
	"database/sql"
	"errors"
	"time"

	errlog "avan/internal/errorlog"
)

type MessageRepository struct {
	Base Repository
}

func nullableMessageContent(value *string) sql.NullString {
	if value == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *value, Valid: true}
}

func nullableMessageStatus(value *int16) *int64 {
	if value == nil {
		return nil
	}
	status := int64(*value)
	return &status
}

func nullableProviderID(value *int64) sql.NullInt64 {
	if value == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *value, Valid: true}
}

func listParams(f dto.MessageListFilters) sqlc.ListMessagesPostgresqlParams {
	bucket := f.Bucket
	if bucket <= 0 {
		bucket = 25
	}
	return sqlc.ListMessagesPostgresqlParams{
		WorkspaceID:  f.WorkspaceID,
		Recipient:    f.Recipient,
		Content:      nullableMessageContent(f.Content),
		Status:       nullableMessageStatus(f.Status),
		ProviderID:   nullableProviderID(f.ProviderID),
		HasErrors:    f.HasErrors,
		UsedFallback: f.UsedFallback,
		FromTime:     f.From,
		ToTime:       f.To,
		Limit:        int32(bucket),
		Offset:       int32(f.Page * bucket),
	}
}

func countParams(f dto.MessageListFilters) sqlc.MessageCountPostgresqlParams {
	return sqlc.MessageCountPostgresqlParams{
		WorkspaceID:  f.WorkspaceID,
		Recipient:    f.Recipient,
		Content:      nullableMessageContent(f.Content),
		Status:       nullableMessageStatus(f.Status),
		ProviderID:   nullableProviderID(f.ProviderID),
		HasErrors:    f.HasErrors,
		UsedFallback: f.UsedFallback,
		FromTime:     f.From,
		ToTime:       f.To,
	}
}

func (w MessageRepository) ListMessages(ctx context.Context, filters dto.MessageListFilters) ([]sqlc.Message, error) {
	messages, err := w.Base.DB.Queries.ListMessagesPostgresql(ctx, listParams(filters))
	if err != nil {
		errlog.Error(err)
	}
	return messages, err
}

func (w MessageRepository) MessageCount(ctx context.Context, filters dto.MessageListFilters) (int64, error) {
	count, err := w.Base.DB.Queries.MessageCountPostgresql(ctx, countParams(filters))
	if err != nil {
		errlog.Error(err)
	}
	return count, err
}

func (w MessageRepository) CreateIdempotentMessage(ctx context.Context, params sqlc.CreateIdempotentMessagePostgresqlParams) (sqlc.Message, bool, error) {
	message, err := w.Base.DB.Queries.CreateIdempotentMessagePostgresql(ctx, params)
	if err == nil {
		return message, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return sqlc.Message{}, false, err
	}
	message, err = w.Base.DB.Queries.GetMessageByIdempotencyKeyPostgresql(ctx, sqlc.GetMessageByIdempotencyKeyPostgresqlParams{
		WorkspaceID:    params.WorkspaceID,
		IdempotencyKey: params.IdempotencyKey,
	})
	return message, false, err
}

func (w MessageRepository) FinishMessage(ctx context.Context, messageID int64, status int32, reason *string) error {
	return w.Base.DB.Queries.FinishMessagePostgresql(ctx, sqlc.FinishMessagePostgresqlParams{
		ID:     messageID,
		Status: int64(status),
		Error:  reason,
	})
}

func (w MessageRepository) UpdateMessageProvider(ctx context.Context, messageID, providerID int64) error {
	return w.Base.DB.Queries.UpdateMessageProviderPostgresql(ctx, sqlc.UpdateMessageProviderPostgresqlParams{
		ID:         messageID,
		ProviderID: providerID,
	})
}

func (w MessageRepository) UpdateMessageStatus(ctx context.Context, messageID int64, status int32) error {
	return w.Base.DB.Queries.UpdateMessageStatusPostgresql(ctx, sqlc.UpdateMessageStatusPostgresqlParams{
		ID:     messageID,
		Status: int64(status),
	})
}

func (w MessageRepository) DeleteScheduledMessage(ctx context.Context, messageID, workspaceID int64) (bool, error) {
	result, err := w.Base.DB.DB.ExecContext(ctx, `
		DELETE FROM messages
		WHERE id = $1 AND workspace_id = $2 AND status = 1
		  AND schedule_at IS NOT NULL AND schedule_at > CURRENT_TIMESTAMP`,
		messageID, workspaceID,
	)
	if err != nil {
		errlog.Error(err)
		return false, err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		errlog.Error(err)
		return false, err
	}
	return rowsAffected > 0, nil
}

func (w MessageRepository) UpdateMessageSentAt(ctx context.Context, messageID int64, sentAt *time.Time) error {
	return w.Base.DB.Queries.UpdateMessageSentAtPostgresql(ctx, sqlc.UpdateMessageSentAtPostgresqlParams{
		ID:     messageID,
		SentAt: sentAt,
	})
}

func (w MessageRepository) GetMessageSummary(ctx context.Context, workspaceID int64) (sqlc.MessageSummaryPostgresqlRow, error) {
	return w.Base.DB.Queries.MessageSummaryPostgresql(ctx, workspaceID)
}

func (w MessageRepository) GetProviderStats(ctx context.Context, workspaceID, providerID int64) (sqlc.GetProviderStatsPostgresqlRow, error) {
	return w.Base.DB.Queries.GetProviderStatsPostgresql(ctx, sqlc.GetProviderStatsPostgresqlParams{
		WorkspaceID: workspaceID,
		ProviderID:  providerID,
	})
}

func (w MessageRepository) GetMessage(ctx context.Context, messageID int64) (sqlc.Message, error) {
	return w.Base.DB.Queries.GetMessagePostgresql(ctx, messageID)
}

func (w MessageRepository) GetMessageDetail(ctx context.Context, messageID, workspaceID int64) (sqlc.GetMessageDetailPostgresqlRow, error) {
	return w.Base.DB.Queries.GetMessageDetailPostgresql(ctx, sqlc.GetMessageDetailPostgresqlParams{
		ID:          messageID,
		WorkspaceID: workspaceID,
	})
}

func (w MessageRepository) GetTimeDistribution(ctx context.Context, workspaceID, providerID int64, startDate, endDate *time.Time) ([]sqlc.GetTimeDistributionPostgresqlRow, error) {
	return w.Base.DB.Queries.GetTimeDistributionPostgresql(ctx, sqlc.GetTimeDistributionPostgresqlParams{
		WorkspaceID: workspaceID,
		ProviderID:  providerID,
		StartDate:   startDate,
		EndDate:     endDate,
	})
}

func NewMessageRepository(base Repository) MessageRepository {
	return MessageRepository{Base: base}
}
