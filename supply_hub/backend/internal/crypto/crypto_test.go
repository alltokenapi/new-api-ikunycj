package crypto

import (
	"bytes"
	"strings"
	"testing"
)

func TestCipherRoundTripAndMissingKey(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	c := New(key)
	if !c.Ready() {
		t.Fatalf("cipher should be ready")
	}
	enc, err := c.Encrypt("sk-secret-abcdef")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if !strings.HasPrefix(enc, "v1:") || strings.Contains(enc, "sk-secret") {
		t.Fatalf("bad ciphertext format: %q", enc)
	}
	enc2, _ := c.Encrypt("sk-secret-abcdef")
	if enc == enc2 {
		t.Fatalf("nonce must randomize ciphertext")
	}
	plain, err := c.Decrypt(enc)
	if err != nil || plain != "sk-secret-abcdef" {
		t.Fatalf("decrypt: %q %v", plain, err)
	}
	if _, err := c.Decrypt("v1:garbage"); err == nil {
		t.Fatalf("expected error on tampered ciphertext")
	}
	if other := New(bytes.Repeat([]byte{8}, 32)); func() bool { _, e := other.Decrypt(enc); return e == nil }() {
		t.Fatalf("wrong key must fail decrypt")
	}

	none := New(nil)
	if none.Ready() {
		t.Fatalf("ready without key")
	}
	if _, err := none.Encrypt("x"); err != ErrKeyMissing {
		t.Fatalf("expected ErrKeyMissing, got %v", err)
	}
	if _, err := none.Decrypt(enc); err != ErrKeyMissing {
		t.Fatalf("expected ErrKeyMissing on decrypt, got %v", err)
	}
}

func TestHint(t *testing.T) {
	if got := Hint("sk-1234567890abcd"); got != "abcd" {
		t.Fatalf("hint=%q", got)
	}
	// 短凭证不暴露任何字符
	if got := Hint("ab"); got != "****" {
		t.Fatalf("short hint=%q", got)
	}
	if got := Hint("abcd"); got != "****" {
		t.Fatalf("4-char hint=%q", got)
	}
	if got := Hint("  "); got != "" {
		t.Fatalf("empty hint=%q", got)
	}
}
