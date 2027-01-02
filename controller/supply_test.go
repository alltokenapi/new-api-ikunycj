package controller

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestSupplyPageAndActorHelpers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/api/supply/upstreams/12", nil)
	// 直接构造参数校验函数的输入（不依赖完整 HTTP 服务）
	c.Params = gin.Params{{Key: "id", Value: "12"}}
	id, ok := supplyParseIdParam(c, "id")
	assert.True(t, ok)
	assert.Equal(t, int64(12), id)

	c.Params = gin.Params{{Key: "id", Value: "abc"}}
	_, ok = supplyParseIdParam(c, "id")
	assert.False(t, ok)
}

func TestSupplyControllerMigrationSmoke(t *testing.T) {
	// 验证 controller 层涉及的 supply 模型可在 SQLite 上完整迁移并运行基础查询。
	gin.SetMode(gin.TestMode)
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	common.RedisEnabled = false

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	prev := model.DB
	model.DB = db
	t.Cleanup(func() {
		model.DB = prev
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	require.NoError(t, db.AutoMigrate(
		&model.User{}, &model.Channel{}, &model.Ability{},
		&model.SupplyUpstream{}, &model.SupplyUpstreamGroup{}, &model.SupplyUpstreamModel{}, &model.SupplyUpstreamChannel{},
		&model.SupplyBinding{}, &model.SupplyUsageReading{}, &model.SupplyUsageDelta{}, &model.SupplyUsageDaily{},
		&model.SupplyUsageHourly{}, &model.SupplyUsageIssue{}, &model.SupplySupplierProfile{}, &model.SupplyPricePlan{},
		&model.SupplyAuditLog{}, &model.SupplySyncJob{}, &model.SupplyLock{},
	))

	up := &model.SupplyUpstream{Name: "u", Endpoint: "https://e", AuthType: "token", Mode: "open"}
	require.NoError(t, model.CreateSupplyUpstream(up))
	assert.Equal(t, "", up.TokenEnc)

	view := buildUpstreamView(up)
	assert.NotNil(t, view)
	require.NoError(t, model.DeleteSupplyUpstreamById(up.Id))
}

// 只传部分字段更新上游时（如只改 mode），未传的 min_interval_seconds / remark 必须保持原值；
// 显式传 0 / 空串才允许清空。
func TestUpdateSupplyUpstreamKeepsOmittedFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	common.RedisEnabled = false

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	prevDB, prevLogDB := model.DB, model.LOG_DB
	model.DB, model.LOG_DB = db, db
	t.Cleanup(func() {
		model.DB, model.LOG_DB = prevDB, prevLogDB
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	require.NoError(t, db.AutoMigrate(
		&model.User{}, &model.Log{},
		&model.SupplyUpstream{}, &model.SupplyUpstreamGroup{}, &model.SupplyUpstreamModel{}, &model.SupplyUpstreamChannel{},
		&model.SupplyBinding{}, &model.SupplyUsageReading{}, &model.SupplyUsageDelta{}, &model.SupplyUsageDaily{},
		&model.SupplyUsageHourly{}, &model.SupplyUsageIssue{}, &model.SupplySupplierProfile{}, &model.SupplyPricePlan{},
		&model.SupplyAuditLog{}, &model.SupplySyncJob{}, &model.SupplyLock{},
	))

	up := &model.SupplyUpstream{
		Name: "u-partial", Endpoint: "https://example.com", AuthType: "token", Mode: "open",
		MinIntervalSeconds: 120, Remark: "keep me",
	}
	require.NoError(t, model.CreateSupplyUpstream(up))

	put := func(body string) {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("PUT", "/api/supply/upstreams/"+fmt.Sprint(up.Id), strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(up.Id)}}
		c.Set("id", 1)
		UpdateSupplyUpstream(c)
		require.Equal(t, 200, w.Code)
	}

	put(`{"mode":"paused"}`)
	got, err := model.GetSupplyUpstreamById(up.Id)
	require.NoError(t, err)
	assert.Equal(t, "paused", got.Mode)
	assert.Equal(t, 120, got.MinIntervalSeconds)
	assert.Equal(t, "keep me", got.Remark)

	put(`{"mode":"open","min_interval_seconds":0,"remark":""}`)
	got, err = model.GetSupplyUpstreamById(up.Id)
	require.NoError(t, err)
	assert.Equal(t, "open", got.Mode)
	assert.Equal(t, 0, got.MinIntervalSeconds)
	assert.Equal(t, "", got.Remark)
}
