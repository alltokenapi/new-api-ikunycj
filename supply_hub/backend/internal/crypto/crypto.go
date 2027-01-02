package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"strings"
)

const prefix = "v1:"

var ErrKeyMissing = errors.New("未配置加密密钥 SUPPLY_ENCRYPTION_KEY，拒绝保存或读取凭证")
var ErrCipherInvalid = errors.New("凭证密文无效")

// Cipher 提供 AES-256-GCM 凭证加解密。key 为 nil 时表示未配置。
type Cipher struct {
	key []byte
}

func New(key []byte) *Cipher {
	if len(key) != 32 {
		return &Cipher{}
	}
	return &Cipher{key: key}
}

func (c *Cipher) Ready() bool { return c != nil && len(c.key) == 32 }

// Encrypt 返回 "v1:" + base64(nonce|ciphertext)。
func (c *Cipher) Encrypt(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	if !c.Ready() {
		return "", ErrKeyMissing
	}
	block, err := aes.NewCipher(c.key)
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
	sealed := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return prefix + base64.StdEncoding.EncodeToString(sealed), nil
}

func (c *Cipher) Decrypt(cipherText string) (string, error) {
	if cipherText == "" {
		return "", nil
	}
	if !strings.HasPrefix(cipherText, prefix) {
		return "", ErrCipherInvalid
	}
	if !c.Ready() {
		return "", ErrKeyMissing
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(cipherText, prefix))
	if err != nil {
		return "", ErrCipherInvalid
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", ErrCipherInvalid
	}
	nonce, data := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, data, nil)
	if err != nil {
		return "", ErrCipherInvalid
	}
	return string(plain), nil
}

// Hint 返回凭证尾 4 位（不暴露明文）。
func Hint(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if len(s) <= 4 {
		return "****"
	}
	return s[len(s)-4:]
}
