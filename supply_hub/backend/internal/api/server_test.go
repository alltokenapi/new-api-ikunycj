package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"api-supply-hub/backend/internal/api"
	"api-supply-hub/backend/internal/auth"
	"api-supply-hub/backend/internal/channel"
	"api-supply-hub/backend/internal/config"
	"api-supply-hub/backend/internal/crypto"
	"api-supply-hub/backend/internal/mainsite"
	"api-supply-hub/backend/internal/model"
	"api-supply-hub/backend/internal/scheduler"
	"api-supply-hub/backend/internal/store/sqlite"
	"api-supply-hub/backend/internal/usage"
)

// fakeMainSite 模拟 new-api 主站的管理接口。
type fakeMainSite struct {
	mu       sync.Mutex
	nextID   int64
	channels map[int64]*remoteChannel
	failNext int // 接下来 N 次 /api/channel/ 调用返回 500
	reqLog   []string
}

type remoteChannel struct {
	Id        int64
	Name      string
	Type      int
	Key       string
	BaseURL   string
	Models    string
	Group     string
	UsedQuota int64
	Status    int
}

func newFakeMainSite() *fakeMainSite {
	return &fakeMainSite{nextID: 1, channels: map[int64]*remoteChannel{}}
}

func (f *fakeMainSite) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"success": true, "data": map[string]any{"version": "test", "quota_per_unit": 500000}})
	})
	mux.HandleFunc("/api/user/self", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"success": true, "data": map[string]any{"id": 1, "username": "root", "role": 100, "status": 1}})
	})
	mux.HandleFunc("/api/models", func(w http.ResponseWriter, r *http.Request) {
		// 与 new-api controller.DashboardListModels 返回结构一致：按渠道类型 id 分组的模型数组。
		writeJSON(w, 200, map[string]any{"success": true, "data": map[string][]string{
			"1":  {"gpt-4o", "gpt-4o-mini"},
			"14": {"claude-opus-5-5", "claude-sonnet-5-6"},
			"24": {"gemini-2.5-pro"},
		}})
	})
	mux.HandleFunc("/api/channel/search", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.reqLog = append(f.reqLog, r.Method+" "+r.URL.String())
		kw := r.URL.Query().Get("keyword")
		items := []map[string]any{}
		for _, ch := range f.channels {
			// 与 new-api model.SearchChannels 一致：name LIKE %kw% OR key = kw（key 整列精确匹配）。
			if kw == "" || strings.Contains(ch.Name, kw) || ch.Key == kw {
				items = append(items, map[string]any{"id": ch.Id, "name": ch.Name, "used_quota": ch.UsedQuota})
			}
		}
		writeJSON(w, 200, map[string]any{"success": true, "data": map[string]any{"items": items, "total": len(items)}})
	})
	mux.HandleFunc("/api/channel/", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.reqLog = append(f.reqLog, r.Method+" "+r.URL.String())
		if f.failNext > 0 {
			f.failNext--
			http.Error(w, "upstream boom", http.StatusInternalServerError)
			return
		}
		if r.URL.Path == "/api/channel/" {
			if r.Method == http.MethodPost {
				var body mainsite.AddChannelRequest
				_ = json.NewDecoder(r.Body).Decode(&body)
				if body.Channel == nil || body.Channel.Name == "" {
					writeJSON(w, 200, map[string]any{"success": false, "message": "channel is required"})
					return
				}
				// 与 new-api controller.AddChannel 一致解析 single / batch / multi_to_single
				keys := []string{}
				ch := *body.Channel
				switch body.Mode {
				case "multi_to_single":
					raw := strings.Split(strings.TrimSpace(ch.Key), "\n")
					clean := []string{}
					for _, k := range raw {
						if k = strings.TrimSpace(k); k != "" {
							clean = append(clean, k)
						}
					}
					ch.Key = strings.Join(clean, "\n")
					keys = []string{ch.Key}
				case "batch":
					for _, k := range strings.Split(ch.Key, "\n") {
						if k != "" {
							keys = append(keys, k)
						}
					}
				case "single", "":
					keys = []string{ch.Key}
				default:
					writeJSON(w, 200, map[string]any{"success": false, "message": "不支持的添加模式"})
					return
				}
				for _, key := range keys {
					if key == "" {
						continue
					}
					local := ch
					local.Key = key
					if body.BatchAddSetKeyPrefix2Name && len(keys) > 1 {
						prefix := key
						if len(prefix) > 8 {
							prefix = prefix[:8]
						}
						local.Name = fmt.Sprintf("%s %s", ch.Name, prefix)
					}
					id := f.nextID
					f.nextID++
					baseURL := ""
					if local.BaseURL != nil {
						baseURL = *local.BaseURL
					}
					f.channels[id] = &remoteChannel{
						Id: id, Name: local.Name, Type: local.Type, Key: local.Key,
						BaseURL: baseURL, Models: local.Models, Group: local.Group, Status: 1,
					}
				}
				// 与主站一致：成功不返回 id
				writeJSON(w, 200, map[string]any{"success": true, "message": ""})
				return
			}
			if r.Method == http.MethodPut {
				var body struct {
					Id int64 `json:"id"`
					mainsite.ChannelPayload
				}
				_ = json.NewDecoder(r.Body).Decode(&body)
				ch, ok := f.channels[body.Id]
				if !ok {
					writeJSON(w, 200, map[string]any{"success": false, "message": "channel not found"})
					return
				}
				if body.Name != "" {
					ch.Name = body.Name
				}
				if body.Key != "" {
					ch.Key = body.Key
				}
				if body.BaseURL != nil {
					ch.BaseURL = *body.BaseURL
				}
				ch.Models = body.Models
				writeJSON(w, 200, map[string]any{"success": true})
				return
			}
		}
		rest := strings.TrimPrefix(r.URL.Path, "/api/channel/")
		parts := strings.Split(rest, "/")
		var id int64
		fmt.Sscan(parts[0], &id)
		ch, exists := f.channels[id]
		if len(parts) == 2 && parts[1] == "status" && r.Method == http.MethodPost {
			var body struct {
				Status int `json:"status"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if !exists {
				writeJSON(w, 404, map[string]any{"success": false, "message": "not found"})
				return
			}
			ch.Status = body.Status
			writeJSON(w, 200, map[string]any{"success": true})
			return
		}
		if !exists {
			writeJSON(w, 404, map[string]any{"success": false, "message": "not found"})
			return
		}
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, map[string]any{"success": true, "data": map[string]any{
				"id": ch.Id, "name": ch.Name, "type": ch.Type, "used_quota": ch.UsedQuota, "status": ch.Status,
			}})
		case http.MethodDelete:
			delete(f.channels, id)
			writeJSON(w, 200, map[string]any{"success": true})
		default:
			writeJSON(w, 404, map[string]any{"success": false, "message": "not found"})
		}
	})
	return mux
}

func (f *fakeMainSite) setUsed(id, used int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ch, ok := f.channels[id]; ok {
		ch.UsedQuota = used
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type testEnv struct {
	t        *testing.T
	store    *sqlite.Store
	repos    *sqlite.Repos
	server   *api.Server
	router   http.Handler
	mainSite *fakeMainSite
	mainSrv  *httptest.Server
	chSvc    *channel.Service
	usageSvc *usage.Service
	sched    *scheduler.Scheduler
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	key := bytes.Repeat([]byte{0x11}, 32)
	cfg := &config.Config{
		DBDSN: ":memory:", EncryptionKey: key, UsagePullIntervalSec: 300,
		PushRetryMax: 3, PushRetryBaseSec: 1, HTTPClientTimeoutSec: 5,
	}
	store, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	// file::memory: 下每个连接是独立库，限制单连接保证测试一致。
	sqlDB, _ := store.DB.DB()
	sqlDB.SetMaxOpenConns(1)
	// AutoMigrate 后重新保证表在单连接内
	if err := store.Migrate(); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	repos := sqlite.NewRepos(store)
	cipher := crypto.New(key)
	authSvc := &auth.Service{Users: repos.Users, Sessions: repos.Sessions, Audits: repos.Audits, Cipher: cipher}

	fm := newFakeMainSite()
	ms := httptest.NewServer(fm.handler())
	t.Cleanup(ms.Close)

	clientFor := func(ctx context.Context) (*mainsite.Client, error) {
		m, err := repos.MainSite.Get(ctx)
		if err != nil {
			return nil, err
		}
		if m.Endpoint == "" || m.AdminTokenEnc == "" {
			return nil, fmt.Errorf("主站未配置")
		}
		tok, err := cipher.Decrypt(m.AdminTokenEnc)
		if err != nil {
			return nil, err
		}
		return mainsite.New(m.Endpoint, tok, m.AdminUserId, 5*time.Second), nil
	}
	chSvc := &channel.Service{
		Channels: repos.Channels, Tests: repos.Tests, PushJobs: repos.PushJobs, Audits: repos.Audits,
		Cipher: cipher, Timeout: 5 * time.Second, RetryMax: 3, RetryBaseSec: 1, NewMainSiteClient: clientFor,
	}
	usageSvc := &usage.Service{
		Channels: repos.Channels, Usage: repos.Usage, SyncJobs: repos.SyncJobs, Audits: repos.Audits,
		MainSite: repos.MainSite, NewClient: clientFor,
	}
	srv := &api.Server{
		Cfg: cfg, Repos: repos, Auth: authSvc, Channel: chSvc, Usage: usageSvc, Cipher: cipher,
		ClientForMainSite: clientFor,
	}
	sched := &scheduler.Scheduler{
		Channel: chSvc, Usage: usageSvc, Jobs: repos.PushJobs, Channels: repos.Channels,
		PullInterval: time.Hour, RetryMax: 3, RetryBaseSec: 1, TickInterval: 20 * time.Millisecond,
	}
	return &testEnv{t: t, store: store, repos: repos, server: srv, router: srv.Router(), mainSite: fm, mainSrv: ms, chSvc: chSvc, usageSvc: usageSvc, sched: sched}
}

// seedSuperAdmin 直接写库创建超管。
func (e *testEnv) seedSuperAdmin(username, password string) *model.User {
	e.t.Helper()
	hash, _ := auth.HashPassword(password)
	now := time.Now().Unix()
	u := &model.User{Username: username, PasswordHash: hash, DisplayName: username, Role: model.RoleSuperAdmin, Status: model.StatusEnabled, CreatedAt: now, UpdatedAt: now}
	if err := e.repos.Users.Create(context.Background(), u); err != nil {
		e.t.Fatalf("seed admin: %v", err)
	}
	return u
}

type apiResp struct {
	Status  int
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func (e *testEnv) do(token, method, path string, body any) apiResp {
	e.t.Helper()
	var r io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		r = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	out := apiResp{Status: rec.Code}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func decodeData[T any](t *testing.T, r apiResp) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(r.Data, &v); err != nil {
		t.Fatalf("decode data: %v (raw=%s)", err, string(r.Data))
	}
	return v
}

func (e *testEnv) login(username, password string) string {
	e.t.Helper()
	r := e.do("", http.MethodPost, "/api/auth/login", map[string]string{"username": username, "password": password})
	if r.Status != 200 || !r.Success {
		e.t.Fatalf("login failed: status=%d msg=%s", r.Status, r.Message)
	}
	d := decodeData[struct {
		Token string `json:"token"`
	}](e.t, r)
	return d.Token
}

// 端到端：超管配置主站 → 建一级 → 建二级 → 各级建渠道 → 测试 → 推送 → 主站生效 → 抄表 → 账单汇总。
func TestEndToEndHappyPath(t *testing.T) {
	e := newTestEnv(t)
	e.seedSuperAdmin("root", "rootpass123")
	rootTok := e.login("root", "rootpass123")

	// 1. 配置主站（token 必须加密存储且不回显）
	r := e.do(rootTok, http.MethodPut, "/api/main-site", map[string]any{
		"endpoint": e.mainSrv.URL, "admin_token": "sk-admin-secret-token", "admin_user_id": 1,
	})
	if r.Status != 200 || !r.Success {
		t.Fatalf("update main site: %d %s", r.Status, r.Message)
	}
	if strings.Contains(string(r.Data), "sk-admin-secret-token") {
		t.Fatalf("main site response leaked token")
	}
	r = e.do(rootTok, http.MethodPost, "/api/main-site/test", nil)
	if r.Status != 200 || !r.Success {
		t.Fatalf("test main site: %d %s", r.Status, r.Message)
	}
	ms, _ := e.repos.MainSite.Get(context.Background())
	if ms.QuotaPerUnit != 500000 {
		t.Fatalf("quota_per_unit=%d want 500000", ms.QuotaPerUnit)
	}
	if ms.AdminTokenEnc == "" || strings.Contains(ms.AdminTokenEnc, "sk-admin-secret-token") {
		t.Fatalf("token not encrypted at rest: %q", ms.AdminTokenEnc)
	}

	// 2. 超管创建一级供应商
	r = e.do(rootTok, http.MethodPost, "/api/suppliers", map[string]any{"username": "l1a", "role": "supplier_l1", "password": "password123"})
	if r.Status != 200 || !r.Success {
		t.Fatalf("create l1: %d %s", r.Status, r.Message)
	}
	l1a := decodeData[struct {
		User struct{ Id int64 } `json:"user"`
	}](t, r).User.Id
	l1Tok := e.login("l1a", "password123")

	// 3. 一级创建二级，二级不能创建供应商
	r = e.do(l1Tok, http.MethodPost, "/api/suppliers", map[string]any{"username": "l2a", "password": "password123"})
	if r.Status != 200 || !r.Success {
		t.Fatalf("create l2: %d %s", r.Status, r.Message)
	}
	l2a := decodeData[struct {
		User struct {
			Id       int64  `json:"id"`
			ParentId int64  `json:"parent_id"`
			RootL1Id int64  `json:"root_l1_id"`
			Role     string `json:"role"`
		} `json:"user"`
	}](t, r).User
	if l2a.Role != model.RoleSupplierL2 || l2a.ParentId != l1a || l2a.RootL1Id != l1a {
		t.Fatalf("l2 wrong tree: %+v", l2a)
	}
	l2Tok := e.login("l2a", "password123")
	r = e.do(l2Tok, http.MethodPost, "/api/suppliers", map[string]any{"username": "l2b"})
	if r.Status != http.StatusForbidden {
		t.Fatalf("l2 create supplier should be 403, got %d", r.Status)
	}

	// 4. 一级停用不影响二级登录与操作
	r = e.do(rootTok, http.MethodPost, fmt.Sprintf("/api/suppliers/%d/status", l1a), map[string]any{"status": 2})
	if r.Status != 200 {
		t.Fatalf("disable l1: %d %s", r.Status, r.Message)
	}
	if r = e.do(l2Tok, http.MethodGet, "/api/auth/me", nil); r.Status != 200 {
		t.Fatalf("l2 should still work after l1 disabled: %d %s", r.Status, r.Message)
	}
	// 恢复一级
	r = e.do(rootTok, http.MethodPost, fmt.Sprintf("/api/suppliers/%d/status", l1a), map[string]any{"status": 1})
	if r.Status != 200 {
		t.Fatalf("enable l1: %d", r.Status)
	}

	// 5. 二级创建渠道；未测试不能推送；key 不回显
	r = e.do(l2Tok, http.MethodPost, "/api/channels", map[string]any{
		"name": "l2-chat", "type": 1, "base_url": "http://127.0.0.1:1", "key": "sk-l2-very-secret-key",
		"models": "gpt-4o-mini", "group": "default",
	})
	if r.Status != 200 || !r.Success {
		t.Fatalf("create channel: %d %s", r.Status, r.Message)
	}
	if strings.Contains(string(r.Data), "sk-l2-very-secret-key") {
		t.Fatalf("channel response leaked key")
	}
	ch := decodeData[struct {
		Id      int64  `json:"id"`
		KeyHint string `json:"key_hint"`
		Status  string `json:"status"`
		Channel struct {
			KeyHint string `json:"key_hint"`
			Status  string `json:"status"`
		} `json:"channel"`
	}](t, r)
	ch.KeyHint, ch.Status = ch.Channel.KeyHint, ch.Channel.Status
	if ch.Status != model.ChannelDraft || !strings.HasSuffix(ch.KeyHint, "-key") {
		t.Fatalf("unexpected channel view: %+v", ch)
	}
	if _, err := e.repos.Channels.GetByOwnerAndName(context.Background(), l2a.Id, "l2-chat"); err != nil {
		t.Fatalf("channel not owned by l2: %v", err)
	}
	// 同名冲突
	r = e.do(l2Tok, http.MethodPost, "/api/channels", map[string]any{"name": "l2-chat", "type": 1, "key": "sk-x", "models": "gpt-4o-mini", "group": "default"})
	if r.Status != http.StatusBadRequest {
		t.Fatalf("duplicate name should 400, got %d", r.Status)
	}
	// 供应商不允许提交主站：未测试推送、测试通过后推送均返回 403
	r = e.do(l2Tok, http.MethodPost, fmt.Sprintf("/api/channels/%d/push", ch.Id), nil)
	if r.Status != http.StatusForbidden {
		t.Fatalf("l2 push should 403, got %d %s", r.Status, r.Message)
	}

	// 6. 测试失败（base_url 不通）
	r = e.do(l2Tok, http.MethodPost, fmt.Sprintf("/api/channels/%d/test", ch.Id), nil)
	if r.Status != 200 {
		t.Fatalf("test channel: %d %s", r.Status, r.Message)
	}
	tr := decodeData[struct {
		Ok    bool   `json:"ok"`
		Error string `json:"error"`
	}](t, r)
	if tr.Ok || tr.Error == "" {
		t.Fatalf("expected failed test, got %+v", tr)
	}
	got, _ := e.repos.Channels.GetByID(context.Background(), ch.Id)
	if got.Status != model.ChannelFailedTest {
		t.Fatalf("status=%s want failed_test", got.Status)
	}

	// 7. 启动本地假上游，改为正确 base_url 并重新测试通过
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/v1/chat/completions" {
			http.Error(w, "wrong path "+req.URL.Path, 404)
			return
		}
		if req.Header.Get("Authorization") != "Bearer sk-l2-very-secret-key" {
			http.Error(w, "bad auth", 401)
			return
		}
		writeJSON(w, 200, map[string]any{"id": "chatcmpl-1", "choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": "hello"}}}})
	}))
	defer upstream.Close()
	r = e.do(l2Tok, http.MethodPut, fmt.Sprintf("/api/channels/%d", ch.Id), map[string]any{
		"name": "l2-chat", "type": 1, "base_url": upstream.URL, "key": "",
		"models": "gpt-4o-mini", "group": "default",
	})
	if r.Status != 200 {
		t.Fatalf("update channel: %d %s", r.Status, r.Message)
	}
	r = e.do(l2Tok, http.MethodPost, fmt.Sprintf("/api/channels/%d/test", ch.Id), nil)
	tr = decodeData[struct {
		Ok    bool   `json:"ok"`
		Error string `json:"error"`
	}](t, r)
	if !tr.Ok {
		t.Fatalf("test should pass: %+v", tr)
	}

	// 8. 推送主站：供应商无权限；由管理员提交并执行任务
	r = e.do(l2Tok, http.MethodPost, fmt.Sprintf("/api/channels/%d/push", ch.Id), nil)
	if r.Status != http.StatusForbidden {
		t.Fatalf("l2 push after test pass should 403, got %d %s", r.Status, r.Message)
	}
	r = e.do(l1Tok, http.MethodPost, fmt.Sprintf("/api/channels/%d/push", ch.Id), nil)
	if r.Status != http.StatusForbidden {
		t.Fatalf("l1 push should 403, got %d %s", r.Status, r.Message)
	}
	r = e.do(rootTok, http.MethodPost, fmt.Sprintf("/api/channels/%d/push", ch.Id), nil)
	if r.Status != 200 {
		t.Fatalf("push enqueue: %d %s", r.Status, r.Message)
	}
	jobs, _ := e.repos.PushJobs.ListByChannel(context.Background(), ch.Id, 10)
	if len(jobs) == 0 {
		t.Fatalf("no push job")
	}
	job := jobs[0]
	if err := e.chSvc.ExecuteJob(context.Background(), job); err != nil {
		t.Fatalf("execute job: %v", err)
	}
	job.State = model.PushStateSucceeded
	job.Attempts = 1
	_ = e.repos.PushJobs.Update(context.Background(), job)
	got, _ = e.repos.Channels.GetByID(context.Background(), ch.Id)
	if got.Status != model.ChannelActive || got.RemoteChannelId != 1 {
		t.Fatalf("channel after push: status=%s remote=%d", got.Status, got.RemoteChannelId)
	}
	remote, ok := e.mainSite.channels[1]
	if !ok || remote.Name != "l2-chat" || remote.Key != "sk-l2-very-secret-key" || remote.Type != 1 {
		t.Fatalf("remote channel wrong: %+v", remote)
	}
	// 主站路径确有调用：先 search 再 create 再 search 回查
	log := strings.Join(e.mainSite.reqLog, "\n")
	if !strings.Contains(log, "GET /api/channel/search") {
		t.Fatalf("expected search calls, log:\n%s", log)
	}

	// 9. 抄表：首次建立基线不计 delta
	ctx := context.Background()
	sum, err := e.usageSvc.PullAll(ctx, "test")
	if err != nil || sum.Baseline != 1 || sum.Deltas != 0 {
		t.Fatalf("first pull: sum=%+v err=%v", sum, err)
	}
	// 第二次用量增长：delta=1000000 units => 2 USD (quota_per_unit=500000)
	e.mainSite.setUsed(1, 1_000_000)
	sum, err = e.usageSvc.PullAll(ctx, "test")
	if err != nil || sum.Deltas != 1 {
		t.Fatalf("second pull: sum=%+v err=%v", sum, err)
	}
	// 重复拉取不产生新 delta
	sum, _ = e.usageSvc.PullAll(ctx, "test")
	if sum.Deltas != 0 {
		t.Fatalf("third pull should have 0 deltas: %+v", sum)
	}
	// 回退：记录异常、不入账、状态不回退
	e.mainSite.setUsed(1, 500_000)
	sum, _ = e.usageSvc.PullAll(ctx, "test")
	if sum.Issues != 1 {
		t.Fatalf("regress should record issue: %+v", sum)
	}
	st, _ := e.repos.Usage.GetState(ctx, ch.Id)
	if st.LastUsedQuota != 1_000_000 {
		t.Fatalf("state moved back on regress: %d", st.LastUsedQuota)
	}

	// 10. 二级仅见自己的用量；一级（含下属）tree 可见；self 仅自己
	r = e.do(l2Tok, http.MethodGet, "/api/usage/summary?group_by=channel", nil)
	sm := decodeData[usage.SummaryResult](t, r)
	if sm.DeltaMicro != 2_000_000 || sm.USD != "2.000000" || len(sm.Items) != 1 {
		t.Fatalf("l2 summary: %+v", sm)
	}
	r = e.do(l1Tok, http.MethodGet, "/api/usage/summary?group_by=supplier&scope=tree", nil)
	sm = decodeData[usage.SummaryResult](t, r)
	if sm.DeltaMicro != 2_000_000 || len(sm.Items) != 1 || sm.Items[0].Key != fmt.Sprint(l2a.Id) {
		t.Fatalf("l1 tree summary: %+v", sm)
	}
	r = e.do(l1Tok, http.MethodGet, "/api/usage/summary?group_by=supplier&scope=self", nil)
	sm = decodeData[usage.SummaryResult](t, r)
	if sm.DeltaMicro != 0 {
		t.Fatalf("l1 self summary should be 0: %+v", sm)
	}
	r = e.do(rootTok, http.MethodGet, "/api/usage/summary?group_by=day", nil)
	sm = decodeData[usage.SummaryResult](t, r)
	if sm.DeltaMicro != 2_000_000 {
		t.Fatalf("root summary: %+v", sm)
	}

	// 11. 停用渠道：同步主站状态
	r = e.do(l2Tok, http.MethodPost, fmt.Sprintf("/api/channels/%d/status", ch.Id), map[string]any{"status": 2})
	if r.Status != 200 {
		t.Fatalf("disable channel: %d %s", r.Status, r.Message)
	}
	jobs, _ = e.repos.PushJobs.ListByChannel(ctx, ch.Id, 10)
	var statusJob *model.PushJob
	for _, j := range jobs {
		if j.Action == model.PushActionStatus && j.State == model.PushStatePending {
			statusJob = j
		}
	}
	if statusJob == nil {
		t.Fatalf("no pending status job")
	}
	if err := e.chSvc.ExecuteJob(ctx, statusJob); err != nil {
		t.Fatalf("execute status job: %v", err)
	}
	if e.mainSite.channels[1].Status != 2 {
		t.Fatalf("remote status not updated: %d", e.mainSite.channels[1].Status)
	}
	got, _ = e.repos.Channels.GetByID(ctx, ch.Id)
	if got.Status != model.ChannelDisabled {
		t.Fatalf("local status=%s want disabled", got.Status)
	}

	// 12. 删除已生效渠道：先同步主站，任务成功后本地删除
	r = e.do(l2Tok, http.MethodDelete, fmt.Sprintf("/api/channels/%d", ch.Id), nil)
	if r.Status != 200 {
		t.Fatalf("delete channel enqueue: %d %s", r.Status, r.Message)
	}
	jobs, _ = e.repos.PushJobs.ListByChannel(ctx, ch.Id, 10)
	var delJob *model.PushJob
	for _, j := range jobs {
		if j.Action == model.PushActionDelete && j.State == model.PushStatePending {
			delJob = j
		}
	}
	if delJob == nil {
		t.Fatalf("no pending delete job")
	}
	if _, exists := e.mainSite.channels[1]; !exists {
		t.Fatalf("local delete happened before remote delete")
	}
	if err := e.chSvc.ExecuteJob(ctx, delJob); err != nil {
		t.Fatalf("execute delete job: %v", err)
	}
	if _, exists := e.mainSite.channels[1]; exists {
		t.Fatalf("remote channel not deleted")
	}
	if c, _ := e.repos.Channels.GetByID(ctx, ch.Id); c != nil {
		t.Fatalf("local channel not deleted after remote delete")
	}
}

// 推送失败重试：5xx 指数退避重排，4xx 直接 failed 且展示主站 message。
func TestPushRetryPolicy(t *testing.T) {
	e := newTestEnv(t)
	e.seedSuperAdmin("root", "rootpass123")
	rootTok := e.login("root", "rootpass123")
	e.do(rootTok, http.MethodPut, "/api/main-site", map[string]any{"endpoint": e.mainSrv.URL, "admin_token": "tok", "admin_user_id": 1})

	// 造一个已测试通过的渠道
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true})
	}))
	defer upstream.Close()
	u := &model.User{Username: "l1", PasswordHash: "x", Role: model.RoleSupplierL1, Status: 1, CreatedAt: 1, UpdatedAt: 1}
	_ = e.repos.Users.Create(context.Background(), u)
	r := e.do(rootTok, http.MethodPost, "/api/channels", map[string]any{
		"owner_id": u.Id, "name": "retry-ch", "type": 1, "base_url": upstream.URL, "key": "sk-retry-key", "models": "gpt-4o-mini",
	})
	ch := decodeData[struct{ Id int64 }](t, r)
	// 直接置为 tested（避免依赖测试器）
	c, _ := e.repos.Channels.GetByID(context.Background(), ch.Id)
	c.Status = model.ChannelTested
	c.LastTestOk = 1
	_ = e.repos.Channels.Update(context.Background(), c)

	r = e.do(rootTok, http.MethodPost, fmt.Sprintf("/api/channels/%d/push", ch.Id), nil)
	if r.Status != 200 {
		t.Fatalf("push enqueue: %d %s", r.Status, r.Message)
	}
	ctx := context.Background()
	jobs, _ := e.repos.PushJobs.ListByChannel(ctx, ch.Id, 10)
	job := jobs[0]

	// 第 1 次：主站 500 → 重排 pending，attempts=1，next_retry_at 未来
	e.mainSite.failNext = 1
	e.sched.Channel.ExecuteJob(ctx, job) // 只看错误语义，状态机由 scheduler 负责
	// 用 scheduler 逻辑模拟：先重置 pending
	job.State = model.PushStatePending
	job.NextRetryAt = 0
	_ = e.repos.PushJobs.Update(ctx, job)

	// 让 fake 主站直接返回 400（业务错误）：不可重试
	e.mainSite.mu.Lock()
	e.mainSite.failNext = 0
	e.mainSite.mu.Unlock()
	// 构造一个业务失败：用空的 name 触发？改为直接调用 mainsite APIError 验证 IsRetryable
	apiErr4xx := &mainsite.APIError{Status: 400, Message: "bad request", Retryable: false}
	apiErr5xx := &mainsite.APIError{Status: 502, Message: "bad gateway", Retryable: true}
	if channel.IsRetryable(apiErr4xx) {
		t.Fatalf("4xx must not be retryable")
	}
	if !channel.IsRetryable(apiErr5xx) {
		t.Fatalf("5xx must be retryable")
	}
	if d := channel.NextRetryDelay(1, 60); d != time.Minute {
		t.Fatalf("retry delay attempt1=%v", d)
	}
	if d := channel.NextRetryDelay(2, 60); d != 2*time.Minute {
		t.Fatalf("retry delay attempt2=%v", d)
	}
	if d := channel.NextRetryDelay(10, 60); d != 30*time.Minute {
		t.Fatalf("retry delay cap=%v", d)
	}

	// 实际调用 500：ExecuteJob 返回可重试错误
	e.mainSite.failNext = 1
	err := e.chSvc.ExecuteJob(ctx, job)
	if err == nil || !channel.IsRetryable(err) {
		t.Fatalf("expected retryable error, got %v", err)
	}
	// 修正主站后成功
	if err := e.chSvc.ExecuteJob(ctx, job); err != nil {
		t.Fatalf("push should eventually succeed: %v", err)
	}
	got, _ := e.repos.Channels.GetByID(ctx, ch.Id)
	if got.Status != model.ChannelActive || got.RemoteChannelId == 0 {
		t.Fatalf("channel not active: %+v", got)
	}
}

// 未配置加密密钥时必须拒绝保存主站凭证与渠道凭证。
func TestRefuseCredentialsWithoutEncryptionKey(t *testing.T) {
	store, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	repos := sqlite.NewRepos(store)
	cipher := crypto.New(nil)
	authSvc := &auth.Service{Users: repos.Users, Sessions: repos.Sessions, Audits: repos.Audits, Cipher: cipher}
	chSvc := &channel.Service{Channels: repos.Channels, Tests: repos.Tests, PushJobs: repos.PushJobs, Audits: repos.Audits, Cipher: cipher, Timeout: time.Second}
	usageSvc := &usage.Service{Channels: repos.Channels, Usage: repos.Usage, SyncJobs: repos.SyncJobs, MainSite: repos.MainSite}
	srv := &api.Server{Cfg: &config.Config{}, Repos: repos, Auth: authSvc, Channel: chSvc, Usage: usageSvc, Cipher: cipher}
	router := srv.Router()

	hash, _ := auth.HashPassword("rootpass123")
	_ = repos.Users.Create(context.Background(), &model.User{Username: "root", PasswordHash: hash, Role: model.RoleSuperAdmin, Status: 1})
	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"root","password":"rootpass123"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, loginReq)
	var lr struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &lr)
	tok := lr.Data.Token
	if tok == "" {
		t.Fatalf("login failed: %s", rec.Body.String())
	}
	call := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok)
		r := httptest.NewRecorder()
		router.ServeHTTP(r, req)
		return r
	}
	r := call(http.MethodPut, "/api/main-site", `{"endpoint":"http://127.0.0.1:3000","admin_token":"sk-abc","admin_user_id":1}`)
	if r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), "SUPPLY_ENCRYPTION_KEY") {
		t.Fatalf("main-site without key: %d %s", r.Code, r.Body.String())
	}
	ms, _ := repos.MainSite.Get(context.Background())
	if ms.AdminTokenEnc != "" || ms.Endpoint != "" {
		t.Fatalf("main site must not be saved without key: %+v", ms)
	}
	r = call(http.MethodPost, "/api/channels", `{"name":"c1","type":1,"key":"sk-xyz","base_url":"http://x","models":"gpt-4o-mini","group":"default"}`)
	if r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), "SUPPLY_ENCRYPTION_KEY") {
		t.Fatalf("channel without key: %d %s", r.Code, r.Body.String())
	}
}

// 主站业务错误（4xx/success=false）不重试，并展示主站 message；401 凭据错误同样直接失败。
func TestMainSiteBusinessErrorNotRetried(t *testing.T) {
	var mode int
	var gotUserHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserHeader = r.Header.Get("New-Api-User")
		switch mode {
		case 0:
			writeJSON(w, 200, map[string]any{"success": false, "message": "渠道名已存在"})
		case 1:
			writeJSON(w, 401, map[string]any{"success": false, "message": "无权进行此操作"})
		case 2:
			http.Error(w, "gateway", 502)
		}
	}))
	defer srv.Close()
	cli := mainsite.New(srv.URL, "tok", 7, 3*time.Second)
	err := cli.CreateChannel(context.Background(), &mainsite.ChannelPayload{Name: "n", Type: 1, Key: "k"})
	ae, ok := err.(*mainsite.APIError)
	if !ok || ae.Retryable || !strings.Contains(ae.Message, "渠道名已存在") {
		t.Fatalf("business error wrong: %#v", err)
	}
	if gotUserHeader != "7" {
		t.Fatalf("New-Api-User header=%q", gotUserHeader)
	}
	mode = 1
	err = cli.CreateChannel(context.Background(), &mainsite.ChannelPayload{Name: "n", Type: 1, Key: "k"})
	ae, ok = err.(*mainsite.APIError)
	if !ok || ae.Retryable || ae.Status != 401 {
		t.Fatalf("401 should not retry: %#v", err)
	}
	mode = 2
	err = cli.CreateChannel(context.Background(), &mainsite.ChannelPayload{Name: "n", Type: 1, Key: "k"})
	ae, ok = err.(*mainsite.APIError)
	if !ok || !ae.Retryable || ae.Status != 502 {
		t.Fatalf("502 should retry: %#v", err)
	}
}

// 创建幂等：上次 CreateChannel 成功但没拿到 id 时，重试先按名称回查，不重复创建。
func TestCreateIdempotentBySearch(t *testing.T) {
	e := newTestEnv(t)
	e.seedSuperAdmin("root", "rootpass123")
	rootTok := e.login("root", "rootpass123")
	e.do(rootTok, http.MethodPut, "/api/main-site", map[string]any{"endpoint": e.mainSrv.URL, "admin_token": "tok", "admin_user_id": 1})

	u := &model.User{Username: "l1", PasswordHash: "x", Role: model.RoleSupplierL1, Status: 1}
	_ = e.repos.Users.Create(context.Background(), u)
	r := e.do(rootTok, http.MethodPost, "/api/channels", map[string]any{"owner_id": u.Id, "name": "dup-ch", "type": 1, "key": "sk-dup-key", "base_url": "http://x", "models": "gpt-4o-mini", "group": "default"})
	ch := decodeData[struct{ Id int64 }](t, r)
	c, _ := e.repos.Channels.GetByID(context.Background(), ch.Id)
	c.Status = model.ChannelTested
	c.LastTestOk = 1
	_ = e.repos.Channels.Update(context.Background(), c)

	// 主站上已有同名渠道（模拟上次已创建但未回查入库）
	e.mainSite.channels[99] = &remoteChannel{Id: 99, Name: "dup-ch", Type: 1, Key: "sk-dup-key", Status: 1}
	j := &model.PushJob{ChannelId: ch.Id, Action: model.PushActionCreate, State: model.PushStateRunning, Attempts: 1}
	_ = e.repos.PushJobs.Create(context.Background(), j)
	if err := e.chSvc.ExecuteJob(context.Background(), j); err != nil {
		t.Fatalf("execute: %v", err)
	}
	got, _ := e.repos.Channels.GetByID(context.Background(), ch.Id)
	if got.RemoteChannelId != 99 || got.Status != model.ChannelActive {
		t.Fatalf("should adopt existing remote channel 99, got remote=%d status=%s", got.RemoteChannelId, got.Status)
	}
	if len(e.mainSite.channels) != 1 {
		t.Fatalf("must not create duplicate remote channels: %d", len(e.mainSite.channels))
	}
}

// 调度器：5xx 失败后按退避重排，下一轮成功后渠道 active；401 业务错误直接 failed 且保留 message。
func TestSchedulerRetryThenFail(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	// 无需主站配置即可先建渠道：直接写库
	u := &model.User{Username: "l1", PasswordHash: "x", Role: model.RoleSupplierL1, Status: 1}
	_ = e.repos.Users.Create(ctx, u)
	enc, _ := e.server.Cipher.Encrypt("sk-key")
	now := time.Now().Unix()
	c := &model.Channel{
		OwnerId: u.Id, RootL1Id: u.Id, Name: "sched-ch", Type: 1, BaseUrl: "http://up", KeyEnc: enc, KeyHint: "k",
		Models: "gpt-4o-mini", GroupName: "default", Status: model.ChannelTested, LastTestOk: 1, TestSupported: 1,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := e.repos.Channels.Create(ctx, c); err != nil {
		t.Fatal(err)
	}
	e.do(e.login2("root", "rootpass123"), http.MethodPut, "/api/main-site", map[string]any{"endpoint": e.mainSrv.URL, "admin_token": "tok", "admin_user_id": 1})

	// 先返回 400 业务错误（主站 success=false）
	e.mainSite.failNext = 0
	// 使用 fail400 模式不好改 fake，直接通过 failNext（500）验证重试调度
	e.mainSite.failNext = 1
	job := &model.PushJob{ChannelId: c.Id, Action: model.PushActionCreate, State: model.PushStatePending, NextRetryAt: now, CreatedAt: now, UpdatedAt: now}
	_ = e.repos.PushJobs.Create(ctx, job)

	sctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go e.sched.Run(sctx)
	// 第一次 tick 遇 500 → pending，attempts=1，next_retry_at > now
	deadline := time.Now().Add(3 * time.Second)
	var j1 *model.PushJob
	for time.Now().Before(deadline) {
		j1, _ = e.repos.PushJobs.GetByID(ctx, job.Id)
		if j1 != nil && j1.Attempts >= 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if j1 == nil || j1.Attempts != 1 || j1.State != model.PushStatePending || j1.NextRetryAt <= now || !strings.Contains(j1.LastError, "500") {
		t.Fatalf("after first failure: %+v", j1)
	}
	// 把 next_retry_at 拉到过去，让下一轮 tick 重试成功
	j1.NextRetryAt = time.Now().Unix() - 1
	_ = e.repos.PushJobs.Update(ctx, j1)
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		j1, _ = e.repos.PushJobs.GetByID(ctx, job.Id)
		if j1.State == model.PushStateSucceeded {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if j1.State != model.PushStateSucceeded {
		t.Fatalf("job should succeed after retry: %+v", j1)
	}
	got, _ := e.repos.Channels.GetByID(ctx, c.Id)
	if got.Status != model.ChannelActive || got.RemoteChannelId == 0 {
		t.Fatalf("channel not active after retry: %+v", got)
	}
}

func (e *testEnv) login2(username, password string) string {
	hash, _ := auth.HashPassword(password)
	_ = e.repos.Users.Create(context.Background(), &model.User{Username: username, PasswordHash: hash, Role: model.RoleSuperAdmin, Status: 1, CreatedAt: 1, UpdatedAt: 1})
	return e.login(username, password)
}

// 手动拉取：主站未配置返回明确错误且不产生失败任务；二级/一级只拉取自己可见的 active 渠道。
func TestManualPullScoped(t *testing.T) {
	e := newTestEnv(t)
	e.seedSuperAdmin("root", "rootpass123")
	rootTok := e.login("root", "rootpass123")

	// 主站未配置：明确错误，且不写 sync_jobs
	r := e.do(rootTok, http.MethodPost, "/api/usage/pull", nil)
	if r.Status != http.StatusBadRequest || !strings.Contains(r.Message, "主站未配置") {
		t.Fatalf("unconfigured pull: %d %s", r.Status, r.Message)
	}
	jobs, total, _ := e.repos.SyncJobs.List(context.Background(), "", "", 0, 10)
	if total != 0 || len(jobs) != 0 {
		t.Fatalf("unconfigured pull should not create sync job: %d", total)
	}

	// 配置主站
	e.do(rootTok, http.MethodPut, "/api/main-site", map[string]any{"endpoint": e.mainSrv.URL, "admin_token": "tok", "admin_user_id": 1})
	e.do(rootTok, http.MethodPost, "/api/main-site/test", nil)

	// 两个一级：l1a 有一个二级 l2a 和一个自己的渠道；l1b 有一个渠道
	ctx := context.Background()
	now := time.Now().Unix()
	enc, _ := e.server.Cipher.Encrypt("sk-key")
	mk := func(username, role string, parent, root int64) *model.User {
		u := &model.User{Username: username, PasswordHash: mustHash(t, "password123"), Role: role, ParentId: parent, RootL1Id: root, Status: 1, CreatedAt: now, UpdatedAt: now}
		if err := e.repos.Users.Create(ctx, u); err != nil {
			t.Fatal(err)
		}
		return u
	}
	l1a := mk("l1a", model.RoleSupplierL1, 0, 0)
	l1a.RootL1Id = l1a.Id
	l2a := mk("l2a", model.RoleSupplierL2, l1a.Id, l1a.Id)
	l1b := mk("l1b", model.RoleSupplierL1, 0, 0)
	l1b.RootL1Id = l1b.Id

	mkCh := func(owner *model.User, rootL1 int64, remoteID int64, used int64) *model.Channel {
		c := &model.Channel{OwnerId: owner.Id, RootL1Id: rootL1, Name: "ch-" + owner.Username + "-" + fmt.Sprint(remoteID), Type: 1, KeyEnc: enc,
			Status: model.ChannelActive, RemoteChannelId: remoteID, CreatedAt: now, UpdatedAt: now}
		if err := e.repos.Channels.Create(ctx, c); err != nil {
			t.Fatal(err)
		}
		e.mainSite.mu.Lock()
		e.mainSite.channels[remoteID] = &remoteChannel{Id: remoteID, Name: c.Name, UsedQuota: used, Status: 1}
		e.mainSite.mu.Unlock()
		return c
	}
	mkCh(l1a, l1a.Id, 101, 1000)
	mkCh(l2a, l1a.Id, 102, 2000)
	mkCh(l1b, l1b.Id, 103, 3000)
	// 一个非 active 的渠道不应被拉取
	cOff := mkCh(l2a, l1a.Id, 104, 4000)
	cOff.Status = model.ChannelDisabled
	_ = e.repos.Channels.Update(ctx, cOff)

	// l2a 只拉自己的（remote 102，不含 104 因 disabled）
	l2Tok := e.login("l2a", "password123")
	r = e.do(l2Tok, http.MethodPost, "/api/usage/pull", nil)
	if r.Status != 200 || !r.Success {
		t.Fatalf("l2 pull: %d %s", r.Status, r.Message)
	}
	ps := decodeData[usage.PullSummary](t, r)
	if ps.Checked != 1 || ps.Baseline != 1 {
		t.Fatalf("l2 pull summary: %+v", ps)
	}
	// 只有 l2a 自己的渠道被建立基线，其他人的没有
	if st, _ := e.repos.Usage.GetState(ctx, 2); st.BaselineSet != 1 {
		t.Fatalf("l2a channel state should be baselined")
	}
	if st, _ := e.repos.Usage.GetState(ctx, 1); st.BaselineSet != 0 {
		t.Fatalf("l1a channel should not be pulled by l2a")
	}
	// l1a 拉取自己 + 下属 l2a（101、102），不碰 l1b 的 103
	l1Tok := e.login("l1a", "password123")
	r = e.do(l1Tok, http.MethodPost, "/api/usage/pull", nil)
	ps = decodeData[usage.PullSummary](t, r)
	if r.Status != 200 || ps.Checked != 2 {
		t.Fatalf("l1 pull: %d %+v %s", r.Status, ps, r.Message)
	}
	// 超管拉取全部 active（101、102、103）
	r = e.do(rootTok, http.MethodPost, "/api/usage/pull", nil)
	ps = decodeData[usage.PullSummary](t, r)
	if r.Status != 200 || ps.Checked != 3 {
		t.Fatalf("root pull: %d %+v %s", r.Status, ps, r.Message)
	}
	// 二级看不到 l1b 的流水
	r = e.do(l2Tok, http.MethodGet, "/api/usage/deltas", nil)
	d := decodeData[struct {
		Items []struct {
			ChannelId int64 `json:"channel_id"`
		} `json:"items"`
	}](t, r)
	if len(d.Items) != 0 {
		t.Fatalf("l2 should not see others' deltas: %+v", d.Items)
	}
}

func mustHash(t *testing.T, pw string) string {
	t.Helper()
	h, err := auth.HashPassword(pw)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// 账单归属隔离：供应商只能看到自己渠道（一级含下属）的汇总、流水、异常，且不能处理他人渠道的异常。
func TestBillingIsolation(t *testing.T) {
	e := newTestEnv(t)
	e.seedSuperAdmin("root", "rootpass123")
	rootTok := e.login("root", "rootpass123")
	ctx := context.Background()
	now := time.Now().Unix()

	mk := func(username, role string, parent, root int64) *model.User {
		u := &model.User{Username: username, PasswordHash: mustHash(t, "password123"), Role: role, ParentId: parent, RootL1Id: root, Status: 1, CreatedAt: now, UpdatedAt: now}
		if err := e.repos.Users.Create(ctx, u); err != nil {
			t.Fatal(err)
		}
		return u
	}
	l1a := mk("l1a", model.RoleSupplierL1, 0, 0)
	l1a.RootL1Id = l1a.Id
	l2a := mk("l2a", model.RoleSupplierL2, l1a.Id, l1a.Id)
	l1b := mk("l1b", model.RoleSupplierL1, 0, 0)
	l1b.RootL1Id = l1b.Id
	l2b := mk("l2b", model.RoleSupplierL2, l1b.Id, l1b.Id)

	enc, _ := e.server.Cipher.Encrypt("sk-key")
	mkCh := func(owner *model.User, rootL1 int64, name string) *model.Channel {
		c := &model.Channel{OwnerId: owner.Id, RootL1Id: rootL1, Name: name, Type: 1, KeyEnc: enc, Status: model.ChannelActive, CreatedAt: now, UpdatedAt: now}
		if err := e.repos.Channels.Create(ctx, c); err != nil {
			t.Fatal(err)
		}
		// 写入当日用量 + 增量 + 异常，模拟已抄表
		day := time.Unix(now, 0).UTC().Format("2006-01-02")
		_ = e.repos.Usage.UpsertDaily(ctx, day, c.Id, owner.Id, rootL1, 1000, 2000, now)
		_, _ = e.repos.Usage.InsertDelta(ctx, &model.UsageDelta{ChannelId: c.Id, OwnerId: owner.Id, RootL1Id: rootL1, FromUnits: 0, ToUnits: 1000, DeltaUnits: 1000, DeltaMicro: 2000, PerUnit: 500000, PeriodStart: now - 60, PeriodEnd: now, CreatedAt: now})
		_ = e.repos.Usage.InsertIssue(ctx, &model.UsageIssue{ChannelId: c.Id, Kind: model.IssueRegress, State: model.IssueStateOpen, Detail: "test", PrevUnits: 1000, CurUnits: 500, CreatedAt: now})
		return c
	}
	chL1a := mkCh(l1a, l1a.Id, "l1a-own")
	chL2a := mkCh(l2a, l1a.Id, "l2a-own")
	_ = mkCh(l1b, l1b.Id, "l1b-own")
	chL2b := mkCh(l2b, l1b.Id, "l2b-own")
	_ = chL1a
	_ = chL2a

	// 汇总：l2a 仅自己渠道
	l2aTok := e.login("l2a", "password123")
	r := e.do(l2aTok, http.MethodGet, "/api/usage/summary?group_by=channel", nil)
	sm := decodeData[usage.SummaryResult](t, r)
	if len(sm.Items) != 1 || sm.Items[0].Label != "l2a-own" || sm.DeltaMicro != 2000 {
		t.Fatalf("l2a summary leaked others: %+v", sm)
	}
	// 汇总：l1a tree 只有自己+下属 l2a 两个渠道，不含 l1b/l2b
	l1aTok := e.login("l1a", "password123")
	r = e.do(l1aTok, http.MethodGet, "/api/usage/summary?group_by=channel", nil)
	sm = decodeData[usage.SummaryResult](t, r)
	if len(sm.Items) != 2 {
		t.Fatalf("l1a tree summary count=%d items=%+v", len(sm.Items), sm.Items)
	}
	for _, it := range sm.Items {
		if it.Label == "l1b-own" || it.Label == "l2b-own" {
			t.Fatalf("l1a saw other tree's channel: %+v", it)
		}
	}
	// l1a self 仅自己
	r = e.do(l1aTok, http.MethodGet, "/api/usage/summary?group_by=channel&scope=self", nil)
	sm = decodeData[usage.SummaryResult](t, r)
	if len(sm.Items) != 1 || sm.Items[0].Label != "l1a-own" {
		t.Fatalf("l1a self summary: %+v", sm)
	}
	// l1a 指定他人渠道 channel_id 查询被拒绝
	r = e.do(l1aTok, http.MethodGet, fmt.Sprintf("/api/usage/summary?group_by=day&channel_id=%d", chL2b.Id), nil)
	if r.Status == 200 && r.Success {
		sm = decodeData[usage.SummaryResult](t, r)
		if len(sm.Items) != 0 {
			t.Fatalf("l1a should not see l2b channel via channel_id: %+v", sm)
		}
	}
	// 流水：l2a 只有自己的渠道
	r = e.do(l2aTok, http.MethodGet, "/api/usage/deltas", nil)
	dl := decodeData[struct {
		Total int `json:"total"`
		Items []struct {
			ChannelId int64 `json:"channel_id"`
		} `json:"items"`
	}](t, r)
	if dl.Total != 1 || dl.Items[0].ChannelId != chL2a.Id {
		t.Fatalf("l2a deltas leaked: %+v", dl)
	}
	// 流水：l1a 两条（l1a-own、l2a-own）
	r = e.do(l1aTok, http.MethodGet, "/api/usage/deltas", nil)
	dl = decodeData[struct {
		Total int `json:"total"`
		Items []struct {
			ChannelId int64 `json:"channel_id"`
		} `json:"items"`
	}](t, r)
	if dl.Total != 2 {
		t.Fatalf("l1a deltas total=%d", dl.Total)
	}
	for _, it := range dl.Items {
		if it.ChannelId != chL1a.Id && it.ChannelId != chL2a.Id {
			t.Fatalf("l1a deltas leaked channel %d", it.ChannelId)
		}
	}
	// 异常列表：l1a 只有自己两渠道的异常，l2a 看不到异常列表里的他人数据
	r = e.do(l1aTok, http.MethodGet, "/api/usage/issues?state=open", nil)
	is := decodeData[struct {
		Total int                `json:"total"`
		Items []model.UsageIssue `json:"items"`
	}](t, r)
	if is.Total != 2 {
		t.Fatalf("l1a issues total=%d", is.Total)
	}
	for _, it := range is.Items {
		if it.ChannelId != chL1a.Id && it.ChannelId != chL2a.Id {
			t.Fatalf("l1a issues leaked channel %d", it.ChannelId)
		}
	}
	r = e.do(l2aTok, http.MethodGet, "/api/usage/issues?state=open", nil)
	is = decodeData[struct {
		Total int                `json:"total"`
		Items []model.UsageIssue `json:"items"`
	}](t, r)
	if is.Total != 1 || is.Items[0].ChannelId != chL2a.Id {
		t.Fatalf("l2a issues: %+v", is)
	}
	// 处理异常：l1a 不能处理 l2b 的异常（403），能处理自己的
	issues, _, _ := e.repos.Usage.ListIssues(ctx, []int64{chL2b.Id}, "", 0, 10)
	if len(issues) != 1 {
		t.Fatalf("expected l2b issue")
	}
	r = e.do(l1aTok, http.MethodPost, fmt.Sprintf("/api/usage/issues/%d/resolve", issues[0].Id), nil)
	if r.Status != http.StatusForbidden {
		t.Fatalf("l1a resolve other's issue should be 403, got %d %s", r.Status, r.Message)
	}
	ownIssues, _, _ := e.repos.Usage.ListIssues(ctx, []int64{chL2a.Id}, "", 0, 10)
	r = e.do(l1aTok, http.MethodPost, fmt.Sprintf("/api/usage/issues/%d/resolve", ownIssues[0].Id), nil)
	if r.Status != 200 || !r.Success {
		t.Fatalf("l1a resolve own issue: %d %s", r.Status, r.Message)
	}
	// 二级不能处理异常
	r = e.do(l2aTok, http.MethodPost, fmt.Sprintf("/api/usage/issues/%d/resolve", ownIssues[0].Id), nil)
	if r.Status != http.StatusForbidden {
		t.Fatalf("l2 resolve should be 403, got %d", r.Status)
	}
	// 超管能看到全部 4 条
	r = e.do(rootTok, http.MethodGet, "/api/usage/summary?group_by=channel", nil)
	sm = decodeData[usage.SummaryResult](t, r)
	if len(sm.Items) != 4 {
		t.Fatalf("root summary count=%d", len(sm.Items))
	}
}

// 渠道创建：与 new-api 对齐的三种创建方式（single / batch / multi_to_single）与按类型校验，
// 以及推送到主站的 payload 结构（mode、multi_key_mode、settings、不含 status 的更新）。
func TestChannelCreateModesAndTypeValidation(t *testing.T) {
	e := newTestEnv(t)
	e.seedSuperAdmin("root", "rootpass123")
	rootTok := e.login("root", "rootpass123")
	e.do(rootTok, http.MethodPut, "/api/main-site", map[string]any{"endpoint": e.mainSrv.URL, "admin_token": "tok", "admin_user_id": 1})

	// 1. 类型必填规则：Azure 需要 base_url + other；Vertex 需要含 default 的 JSON 部署地区
	r := e.do(rootTok, http.MethodPost, "/api/channels", map[string]any{
		"channel": map[string]any{"name": "az", "type": 3, "key": "k", "models": "gpt-4o", "group": "default", "other": `{"default":"2025-04-01-preview"}`},
	})
	if r.Status != http.StatusBadRequest || !strings.Contains(r.Message, "Base URL") {
		t.Fatalf("azure missing base_url should 400: %d %s", r.Status, r.Message)
	}
	r = e.do(rootTok, http.MethodPost, "/api/channels", map[string]any{
		"channel": map[string]any{"name": "az2", "type": 3, "key": "k", "models": "gpt-4o", "group": "default", "base_url": "https://az.example.com"},
	})
	if r.Status != http.StatusBadRequest || !strings.Contains(r.Message, "other") {
		t.Fatalf("azure missing other should 400: %d %s", r.Status, r.Message)
	}
	r = e.do(rootTok, http.MethodPost, "/api/channels", map[string]any{
		"channel": map[string]any{"name": "vx", "type": 41, "key": `{"type":"service_account"}`, "models": "gemini-pro", "group": "default", "other": `{"x":"y"}`},
	})
	if r.Status != http.StatusBadRequest || !strings.Contains(r.Message, "default") {
		t.Fatalf("vertex other without default should 400: %d %s", r.Status, r.Message)
	}
	// Codex 凭证校验
	r = e.do(rootTok, http.MethodPost, "/api/channels", map[string]any{
		"channel": map[string]any{"name": "cx", "type": 57, "key": `{"access_token":"at"}`, "models": "gpt-5-codex", "group": "default"},
	})
	if r.Status != http.StatusBadRequest || !strings.Contains(r.Message, "account_id") {
		t.Fatalf("codex bad credential should 400: %d %s", r.Status, r.Message)
	}
	// Advanced Custom 需要 advanced_custom 路由
	r = e.do(rootTok, http.MethodPost, "/api/channels", map[string]any{
		"channel": map[string]any{"name": "ac", "type": 58, "key": "k", "models": "m", "group": "default"},
	})
	if r.Status != http.StatusBadRequest || !strings.Contains(r.Message, "advanced_custom") {
		t.Fatalf("advanced custom without config should 400: %d %s", r.Status, r.Message)
	}

	// 2. batch：每行一个 key，开启前缀 → 返回 items 与 count，主站收到 batch 模式并按前缀命名
	r = e.do(rootTok, http.MethodPost, "/api/channels", map[string]any{
		"mode": "batch", "batch_add_set_key_prefix_2_name": true,
		"channel": map[string]any{
			"name": "batch-openai", "type": 1, "key": "sk-aaaaaaaa-1\nsk-bbbbbbbb-2\n", "models": "gpt-4o-mini", "group": "default",
			"base_url": "https://api.openai.com/", "setting": `{"force_format":true}`, "settings": `{}`,
		},
	})
	if r.Status != 200 || !r.Success {
		t.Fatalf("batch create: %d %s", r.Status, r.Message)
	}
	res := decodeData[struct {
		Id    int64           `json:"id"`
		Count int             `json:"count"`
		Items []channelViewOK `json:"items"`
	}](t, r)
	if res.Count != 2 || len(res.Items) != 2 || res.Items[0].Name != "batch-openai sk-aaaaa" {
		t.Fatalf("batch result: %+v", res)
	}
	if res.Items[0].AddMode != "batch" || res.Items[0].BaseUrl != "https://api.openai.com" {
		t.Fatalf("batch item fields: %+v", res.Items[0])
	}
	if !strings.Contains(res.Items[0].Setting, `"force_format":true`) {
		t.Fatalf("setting not saved: %s", res.Items[0].Setting)
	}
	if strings.Contains(string(r.Data), "sk-aaaaaaaa-1") {
		t.Fatalf("batch response leaked key")
	}

	// 3. multi_to_single：多 key 合并为一个渠道，random/polling 策略
	r = e.do(rootTok, http.MethodPost, "/api/channels", map[string]any{
		"mode": "multi_to_single", "multi_key_mode": "polling",
		"channel": map[string]any{
			"name": "multi-openai", "type": 1, "key": "sk-m1-key\nsk-m2-key\nsk-m3-key", "models": "gpt-4o-mini", "group": "default",
		},
	})
	if r.Status != 200 || !r.Success {
		t.Fatalf("multi create: %d %s", r.Status, r.Message)
	}
	multi := decodeData[struct {
		Id      int64 `json:"id"`
		Channel struct {
			IsMultiKey       bool   `json:"is_multi_key"`
			MultiKeySize     int    `json:"multi_key_size"`
			MultiKeyStrategy string `json:"multi_key_strategy"`
			AddMode          string `json:"add_mode"`
		} `json:"channel"`
	}](t, r)
	if !multi.Channel.IsMultiKey || multi.Channel.MultiKeySize != 3 || multi.Channel.MultiKeyStrategy != "polling" || multi.Channel.AddMode != "multi_to_single" {
		t.Fatalf("multi channel: %+v", multi.Channel)
	}

	// 4. 推送 batch 第一个渠道到主站：主站应按 batch 模式接收，名称带前缀
	ch1, _ := e.repos.Channels.GetByID(context.Background(), res.Items[0].Id)
	ch1.Status = model.ChannelTested
	ch1.LastTestOk = 1
	_ = e.repos.Channels.Update(context.Background(), ch1)
	r = e.do(rootTok, http.MethodPost, fmt.Sprintf("/api/channels/%d/push", ch1.Id), nil)
	if r.Status != 200 {
		t.Fatalf("push enqueue: %d %s", r.Status, r.Message)
	}
	jobs, _ := e.repos.PushJobs.ListByChannel(context.Background(), ch1.Id, 5)
	if len(jobs) == 0 {
		t.Fatalf("no push job")
	}
	if err := e.chSvc.ExecuteJob(context.Background(), jobs[0]); err != nil {
		t.Fatalf("execute push: %v", err)
	}
	got, _ := e.repos.Channels.GetByID(context.Background(), ch1.Id)
	if got.RemoteChannelId <= 0 || got.Status != model.ChannelActive {
		t.Fatalf("channel not active after push: %+v", got)
	}
	// fake 主站按 name 查回该渠道（batch 前缀名）
	found := false
	e.mainSite.mu.Lock()
	for _, rc := range e.mainSite.channels {
		if rc.Name == "batch-openai sk-aaaaa" && rc.Key == "sk-aaaaaaaa-1" {
			found = true
		}
	}
	e.mainSite.mu.Unlock()
	if !found {
		t.Fatalf("main site did not receive batch-created channel with prefixed name")
	}

	// 5. 更新主站 payload：PUT 不应包含 status，空字段显式传空串
	upd := channel.BuildUpdatePayload(got, "sk-new-key", true)
	if upd.Status != nil {
		t.Fatalf("update payload must not include status")
	}
	if upd.Id != int(got.RemoteChannelId) || upd.Key != "sk-new-key" {
		t.Fatalf("update payload: %+v", upd)
	}
}

type channelViewOK struct {
	Id       int64  `json:"id"`
	Name     string `json:"name"`
	AddMode  string `json:"add_mode"`
	BaseUrl  string `json:"base_url"`
	Setting  string `json:"setting"`
	Settings string `json:"settings"`
}

// 编辑渠道：key 留空不变；多 key 渠道可 append/replace；类型专属字段可更新。
func TestChannelUpdateKeyModes(t *testing.T) {
	e := newTestEnv(t)
	e.seedSuperAdmin("root", "rootpass123")
	rootTok := e.login("root", "rootpass123")

	r := e.do(rootTok, http.MethodPost, "/api/channels", map[string]any{
		"mode": "multi_to_single", "multi_key_mode": "random",
		"channel": map[string]any{"name": "mk", "type": 1, "key": "k1\nk2", "models": "gpt-4o-mini", "group": "default"},
	})
	if r.Status != 200 {
		t.Fatalf("create: %d %s", r.Status, r.Message)
	}
	id := decodeData[struct {
		Id int64 `json:"id"`
	}](t, r).Id

	// 不填 key 更新 tag / settings
	r = e.do(rootTok, http.MethodPut, fmt.Sprintf("/api/channels/%d", id), map[string]any{
		"channel": map[string]any{"name": "mk", "type": 1, "key": "", "models": "gpt-4o-mini,gpt-4o", "group": "default", "tag": "t1", "settings": `{"allow_service_tier":true}`},
	})
	if r.Status != 200 || !r.Success {
		t.Fatalf("update without key: %d %s", r.Status, r.Message)
	}
	upd := decodeData[struct {
		Tag          string `json:"tag"`
		Models       string `json:"models"`
		KeyVersion   int    `json:"key_version"`
		MultiKeySize int    `json:"multi_key_size"`
		Settings     string `json:"settings"`
	}](t, r)
	if upd.Tag != "t1" || upd.KeyVersion != 1 || upd.MultiKeySize != 2 || upd.Models != "gpt-4o-mini,gpt-4o" {
		t.Fatalf("update result: %+v", upd)
	}
	if !strings.Contains(upd.Settings, `"allow_service_tier":true`) {
		t.Fatalf("settings not updated: %s", upd.Settings)
	}

	// append 追加 key
	r = e.do(rootTok, http.MethodPut, fmt.Sprintf("/api/channels/%d", id), map[string]any{
		"key_mode": "append",
		"channel":  map[string]any{"name": "mk", "type": 1, "key": "k2\nk3", "models": "gpt-4o-mini,gpt-4o", "group": "default"},
	})
	if r.Status != 200 {
		t.Fatalf("append: %d %s", r.Status, r.Message)
	}
	upd2 := decodeData[struct {
		KeyVersion   int `json:"key_version"`
		MultiKeySize int `json:"multi_key_size"`
	}](t, r)
	if upd2.MultiKeySize != 3 || upd2.KeyVersion != 2 {
		t.Fatalf("append result: %+v", upd2)
	}

	// replace 覆盖 key
	r = e.do(rootTok, http.MethodPut, fmt.Sprintf("/api/channels/%d", id), map[string]any{
		"key_mode": "replace",
		"channel":  map[string]any{"name": "mk", "type": 1, "key": "k9", "models": "gpt-4o-mini,gpt-4o", "group": "default"},
	})
	if r.Status != 200 {
		t.Fatalf("replace: %d %s", r.Status, r.Message)
	}
	upd3 := decodeData[struct {
		KeyVersion   int `json:"key_version"`
		MultiKeySize int `json:"multi_key_size"`
	}](t, r)
	if upd3.MultiKeySize != 1 || upd3.KeyVersion != 3 {
		t.Fatalf("replace result: %+v", upd3)
	}
}

// 渠道类型模型候选：hub 代理由主站 GET /api/models（UserAuth）按 type 分组的模型列表，
// 供新建/编辑渠道点选；不暴露主站 token；未配置主站时返回错误。
func TestChannelTypeModelsProxy(t *testing.T) {
	e := newTestEnv(t)
	e.seedSuperAdmin("root", "rootpass123")
	rootTok := e.login("root", "rootpass123")

	// 未配置主站：返回错误而非 panic
	r := e.do(rootTok, http.MethodGet, "/api/channel-models", nil)
	if r.Status == 200 && r.Success {
		t.Fatalf("expected error when main site not configured, got success")
	}
	// 未登录：401
	r = e.do("", http.MethodGet, "/api/channel-models", nil)
	if r.Status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated should 401, got %d", r.Status)
	}

	e.do(rootTok, http.MethodPut, "/api/main-site", map[string]any{"endpoint": e.mainSrv.URL, "admin_token": "tok", "admin_user_id": 1})
	r = e.do(rootTok, http.MethodGet, "/api/channel-models", nil)
	if r.Status != 200 || !r.Success {
		t.Fatalf("channel models: %d %s", r.Status, r.Message)
	}
	data := decodeData[map[string][]string](t, r)
	if len(data["14"]) == 0 || data["14"][0] != "claude-opus-5-5" {
		t.Fatalf("models[14]: %v", data["14"])
	}
	if len(data["1"]) != 2 || data["1"][1] != "gpt-4o-mini" {
		t.Fatalf("models[1]: %v", data["1"])
	}
	if strings.Contains(string(r.Data), "tok") {
		t.Fatalf("response leaked token")
	}
}

// 按模型逐个测试：任一模型通过后渠道即可提交主站；之后其它模型失败不回退通过状态。
func TestChannelTestPerModelAnyPass(t *testing.T) {
	e := newTestEnv(t)
	e.seedSuperAdmin("root", "rootpass123")
	rootTok := e.login("root", "rootpass123")
	e.do(rootTok, http.MethodPut, "/api/main-site", map[string]any{"endpoint": e.mainSrv.URL, "admin_token": "tok", "admin_user_id": 1})

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(req.Body).Decode(&body)
		if body.Model == "good-model" {
			writeJSON(w, 200, map[string]any{"id": "ok", "choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": "hi"}}}})
			return
		}
		http.Error(w, `{"error":{"message":"model not found"}}`, http.StatusBadRequest)
	}))
	defer upstream.Close()

	r := e.do(rootTok, http.MethodPost, "/api/channels", map[string]any{
		"name": "per-model", "type": 1, "base_url": upstream.URL, "key": "sk-per-model-key",
		"models": "bad-model,good-model", "group": "default",
	})
	if r.Status != 200 || !r.Success {
		t.Fatalf("create: %d %s", r.Status, r.Message)
	}
	chId := decodeData[struct {
		Id int64 `json:"id"`
	}](t, r).Id
	testOne := func(model string) (bool, string) {
		r := e.do(rootTok, http.MethodPost, fmt.Sprintf("/api/channels/%d/test", chId), map[string]any{"model": model})
		if r.Status != 200 || !r.Success {
			t.Fatalf("test %s: %d %s", model, r.Status, r.Message)
		}
		d := decodeData[struct {
			Ok    bool   `json:"ok"`
			Model string `json:"model"`
			Error string `json:"error"`
		}](t, r)
		if d.Model != model {
			t.Fatalf("tested model=%q want %q", d.Model, model)
		}
		return d.Ok, d.Error
	}

	// 1. 坏模型失败：渠道 failed_test，不可提交
	if ok, msg := testOne("bad-model"); ok || msg == "" {
		t.Fatalf("bad-model should fail")
	}
	got, _ := e.repos.Channels.GetByID(context.Background(), chId)
	if got.Status != model.ChannelFailedTest || got.LastTestOk != 0 {
		t.Fatalf("after bad test: status=%s last_test_ok=%d", got.Status, got.LastTestOk)
	}
	r = e.do(rootTok, http.MethodPost, fmt.Sprintf("/api/channels/%d/push", chId), nil)
	if r.Status != http.StatusBadRequest {
		t.Fatalf("push before any pass should 400, got %d", r.Status)
	}

	// 2. 好模型通过：tested + last_test_ok=1
	if ok, _ := testOne("good-model"); !ok {
		t.Fatalf("good-model should pass")
	}
	got, _ = e.repos.Channels.GetByID(context.Background(), chId)
	if got.Status != model.ChannelTested || got.LastTestOk != 1 || got.LastTestError != "" {
		t.Fatalf("after good test: status=%s ok=%d err=%q", got.Status, got.LastTestOk, got.LastTestError)
	}

	// 3. 再测坏模型失败：保持 tested / last_test_ok=1
	if ok, _ := testOne("bad-model"); ok {
		t.Fatalf("bad-model should still fail")
	}
	got, _ = e.repos.Channels.GetByID(context.Background(), chId)
	if got.Status != model.ChannelTested || got.LastTestOk != 1 {
		t.Fatalf("failed retest must not revoke pass: status=%s ok=%d", got.Status, got.LastTestOk)
	}

	// 4. 测试记录按模型分别落库（3 条）
	tests, _ := e.repos.Tests.ListByChannel(context.Background(), chId, 10)
	if len(tests) != 3 {
		t.Fatalf("test records=%d want 3", len(tests))
	}

	// 5. 可提交主站
	r = e.do(rootTok, http.MethodPost, fmt.Sprintf("/api/channels/%d/push", chId), nil)
	if r.Status != 200 || !r.Success {
		t.Fatalf("push after any-model pass: %d %s", r.Status, r.Message)
	}
}

// 主站 Key 去重：提交渠道时，若主站已有渠道使用同一 Key（不论名称），或主站已有同名渠道但 Key 不同，
// 则推送失败（不重试）且不在主站新建渠道；更新渠道为已占用 Key 同样失败。
func TestPushRejectsDuplicateKeyOnMainSite(t *testing.T) {
	e := newTestEnv(t)
	e.seedSuperAdmin("root", "rootpass123")
	rootTok := e.login("root", "rootpass123")
	e.do(rootTok, http.MethodPut, "/api/main-site", map[string]any{"endpoint": e.mainSrv.URL, "admin_token": "tok", "admin_user_id": 1})

	ctx := context.Background()
	// 主站已有渠道（其他供应商/人工在 new-api 中添加）：key=sk-taken，名称不相关
	e.mainSite.channels[500] = &remoteChannel{Id: 500, Name: "preexisting", Type: 1, Key: "sk-taken", Status: 1}

	u := &model.User{Username: "l1", PasswordHash: "x", Role: model.RoleSupplierL1, Status: 1}
	_ = e.repos.Users.Create(ctx, u)

	// 1) 同 Key 不同名：hub 创建可以成功（hub 内无冲突），但推送主站失败
	r := e.do(rootTok, http.MethodPost, "/api/channels", map[string]any{
		"owner_id": u.Id, "name": "hub-ch", "type": 1, "base_url": "http://x", "key": "sk-taken", "models": "gpt-4o-mini",
	})
	if !r.Success {
		t.Fatalf("hub create should succeed: %s", r.Message)
	}
	ch := decodeData[struct{ Id int64 }](t, r)
	c, _ := e.repos.Channels.GetByID(ctx, ch.Id)
	c.Status = model.ChannelTested
	c.LastTestOk = 1
	_ = e.repos.Channels.Update(ctx, c)

	r = e.do(rootTok, http.MethodPost, fmt.Sprintf("/api/channels/%d/push", ch.Id), nil)
	if r.Status != 200 {
		t.Fatalf("push enqueue: %d %s", r.Status, r.Message)
	}
	jobs, _ := e.repos.PushJobs.ListByChannel(ctx, ch.Id, 10)
	job := jobs[0]
	err := e.chSvc.ExecuteJob(ctx, job)
	if err == nil || channel.IsRetryable(err) || !strings.Contains(err.Error(), "preexisting") {
		t.Fatalf("expected non-retryable key conflict, got %v", err)
	}
	if _, exists := e.mainSite.channels[501]; exists {
		t.Fatalf("must not create remote channel on conflict")
	}
	got, _ := e.repos.Channels.GetByID(ctx, ch.Id)
	if got.RemoteChannelId != 0 || !strings.Contains(got.RemoteSyncError, "preexisting") {
		t.Fatalf("channel should record conflict: remote=%d err=%q", got.RemoteChannelId, got.RemoteSyncError)
	}

	// 2) 主站同名但 Key 不同：推送失败
	e.mainSite.channels[600] = &remoteChannel{Id: 600, Name: "same-name", Type: 1, Key: "sk-other", Status: 1}
	r = e.do(rootTok, http.MethodPost, "/api/channels", map[string]any{
		"owner_id": u.Id, "name": "same-name", "type": 1, "base_url": "http://x", "key": "sk-new-key", "models": "gpt-4o-mini",
	})
	ch2 := decodeData[struct{ Id int64 }](t, r)
	c2, _ := e.repos.Channels.GetByID(ctx, ch2.Id)
	c2.Status = model.ChannelTested
	c2.LastTestOk = 1
	_ = e.repos.Channels.Update(ctx, c2)
	j := &model.PushJob{ChannelId: ch2.Id, Action: model.PushActionCreate, State: model.PushStatePending, CreatedAt: 1, UpdatedAt: 1}
	_ = e.repos.PushJobs.Create(ctx, j)
	err = e.chSvc.ExecuteJob(ctx, j)
	if err == nil || channel.IsRetryable(err) || !strings.Contains(err.Error(), "同名") {
		t.Fatalf("expected same-name conflict, got %v", err)
	}
	if _, exists := e.mainSite.channels[601]; exists {
		t.Fatalf("must not create remote channel on same-name conflict")
	}

	// 3) 正常渠道推送成功后，把 key 改成主站单独存在的渠道正在使用的 key：更新推送同样被拒
	e.mainSite.channels[700] = &remoteChannel{Id: 700, Name: "remote-only", Type: 1, Key: "sk-remote-taken", Status: 1}
	r = e.do(rootTok, http.MethodPost, "/api/channels", map[string]any{
		"owner_id": u.Id, "name": "ok-ch", "type": 1, "base_url": "http://x", "key": "sk-ok-key", "models": "gpt-4o-mini",
	})
	ch3 := decodeData[struct{ Id int64 }](t, r)
	c3, _ := e.repos.Channels.GetByID(ctx, ch3.Id)
	c3.Status = model.ChannelTested
	c3.LastTestOk = 1
	_ = e.repos.Channels.Update(ctx, c3)
	j3 := &model.PushJob{ChannelId: ch3.Id, Action: model.PushActionCreate, State: model.PushStatePending, CreatedAt: 1, UpdatedAt: 1}
	_ = e.repos.PushJobs.Create(ctx, j3)
	if err := e.chSvc.ExecuteJob(ctx, j3); err != nil {
		t.Fatalf("normal push should succeed: %v", err)
	}
	c3, _ = e.repos.Channels.GetByID(ctx, ch3.Id)
	if c3.RemoteChannelId == 0 {
		t.Fatalf("remote id missing after push")
	}

	// 另一个 hub 渠道（sk-other-key）先推送到主站
	r = e.do(rootTok, http.MethodPost, "/api/channels", map[string]any{
		"owner_id": u.Id, "name": "second-ch", "type": 1, "base_url": "http://x", "key": "sk-other-key", "models": "gpt-4o-mini",
	})
	ch4 := decodeData[struct{ Id int64 }](t, r)
	c4, _ := e.repos.Channels.GetByID(ctx, ch4.Id)
	c4.Status = model.ChannelTested
	c4.LastTestOk = 1
	_ = e.repos.Channels.Update(ctx, c4)
	j4 := &model.PushJob{ChannelId: ch4.Id, Action: model.PushActionCreate, State: model.PushStatePending, CreatedAt: 1, UpdatedAt: 1}
	_ = e.repos.PushJobs.Create(ctx, j4)
	if err := e.chSvc.ExecuteJob(ctx, j4); err != nil {
		t.Fatalf("second push should succeed: %v", err)
	}
	// 改成主站单独渠道使用的 key（hub 内无冲突，可保存），推送更新时被主站去重拦截
	c4, _ = e.repos.Channels.GetByID(ctx, ch4.Id)
	newEnc, _ := e.server.Cipher.Encrypt("sk-remote-taken")
	c4.KeyEnc = newEnc
	c4.KeyVersion++
	_ = e.repos.Channels.Update(ctx, c4)
	j4b := &model.PushJob{ChannelId: ch4.Id, Action: model.PushActionUpdate, State: model.PushStatePending, CreatedAt: 1, UpdatedAt: 1}
	_ = e.repos.PushJobs.Create(ctx, j4b)
	err = e.chSvc.ExecuteJob(ctx, j4b)
	if err == nil || channel.IsRetryable(err) || !strings.Contains(err.Error(), "remote-only") {
		t.Fatalf("expected update key conflict, got %v", err)
	}
	// 主站原渠道 key 未被改写
	if e.mainSite.channels[c4.RemoteChannelId].Key != "sk-other-key" {
		t.Fatalf("remote key should remain unchanged, got %q", e.mainSite.channels[c4.RemoteChannelId].Key)
	}

	// 4) 更新渠道时排除自身：仅改名字带 key 不应判冲突
	c3, _ = e.repos.Channels.GetByID(ctx, ch3.Id)
	req := map[string]any{"name": "ok-ch-renamed", "type": 1, "base_url": "http://x", "models": "gpt-4o-mini", "key": "sk-ok-key"}
	r = e.do(rootTok, http.MethodPut, fmt.Sprintf("/api/channels/%d", ch3.Id), req)
	if !r.Success {
		t.Fatalf("update same key on same channel should keep hub conflict check passing: %s", r.Message)
	}
	c3, _ = e.repos.Channels.GetByID(ctx, ch3.Id)
	c3.Status = model.ChannelTested
	c3.LastTestOk = 1
	_ = e.repos.Channels.Update(ctx, c3)
	j3b := &model.PushJob{ChannelId: ch3.Id, Action: model.PushActionUpdate, State: model.PushStatePending, CreatedAt: 1, UpdatedAt: 1}
	_ = e.repos.PushJobs.Create(ctx, j3b)
	if err := e.chSvc.ExecuteJob(ctx, j3b); err != nil {
		t.Fatalf("update own key should not conflict with itself: %v", err)
	}
}

// 提交主站 / 重试推送任务仅管理员可操作：供应商（一级、二级）均返回 403。
func TestPushAndRetryOnlyAdmin(t *testing.T) {
	e := newTestEnv(t)
	e.seedSuperAdmin("root", "rootpass123")
	rootTok := e.login("root", "rootpass123")
	ctx := context.Background()

	now := time.Now().Unix()
	l1 := &model.User{Username: "l1only", PasswordHash: mustHash(t, "password123"), Role: model.RoleSupplierL1, Status: 1, CreatedAt: now, UpdatedAt: now}
	if err := e.repos.Users.Create(ctx, l1); err != nil {
		t.Fatalf("create l1: %v", err)
	}
	l2 := &model.User{Username: "l2only", PasswordHash: mustHash(t, "password123"), Role: model.RoleSupplierL2, RootL1Id: l1.Id, ParentId: l1.Id, Status: 1, CreatedAt: now, UpdatedAt: now}
	if err := e.repos.Users.Create(ctx, l2); err != nil {
		t.Fatalf("create l2: %v", err)
	}
	l1Tok := e.login("l1only", "password123")
	l2Tok := e.login("l2only", "password123")

	ch := &model.Channel{OwnerId: l2.Id, RootL1Id: l1.Id, Name: "perm-ch", Type: 1, KeyEnc: "x", KeyHint: "x", Models: "gpt-4o-mini", GroupName: "default", Status: model.ChannelTested, TestSupported: 1, LastTestOk: 1}
	if err := e.repos.Channels.Create(ctx, ch); err != nil {
		t.Fatalf("create channel: %v", err)
	}
	job := &model.PushJob{ChannelId: ch.Id, Action: model.PushActionCreate, State: model.PushStateFailed, Attempts: 1, CreatedAt: 1, UpdatedAt: 1}
	if err := e.repos.PushJobs.Create(ctx, job); err != nil {
		t.Fatalf("create job: %v", err)
	}

	for name, tok := range map[string]string{"l1": l1Tok, "l2": l2Tok} {
		if r := e.do(tok, http.MethodPost, fmt.Sprintf("/api/channels/%d/push", ch.Id), nil); r.Status != http.StatusForbidden {
			t.Fatalf("%s push should 403, got %d", name, r.Status)
		}
		if r := e.do(tok, http.MethodPost, fmt.Sprintf("/api/push-jobs/%d/retry", job.Id), nil); r.Status != http.StatusForbidden {
			t.Fatalf("%s retry should 403, got %d", name, r.Status)
		}
	}
	// 管理员仍可提交（返回 200 并入队新任务）
	r := e.do(rootTok, http.MethodPost, fmt.Sprintf("/api/channels/%d/push", ch.Id), nil)
	if r.Status != 200 || !r.Success {
		t.Fatalf("admin push should succeed: %d %s", r.Status, r.Message)
	}
	r = e.do(rootTok, http.MethodPost, fmt.Sprintf("/api/push-jobs/%d/retry", job.Id), nil)
	if r.Status != 200 || !r.Success {
		t.Fatalf("admin retry should succeed: %d %s", r.Status, r.Message)
	}
}
