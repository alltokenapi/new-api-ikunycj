package channel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"api-supply-hub/backend/internal/crypto"
	"api-supply-hub/backend/internal/mainsite"
	"api-supply-hub/backend/internal/model"
)

// Service 渠道业务：CRUD、连通性测试、推送主站、启停/删除同步。
type Service struct {
	Channels     model.ChannelRepo
	Tests        model.ChannelTestRepo
	PushJobs     model.PushJobRepo
	Audits       model.AuditRepo
	Cipher       *crypto.Cipher
	Timeout      time.Duration
	RetryMax     int
	RetryBaseSec int
	// NewMainSiteClient 按当前主站配置构造客户端；由上层注入以便测试替换。
	NewMainSiteClient func(ctx context.Context) (*mainsite.Client, error)
}

// ---- 请求结构（与 new-api 渠道创建/编辑表单对齐）----

// UpsertInput 是渠道创建/编辑的统一输入。
// Mode / MultiKeyMode / BatchAddSetKeyPrefix2Name / Channel 与 new-api AddChannelRequest 对齐；
// OwnerId / RootL1Id / EndpointType 为 hub 侧附加字段。
type UpsertInput struct {
	OwnerId                   int64       `json:"-"`
	RootL1Id                  int64       `json:"-"`
	Mode                      string      `json:"mode"`
	MultiKeyMode              string      `json:"multi_key_mode"`
	BatchAddSetKeyPrefix2Name bool        `json:"batch_add_set_key_prefix_2_name"`
	Channel                   ChannelForm `json:"channel"`
	// 编辑多 key 渠道时：append 追加 / replace 覆盖（与 new-api key_mode 对齐）
	KeyMode      string `json:"key_mode"`
	EndpointType string `json:"endpoint_type"`
}

// ToCreateRequest 转为校验用的 CreateRequest（共用 Normalize/Validate）。
func (in *UpsertInput) ToCreateRequest() *CreateRequest {
	r := &CreateRequest{
		Mode:                      in.Mode,
		MultiKeyMode:              in.MultiKeyMode,
		BatchAddSetKeyPrefix2Name: in.BatchAddSetKeyPrefix2Name,
		Channel:                   in.Channel,
	}
	if in.EndpointType != "" {
		r.Channel.EndpointType = in.EndpointType
	}
	return r
}

// Create 创建渠道。支持 new-api 的三种方式：
//   - single：创建一个渠道
//   - multi_to_single：多 key 合并为一个渠道（is_multi_key，random/polling）
//   - batch：每行一个 key，分别创建多个渠道（可选以 key 前 8 位区分渠道名）
func (s *Service) Create(ctx context.Context, in UpsertInput, actorId int64) ([]*model.Channel, error) {
	if !s.Cipher.Ready() {
		return nil, crypto.ErrKeyMissing
	}
	req := in.ToCreateRequest()
	req.Normalize()
	if err := req.ValidateAll(true, true); err != nil {
		return nil, err
	}
	f := &req.Channel
	keys, err := extractKeys(f.Type, f.Settings, f.Key, req.Mode)
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, errors.New("API Key 必填")
	}

	type item struct {
		name      string
		key       string
		isMulti   bool
		multiSize int
		strategy  string
	}
	items := make([]item, 0, len(keys))
	switch req.Mode {
	case AddModeBatch:
		for _, k := range keys {
			name := strings.TrimSpace(f.Name)
			if req.BatchAddSetKeyPrefix2Name && len(keys) > 1 {
				prefix := k
				if len(prefix) > 8 {
					prefix = prefix[:8]
				}
				name = fmt.Sprintf("%s %s", name, prefix)
			}
			items = append(items, item{name: name, key: k})
		}
	case AddModeMultiToSingle:
		items = append(items, item{
			name: strings.TrimSpace(f.Name), key: strings.Join(keys, "\n"),
			isMulti: true, multiSize: len(keys), strategy: req.MultiKeyMode,
		})
	default:
		items = append(items, item{name: strings.TrimSpace(f.Name), key: keys[0]})
	}

	// 预检查重名（同归属下渠道名唯一）
	seen := map[string]bool{}
	for _, it := range items {
		if seen[it.name] {
			return nil, fmt.Errorf("批量创建时渠道名重复「%s」，请开启「以 Key 前缀区分渠道名」或修改渠道名称", it.name)
		}
		seen[it.name] = true
		if existing, _ := s.Channels.GetByOwnerAndName(ctx, in.OwnerId, it.name); existing != nil {
			return nil, fmt.Errorf("同归属下已存在同名渠道: %s", it.name)
		}
	}

	// Key 去重：同一次创建中的多个渠道之间、以及与 hub 已有渠道之间，均不允许出现重复 Key。
	// 多 key 合并渠道（multi_to_single）按单个 key 检查（与主站一致，存储为多行拼接）。
	usedKeys := map[string]bool{}
	for _, it := range items {
		itKeys := uniqueNonEmpty([]string{it.key})
		if it.isMulti {
			itKeys = uniqueNonEmpty(splitKeyLines(it.key))
		}
		for _, k := range itKeys {
			if usedKeys[k] {
				return nil, &KeyConflictError{Msg: "提交的多个渠道中存在重复的 API Key，不允许重复提交"}
			}
			usedKeys[k] = true
		}
		if err := s.checkHubKeyConflict(ctx, itKeys, 0, in.OwnerId); err != nil {
			return nil, err
		}
	}

	now := time.Now().Unix()
	created := make([]*model.Channel, 0, len(items))
	for _, it := range items {
		enc, err := s.Cipher.Encrypt(it.key)
		if err != nil {
			return nil, err
		}
		c := &model.Channel{
			OwnerId: in.OwnerId, RootL1Id: in.RootL1Id, Name: it.name, Type: f.Type,
			BaseUrl:            normalizeBaseURL(f.BaseURL),
			KeyEnc:             enc,
			KeyHint:            keyHint(it.key),
			KeyVersion:         1,
			OpenAIOrganization: strings.TrimSpace(f.OpenAIOrganization),
			Models:             f.Models,
			GroupName:          f.Group,
			Priority:           f.priority(),
			Weight:             f.weight(),
			ModelMapping:       strings.TrimSpace(f.ModelMapping),
			StatusCodeMapping:  strings.TrimSpace(f.StatusCodeMapping),
			ParamOverride:      strings.TrimSpace(f.ParamOverride),
			HeaderOverride:     strings.TrimSpace(f.HeaderOverride),
			Setting:            strings.TrimSpace(f.Setting),
			Settings:           strings.TrimSpace(f.Settings),
			Other:              strings.TrimSpace(f.Other),
			Tag:                strings.TrimSpace(f.Tag),
			AutoBan:            f.autoBan(),
			AddMode:            req.Mode,
			IsMultiKey:         boolInt(it.isMulti),
			MultiKeyStrategy:   it.strategy,
			MultiKeySize:       it.multiSize,
			BatchKeyPrefix:     boolInt(req.BatchAddSetKeyPrefix2Name),
			TestModel:          strings.TrimSpace(f.TestModel),
			EndpointType:       strings.TrimSpace(f.EndpointType),
			Remark:             strings.TrimSpace(f.Remark),
			Status:             model.ChannelDraft,
			TestSupported:      boolInt(TestSupported(f.Type)),
			CreatedBy:          actorId, CreatedAt: now, UpdatedAt: now,
		}
		if err := s.Channels.Create(ctx, c); err != nil {
			return nil, err
		}
		created = append(created, c)
	}
	s.audit(ctx, actorId, "channel.create", created[0].Id, map[string]any{
		"name": f.Name, "type": f.Type, "mode": req.Mode, "count": len(created),
	})
	return created, nil
}

// Update 编辑渠道。任何影响连通性的字段变化都会把已生效渠道降级为 tested，
// 要求重新测试通过后才能再次推送；key 为空表示不变。
func (s *Service) Update(ctx context.Context, c *model.Channel, in UpsertInput, actorId int64) (*model.Channel, error) {
	req := in.ToCreateRequest()
	req.Mode = AddModeSingle
	req.Normalize()
	// 编辑时 key 可留空：仅当填写了新 key 时校验 key 相关规则
	keyChanged := strings.TrimSpace(req.Channel.Key) != ""
	requireKey := keyChanged && c.IsMultiKey != 1
	if err := req.ValidateAll(requireKey, keyChanged); err != nil {
		return nil, err
	}
	f := &req.Channel
	name := strings.TrimSpace(f.Name)
	if name != c.Name {
		if existing, _ := s.Channels.GetByOwnerAndName(ctx, c.OwnerId, name); existing != nil && existing.Id != c.Id {
			return nil, fmt.Errorf("同归属下已存在同名渠道: %s", name)
		}
	}
	affected := false
	if f.Type != c.Type {
		c.Type = f.Type
		c.TestSupported = boolInt(TestSupported(f.Type))
		affected = true
	}
	setStr := func(dst *string, v string, sensitive bool) {
		v = strings.TrimSpace(v)
		if v != *dst {
			*dst = v
			if sensitive {
				affected = true
			}
		}
	}
	newBase := normalizeBaseURL(f.BaseURL)
	if newBase != c.BaseUrl {
		c.BaseUrl = newBase
		affected = true
	}
	if keyChanged {
		if !s.Cipher.Ready() {
			return nil, crypto.ErrKeyMissing
		}
		newKey, err := s.mergeKeys(c, f, in.KeyMode)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(newKey) != "" {
			if err := s.checkHubKeyConflict(ctx, channelKeys(c, newKey), c.Id, c.OwnerId); err != nil {
				return nil, err
			}
		}
		enc, err := s.Cipher.Encrypt(newKey)
		if err != nil {
			return nil, err
		}
		c.KeyEnc = enc
		c.KeyHint = keyHint(newKey)
		c.KeyVersion++
		if c.IsMultiKey == 1 {
			c.MultiKeySize = len(splitKeyLines(newKey))
		}
		affected = true
	}
	setStr(&c.Models, f.Models, true)
	if f.Group != "" {
		setStr(&c.GroupName, f.Group, true)
	}
	setStr(&c.OpenAIOrganization, f.OpenAIOrganization, true)
	setStr(&c.ModelMapping, f.ModelMapping, true)
	setStr(&c.StatusCodeMapping, f.StatusCodeMapping, true)
	setStr(&c.ParamOverride, f.ParamOverride, true)
	setStr(&c.HeaderOverride, f.HeaderOverride, true)
	setStr(&c.Setting, f.Setting, true)
	setStr(&c.Settings, f.Settings, true)
	setStr(&c.Other, f.Other, true)
	setStr(&c.TestModel, f.TestModel, true)
	setStr(&c.EndpointType, f.EndpointType, true)
	if c.Priority != f.priority() {
		c.Priority = f.priority()
	}
	if c.Weight != f.weight() {
		c.Weight = f.weight()
	}
	if c.AutoBan != f.autoBan() {
		c.AutoBan = f.autoBan()
	}
	c.Name = name
	c.Tag = strings.TrimSpace(f.Tag)
	c.Remark = strings.TrimSpace(f.Remark)
	// 影响连通的字段变化：已生效/推送中的渠道回到未测试状态。
	if affected && (c.Status == model.ChannelActive || c.Status == model.ChannelPushFailed || c.Status == model.ChannelPushing) {
		c.Status = model.ChannelTested
		c.LastTestOk = 0
		c.LastTestError = ""
		c.LastTestAt = 0
	}
	c.UpdatedAt = time.Now().Unix()
	if err := s.Channels.Update(ctx, c); err != nil {
		return nil, err
	}
	s.audit(ctx, actorId, "channel.update", c.Id, map[string]any{"affected": affected, "key_rotated": keyChanged})
	return c, nil
}

// mergeKeys 计算编辑后的完整 key 列表：
//   - 多 key 渠道且 key_mode=append：追加去重
//   - 其余情况（replace / 单 key）：直接使用新 key（多 key 用换行连接）
func (s *Service) mergeKeys(c *model.Channel, f *ChannelForm, keyMode string) (string, error) {
	if c.IsMultiKey != 1 {
		keys, err := extractKeys(f.Type, f.Settings, f.Key, AddModeSingle)
		if err != nil {
			return "", err
		}
		if len(keys) == 0 {
			return "", nil
		}
		return keys[0], nil
	}
	// 多 key：按 multi_to_single 规则解析（Vertex JSON 模式支持 JSON 数组，其余按行拆分）
	lines, err := extractKeys(f.Type, f.Settings, f.Key, AddModeMultiToSingle)
	if err != nil {
		return "", err
	}
	if len(lines) == 0 {
		return "", nil
	}
	if keyMode == "append" {
		oldKey, err := s.DecryptKey(c)
		if err != nil {
			return "", fmt.Errorf("原有 key 解密失败: %v", err)
		}
		existing := splitKeyLines(oldKey)
		seen := map[string]bool{}
		out := make([]string, 0, len(existing)+len(lines))
		for _, k := range existing {
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
		for _, k := range lines {
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
		return strings.Join(out, "\n"), nil
	}
	return strings.Join(lines, "\n"), nil
}

// DecryptKey 仅在测试/推送内部使用，不对外返回。
func (s *Service) DecryptKey(c *model.Channel) (string, error) {
	return s.Cipher.Decrypt(c.KeyEnc)
}

// ---- 连通性测试 ----

// Test 按默认规则测试单个模型（test_model → 模型列表第一个 → 兜底 gpt-4o-mini）。
func (s *Service) Test(ctx context.Context, c *model.Channel, actorId int64) (*TestResult, error) {
	return s.TestModel(ctx, c, actorId, "")
}

// TestModel 测试指定模型；model 为空时沿用默认规则。
// 判定规则：只要有一个模型测试通过，渠道即可提交主站（LastTestOk=1）；
// 之后测试其它模型失败不会清除已通过状态，也不会把渠道降级为失败。
func (s *Service) TestModel(ctx context.Context, c *model.Channel, actorId int64, modelName string) (*TestResult, error) {
	if !TestSupported(c.Type) {
		return nil, errors.New("该渠道类型不支持自动测试，可在页面确认后人工提交")
	}
	key, err := s.DecryptKey(c)
	if err != nil {
		return nil, fmt.Errorf("渠道 key 解密失败: %v", err)
	}
	testKey := firstTestKey(key)
	// 仅对尚未上线的渠道展示 testing 状态；已生效/已停用的渠道保持原状态。
	prePush := isPrePushStatus(c.Status)
	prevStatus := c.Status
	if prePush {
		c.Status = model.ChannelTesting
		c.UpdatedAt = time.Now().Unix()
		_ = s.Channels.Update(ctx, c)
	}

	in := TestInput{
		ChannelType: c.Type, BaseURL: c.BaseUrl, Key: testKey, OpenAIOrganization: c.OpenAIOrganization, Models: c.Models,
		TestModel: c.TestModel, EndpointType: c.EndpointType,
		Other: c.Other, Settings: c.Settings, Setting: c.Setting, ModelMapping: c.ModelMapping,
	}
	if m := strings.TrimSpace(modelName); m != "" {
		in.TestModel = m
	}
	res := TestChannel(ctx, in, s.Timeout)

	now := time.Now().Unix()
	rec := &model.ChannelTest{
		ChannelId: c.Id, Ok: boolInt(res.Ok), Model: res.Model, RequestPath: res.RequestPath,
		HttpStatus: res.HttpStatus, ResponseTimeMs: res.ResponseTimeMs, Error: res.Error, CreatedAt: now,
	}
	_ = s.Tests.Insert(ctx, rec)

	c.LastTestAt = now
	c.ResponseTimeMs = res.ResponseTimeMs
	if res.Ok {
		c.LastTestOk = 1
		c.LastTestError = ""
		if prePush {
			c.Status = model.ChannelTested
		}
	} else if c.LastTestOk == 0 {
		// 尚无任何模型通过时才标记失败；已有通过的模型时保留可提交状态与通过标记。
		c.LastTestError = res.Error
		if prePush {
			c.Status = model.ChannelFailedTest
		}
	} else if prePush && prevStatus == model.ChannelTested {
		// 已有模型通过：本次失败不降级，恢复为 tested。
		c.Status = model.ChannelTested
	}
	c.UpdatedAt = now
	if err := s.Channels.Update(ctx, c); err != nil {
		return res, err
	}
	s.audit(ctx, actorId, "channel.test", c.Id, map[string]any{"ok": res.Ok, "model": res.Model, "path": res.RequestPath})
	return res, nil
}

// isPrePushStatus 表示渠道尚未推送/生效，允许随测试结果在 draft/testing/tested/failed_test 间流转。
func isPrePushStatus(status string) bool {
	switch status {
	case model.ChannelDraft, model.ChannelTesting, model.ChannelTested, model.ChannelFailedTest:
		return true
	}
	return false
}

// ---- 推送主站 ----

// EnqueuePush 创建推送任务（创建或更新）。要求渠道已测试通过（不支持自动测试的类型除外，需人工确认）。
func (s *Service) EnqueuePush(ctx context.Context, c *model.Channel, action string, actorId int64, humanConfirmed bool) (*model.PushJob, error) {
	if c.Status == model.ChannelDisabled {
		return nil, errors.New("渠道已停用")
	}
	if c.Status == model.ChannelDraft || c.Status == model.ChannelFailedTest {
		return nil, errors.New("渠道尚未通过连通性测试")
	}
	if c.Status == model.ChannelTesting {
		return nil, errors.New("渠道测试进行中")
	}
	if !TestSupported(c.Type) && !humanConfirmed && c.LastTestOk == 0 {
		return nil, errors.New("该渠道类型不支持自动测试，需人工确认后提交")
	}
	if c.LastTestOk == 0 && TestSupported(c.Type) {
		return nil, errors.New("渠道尚未通过连通性测试")
	}
	if action == "" {
		if c.RemoteChannelId > 0 {
			action = model.PushActionUpdate
		} else {
			action = model.PushActionCreate
		}
	}
	now := time.Now().Unix()
	job := &model.PushJob{
		ChannelId: c.Id, Action: action, State: model.PushStatePending,
		Attempts: 0, NextRetryAt: now, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.PushJobs.Create(ctx, job); err != nil {
		return nil, err
	}
	s.audit(ctx, actorId, "channel.push.enqueue", c.Id, map[string]any{"job_id": job.Id, "action": action})
	return job, nil
}

// EnqueueStatus 启停同步：action=status，payload 为目标远程状态 1/2。
func (s *Service) EnqueueStatus(ctx context.Context, c *model.Channel, enable bool, actorId int64) (*model.PushJob, error) {
	if c.RemoteChannelId <= 0 {
		return nil, errors.New("渠道尚未推送主站，无需同步状态")
	}
	target := "1"
	if !enable {
		target = "2"
	}
	now := time.Now().Unix()
	job := &model.PushJob{
		ChannelId: c.Id, Action: model.PushActionStatus, Payload: target,
		State: model.PushStatePending, NextRetryAt: now, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.PushJobs.Create(ctx, job); err != nil {
		return nil, err
	}
	s.audit(ctx, actorId, "channel.status.enqueue", c.Id, map[string]any{"job_id": job.Id, "enable": enable})
	return job, nil
}

// EnqueueDelete 删除：已推送的渠道先入队删除任务，由执行器调用主站后删除本地记录。
func (s *Service) EnqueueDelete(ctx context.Context, c *model.Channel, actorId int64) (*model.PushJob, error) {
	if c.RemoteChannelId <= 0 {
		return nil, errors.New("渠道未推送主站，无法同步删除")
	}
	now := time.Now().Unix()
	job := &model.PushJob{
		ChannelId: c.Id, Action: model.PushActionDelete, State: model.PushStatePending,
		NextRetryAt: now, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.PushJobs.Create(ctx, job); err != nil {
		return nil, err
	}
	s.audit(ctx, actorId, "channel.delete.enqueue", c.Id, map[string]any{"job_id": job.Id})
	return job, nil
}

// RetryJob 人工重试失败的推送任务。
func (s *Service) RetryJob(ctx context.Context, job *model.PushJob, actorId int64) error {
	if job.State != model.PushStateFailed {
		return errors.New("只有失败的任务可以重试")
	}
	now := time.Now().Unix()
	job.State = model.PushStatePending
	job.Attempts = 0
	job.NextRetryAt = now
	job.LastError = ""
	job.FinishedAt = 0
	job.UpdatedAt = now
	s.audit(ctx, actorId, "channel.push.retry", job.ChannelId, map[string]any{"job_id": job.Id})
	return s.PushJobs.Update(ctx, job)
}

// ExecuteJob 执行一个推送任务（由调度器调用，也可在测试中直接调用）。
// 成功返回 nil，失败返回 error（调用方决定是否重试）。
func (s *Service) ExecuteJob(ctx context.Context, job *model.PushJob) error {
	c, err := s.Channels.GetByID(ctx, job.ChannelId)
	if err != nil {
		return fmt.Errorf("渠道不存在: %w", err)
	}
	cli, err := s.NewMainSiteClient(ctx)
	if err != nil {
		return err
	}
	switch job.Action {
	case model.PushActionCreate, model.PushActionUpdate:
		return s.pushChannel(ctx, cli, c, job)
	case model.PushActionStatus:
		return s.syncStatus(ctx, cli, c, job)
	case model.PushActionDelete:
		return s.syncDelete(ctx, cli, c, job)
	default:
		return fmt.Errorf("未知推送动作: %s", job.Action)
	}
}

// BuildCreatePayload 构造主站创建渠道请求（与 new-api 前端 transformFormDataToCreatePayload 对齐）。
func BuildCreatePayload(c *model.Channel, key string) mainsite.AddChannelRequest {
	f := formFromChannel(c)
	f.Key = key
	p := buildChannelPayload(f, true)
	mode := AddModeSingle
	req := mainsite.AddChannelRequest{Mode: mode, Channel: p}
	if c.IsMultiKey == 1 {
		req.Mode = AddModeMultiToSingle
		req.MultiKeyMode = c.MultiKeyStrategy
		if req.MultiKeyMode == "" {
			req.MultiKeyMode = MultiKeyRandom
		}
	}
	return req
}

// BuildUpdatePayload 构造主站更新渠道请求（与 new-api 前端 transformFormDataToUpdatePayload 对齐；不含 status）。
func BuildUpdatePayload(c *model.Channel, key string, includeKey bool) *mainsite.ChannelPayload {
	f := formFromChannel(c)
	if includeKey {
		f.Key = key
	}
	p := buildChannelPayload(f, false)
	p.Id = int(c.RemoteChannelId)
	if includeKey {
		p.Key = key
	}
	return p
}

func formFromChannel(c *model.Channel) *ChannelForm {
	autoBan := c.AutoBan
	if autoBan == 0 && c.AutoBan == 0 {
		autoBan = 0
	}
	prio := c.Priority
	weight := c.Weight
	return &ChannelForm{
		Name: c.Name, Type: c.Type, BaseURL: c.BaseUrl,
		OpenAIOrganization: c.OpenAIOrganization, Models: c.Models, Group: c.GroupName,
		ModelMapping: c.ModelMapping, Priority: &prio, Weight: &weight,
		TestModel: c.TestModel, AutoBan: &autoBan,
		StatusCodeMapping: c.StatusCodeMapping, Tag: c.Tag, Remark: c.Remark,
		Setting: c.Setting, ParamOverride: c.ParamOverride, HeaderOverride: c.HeaderOverride,
		Settings: c.Settings, Other: c.Other, EndpointType: c.EndpointType,
	}
}

func strPtrNilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	v := s
	return &v
}

func strPtr(s string) *string { v := s; return &v }

// buildChannelPayload 创建时空字段传 null；更新时显式传空串以便主站清空 GORM 字段。
func buildChannelPayload(f *ChannelForm, isCreate bool) *mainsite.ChannelPayload {
	nullable := func(s string) *string {
		if isCreate {
			return strPtrNilIfEmpty(s)
		}
		return strPtr(s)
	}
	status := 1
	p := &mainsite.ChannelPayload{
		Name:               f.Name,
		Type:               f.Type,
		Key:                f.Key,
		OpenAIOrganization: nullable(f.OpenAIOrganization),
		TestModel:          nullable(f.TestModel),
		Weight:             f.Weight,
		BaseURL:            nullable(normalizeBaseURL(f.BaseURL)),
		Other:              strPtr(f.Other),
		Models:             f.Models,
		Group:              f.Group,
		ModelMapping:       nullable(f.ModelMapping),
		StatusCodeMapping:  nullable(f.StatusCodeMapping),
		Priority:           f.Priority,
		AutoBan:            f.AutoBan,
		Tag:                nullable(f.Tag),
		Setting:            strPtr(f.Setting),
		ParamOverride:      nullable(f.ParamOverride),
		HeaderOverride:     nullable(f.HeaderOverride),
		Remark:             nullable(f.Remark),
		Settings:           strPtr(f.Settings),
	}
	if isCreate {
		p.Status = &status
	}
	return p
}

func (s *Service) pushChannel(ctx context.Context, cli *mainsite.Client, c *model.Channel, job *model.PushJob) error {
	key, err := s.DecryptKey(c)
	if err != nil {
		return fmt.Errorf("渠道 key 解密失败: %v", err)
	}
	now := time.Now().Unix()
	keys := channelKeys(c, key)
	// hub 内去重兜底（历史数据或并发场景）：同一 Key 不允许存在于多条 hub 渠道。
	if herr := s.checkHubKeyConflict(ctx, keys, c.Id, c.OwnerId); herr != nil {
		s.failChannel(c, herr, now)
		return herr
	}
	if c.RemoteChannelId <= 0 {
		attempts := 0
		if job != nil {
			attempts = job.Attempts
		}
		// 主站去重：已有渠道使用同一 Key（或同名但 Key 不同）则拒绝提交，不新建、不覆盖。
		// 仅当本次是失败重试（attempts>0）且主站存在同名同 Key 的唯一渠道时，视为上次已创建成功但未回查入库，沿用该渠道（幂等）。
		adoptId, cerr := s.resolveRemoteConflict(ctx, cli, c.Name, keys, 0, attempts > 0)
		if cerr != nil {
			s.failChannel(c, cerr, now)
			return cerr
		}
		if adoptId > 0 {
			c.RemoteChannelId = adoptId
		} else {
			req := BuildCreatePayload(c, key)
			if err := cli.AddChannel(ctx, req); err != nil {
				s.failChannel(c, err, now)
				return err
			}
			id, err := cli.FindChannelIDByName(ctx, c.Name)
			if err != nil {
				s.failChannel(c, err, now)
				return err
			}
			c.RemoteChannelId = id
		}
	} else {
		// 推送主站：新建后首次更新时带上 key（主站创建时用的就是当前 key），之后仅在 key 变更时带 key。
		includeKey := c.RemoteKeyVersion == 0 || c.KeyVersion > c.RemoteKeyVersion
		if includeKey {
			// 更新 Key 前做主站去重：排除当前渠道自身，其他渠道使用同一 Key 则拒绝。
			if _, cerr := s.resolveRemoteConflict(ctx, cli, c.Name, keys, c.RemoteChannelId, false); cerr != nil {
				s.failChannel(c, cerr, now)
				return cerr
			}
		}
		payload := BuildUpdatePayload(c, key, includeKey)
		if err := cli.UpdateChannel(ctx, payload); err != nil {
			s.failChannel(c, err, now)
			return err
		}
		c.RemoteKeyVersion = c.KeyVersion
	}
	c.Status = model.ChannelActive
	c.RemoteSyncedAt = now
	c.RemoteSyncError = ""
	c.UpdatedAt = now
	if err := s.Channels.Update(ctx, c); err != nil {
		return err
	}
	// 已生效渠道的抄表基线由 usage 服务在下一次拉取时建立。
	return nil
}

func (s *Service) syncStatus(ctx context.Context, cli *mainsite.Client, c *model.Channel, job *model.PushJob) error {
	status := 1
	if strings.TrimSpace(job.Payload) == "2" {
		status = 2
	}
	if err := cli.SetChannelStatus(ctx, c.RemoteChannelId, status); err != nil {
		return err
	}
	now := time.Now().Unix()
	if status == 2 {
		c.Status = model.ChannelDisabled
	} else {
		c.Status = model.ChannelActive
	}
	c.UpdatedAt = now
	return s.Channels.Update(ctx, c)
}

func (s *Service) syncDelete(ctx context.Context, cli *mainsite.Client, c *model.Channel, job *model.PushJob) error {
	if err := cli.DeleteChannel(ctx, c.RemoteChannelId); err != nil {
		// 主站已不存在时按成功处理。
		if ae, ok := err.(*mainsite.APIError); ok && ae.Status == 404 {
			_ = s.Channels.Delete(ctx, c.Id)
			return nil
		}
		return err
	}
	return s.Channels.Delete(ctx, c.Id)
}

func (s *Service) failChannel(c *model.Channel, err error, now int64) {
	c.RemoteSyncError = truncateStr(err.Error(), 512)
	c.UpdatedAt = now
	_ = s.Channels.Update(context.Background(), c)
}

// ---- key 拆分（与 new-api controller.AddChannel 对齐）----

// extractKeys 返回用于创建/测试/校验的 key 列表。
//   - single：整段 key（trim）
//   - batch / multi_to_single：Vertex JSON 模式按 JSON 数组解析，其余按行拆分
func extractKeys(channelType int, settingsJSON, key, mode string) ([]string, error) {
	key = strings.TrimSpace(key)
	if mode == AddModeSingle {
		if key == "" {
			return nil, nil
		}
		return []string{key}, nil
	}
	var settings map[string]any
	_ = json.Unmarshal([]byte(settingsJSON), &settings)
	if channelType == TypeVertexAi && vertexKeyType(settings) != "api_key" {
		return parseVertexArrayKeys(key)
	}
	return splitKeyLines(key), nil
}

func splitKeyLines(key string) []string {
	out := make([]string, 0)
	for _, line := range strings.Split(key, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// parseVertexArrayKeys 对应 new-api getVertexArrayKeys：批量/多 key 的 Vertex JSON 必须是 JSON 数组。
func parseVertexArrayKeys(key string) ([]string, error) {
	if key == "" {
		return nil, nil
	}
	var arr []any
	if err := json.Unmarshal([]byte(key), &arr); err != nil {
		return nil, errors.New("批量添加 Vertex AI 必须使用标准 JSON 数组格式，例如 [{key1}, {key2}...]，请检查输入: " + err.Error())
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		var s string
		switch v := item.(type) {
		case string:
			s = strings.TrimSpace(v)
		default:
			b, err := json.Marshal(v)
			if err != nil {
				return nil, fmt.Errorf("Vertex AI key JSON 编码失败: %v", err)
			}
			s = string(b)
		}
		if s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("批量添加 Vertex AI 的 keys 不能为空")
	}
	return out, nil
}

// keyHint 取最后一个 key 的尾号（多 key 时避免把换行拼进 hint）。
func keyHint(key string) string {
	parts := splitKeyLines(key)
	if len(parts) == 0 {
		return ""
	}
	return crypto.Hint(parts[len(parts)-1])
}

// firstTestKey 测试时使用第一个 key（多 key 渠道取首行 / Vertex JSON 数组首项）。
func firstTestKey(key string) string {
	key = strings.TrimSpace(key)
	if strings.HasPrefix(key, "[") {
		if arr, err := parseVertexArrayKeys(key); err == nil && len(arr) > 0 {
			return arr[0]
		}
	}
	if lines := splitKeyLines(key); len(lines) > 0 {
		return lines[0]
	}
	return key
}

// ---- 重试策略 ----

// NextRetryDelay 指数退避：base*2^(attempts-1)，上限 30 分钟。
func NextRetryDelay(attempts int, baseSec int) time.Duration {
	if baseSec <= 0 {
		baseSec = 60
	}
	d := time.Duration(baseSec) * time.Second
	for i := 1; i < attempts; i++ {
		d *= 2
		if d > 30*time.Minute {
			return 30 * time.Minute
		}
	}
	if d > 30*time.Minute {
		return 30 * time.Minute
	}
	return d
}

// IsRetryable 判断主站调用错误是否值得重试：仅网络错误、超时、5xx（及 429）重试；
// Key 重复等业务冲突不重试。
func IsRetryable(err error) bool {
	if err == nil {
		return false
	}
	if _, ok := err.(*KeyConflictError); ok {
		return false
	}
	if ae, ok := err.(*mainsite.APIError); ok {
		return ae.Retryable
	}
	return true
}

func (s *Service) audit(ctx context.Context, actorId int64, action string, targetId int64, detail map[string]any) {
	if s.Audits == nil {
		return
	}
	raw, _ := jsonMarshal(detail)
	_ = s.Audits.Insert(ctx, &model.AuditLog{
		ActorId: actorId, Action: action, TargetType: "channel", TargetId: targetId,
		Detail: string(raw), CreatedAt: time.Now().Unix(),
	})
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
