package security

import (
	errlog "avan/internal/errorlog"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

var ErrEncryptionKeyNotConfigured = errors.New("provider encryption keys are not configured")

type ProviderKeyring struct {
	CurrentVersion int
	Keys           map[int][]byte
}

func ProviderKeyringFromEnvironment() (ProviderKeyring, error) {
	encodedKeys := strings.TrimSpace(os.Getenv("PROVIDER_ENCRYPTION_KEYS"))
	if encodedKeys == "" {
		if single := strings.TrimSpace(os.Getenv("PROVIDER_ENCRYPTION_KEY")); single != "" {
			encodedKeys = "1:" + single
		} else {
			return ProviderKeyring{}, ErrEncryptionKeyNotConfigured
		}
	}

	keys := make(map[int][]byte)
	for _, entry := range strings.Split(encodedKeys, ",") {
		versionText, encodedKey, ok := strings.Cut(strings.TrimSpace(entry), ":")
		if !ok {
			return ProviderKeyring{}, errors.New("provider encryption key entries must use version:base64 format")
		}
		version, err := strconv.Atoi(versionText)
		if err != nil || version < 1 {
			errlog.Error(err)
			return ProviderKeyring{}, errors.New("provider encryption key version must be a positive integer")
		}
		key, err := base64.StdEncoding.DecodeString(encodedKey)
		if err != nil || len(key) != 32 {
			errlog.Error(err)
			return ProviderKeyring{}, fmt.Errorf("provider encryption key version %d must decode to exactly 32 bytes", version)
		}
		keys[version] = key
	}

	currentVersion := 0
	if value := strings.TrimSpace(os.Getenv("PROVIDER_ENCRYPTION_CURRENT_VERSION")); value != "" {
		version, err := strconv.Atoi(value)
		if err != nil || version < 1 {
			errlog.Error(err)
			return ProviderKeyring{}, errors.New("provider encryption current version must be a positive integer")
		}
		currentVersion = version
	} else {
		for version := range keys {
			if version > currentVersion {
				currentVersion = version
			}
		}
	}
	if _, ok := keys[currentVersion]; !ok {
		return ProviderKeyring{}, errors.New("current provider encryption key version is missing from the keyring")
	}
	return ProviderKeyring{CurrentVersion: currentVersion, Keys: keys}, nil
}

func (k ProviderKeyring) Encrypt(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	key, ok := k.Keys[k.CurrentVersion]
	if !ok || len(key) != 32 {
		return "", ErrEncryptionKeyNotConfigured
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		errlog.Error(err)
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		errlog.Error(err)
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		errlog.Error(err)
		return "", err
	}
	ciphertext := aead.Seal(nonce, nonce, []byte(value), nil)
	return fmt.Sprintf("enc:v%d:%s", k.CurrentVersion, base64.RawStdEncoding.EncodeToString(ciphertext)), nil
}

func (k ProviderKeyring) Decrypt(value string) (string, error) {
	if !strings.HasPrefix(value, "enc:v") {
		return value, nil
	}
	versionEnd := strings.IndexByte(value[5:], ':')
	if versionEnd < 0 {
		return "", errors.New("invalid encrypted provider value")
	}
	versionEnd += 5
	version, err := strconv.Atoi(value[5:versionEnd])
	if err != nil || version < 1 {
		errlog.Error(err)
		return "", errors.New("invalid encrypted provider value version")
	}
	key, ok := k.Keys[version]
	if !ok || len(key) != 32 {
		return "", fmt.Errorf("provider encryption key version %d is unavailable", version)
	}
	encoded := value[versionEnd+1:]
	data, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil {
		errlog.Error(err)
		return "", errors.New("invalid encrypted provider value")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		errlog.Error(err)
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		errlog.Error(err)
		return "", err
	}
	if len(data) < aead.NonceSize() {
		return "", errors.New("invalid encrypted provider value")
	}
	nonce, ciphertext := data[:aead.NonceSize()], data[aead.NonceSize():]
	plaintext, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		errlog.Error(err)
		return "", errors.New("could not decrypt provider value")
	}
	return string(plaintext), nil
}

func EncryptProviderSecret(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	keyring, err := ProviderKeyringFromEnvironment()
	if err != nil {
		errlog.Error(err)
		return "", err
	}
	return keyring.Encrypt(value)
}

func DecryptProviderSecret(value string) (string, error) {
	if !strings.HasPrefix(value, "enc:v") {
		return value, nil
	}
	keyring, err := ProviderKeyringFromEnvironment()
	if err != nil {
		errlog.Error(err)
		return "", err
	}
	return keyring.Decrypt(value)
}
