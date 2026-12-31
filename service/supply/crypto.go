package supply

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"

	"golang.org/x/crypto/hkdf"
)

const (
	supplyCipherPrefix = "v1:"
	supplyHKDFSalt     = "new-api-supply"
	supplyHKDFInfo     = "credential-v1"
)

// ErrCredentialKeyMissing 表示未配置任何可用于派生凭据加密密钥的环境变量。
var ErrCredentialKeyMissing = errors.New("未配置凭据加密密钥：请设置环境变量 SUPPLY_ENCRYPTION_KEY 或 CRYPTO_SECRET（或 SESSION_SECRET）")

// ErrCredentialCipherInvalid 表示密文格式不正确或已被篡改。
var ErrCredentialCipherInvalid = errors.New("凭据密文无效或已损坏")

// CredentialKeyConfigured 报告当前进程是否具备持久加密能力。
// 未设置 SESSION_SECRET 时 common.CryptoSecret 是随机生成的，不能用于落库加密，
// 因此这里只认环境变量。
func CredentialKeyConfigured() bool {
	_, err := deriveCredentialKey(nil)
	return err == nil
}

// EncryptCredential 用 AES-256-GCM 加密明文字符串，输出 `v1:` 前缀的密文。
func EncryptCredential(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	key, err := deriveCredentialKey(nil)
	if err != nil {
		return "", err
	}
	return encryptWithKey(key, []byte(plaintext))
}

// DecryptCredential 解密 EncryptCredential 的输出。
func DecryptCredential(ciphertext string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	if !strings.HasPrefix(ciphertext, supplyCipherPrefix) {
		return "", ErrCredentialCipherInvalid
	}
	key, err := deriveCredentialKey(nil)
	if err != nil {
		return "", err
	}
	plain, err := decryptWithKey(key, ciphertext)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func encryptWithKey(key, plaintext []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nil, nonce, plaintext, nil)
	buf := make([]byte, 0, len(nonce)+len(sealed))
	buf = append(buf, nonce...)
	buf = append(buf, sealed...)
	return supplyCipherPrefix + base64.StdEncoding.EncodeToString(buf), nil
}

func decryptWithKey(key []byte, ciphertext string) ([]byte, error) {
	if !strings.HasPrefix(ciphertext, supplyCipherPrefix) {
		return nil, ErrCredentialCipherInvalid
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ciphertext, supplyCipherPrefix))
	if err != nil {
		return nil, ErrCredentialCipherInvalid
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize()+gcm.Overhead() {
		return nil, ErrCredentialCipherInvalid
	}
	nonce := raw[:gcm.NonceSize()]
	body := raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, body, nil)
	if err != nil {
		return nil, ErrCredentialCipherInvalid
	}
	return plain, nil
}

func deriveCredentialKey(_ []byte) ([]byte, error) {
	if raw := strings.TrimSpace(os.Getenv("SUPPLY_ENCRYPTION_KEY")); raw != "" {
		key, err := parseEncryptionKeyMaterial(raw)
		if err != nil {
			return nil, errors.New("环境变量 SUPPLY_ENCRYPTION_KEY 无效：需要 32 字节的 hex 或 base64 字符串")
		}
		return key, nil
	}
	secret := ""
	switch {
	case strings.TrimSpace(os.Getenv("CRYPTO_SECRET")) != "":
		secret = os.Getenv("CRYPTO_SECRET")
	case strings.TrimSpace(os.Getenv("SESSION_SECRET")) != "":
		secret = os.Getenv("SESSION_SECRET")
	}
	if secret == "" {
		return nil, ErrCredentialKeyMissing
	}
	reader := hkdf.New(sha256.New, []byte(secret), []byte(supplyHKDFSalt), []byte(supplyHKDFInfo))
	key := make([]byte, 32)
	if _, err := io.ReadFull(reader, key); err != nil {
		return nil, err
	}
	return key, nil
}

func parseEncryptionKeyMaterial(raw string) ([]byte, error) {
	clean := strings.TrimSpace(raw)
	if len(clean) == 64 {
		if b, err := hex.DecodeString(clean); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	if b, err := base64.StdEncoding.DecodeString(clean); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(clean); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.URLEncoding.DecodeString(clean); err == nil && len(b) == 32 {
		return b, nil
	}
	if len(clean) == 32 {
		return []byte(clean), nil
	}
	return nil, errors.New("invalid key length")
}

// TokenHint 返回令牌末 4 位（不足 4 位则全部掩码），用于列表展示。
func TokenHint(token string) string {
	token = strings.TrimSpace(token)
	if token == "" {
		return ""
	}
	if len(token) <= 4 {
		return "****"
	}
	return token[len(token)-4:]
}
