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

type LiveDeliveryAttempt struct {
	ID           int64      `json:"id"`
	MessageID    int64      `json:"message_id"`
	ProviderID   int64      `json:"provider_id"`
	ProviderName string     `json:"provider_name"`
	ConsumerID   string     `json:"consumer_id"`
	Outcome      string     `json:"outcome"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	IsRetry      bool       `json:"is_retry"`
	IsFallback   bool       `json:"is_fallback"`
}

func (w DeliveryAttemptRepository) Start(ctx context.Context, messageID, providerID int64, attemptNumber int64, retry, fallback bool, consumerID string) (int64, error) {
	return w.Base.DB.Queries.CreateDeliveryAttemptPostgresql(ctx, sqlc.CreateDeliveryAttemptPostgresqlParams{
		MessageID:     messageID,
		ProviderID:    providerID,
		AttemptNumber: attemptNumber,
		IsRetry:       retry,
		IsFallback:    fallback,
		ConsumerID:    consumerID,
	})
}

func (w DeliveryAttemptRepository) Recent(ctx context.Context, workspaceID int64) ([]LiveDeliveryAttempt, error) {
	rows, err := w.Base.DB.DB.QueryContext(ctx, `
		SELECT a.id, a.message_id, a.provider_id, p.name, a.consumer_id, a.outcome,
		       a.started_at, a.finished_at, a.is_retry, a.is_fallback
		FROM delivery_attempts a
		JOIN providers p ON p.id = a.provider_id
		WHERE p.workspace_id = $1
		  AND (a.started_at >= CURRENT_TIMESTAMP - INTERVAL '5 minutes' OR a.outcome = 'started')
		ORDER BY a.started_at DESC, a.id DESC
		LIMIT 100`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []LiveDeliveryAttempt
	for rows.Next() {
		var event LiveDeliveryAttempt
		if err := rows.Scan(&event.ID, &event.MessageID, &event.ProviderID, &event.ProviderName,
			&event.ConsumerID, &event.Outcome, &event.StartedAt, &event.FinishedAt, &event.IsRetry, &event.IsFallback); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return events, nil
}

type ProviderAttemptStats struct {
	ProviderID         int64 `json:"provider_id"`
	Total5m            int64 `json:"total_5m"`
	Success5m          int64 `json:"success_5m"`
	Error5m            int64 `json:"error_5m"`
	FallbackMessages5m int64 `json:"fallback_messages_5m"`
	Active             int64 `json:"active"`
	Total1h            int64 `json:"total_1h"`
	Success1h          int64 `json:"success_1h"`
	Error1h            int64 `json:"error_1h"`
}

type ProviderFailureEvent struct {
	MessageID int64
	At        time.Time
}

func (w DeliveryAttemptRepository) RecentProviderFailures(ctx context.Context, groupID int64, since time.Time) (map[int64][]ProviderFailureEvent, error) {
	rows, err := w.Base.DB.DB.QueryContext(ctx, `
		SELECT a.provider_id, a.message_id, MAX(a.finished_at)
		FROM delivery_attempts a
		JOIN load_balancing_group_members m ON m.provider_id = a.provider_id
		WHERE m.group_id = $1 AND a.outcome = 'error' AND a.finished_at >= $2
		GROUP BY a.provider_id, a.message_id`, groupID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	failures := make(map[int64][]ProviderFailureEvent)
	for rows.Next() {
		var providerID int64
		var failure ProviderFailureEvent
		if err := rows.Scan(&providerID, &failure.MessageID, &failure.At); err != nil {
			return nil, err
		}
		failures[providerID] = append(failures[providerID], failure)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return failures, nil
}

func (w DeliveryAttemptRepository) WorkspaceStats(ctx context.Context, workspaceID int64) ([]ProviderAttemptStats, error) {
	rows, err := w.Base.DB.DB.QueryContext(ctx, `
		SELECT a.provider_id,
		       COUNT(*) FILTER (WHERE a.started_at >= CURRENT_TIMESTAMP - INTERVAL '5 minutes'),
		       COUNT(*) FILTER (WHERE a.outcome = 'success' AND a.started_at >= CURRENT_TIMESTAMP - INTERVAL '5 minutes'),
		       COUNT(*) FILTER (WHERE a.outcome = 'error' AND a.started_at >= CURRENT_TIMESTAMP - INTERVAL '5 minutes'),
		       COUNT(DISTINCT a.message_id) FILTER (WHERE a.is_fallback AND a.started_at >= CURRENT_TIMESTAMP - INTERVAL '5 minutes'),
		       COUNT(*) FILTER (WHERE a.finished_at IS NULL),
		       COUNT(*) FILTER (WHERE a.started_at >= CURRENT_TIMESTAMP - INTERVAL '1 hour'),
		       COUNT(*) FILTER (WHERE a.outcome = 'success' AND a.started_at >= CURRENT_TIMESTAMP - INTERVAL '1 hour'),
		       COUNT(*) FILTER (WHERE a.outcome = 'error' AND a.started_at >= CURRENT_TIMESTAMP - INTERVAL '1 hour')
		FROM delivery_attempts a
		JOIN providers p ON p.id = a.provider_id
		WHERE p.workspace_id = $1
		GROUP BY a.provider_id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var stats []ProviderAttemptStats
	for rows.Next() {
		var stat ProviderAttemptStats
		if err := rows.Scan(&stat.ProviderID, &stat.Total5m, &stat.Success5m, &stat.Error5m, &stat.FallbackMessages5m,
			&stat.Active, &stat.Total1h, &stat.Success1h, &stat.Error1h); err != nil {
			return nil, err
		}
		stats = append(stats, stat)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return stats, nil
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
