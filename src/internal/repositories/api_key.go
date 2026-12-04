package repositories

import (
	"avan/internal/db/sqlc"
	errlog "avan/internal/errorlog"
	"context"
	"time"
)

type ApiKeyRepository struct {
	Base Repository
}

func (w ApiKeyRepository) FindAllApiKeys(ctx context.Context, providerID int64) ([]sqlc.ApiKey, error) {
	return w.Base.DB.Queries.GetApiKeysPostgresql(ctx, providerID)
}

func (w ApiKeyRepository) FindApiKey(ctx context.Context, id, providerID int64) (sqlc.ApiKey, error) {
	return w.Base.DB.Queries.GetApiKeyPostgresql(ctx, sqlc.GetApiKeyPostgresqlParams{
		ID:         id,
		ProviderID: providerID,
	})
}

func (w ApiKeyRepository) CreateApiKey(ctx context.Context, providerID, ownerID int64, name, keyHash, keyPrefix, keyLast4 string, expireAt *time.Time) (bool, error) {
	if err := w.Base.DB.Queries.CreateAPIKeyPostgresql(ctx, sqlc.CreateAPIKeyPostgresqlParams{
		ProviderID: providerID,
		OwnerID:    ownerID,
		Name:       name,
		KeyHash:    keyHash,
		KeyPrefix:  keyPrefix,
		KeyLast4:   keyLast4,
		ExpireAt:   expireAt,
	}); err != nil {
		errlog.Error(err)
		return false, err
	}
	return true, nil
}

func (w ApiKeyRepository) FindApiKeyByHash(ctx context.Context, hash string) (sqlc.ApiKey, error) {
	return w.Base.DB.Queries.FindAPIKeyPostgresql(ctx, hash)
}

func (w ApiKeyRepository) DeleteApiKey(ctx context.Context, id, providerID int64) error {
	return w.Base.DB.Queries.DeleteAPIKeyPostgresql(ctx, sqlc.DeleteAPIKeyPostgresqlParams{
		ID:         id,
		ProviderID: providerID,
	})
}

func NewApiKeyRepository(base Repository) ApiKeyRepository {
	return ApiKeyRepository{Base: base}
}
