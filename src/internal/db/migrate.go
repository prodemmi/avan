package db

import (
	errlog "avan/internal/errorlog"
	"avan/internal/security"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"github.com/pressly/goose/v3"
	"go.uber.org/zap"
	"os"
	"path/filepath"
	"strings"
)

func postgresMigrationsPath() string {
	path, _ := os.Getwd()
	return filepath.Join(path, "internal", "db", "migrations", "postgresql")
}

func MigratePostgres(logger zap.Logger, db *sql.DB) {
	if err := goose.SetDialect("postgres"); err != nil {
		errlog.Error(err)
		logger.Fatal("failed to set migration dialect", zap.Error(err))
	}

	path := postgresMigrationsPath()
	version, err := goose.GetDBVersion(db)
	if err != nil {
		errlog.Error(err)
		logger.Fatal("failed to read migration version", zap.Error(err))
		return
	}
	if version < 8 {
		if err := goose.UpTo(db, path, 8); err != nil {
			errlog.Error(err)
			logger.Fatal("failed to apply schema migration 008", zap.Error(err))
			return
		}
		version = 8
	}
	if version < 9 {
		if err := backfillLegacyAPIKeys(db); err != nil {
			errlog.Error(err)
			logger.Fatal("failed to hash legacy API keys", zap.Error(err))
			return
		}
		if err := encryptLegacyProviderSecrets(db); err != nil {
			errlog.Error(err)
			logger.Fatal("failed to encrypt provider credentials", zap.Error(err))
			return
		}
		if err := goose.UpTo(db, path, 9); err != nil {
			errlog.Error(err)
			logger.Fatal("failed to apply schema migration 009", zap.Error(err))
			return
		}
	}
	if err := goose.Up(db, path); err != nil {
		errlog.Error(err)
		logger.Fatal("failed to migrate", zap.Error(err))
		return
	}
	if err := encryptLegacyProviderSecrets(db); err != nil {
		errlog.Error(err)
		logger.Fatal("failed to encrypt provider credentials", zap.Error(err))
	}
}

func backfillLegacyAPIKeys(db *sql.DB) error {
	rows, err := db.Query(`SELECT id, api_key FROM api_keys WHERE key_hash IS NULL OR key_prefix IS NULL OR key_last4 IS NULL`)
	if err != nil {
		errlog.Error(err)
		return err
	}
	type legacyKey struct {
		id    int64
		token string
	}
	var keys []legacyKey
	for rows.Next() {
		var item legacyKey
		if err := rows.Scan(&item.id, &item.token); err != nil {
			errlog.Error(err)
			rows.Close()
			return err
		}
		keys = append(keys, item)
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
	if len(keys) == 0 {
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		errlog.Error(err)
		return err
	}
	defer tx.Rollback()
	for _, item := range keys {
		if item.token == "" {
			return errors.New("legacy API key has an empty token")
		}
		hash := sha256.Sum256([]byte(item.token))
		prefix := item.token
		if len(prefix) > 24 {
			prefix = prefix[:24]
		}
		last4 := item.token
		if len(last4) > 4 {
			last4 = last4[len(last4)-4:]
		}
		if _, err := tx.Exec(`UPDATE api_keys SET key_hash = $1, key_prefix = $2, key_last4 = $3 WHERE id = $4`, hex.EncodeToString(hash[:]), prefix, last4, item.id); err != nil {
			errlog.Error(err)
			return err
		}
	}
	return tx.Commit()
}

func encryptLegacyProviderSecrets(db *sql.DB) error {
	keyring, keyringErr := security.ProviderKeyringFromEnvironment()
	if errors.Is(keyringErr, security.ErrEncryptionKeyNotConfigured) {
		var count int64
		for _, field := range providerSecretColumns {
			query := "SELECT COUNT(*) FROM " + field.table + " WHERE " + field.column + " IS NOT NULL AND " + field.column + " <> '' AND " + field.column + " NOT LIKE 'enc:v%'"
			var columnCount int64
			if err := db.QueryRow(query).Scan(&columnCount); err != nil {
				errlog.Error(err)
				return err
			}
			count += columnCount
		}
		if count == 0 {
			return nil
		}
		return security.ErrEncryptionKeyNotConfigured
	}
	if keyringErr != nil {
		return keyringErr
	}

	tx, err := db.Begin()
	if err != nil {
		errlog.Error(err)
		return err
	}
	defer tx.Rollback()
	for _, field := range providerSecretColumns {
		query := "SELECT id, " + field.column + " FROM " + field.table + " WHERE " + field.column + " IS NOT NULL AND " + field.column + " <> '' AND " + field.column + " NOT LIKE 'enc:v%'"
		rows, err := tx.Query(query)
		if err != nil {
			errlog.Error(err)
			return err
		}
		type secretRow struct {
			id    int64
			value string
		}
		var values []secretRow
		for rows.Next() {
			var item secretRow
			if err := rows.Scan(&item.id, &item.value); err != nil {
				errlog.Error(err)
				rows.Close()
				return err
			}
			values = append(values, item)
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
		for _, item := range values {
			ciphertext, err := keyring.Encrypt(item.value)
			if err != nil {
				errlog.Error(err)
				return err
			}
			update := "UPDATE " + field.table + " SET " + field.column + " = $1 WHERE id = $2"
			if _, err := tx.Exec(update, ciphertext, item.id); err != nil {
				errlog.Error(err)
				return err
			}
		}
	}
	return tx.Commit()
}

type providerSecretColumn struct {
	table  string
	column string
}

var providerSecretColumns = []providerSecretColumn{
	{table: "sms_configs", column: "url"},
	{table: "sms_configs", column: "auth_token_value"},
	{table: "sms_configs", column: "auth_username"},
	{table: "sms_configs", column: "account_sid"},
	{table: "email_configs", column: "username"},
	{table: "email_configs", column: "password"},
	{table: "telegram_configs", column: "bot_token"},
	{table: "slack_configs", column: "webhook_url"},
	{table: "webhook_configs", column: "url"},
}

func encryptSecretColumn(value *string) (*string, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return value, nil
	}
	ciphertext, err := security.EncryptProviderSecret(*value)
	if err != nil {
		errlog.Error(err)
		return nil, err
	}
	return &ciphertext, nil
}

func decryptSecretColumn(value *string) error {
	if value == nil || *value == "" {
		return nil
	}
	plaintext, err := security.DecryptProviderSecret(*value)
	if err != nil {
		errlog.Error(err)
		return err
	}
	*value = plaintext
	return nil
}
