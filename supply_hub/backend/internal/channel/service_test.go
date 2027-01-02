package channel

import (
	"context"
	"strings"
	"testing"
	"time"

	"api-supply-hub/backend/internal/crypto"
	"api-supply-hub/backend/internal/model"
	"api-supply-hub/backend/internal/store/sqlite"
)

func strp(s string) *string { return &s }
func intp(v int) *int       { return &v }
func i64p(v int64) *int64   { return &v }

func baseForm() ChannelForm {
	return ChannelForm{
		Name: "c1", Type: TypeOpenAI, BaseURL: "https://api.example.com/", Key: "sk-1234567890",
		Models: "gpt-4o-mini, gpt-4o", Group: "default",
	}
}

func TestValidateAllRules(t *testing.T) {
	cases := []struct {
		name    string
		mode    string
		mutate  func(f *ChannelForm)
		wantErr string
	}{
		{"ok openai", AddModeSingle, func(f *ChannelForm) {}, ""},
		{"name required", AddModeSingle, func(f *ChannelForm) { f.Name = " " }, "渠道名称必填"},
		{"type invalid", AddModeSingle, func(f *ChannelForm) { f.Type = 6 }, "不支持的渠道类型"},
		{"models required", AddModeSingle, func(f *ChannelForm) { f.Models = "" }, "模型列表必填"},
		{"group defaulted", AddModeSingle, func(f *ChannelForm) { f.Group = "" }, ""},
		{"key required", AddModeSingle, func(f *ChannelForm) { f.Key = "" }, "API Key 必填"},
		{"azure base url required", AddModeSingle, func(f *ChannelForm) { f.Type = 3; f.BaseURL = ""; f.Other = `{"default":"2024-06-01"}` }, "Base URL 必填"},
		{"azure other required", AddModeSingle, func(f *ChannelForm) { f.Type = 3; f.BaseURL = "https://x"; f.Other = "" }, "other 附加配置"},
		{"custom base url required", AddModeSingle, func(f *ChannelForm) { f.Type = TypeCustom; f.BaseURL = "" }, "Base URL 必填"},
		{"fastgpt base url optional", AddModeSingle, func(f *ChannelForm) { f.Type = TypeFastGPT; f.BaseURL = "" }, ""},
		{"cloudflare other required", AddModeSingle, func(f *ChannelForm) { f.Type = TypeCloudflare; f.Other = "" }, "other 附加配置"},
		{"coze other required", AddModeSingle, func(f *ChannelForm) { f.Type = 49; f.Other = "" }, "other 附加配置"},
		{"xunfei other required", AddModeSingle, func(f *ChannelForm) { f.Type = TypeXunfei; f.Other = "" }, "other 附加配置"},
		{"vertex other must be json", AddModeSingle, func(f *ChannelForm) { f.Type = TypeVertexAi; f.Other = "us-central1" }, "部署地区"},
		{"vertex other needs default", AddModeSingle, func(f *ChannelForm) { f.Type = TypeVertexAi; f.Other = `{"x":"y"}` }, "default"},
		{"vertex json key valid", AddModeSingle, func(f *ChannelForm) {
			f.Type = TypeVertexAi
			f.Other = `{"default":"us-central1"}`
			f.Key = `{"type":"service_account","project_id":"p"}`
		}, ""},
		{"vertex json key invalid", AddModeSingle, func(f *ChannelForm) {
			f.Type = TypeVertexAi
			f.Other = `{"default":"us-central1"}`
			f.Key = `not-json`
		}, "JSON"},
		{"vertex api_key rejects batch", AddModeBatch, func(f *ChannelForm) {
			f.Type = TypeVertexAi
			f.Other = `{"default":"us-central1"}`
			f.Settings = `{"vertex_key_type":"api_key"}`
			f.Key = "k1\nk2"
		}, "不支持批量"},
		{"codex rejects batch", AddModeBatch, func(f *ChannelForm) {
			f.Type = TypeCodex
			f.Key = `{"access_token":"at","account_id":"acc"}`
		}, "Codex"},
		{"codex invalid credential", AddModeSingle, func(f *ChannelForm) {
			f.Type = TypeCodex
			f.Key = `{"access_token":"at"}`
		}, "account_id"},
		{"codex ok", AddModeSingle, func(f *ChannelForm) {
			f.Type = TypeCodex
			f.Key = `{"access_token":"at","account_id":"acc"}`
		}, ""},
		{"advanced custom requires config", AddModeSingle, func(f *ChannelForm) { f.Type = TypeAdvancedCustom }, "advanced_custom"},
		{"advanced custom relative needs base url", AddModeSingle, func(f *ChannelForm) {
			f.Type = TypeAdvancedCustom
			f.BaseURL = ""
			f.Settings = `{"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"/v1/chat/completions"}]}}`
		}, "Base URL 必填"},
		{"advanced custom absolute ok", AddModeSingle, func(f *ChannelForm) {
			f.Type = TypeAdvancedCustom
			f.BaseURL = ""
			f.Settings = `{"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"https://up.example.com/v1/chat/completions"}]}}`
		}, ""},
		{"advanced custom bad converter", AddModeSingle, func(f *ChannelForm) {
			f.Type = TypeAdvancedCustom
			f.Settings = `{"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/responses","upstream_path":"https://u/x","converter":"anthropic_messages_to_openai_chat_completions"}]}}`
		}, "converter"},
		{"model_mapping values must string", AddModeSingle, func(f *ChannelForm) { f.ModelMapping = `{"a":1}` }, "model_mapping"},
		{"model_mapping ok", AddModeSingle, func(f *ChannelForm) { f.ModelMapping = `{"a":"b"}` }, ""},
		{"status_code_mapping invalid range", AddModeSingle, func(f *ChannelForm) { f.StatusCodeMapping = `{"400":999}` }, "status_code_mapping"},
		{"status_code_mapping ok", AddModeSingle, func(f *ChannelForm) { f.StatusCodeMapping = `{"400":"500","429":503}` }, ""},
		{"setting must object", AddModeSingle, func(f *ChannelForm) { f.Setting = `[]` }, "setting"},
		{"remark too long", AddModeSingle, func(f *ChannelForm) { f.Remark = strings.Repeat("a", 256) }, "备注"},
		{"bad mode", "weird", func(f *ChannelForm) {}, "不支持的创建方式"},
		{"bad multi key strategy", AddModeMultiToSingle, func(f *ChannelForm) { f.Key = "a\nb" }, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := baseForm()
			tc.mutate(&f)
			r := &CreateRequest{Mode: tc.mode, MultiKeyMode: "random", Channel: f}
			r.Normalize()
			err := r.ValidateAll(true, true)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
	// 非法 multi key 策略
	r := &CreateRequest{Mode: AddModeMultiToSingle, MultiKeyMode: "weird", Channel: func() ChannelForm { f := baseForm(); f.Key = "a\nb"; return f }()}
	r.Normalize()
	if err := r.ValidateAll(true, true); err == nil || !strings.Contains(err.Error(), "多 key 策略") {
		t.Fatalf("bad strategy: %v", err)
	}
}

func TestNormalizeSettingsForType(t *testing.T) {
	// 非 Vertex 删除 vertex_key_type；Vertex 默认写 json
	if got := normalizeSettingsForType(1, `{"vertex_key_type":"json","force_format":true}`); strings.Contains(got, "vertex_key_type") {
		t.Fatalf("vertex_key_type should be removed for type 1: %s", got)
	}
	if got := normalizeSettingsForType(TypeVertexAi, `{}`); !strings.Contains(got, `"vertex_key_type":"json"`) {
		t.Fatalf("vertex_key_type default json: %s", got)
	}
	if got := normalizeSettingsForType(TypeCodex, `{"allow_service_tier":true,"disable_store":true}`); !strings.Contains(got, "allow_service_tier") || !strings.Contains(got, "disable_store") {
		t.Fatalf("codex settings: %s", got)
	}
	if got := normalizeSettingsForType(1, `{"allow_service_tier":true,"disable_store":true,"allow_inference_geo":true}`); !strings.Contains(got, "disable_store") || !strings.Contains(got, "allow_inference_geo") {
		t.Fatalf("type 1 settings: %s", got)
	}
	if got := normalizeSettingsForType(1, `{}`); !strings.Contains(got, `"upstream_model_update_check_enabled":false`) || !strings.Contains(got, `"disable_task_polling_sleep":false`) {
		t.Fatalf("type 1 defaults: %s", got)
	}
	if got := normalizeSettingsForType(3, `{}`); strings.Contains(got, "upstream_model_update") {
		t.Fatalf("type 3 should not have upstream model update: %s", got)
	}
	if got := normalizeSettingsForType(14, `{"allow_inference_geo":true,"allow_speed":true,"claude_beta_query":"x"}`); !strings.Contains(got, "allow_inference_geo") || !strings.Contains(got, "allow_speed") || !strings.Contains(got, "claude_beta_query") {
		t.Fatalf("anthropic settings: %s", got)
	}
	if got := normalizeSettingsForType(TypeVertexAi, `{"vertex_key_type":"api_key"}`); !strings.Contains(got, `"vertex_key_type":"api_key"`) {
		t.Fatalf("vertex api_key preserved: %s", got)
	}
}

func newSvc(t *testing.T) (*Service, *sqlite.Repos) {
	t.Helper()
	store, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	sqlDB, _ := store.DB.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := store.Migrate(); err != nil {
		t.Fatal(err)
	}
	repos := sqlite.NewRepos(store)
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	svc := &Service{
		Channels: repos.Channels, Tests: repos.Tests, PushJobs: repos.PushJobs, Audits: repos.Audits,
		Cipher: crypto.New(key), Timeout: 5 * time.Second, RetryMax: 3, RetryBaseSec: 1,
	}
	return svc, repos
}

func TestCreateModes(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	// single
	got, err := svc.Create(ctx, UpsertInput{OwnerId: 1, RootL1Id: 1, Mode: AddModeSingle, Channel: baseForm()}, 1)
	if err != nil || len(got) != 1 || got[0].IsMultiKey != 0 || got[0].AddMode != AddModeSingle {
		t.Fatalf("single: %v %+v", err, got)
	}
	if got[0].BaseUrl != "https://api.example.com" || got[0].GroupName != "default" {
		t.Fatalf("normalize: base=%q group=%q models=%q", got[0].BaseUrl, got[0].GroupName, got[0].Models)
	}
	if got[0].Models != "gpt-4o-mini,gpt-4o" {
		t.Fatalf("models should be normalized: %q", got[0].Models)
	}
	if !svc.Cipher.Ready() || got[0].KeyHint == "" || strings.Contains(got[0].KeyEnc, "sk-1234567890") {
		t.Fatalf("key not encrypted: %+v", got[0])
	}

	// batch：每行一个 key，开启前缀
	f := baseForm()
	f.Name = "batch-ch"
	f.Key = "sk-aaaaaaaa-1\n\nsk-bbbbbbbb-2\n"
	got, err = svc.Create(ctx, UpsertInput{OwnerId: 1, RootL1Id: 1, Mode: AddModeBatch, BatchAddSetKeyPrefix2Name: true, Channel: f}, 1)
	if err != nil || len(got) != 2 {
		t.Fatalf("batch: %v len=%d", err, len(got))
	}
	if got[0].Name != "batch-ch sk-aaaaa" || got[1].Name != "batch-ch sk-bbbbb" {
		t.Fatalf("batch names: %q %q", got[0].Name, got[1].Name)
	}
	if got[0].AddMode != AddModeBatch || got[0].IsMultiKey != 0 {
		t.Fatalf("batch flags: %+v", got[0])
	}
	// batch 不带前缀且多 key → 名称重复，拒绝
	f2 := baseForm()
	f2.Name = "dup-batch"
	f2.Key = "k1\nk2"
	if _, err := svc.Create(ctx, UpsertInput{OwnerId: 1, RootL1Id: 1, Mode: AddModeBatch, Channel: f2}, 1); err == nil || !strings.Contains(err.Error(), "重复") {
		t.Fatalf("batch dup names should fail: %v", err)
	}

	// multi_to_single：合并为一个多 key 渠道
	f3 := baseForm()
	f3.Name = "multi-ch"
	f3.Key = "k1\nk2\nk3\nk2"
	got, err = svc.Create(ctx, UpsertInput{OwnerId: 1, RootL1Id: 1, Mode: AddModeMultiToSingle, MultiKeyMode: MultiKeyPolling, Channel: f3}, 1)
	if err != nil || len(got) != 1 {
		t.Fatalf("multi: %v", err)
	}
	c := got[0]
	if c.IsMultiKey != 1 || c.MultiKeySize != 4 || c.MultiKeyStrategy != MultiKeyPolling || c.AddMode != AddModeMultiToSingle {
		t.Fatalf("multi flags: %+v", c)
	}
	plain, _ := svc.DecryptKey(c)
	if plain != "k1\nk2\nk3\nk2" {
		t.Fatalf("multi key plain=%q", plain)
	}
	if c.KeyHint != "****" && !strings.HasSuffix(c.KeyHint, "k2") {
		t.Fatalf("hint=%q", c.KeyHint)
	}
	if strings.ContainsAny(c.KeyHint, "\n\r") {
		t.Fatalf("hint should not contain newline: %q", c.KeyHint)
	}

	// Vertex JSON 批量：JSON 数组
	f4 := baseForm()
	f4.Name = "vertex-batch"
	f4.Type = TypeVertexAi
	f4.Other = `{"default":"us-central1"}`
	f4.Settings = `{"vertex_key_type":"json"}`
	f4.Key = `[{"type":"service_account","project_id":"p1"},{"type":"service_account","project_id":"p2"}]`
	got, err = svc.Create(ctx, UpsertInput{OwnerId: 1, RootL1Id: 1, Mode: AddModeMultiToSingle, Channel: f4}, 1)
	if err != nil || len(got) != 1 || got[0].MultiKeySize != 2 {
		t.Fatalf("vertex multi: %v %+v", err, got)
	}
	// Vertex JSON 非数组 → 报错
	f5 := f4
	f5.Name = "vertex-bad"
	f5.Key = `{"type":"service_account"}`
	if _, err := svc.Create(ctx, UpsertInput{OwnerId: 1, RootL1Id: 1, Mode: AddModeBatch, Channel: f5}, 1); err == nil || !strings.Contains(err.Error(), "JSON 数组") {
		t.Fatalf("vertex batch non-array should fail: %v", err)
	}

	// 未配置加密密钥拒绝保存
	svc.Cipher = crypto.New(nil)
	f6 := baseForm()
	f6.Name = "no-key"
	if _, err := svc.Create(ctx, UpsertInput{OwnerId: 1, RootL1Id: 1, Channel: f6}, 1); err == nil || !strings.Contains(err.Error(), "SUPPLY_ENCRYPTION_KEY") {
		t.Fatalf("cipher missing should fail: %v", err)
	}
}

func TestUpdateKeyModesAndPayloads(t *testing.T) {
	ctx := context.Background()
	svc, repos := newSvc(t)
	f := baseForm()
	f.Name = "upd"
	f.Key = "k1\nk2"
	created, err := svc.Create(ctx, UpsertInput{OwnerId: 1, RootL1Id: 1, Mode: AddModeMultiToSingle, Channel: f}, 1)
	if err != nil {
		t.Fatal(err)
	}
	c := created[0]
	c.Status = model.ChannelActive
	c.RemoteChannelId = 77
	c.RemoteKeyVersion = c.KeyVersion
	_ = repos.Channels.Update(ctx, c)

	// append 追加去重
	upd := UpsertInput{Channel: ChannelForm{Name: "upd", Type: TypeOpenAI, BaseURL: "https://api.example.com", Models: "gpt-4o-mini", Group: "default", Key: "k2\nk3", ModelMapping: `{"a":"b"}`}, KeyMode: "append"}
	got, err := svc.Update(ctx, c, upd, 1)
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := svc.DecryptKey(got)
	if plain != "k1\nk2\nk3" || got.MultiKeySize != 3 || got.KeyVersion != 2 {
		t.Fatalf("append: plain=%q size=%d ver=%d", plain, got.MultiKeySize, got.KeyVersion)
	}
	if got.Status != model.ChannelTested || got.LastTestOk != 0 {
		t.Fatalf("key change should demote active channel: %s", got.Status)
	}
	// replace 覆盖
	got, err = svc.Update(ctx, got, UpsertInput{Channel: ChannelForm{Name: "upd", Type: TypeOpenAI, BaseURL: "https://api.example.com", Models: "gpt-4o-mini", Group: "default", Key: "k9\nk10"}, KeyMode: "replace"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	plain, _ = svc.DecryptKey(got)
	if plain != "k9\nk10" || got.MultiKeySize != 2 {
		t.Fatalf("replace: plain=%q", plain)
	}
	// 不填 key：保持原 key
	got, err = svc.Update(ctx, got, UpsertInput{Channel: ChannelForm{Name: "upd", Type: TypeOpenAI, BaseURL: "https://api.example.com", Models: "gpt-4o-mini", Group: "default", Tag: "t"}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	plain, _ = svc.DecryptKey(got)
	if plain != "k9\nk10" || got.Tag != "t" || got.KeyVersion != 3 {
		t.Fatalf("keep key: plain=%q tag=%q ver=%d", plain, got.Tag, got.KeyVersion)
	}

	// 创建 payload：多 key 用 multi_to_single + strategy，不带 status
	cp := BuildCreatePayload(got, "k9\nk10")
	if cp.Mode != AddModeMultiToSingle || cp.MultiKeyMode != MultiKeyRandom || cp.Channel == nil {
		t.Fatalf("create payload: %+v", cp)
	}
	if cp.Channel.Status == nil || *cp.Channel.Status != 1 {
		t.Fatalf("create payload status: %+v", cp.Channel.Status)
	}
	if cp.Channel.BaseURL == nil || *cp.Channel.BaseURL != "https://api.example.com" {
		t.Fatalf("create payload base: %+v", cp.Channel.BaseURL)
	}
	if cp.Channel.Settings == nil || cp.Channel.Setting == nil {
		t.Fatalf("create payload setting/settings must be present")
	}

	// 更新 payload：不含 status；空字段显式传空串；includeKey 控制 key
	got.RemoteChannelId = 77
	up := BuildUpdatePayload(got, "k9\nk10", false)
	if up.Id != 77 || up.Status != nil || up.Key != "" {
		t.Fatalf("update payload: id=%d status=%v key=%q", up.Id, up.Status, up.Key)
	}
	if up.Tag == nil || *up.Tag != "t" || up.BaseURL == nil || *up.BaseURL != "https://api.example.com" {
		t.Fatalf("update payload fields: %+v", up)
	}
	up2 := BuildUpdatePayload(got, "k9\nk10", true)
	if up2.Key != "k9\nk10" {
		t.Fatalf("update payload includeKey: %q", up2.Key)
	}
	// 单 key 创建 payload 用 single
	single := baseForm()
	sc := &model.Channel{Name: "s", Type: TypeOpenAI, BaseUrl: "https://x", Models: "m", GroupName: "default", Setting: "{}", Settings: "{}", AutoBan: 1}
	sp := BuildCreatePayload(sc, "sk-1")
	if sp.Mode != AddModeSingle || sp.MultiKeyMode != "" || sp.Channel.Key != "sk-1" {
		t.Fatalf("single payload: %+v", sp)
	}
	_ = single
}

func TestFirstTestKeyAndSplit(t *testing.T) {
	if k := firstTestKey("a\nb"); k != "a" {
		t.Fatalf("first=%q", k)
	}
	if k := firstTestKey(`[{"a":1},"b"]`); k != `{"a":1}` {
		t.Fatalf("vertex first=%q", k)
	}
	if got := splitKeyLines(" a \n\n b "); len(got) != 2 {
		t.Fatalf("split=%v", got)
	}
}
