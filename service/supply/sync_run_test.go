package supply

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type syncFake struct {
	mu           sync.Mutex
	quotaPerUnit any
	channels     []map[string]any
}

func (s *syncFake) start(t *testing.T) string {
	t.Helper()
	mux := http.NewServeMux()
	write := func(w http.ResponseWriter, data any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data})
	}
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		q := s.quotaPerUnit
		s.mu.Unlock()
		write(w, map[string]any{"version": "test", "quota_per_unit": q})
	})
	mux.HandleFunc("/api/channel/search", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		items := append([]map[string]any{}, s.channels...)
		s.mu.Unlock()
		write(w, map[string]any{"items": items, "total": len(items)})
	})
	mux.HandleFunc("/api/channel/", func(w http.ResponseWriter, r *http.Request) {
		// GET /api/channel/<id>
		id := strings.TrimPrefix(r.URL.Path, "/api/channel/")
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, ch := range s.channels {
			if fmt.Sprintf("%v", ch["id"]) == id {
				write(w, ch)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "message": "not found"})
	})
	mux.HandleFunc("/api/user/self/groups", func(w http.ResponseWriter, r *http.Request) {
		write(w, map[string]any{"default": map[string]any{"desc": "默认"}, "vip": map[string]any{"desc": ""}})
	})
	mux.HandleFunc("/api/channel/models_enabled", func(w http.ResponseWriter, r *http.Request) {
		write(w, []string{"gpt-4o", "claude-3"})
	})
	srv := newHTTPServer(t, mux)
	return srv
}

func TestSyncRunEndToEnd(t *testing.T) {
	truncateSupplyTables(t)
	t.Setenv("SUPPLY_ENCRYPTION_KEY", "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
	st := GetSupplySetting()
	st.AllowPrivateUpstream = true
	SetSupplySettingForTest(st)

	fake := &syncFake{quotaPerUnit: 500000, channels: []map[string]any{
		{"id": 10, "name": "c-10", "status": 1, "used_quota": 1000, "models": "gpt-4o", "group": "default"},
		{"id": 11, "name": "c-11", "status": 1, "used_quota": 0, "models": "claude-3", "group": "vip"},
	}}
	base := fake.start(t)

	enc, err := EncryptCredential("sk-upstream-token")
	require.NoError(t, err)
	up := &model.SupplyUpstream{
		Name: "u1", Endpoint: base, AuthType: "token", TokenEnc: enc, TokenHint: "oken",
		Mode: "open", CreatedAt: common.GetTimestamp(),
	}
	require.NoError(t, model.CreateSupplyUpstream(up))
	b, err := BindExisting(BindExistingRequest{UpstreamId: up.Id, RemoteId: 10, ActorId: 1, ActorIp: "ip"})
	require.NoError(t, err)

	// 第一轮：建基线 + 快照
	res := RunSyncForUpstreamNow(context.Background(), up.Id)
	require.Empty(t, res.Error, "res=%+v", res)
	assert.Equal(t, 2, res.Channels)
	assert.True(t, res.CatalogSynced)
	assert.Equal(t, 1, res.Bindings)
	assert.Equal(t, 0, res.Deltas)

	got, _ := model.GetSupplyBindingById(b.Id)
	assert.Equal(t, 1, got.BaselineSet)
	assert.Equal(t, int64(1000), got.LastRawUnits)

	groups, _ := model.ListSupplyUpstreamGroups(up.Id)
	assert.Len(t, groups, 2)
	models, _ := model.ListSupplyUpstreamModels(up.Id)
	assert.Len(t, models, 2)
	snaps, _ := model.ListSupplyUpstreamChannels(up.Id)
	assert.Len(t, snaps, 2)

	// 第二轮：10 号渠道增长 500000 -> 1 USD
	fake.mu.Lock()
	fake.channels[0]["used_quota"] = 501000
	fake.mu.Unlock()
	res = RunSyncForUpstreamNow(context.Background(), up.Id)
	require.Empty(t, res.Error)
	assert.Equal(t, 1, res.Deltas)
	got, _ = model.GetSupplyBindingById(b.Id)
	assert.Equal(t, int64(501000), got.LastRawUnits)
	assert.Equal(t, 2, got.Version)

	sum, err := QueryUsageSummary("day", "", "", up.Id, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, int64(500000), sum.DeltaUnits)
	assert.Equal(t, int64(1_000_000), sum.DeltaMicro)

	// 第三轮：上游 quota_per_unit 变化 -> 记上游级 unit_change 异常、暂停入账但更新快照
	fake.mu.Lock()
	fake.quotaPerUnit = 1000000
	fake.channels[0]["used_quota"] = 2001000
	fake.channels = append(fake.channels, map[string]any{"id": 12, "name": "c-12", "status": 1, "used_quota": 0, "models": "gpt-4o", "group": "default"})
	fake.mu.Unlock()
	res = RunSyncForUpstreamNow(context.Background(), up.Id)
	assert.Equal(t, "unit_change_pending", res.Skipped)
	assert.Empty(t, res.Error)
	assert.Equal(t, 3, res.Channels)
	issue, err := model.FindOpenSupplyIssue(up.Id, 0, model.SupplyIssueUnitChange)
	require.NoError(t, err)
	require.NotNil(t, issue)
	assert.Equal(t, int64(500000), issue.PrevPerUnit)
	assert.Equal(t, int64(1000000), issue.CurPerUnit)
	got, _ = model.GetSupplyBindingById(b.Id)
	assert.Equal(t, int64(501000), got.LastRawUnits) // 未入账
	var dcnt int64
	model.DB.Model(&model.SupplyUsageDelta{}).Where("binding_id = ?", b.Id).Count(&dcnt)
	assert.Equal(t, int64(1), dcnt)

	// confirm 采用新单位 -> 下一轮正常入账（新单位下 2001000-501000=1500000 / 1e6 = 1.5 USD）
	_, err = ResolveUsageIssue(issue.Id, IssueActionConfirm, "", 1, "ip")
	require.NoError(t, err)
	res = RunSyncForUpstreamNow(context.Background(), up.Id)
	require.Empty(t, res.Error)
	assert.Equal(t, 1, res.Deltas)
	got, _ = model.GetSupplyBindingById(b.Id)
	assert.Equal(t, int64(2001000), got.LastRawUnits)
	assert.Equal(t, int64(1000000), got.LastPerUnit)
	var latest model.SupplyUsageDelta
	require.NoError(t, model.DB.Where("binding_id = ?", b.Id).Order("id DESC").First(&latest).Error)
	assert.Equal(t, int64(1500000), latest.DeltaMicro)

	// 模型缺口：gpt-4o / claude-3 本地未启用
	gaps, err := ComputeModelGaps(up.Id)
	require.NoError(t, err)
	assert.Len(t, gaps, 2)

	// 手动 job：创建并 tick
	job := &model.SupplySyncJob{UpstreamId: up.Id, Kind: model.SupplyJobKindCatalog, Trigger: model.SupplyJobTriggerManual, State: model.SupplyJobStatePending}
	require.NoError(t, model.CreateSupplySyncJob(job))
	gotJob, _ := model.GetSupplySyncJobById(job.Id)
	require.Equal(t, model.SupplyJobStatePending, gotJob.State)
	tick := RunSyncTickSafe(context.Background())
	assert.Empty(t, tick.Runs[0].Error)
	gotJob, _ = model.GetSupplySyncJobById(job.Id)
	assert.Equal(t, model.SupplyJobStateSucceeded, gotJob.State)
	assert.NotEmpty(t, gotJob.Summary)
}

func newHTTPServer(t *testing.T, mux *http.ServeMux) string {
	t.Helper()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL
}

// 手动同步 job 遇到上游 quota_per_unit 变化时应进入终态，不能一直停在 running。
func TestSyncRunUnitChangeFinishesManualJob(t *testing.T) {
	truncateSupplyTables(t)
	t.Setenv("SUPPLY_ENCRYPTION_KEY", "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
	st := GetSupplySetting()
	st.AllowPrivateUpstream = true
	SetSupplySettingForTest(st)

	fake := &syncFake{quotaPerUnit: 500000, channels: []map[string]any{
		{"id": 10, "name": "c-10", "status": 1, "used_quota": 1000, "models": "gpt-4o", "group": "default"},
	}}
	base := fake.start(t)

	enc, err := EncryptCredential("sk-upstream-token")
	require.NoError(t, err)
	up := &model.SupplyUpstream{
		Name: "u-unit-job", Endpoint: base, AuthType: "token", TokenEnc: enc, TokenHint: "oken",
		Mode: "open", CreatedAt: common.GetTimestamp(),
	}
	require.NoError(t, model.CreateSupplyUpstream(up))
	_, err = BindExisting(BindExistingRequest{UpstreamId: up.Id, RemoteId: 10, ActorId: 1, ActorIp: "ip"})
	require.NoError(t, err)

	// 首轮同步：建立基线并缓存 quota_per_unit
	res := RunSyncForUpstreamNow(context.Background(), up.Id)
	require.Empty(t, res.Error, "res=%+v", res)

	// 上游 quota_per_unit 变化后，管理员手动点同步
	fake.mu.Lock()
	fake.quotaPerUnit = 1000000
	fake.mu.Unlock()
	job := &model.SupplySyncJob{UpstreamId: up.Id, Kind: model.SupplyJobKindAll, Trigger: model.SupplyJobTriggerManual, State: model.SupplyJobStatePending}
	require.NoError(t, model.CreateSupplySyncJob(job))

	tick := RunSyncTickSafe(context.Background())
	require.NotEmpty(t, tick.Runs)
	assert.Equal(t, "unit_change_pending", tick.Runs[0].Skipped)

	gotJob, err := model.GetSupplySyncJobById(job.Id)
	require.NoError(t, err)
	assert.Equal(t, model.SupplyJobStateFailed, gotJob.State, "unit_change 后手动 job 应离开 running，实际 state=%s", gotJob.State)
	assert.Contains(t, gotJob.Error, "quota_per_unit")
	assert.NotZero(t, gotJob.FinishedAt)
}
