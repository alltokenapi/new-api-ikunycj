package supply

import (
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/setting/config"
)

// SupplySetting 是供应商中心（api-supply-hub 能力）的运行时配置，
// 通过 config.GlobalConfig 注册后由 options 表持久化（键前缀 supply_setting.）。
type SupplySetting struct {
	SyncEnabled            bool `json:"sync_enabled"`
	SyncIntervalSeconds    int  `json:"sync_interval_seconds"`
	TickIntervalSeconds    int  `json:"tick_interval_seconds"`
	MinRequestIntervalMs   int  `json:"min_request_interval_ms"`
	RequestTimeoutSeconds  int  `json:"request_timeout_seconds"`
	PageSize               int  `json:"page_size"`
	AllowPrivateUpstream   bool `json:"allow_private_upstream"`
	MaxConsecutiveFailures int  `json:"max_consecutive_failures"`
}

var (
	supplySetting = SupplySetting{
		SyncEnabled:            true,
		SyncIntervalSeconds:    300,
		TickIntervalSeconds:    60,
		MinRequestIntervalMs:   100,
		RequestTimeoutSeconds:  15,
		PageSize:               100,
		AllowPrivateUpstream:   false,
		MaxConsecutiveFailures: 5,
	}
	supplySettingMu sync.RWMutex
)

func init() {
	config.GlobalConfig.Register("supply_setting", &supplySetting)
}

// GetSupplySetting 返回当前生效配置的副本（已做边界收敛）。
func GetSupplySetting() SupplySetting {
	supplySettingMu.RLock()
	s := supplySetting
	supplySettingMu.RUnlock()
	return normalizeSupplySetting(s)
}

// SetSupplySettingForTest 仅用于测试，直接覆盖进程内配置。
func SetSupplySettingForTest(s SupplySetting) {
	supplySettingMu.Lock()
	supplySetting = s
	supplySettingMu.Unlock()
}

// ResetSupplySettingForTest 恢复默认配置，仅用于测试。
func ResetSupplySettingForTest() {
	SetSupplySettingForTest(defaultSupplySetting())
}

func defaultSupplySetting() SupplySetting {
	return SupplySetting{
		SyncEnabled:            true,
		SyncIntervalSeconds:    300,
		TickIntervalSeconds:    60,
		MinRequestIntervalMs:   100,
		RequestTimeoutSeconds:  15,
		PageSize:               100,
		AllowPrivateUpstream:   false,
		MaxConsecutiveFailures: 5,
	}
}

func envBool(name string) (bool, bool) {
	v, ok := os.LookupEnv(name)
	if !ok || strings.TrimSpace(v) == "" {
		return false, false
	}
	b, err := strconv.ParseBool(strings.TrimSpace(v))
	if err != nil {
		return false, false
	}
	return b, true
}

func normalizeSupplySetting(s SupplySetting) SupplySetting {
	if s.SyncIntervalSeconds < 30 {
		s.SyncIntervalSeconds = 30
	}
	if s.TickIntervalSeconds < 10 {
		s.TickIntervalSeconds = 10
	}
	if s.MinRequestIntervalMs < 0 {
		s.MinRequestIntervalMs = 0
	}
	if s.RequestTimeoutSeconds < 1 {
		s.RequestTimeoutSeconds = 15
	}
	if s.PageSize < 1 {
		s.PageSize = 100
	}
	if s.PageSize > 100 {
		s.PageSize = 100
	}
	if s.MaxConsecutiveFailures < 1 {
		s.MaxConsecutiveFailures = 5
	}
	if b, ok := envBool("SUPPLY_ALLOW_PRIVATE_UPSTREAM"); ok {
		s.AllowPrivateUpstream = b
	}
	return s
}
