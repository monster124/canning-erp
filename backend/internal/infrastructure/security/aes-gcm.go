package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"

	"canning-erp/internal/domain/tenant"
)

// AESGCMEncryptor — AES-256-GCM шифрование строк.
// Ключ: 64 hex-символа (32 байта) — из cfg.EncryptionKey.
//
// Формат: base64.RawStdEncoding(nonce[12] || ciphertext+tag).
type AESGCMEncryptor struct {
	aead cipher.AEAD
}

// compile-time assertion: реализация удовлетворяет ДОМЕННОМУ порту
// (infrastructure → domain разрешено; цикла нет).
var _ tenant.PasswordEncryptor = (*AESGCMEncryptor)(nil)

func NewAESGCMEncryptor(hexKey string) (*AESGCMEncryptor, error) {
	if len(hexKey) != 64 {
		return nil, fmt.Errorf("encryption key must be 64 hex chars (32 bytes), got %d chars", len(hexKey))
	}

	key, err := hex.DecodeString(hexKey)
	if err != nil {
		return nil, fmt.Errorf("decode encryption key hex: %w", err)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("encryption key must decode to 32 bytes, got %d", len(key))
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("init aes cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("init gcm: %w", err)
	}

	return &AESGCMEncryptor{aead: aead}, nil
}

func (e *AESGCMEncryptor) Encrypt(plaintext string) (string, error) {
	nonce := make([]byte, e.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	sealed := e.aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.RawStdEncoding.EncodeToString(sealed), nil
}

func (e *AESGCMEncryptor) Decrypt(ciphertext string) (string, error) {
	data, err := base64.RawStdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", fmt.Errorf("decode base64: %w", err)
	}
	nonceSize := e.aead.NonceSize()
	if len(data) < nonceSize {
		return "", fmt.Errorf("ciphertext too short: %d bytes", len(data))
	}
	nonce, ct := data[:nonceSize], data[nonceSize:]
	plaintext, err := e.aead.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt (wrong key or corrupted data): %w", err)
	}
	return string(plaintext), nil
}