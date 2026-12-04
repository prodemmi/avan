package services

import (
	"avan/internal/db/sqlc"
	errlog "avan/internal/errorlog"
	"avan/internal/repositories"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"
)

type ApiKeyService struct {
	ApiKeyRepository repositories.ApiKeyRepository
}

func (a ApiKeyService) CreateToken() (string, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		errlog.Error(err)
		return "", err
	}
	return "avan_" + base64.RawURLEncoding.EncodeToString(secret), nil
}

func (a ApiKeyService) GetApiKeys(providerID int64) ([]sqlc.ApiKey, error) {
	ctx := context.Background()
	return a.ApiKeyRepository.FindAllApiKeys(ctx, providerID)
}

func (a ApiKeyService) CreateApiKey(providerID, ownerID int64, name, token string, expireAt *time.Time) (bool, error) {
	ctx := context.Background()
	hash, prefix, last4 := apiKeyFingerprint(token)
	return a.ApiKeyRepository.CreateApiKey(ctx, providerID, ownerID, name, hash, prefix, last4, expireAt)
}

func (a ApiKeyService) GetApiKey(id, providerID int64) (sqlc.ApiKey, error) {
	ctx := context.Background()
	return a.ApiKeyRepository.FindApiKey(ctx, id, providerID)
}

func (a ApiKeyService) FindApiKeyByToken(token string) (sqlc.ApiKey, error) {
	ctx := context.Background()
	hash, _, _ := apiKeyFingerprint(token)
	return a.ApiKeyRepository.FindApiKeyByHash(ctx, hash)
}

func (a ApiKeyService) DeleteApiKey(id, providerID int64) error {
	ctx := context.Background()
	return a.ApiKeyRepository.DeleteApiKey(ctx, id, providerID)
}

func apiKeyFingerprint(token string) (hash, prefix, last4 string) {
	digest := sha256.Sum256([]byte(token))
	hash = hex.EncodeToString(digest[:])
	prefix = token
	if len(prefix) > 24 {
		prefix = prefix[:24]
	}
	last4 = token
	if len(last4) > 4 {
		last4 = last4[len(last4)-4:]
	}
	return hash, prefix, last4
}

func (a ApiKeyService) ValidateApiKey(apiKey string) (sqlc.ApiKey, error) {
	entity, err := a.FindApiKeyByToken(apiKey)
	if err != nil {
		errlog.Error(err)
		return sqlc.ApiKey{}, err
	}
	if apiKeyIsExpired(entity.ExpireAt, time.Now()) {
		return sqlc.ApiKey{}, errors.New("API key has expired")
	}
	return entity, nil
}

func apiKeyIsExpired(expireAt *time.Time, now time.Time) bool {
	return expireAt != nil && !expireAt.After(now)
}

func NewApiKeyService(apiKeyRepository repositories.ApiKeyRepository) ApiKeyService {
	return ApiKeyService{ApiKeyRepository: apiKeyRepository}
}
