package repositories

import (
	"avan/internal/db/sqlc"
	errlog "avan/internal/errorlog"
	"context"
	"database/sql"
	"time"
)

type DeliveryAttemptRepository struct {
	Base Repository
}

func (w DeliveryAttemptRepository) Start(ctx context.Context, messageID, providerID int64, attemptNumber int64, retry, fallback bool) (int64, error) {
	return w.Base.DB.Queries.CreateDeliveryAttemptPostgresql(ctx, sqlc.CreateDeliveryAttemptPostgresqlParams{
		MessageID:     messageID,
		ProviderID:    providerID,
		AttemptNumber: attemptNumber,
		IsRetry:       retry,
		IsFallback:    fallback,
	})
}

func (w DeliveryAttemptRepository) Finish(ctx context.Context, attemptID int64, outcome string, code, message, response *string) error {
	return w.Base.DB.Queries.FinishDeliveryAttemptPostgresql(ctx, sqlc.FinishDeliveryAttemptPostgresqlParams{
		ID:               attemptID,
		Outcome:          outcome,
		ErrorCode:        code,
		ErrorMessage:     nullString(message),
		ProviderResponse: nullString(response),
	})
}

func (w DeliveryAttemptRepository) List(ctx context.Context, messageID int64) ([]sqlc.ListDeliveryAttemptsPostgresqlRow, error) {
	return w.Base.DB.Queries.ListDeliveryAttemptsPostgresql(ctx, messageID)
}

func (w DeliveryAttemptRepository) ProviderHealth(ctx context.Context, since time.Time) (map[int64]sqlc.ProviderHealthPostgresqlRow, error) {
	rows, err := w.Base.DB.Queries.ProviderHealthPostgresql(ctx, since)
	if err != nil {
		errlog.Error(err)
		return nil, err
	}
	result := make(map[int64]sqlc.ProviderHealthPostgresqlRow, len(rows))
	for _, row := range rows {
		result[row.ProviderID] = row
	}
	return result, nil
}

func NewDeliveryAttemptRepository(base Repository) DeliveryAttemptRepository {
	return DeliveryAttemptRepository{Base: base}
}

func nullString(value *string) sql.NullString {
	if value == nil || *value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: *value, Valid: true}
}
