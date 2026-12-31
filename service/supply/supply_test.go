package supply

import (
	"os"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestMain(m *testing.M) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		panic("failed to open test db: " + err.Error())
	}
	model.DB = db
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	common.RedisEnabled = false
	sqlDB, err := db.DB()
	if err != nil {
		panic("failed to get sql.DB: " + err.Error())
	}
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(
		&model.User{},
		&model.Channel{},
		&model.Ability{},
		&model.SupplyUpstream{},
		&model.SupplyUpstreamGroup{},
		&model.SupplyUpstreamModel{},
		&model.SupplyUpstreamChannel{},
		&model.SupplyBinding{},
		&model.SupplyUsageReading{},
		&model.SupplyUsageDelta{},
		&model.SupplyUsageDaily{},
		&model.SupplyUsageHourly{},
		&model.SupplyUsageIssue{},
		&model.SupplySupplierProfile{},
		&model.SupplyPricePlan{},
		&model.SupplyAuditLog{},
		&model.SupplySyncJob{},
		&model.SupplyLock{},
	); err != nil {
		panic("failed to migrate: " + err.Error())
	}
	os.Exit(m.Run())
}

func truncateSupplyTables(t *testing.T) {
	t.Helper()
	tables := []string{
		"supply_upstreams", "supply_upstream_groups", "supply_upstream_models", "supply_upstream_channels",
		"supply_bindings", "supply_usage_readings", "supply_usage_deltas", "supply_usage_daily",
		"supply_usage_hourly", "supply_usage_issues", "supply_supplier_profiles", "supply_audit_logs",
		"supply_sync_jobs", "supply_locks", "channels", "abilities", "users",
	}
	for _, tbl := range tables {
		model.DB.Exec("DELETE FROM " + tbl)
	}
	ResetSupplySettingForTest()
	t.Cleanup(func() {
		for _, tbl := range tables {
			model.DB.Exec("DELETE FROM " + tbl)
		}
		ResetSupplySettingForTest()
	})
}

func base64Std(b []byte) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	var out []byte
	for i := 0; i < len(b); i += 3 {
		var chunk [3]byte
		n := copy(chunk[:], b[i:])
		out = append(out, alphabet[chunk[0]>>2])
		out = append(out, alphabet[((chunk[0]&0x03)<<4)|(chunk[1]>>4)])
		if n > 1 {
			out = append(out, alphabet[((chunk[1]&0x0f)<<2)|(chunk[2]>>6)])
		}
		if n > 2 {
			out = append(out, alphabet[chunk[2]&0x3f])
		}
	}
	for len(out)%4 != 0 {
		out = append(out, '=')
	}
	return string(out)
}
