package supply

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCredentialEncryptRoundTrip(t *testing.T) {
	t.Setenv("SUPPLY_ENCRYPTION_KEY", strings.Repeat("ab", 32))
	plain := "sk-test-token-123456"
	enc, err := EncryptCredential(plain)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(enc, "v1:"))
	assert.NotContains(t, enc, plain)
	dec, err := DecryptCredential(enc)
	require.NoError(t, err)
	assert.Equal(t, plain, dec)
}

func TestCredentialRandomNonce(t *testing.T) {
	t.Setenv("SUPPLY_ENCRYPTION_KEY", strings.Repeat("cd", 32))
	a, err := EncryptCredential("same")
	require.NoError(t, err)
	b, err := EncryptCredential("same")
	require.NoError(t, err)
	assert.NotEqual(t, a, b)
}

func TestCredentialTamperFails(t *testing.T) {
	t.Setenv("SUPPLY_ENCRYPTION_KEY", strings.Repeat("ef", 32))
	enc, err := EncryptCredential("secret")
	require.NoError(t, err)
	tampered := enc[:len(enc)-2] + "AA"
	if tampered == enc {
		tampered = enc[:len(enc)-2] + "BB"
	}
	_, err = DecryptCredential(tampered)
	assert.ErrorIs(t, err, ErrCredentialCipherInvalid)
}

func TestCredentialKeyMissing(t *testing.T) {
	t.Setenv("SUPPLY_ENCRYPTION_KEY", "")
	t.Setenv("CRYPTO_SECRET", "")
	t.Setenv("SESSION_SECRET", "")
	assert.False(t, CredentialKeyConfigured())
	_, err := EncryptCredential("x")
	assert.ErrorIs(t, err, ErrCredentialKeyMissing)
}

func TestCredentialKeyPriorityAndDerivation(t *testing.T) {
	t.Setenv("SUPPLY_ENCRYPTION_KEY", "")
	t.Setenv("CRYPTO_SECRET", "crypto-secret-value")
	t.Setenv("SESSION_SECRET", "session-secret-value")
	enc, err := EncryptCredential("hello")
	require.NoError(t, err)

	// 同 SESSION_SECRET 但去掉 CRYPTO_SECRET：应由 SESSION_SECRET 派生，无法解密
	t.Setenv("CRYPTO_SECRET", "")
	_, err = DecryptCredential(enc)
	assert.ErrorIs(t, err, ErrCredentialCipherInvalid)

	// 还原 CRYPTO_SECRET 后恢复可解密
	t.Setenv("CRYPTO_SECRET", "crypto-secret-value")
	dec, err := DecryptCredential(enc)
	require.NoError(t, err)
	assert.Equal(t, "hello", dec)

	// base64 32 字节 SUPPLY_ENCRYPTION_KEY 优先
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	t.Setenv("SUPPLY_ENCRYPTION_KEY", strings.TrimRight(base64Std(key), "="))
	c2, err := EncryptCredential("p")
	require.NoError(t, err)
	_, err = DecryptCredential(enc)
	assert.ErrorIs(t, err, ErrCredentialCipherInvalid)
	dec2, err := DecryptCredential(c2)
	require.NoError(t, err)
	assert.Equal(t, "p", dec2)
}

func TestTokenHint(t *testing.T) {
	assert.Equal(t, "3456", TokenHint("sk-123456"))
	assert.Equal(t, "****", TokenHint("abc"))
	assert.Equal(t, "", TokenHint(""))
}
