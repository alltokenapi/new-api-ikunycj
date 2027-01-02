package config

import (
	"os"
	"strconv"
	"strings"
)

// Config 为后端运行配置，全部来自环境变量。
type Config struct {
	Port                 int
	DBDSN                string
	EncryptionKey        []byte // nil 表示未配置，拒绝保存凭证
	SessionSecret        string
	UsagePullIntervalSec int
	PushRetryMax         int
	PushRetryBaseSec     int
	HTTPClientTimeoutSec int
	WebDist              string // 可选：前端构建产物目录，非空时由后端托管
}

func Load() *Config {
	cfg := &Config{
		Port:                 envInt("PORT", 3002),
		DBDSN:                env("DB_DSN", "./data/supply-hub.db"),
		SessionSecret:        env("SESSION_SECRET", ""),
		UsagePullIntervalSec: envInt("USAGE_PULL_INTERVAL_SECONDS", 300),
		PushRetryMax:         envInt("PUSH_RETRY_MAX", 8),
		PushRetryBaseSec:     envInt("PUSH_RETRY_BASE_SECONDS", 60),
		HTTPClientTimeoutSec: envInt("HTTP_CLIENT_TIMEOUT_SECONDS", 15),
		WebDist:              env("WEB_DIST", ""),
	}
	if raw := strings.TrimSpace(os.Getenv("SUPPLY_ENCRYPTION_KEY")); raw != "" {
		if key, err := decodeHexKey(raw); err == nil {
			cfg.EncryptionKey = key
		}
	}
	if cfg.UsagePullIntervalSec < 30 {
		cfg.UsagePullIntervalSec = 30
	}
	if cfg.PushRetryMax <= 0 {
		cfg.PushRetryMax = 8
	}
	if cfg.PushRetryBaseSec <= 0 {
		cfg.PushRetryBaseSec = 60
	}
	if cfg.HTTPClientTimeoutSec <= 0 {
		cfg.HTTPClientTimeoutSec = 15
	}
	return cfg
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func decodeHexKey(raw string) ([]byte, error) {
	if len(raw) == 64 {
		out := make([]byte, 32)
		for i := 0; i < 32; i++ {
			hi, err := hexVal(raw[2*i])
			if err != nil {
				return nil, err
			}
			lo, err := hexVal(raw[2*i+1])
			if err != nil {
				return nil, err
			}
			out[i] = hi<<4 | lo
		}
		return out, nil
	}
	return nil, errInvalidKey
}

func hexVal(c byte) (byte, error) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', nil
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, nil
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, nil
	}
	return 0, errInvalidKey
}

type keyErr string

func (e keyErr) Error() string { return string(e) }

const errInvalidKey = keyErr("SUPPLY_ENCRYPTION_KEY must be 64 hex chars (32 bytes)")
