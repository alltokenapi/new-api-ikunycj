package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"api-supply-hub/backend/internal/auth"
	"api-supply-hub/backend/internal/channel"
	"api-supply-hub/backend/internal/model"
)

type channelView struct {
	Id                 int64  `json:"id"`
	OwnerId            int64  `json:"owner_id"`
	OwnerName          string `json:"owner_name,omitempty"`
	RootL1Id           int64  `json:"root_l1_id"`
	Name               string `json:"name"`
	Type               int    `json:"type"`
	BaseUrl            string `json:"base_url"`
	KeyHint            string `json:"key_hint"`
	KeyVersion         int    `json:"key_version"`
	OpenAIOrganization string `json:"openai_organization"`
	Models             string `json:"models"`
	Group              string `json:"group"`
	Priority           int64  `json:"priority"`
	Weight             int64  `json:"weight"`
	ModelMapping       string `json:"model_mapping"`
	StatusCodeMapping  string `json:"status_code_mapping"`
	ParamOverride      string `json:"param_override"`
	HeaderOverride     string `json:"header_override"`
	Setting            string `json:"setting"`
	Settings           string `json:"settings"`
	Other              string `json:"other"`
	Tag                string `json:"tag"`
	AutoBan            int    `json:"auto_ban"`
	AddMode            string `json:"add_mode"`
	IsMultiKey         bool   `json:"is_multi_key"`
	MultiKeyStrategy   string `json:"multi_key_strategy"`
	MultiKeySize       int    `json:"multi_key_size"`
	TestModel          string `json:"test_model"`
	EndpointType       string `json:"endpoint_type"`
	Remark             string `json:"remark"`
	Status             string `json:"status"`
	TestSupported      bool   `json:"test_supported"`
	LastTestOk         bool   `json:"last_test_ok"`
	LastTestError      string `json:"last_test_error"`
	LastTestAt         int64  `json:"last_test_at"`
	ResponseTimeMs     int    `json:"response_time_ms"`
	RemoteChannelId    int64  `json:"remote_channel_id"`
	RemoteSyncedAt     int64  `json:"remote_synced_at"`
	RemoteSyncError    string `json:"remote_sync_error"`
	CreatedAt          int64  `json:"created_at"`
	UpdatedAt          int64  `json:"updated_at"`
}

func channelViewOf(c *model.Channel) channelView {
	return channelView{
		Id: c.Id, OwnerId: c.OwnerId, RootL1Id: c.RootL1Id, Name: c.Name, Type: c.Type,
		BaseUrl: c.BaseUrl, KeyHint: c.KeyHint, KeyVersion: c.KeyVersion,
		OpenAIOrganization: c.OpenAIOrganization, Models: c.Models,
		Group: c.GroupName, Priority: c.Priority, Weight: c.Weight,
		ModelMapping: c.ModelMapping, StatusCodeMapping: c.StatusCodeMapping,
		ParamOverride: c.ParamOverride, HeaderOverride: c.HeaderOverride,
		Setting: c.Setting, Settings: c.Settings, Other: c.Other, Tag: c.Tag,
		AutoBan: c.AutoBan, AddMode: c.AddMode, IsMultiKey: c.IsMultiKey == 1,
		MultiKeyStrategy: c.MultiKeyStrategy, MultiKeySize: c.MultiKeySize,
		TestModel: c.TestModel, EndpointType: c.EndpointType, Remark: c.Remark,
		Status: c.Status, TestSupported: c.TestSupported == 1,
		LastTestOk: c.LastTestOk == 1, LastTestError: c.LastTestError, LastTestAt: c.LastTestAt,
		ResponseTimeMs: c.ResponseTimeMs, RemoteChannelId: c.RemoteChannelId,
		RemoteSyncedAt: c.RemoteSyncedAt, RemoteSyncError: c.RemoteSyncError,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

// canAccessChannel 校验当前用户是否能操作渠道：超管全部；一级：自己+下级；二级：仅自己。
func (s *Server) canAccessChannel(u *model.User, c *model.Channel) bool {
	if u == nil || c == nil {
		return false
	}
	switch u.Role {
	case model.RoleSuperAdmin:
		return true
	case model.RoleSupplierL1:
		return c.RootL1Id == u.Id || c.OwnerId == u.Id
	case model.RoleSupplierL2:
		return c.OwnerId == u.Id
	}
	return false
}

func (s *Server) visibleChannelFilter(u *model.User, c *gin.Context) model.ChannelFilter {
	f := model.ChannelFilter{Keyword: strings.TrimSpace(c.Query("keyword")), Status: strings.TrimSpace(c.Query("status"))}
	switch u.Role {
	case model.RoleSuperAdmin:
		if v := c.Query("owner_id"); v != "" {
			if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
				f.OwnerIds = []int64{id}
			}
		}
	case model.RoleSupplierL1:
		f.RootL1Id = u.Id
	case model.RoleSupplierL2:
		f.OwnerIds = []int64{u.Id}
	}
	return f
}

func (s *Server) listChannels(c *gin.Context) {
	u := currentUser(c)
	offset, limit, page := pageParams(c)
	f := s.visibleChannelFilter(u, c)
	f.Offset, f.Limit = offset, limit
	ctx := c.Request.Context()
	list, total, err := s.Repos.Channels.List(ctx, f)
	if err != nil {
		failErr(c, err)
		return
	}
	owners := map[int64]string{}
	items := make([]channelView, 0, len(list))
	for _, ch := range list {
		v := channelViewOf(ch)
		if _, seen := owners[ch.OwnerId]; !seen {
			if ou, err := s.Repos.Users.GetByID(ctx, ch.OwnerId); err == nil && ou != nil {
				owners[ch.OwnerId] = ou.Username
			} else {
				owners[ch.OwnerId] = ""
			}
		}
		v.OwnerName = owners[ch.OwnerId]
		items = append(items, v)
	}
	ok(c, gin.H{"items": items, "total": total, "page": page, "page_size": limit})
}

func (s *Server) createChannel(c *gin.Context) {
	u := currentUser(c)
	var req channelUpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	ownerId := u.Id
	rootL1Id := u.Id
	if u.Role == model.RoleSupplierL2 {
		rootL1Id = u.RootL1Id
	}
	if u.Role == model.RoleSuperAdmin && req.OwnerId > 0 {
		ou, err := s.Repos.Users.GetByID(c.Request.Context(), req.OwnerId)
		if err != nil || (ou.Role != model.RoleSupplierL1 && ou.Role != model.RoleSupplierL2) {
			fail(c, http.StatusBadRequest, "指定的 owner_id 不是供应商")
			return
		}
		ownerId = ou.Id
		rootL1Id = ou.RootL1Id
		if ou.Role == model.RoleSupplierL1 {
			rootL1Id = ou.Id
		}
	} else if u.Role == model.RoleSupplierL1 && req.OwnerId > 0 && req.OwnerId != u.Id {
		// 一级可以为自己的二级创建渠道
		ou, err := s.Repos.Users.GetByID(c.Request.Context(), req.OwnerId)
		if err != nil || ou.Role != model.RoleSupplierL2 || ou.ParentId != u.Id {
			fail(c, http.StatusForbidden, "只能为自己的下级创建渠道")
			return
		}
		ownerId = ou.Id
		rootL1Id = u.Id
	}
	in := req.toUpsertInput()
	in.OwnerId, in.RootL1Id = ownerId, rootL1Id
	created, err := s.Channel.Create(c.Request.Context(), in, u.Id)
	if err != nil {
		failErr(c, err)
		return
	}
	views := make([]channelView, 0, len(created))
	for _, ch := range created {
		views = append(views, channelViewOf(ch))
	}
	// 兼容旧前端：单个创建时返回渠道对象（含 id 等字段）；批量创建时 items 为全部渠道，channel 为首个。
	first := channelViewOf(created[0])
	ok(c, gin.H{
		"id": first.Id, "channel": first,
		"items": views, "count": len(views),
	})
}

// channelUpsertRequest 接收 new-api 渠道表单（与前端 transformFormDataToCreatePayload 对齐）。
// 兼容旧的扁平字段：既支持 {mode, channel:{...}} 也支持直接平铺 channel 字段。
type channelUpsertRequest struct {
	OwnerId                   int64                `json:"owner_id"`
	Mode                      string               `json:"mode"`
	MultiKeyMode              string               `json:"multi_key_mode"`
	MultiKeyStrategy          string               `json:"multi_key_strategy"`
	MultiKeyType              string               `json:"multi_key_type"`
	BatchAddSetKeyPrefix2Name bool                 `json:"batch_add_set_key_prefix_2_name"`
	KeyMode                   string               `json:"key_mode"`
	EndpointType              string               `json:"endpoint_type"`
	Channel                   *channel.ChannelForm `json:"channel"`
	// 扁平字段（旧接口兼容 / 便捷调用）
	Name               string `json:"name"`
	Type               int    `json:"type"`
	BaseUrl            string `json:"base_url"`
	Key                string `json:"key"`
	OpenAIOrganization string `json:"openai_organization"`
	Models             string `json:"models"`
	Group              string `json:"group"`
	Priority           *int64 `json:"priority"`
	Weight             *int64 `json:"weight"`
	ModelMapping       string `json:"model_mapping"`
	StatusCodeMapping  string `json:"status_code_mapping"`
	ParamOverride      string `json:"param_override"`
	HeaderOverride     string `json:"header_override"`
	Setting            string `json:"setting"`
	Settings           string `json:"settings"`
	Other              string `json:"other"`
	Tag                string `json:"tag"`
	AutoBan            *int   `json:"auto_ban"`
	Status             *int   `json:"status"`
	TestModel          string `json:"test_model"`
	Remark             string `json:"remark"`
	// 旧字段：endpoint_type 可在顶层或 channel 内
}

func (req *channelUpsertRequest) toUpsertInput() channel.UpsertInput {
	var f channel.ChannelForm
	if req.Channel != nil {
		f = *req.Channel
	}
	if f.Name == "" {
		f.Name = req.Name
	}
	if f.Type == 0 {
		f.Type = req.Type
	}
	if f.BaseURL == "" {
		f.BaseURL = req.BaseUrl
	}
	if f.Key == "" {
		f.Key = req.Key
	}
	if f.OpenAIOrganization == "" {
		f.OpenAIOrganization = req.OpenAIOrganization
	}
	if f.Models == "" {
		f.Models = req.Models
	}
	if f.Group == "" {
		f.Group = req.Group
	}
	if f.Priority == nil {
		f.Priority = req.Priority
	}
	if f.Weight == nil {
		f.Weight = req.Weight
	}
	if f.ModelMapping == "" {
		f.ModelMapping = req.ModelMapping
	}
	if f.StatusCodeMapping == "" {
		f.StatusCodeMapping = req.StatusCodeMapping
	}
	if f.ParamOverride == "" {
		f.ParamOverride = req.ParamOverride
	}
	if f.HeaderOverride == "" {
		f.HeaderOverride = req.HeaderOverride
	}
	if f.Setting == "" {
		f.Setting = req.Setting
	}
	if f.Settings == "" {
		f.Settings = req.Settings
	}
	if f.Other == "" {
		f.Other = req.Other
	}
	if f.Tag == "" {
		f.Tag = req.Tag
	}
	if f.AutoBan == nil {
		f.AutoBan = req.AutoBan
	}
	if f.Status == nil && req.Status != nil {
		f.Status = req.Status
	}
	if f.TestModel == "" {
		f.TestModel = req.TestModel
	}
	if f.Remark == "" {
		f.Remark = req.Remark
	}
	mode := req.Mode
	if mode == "" {
		mode = channel.AddModeSingle
	}
	multiMode := req.MultiKeyMode
	if multiMode == "" {
		multiMode = req.MultiKeyStrategy
	}
	if multiMode == "" {
		multiMode = req.MultiKeyType
	}
	endpoint := req.EndpointType
	if endpoint == "" {
		endpoint = f.EndpointType
	}
	return channel.UpsertInput{
		Mode: mode, MultiKeyMode: multiMode,
		BatchAddSetKeyPrefix2Name: req.BatchAddSetKeyPrefix2Name,
		Channel:                   f, KeyMode: req.KeyMode, EndpointType: endpoint,
	}
}

func (s *Server) getChannel(c *gin.Context) {
	id, okID := pathID(c)
	if !okID {
		return
	}
	ch, err := s.Repos.Channels.GetByID(c.Request.Context(), id)
	if err != nil {
		fail(c, http.StatusNotFound, "渠道不存在")
		return
	}
	if !s.canAccessChannel(currentUser(c), ch) {
		fail(c, http.StatusForbidden, auth.ErrForbidden.Error())
		return
	}
	ok(c, channelViewOf(ch))
}

func (s *Server) updateChannel(c *gin.Context) {
	id, okID := pathID(c)
	if !okID {
		return
	}
	ctx := c.Request.Context()
	ch, err := s.Repos.Channels.GetByID(ctx, id)
	if err != nil {
		fail(c, http.StatusNotFound, "渠道不存在")
		return
	}
	u := currentUser(c)
	if !s.canAccessChannel(u, ch) {
		fail(c, http.StatusForbidden, auth.ErrForbidden.Error())
		return
	}
	var req channelUpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	in := req.toUpsertInput()
	updated, err := s.Channel.Update(ctx, ch, in, u.Id)
	if err != nil {
		failErr(c, err)
		return
	}
	ok(c, channelViewOf(updated))
}

func (s *Server) deleteChannel(c *gin.Context) {
	id, okID := pathID(c)
	if !okID {
		return
	}
	ctx := c.Request.Context()
	ch, err := s.Repos.Channels.GetByID(ctx, id)
	if err != nil {
		fail(c, http.StatusNotFound, "渠道不存在")
		return
	}
	u := currentUser(c)
	if !s.canAccessChannel(u, ch) {
		fail(c, http.StatusForbidden, auth.ErrForbidden.Error())
		return
	}
	// 已生效渠道：先入队主站删除任务
	if ch.RemoteChannelId > 0 {
		job, err := s.Channel.EnqueueDelete(ctx, ch, u.Id)
		if err != nil {
			failErr(c, err)
			return
		}
		ok(c, gin.H{"job_id": job.Id, "pending_delete": true})
		return
	}
	if err := s.Repos.Channels.Delete(ctx, ch.Id); err != nil {
		failErr(c, err)
		return
	}
	s.audit(c, "channel.delete", "channel", ch.Id, map[string]any{"name": ch.Name})
	ok(c, nil)
}

func (s *Server) testChannel(c *gin.Context) {
	id, okID := pathID(c)
	if !okID {
		return
	}
	ctx := c.Request.Context()
	ch, err := s.Repos.Channels.GetByID(ctx, id)
	if err != nil {
		fail(c, http.StatusNotFound, "渠道不存在")
		return
	}
	u := currentUser(c)
	if !s.canAccessChannel(u, ch) {
		fail(c, http.StatusForbidden, auth.ErrForbidden.Error())
		return
	}
	var req struct {
		Model string `json:"model"`
	}
	_ = c.ShouldBindJSON(&req)
	res, err := s.Channel.TestModel(ctx, ch, u.Id, req.Model)
	if err != nil {
		failErr(c, err)
		return
	}
	ok(c, gin.H{
		"ok": res.Ok, "model": res.Model, "request_path": res.RequestPath,
		"http_status": res.HttpStatus, "response_time_ms": res.ResponseTimeMs, "error": res.Error,
		"channel": channelViewOf(ch),
	})
}

func (s *Server) listChannelTests(c *gin.Context) {
	id, okID := pathID(c)
	if !okID {
		return
	}
	ctx := c.Request.Context()
	ch, err := s.Repos.Channels.GetByID(ctx, id)
	if err != nil {
		fail(c, http.StatusNotFound, "渠道不存在")
		return
	}
	if !s.canAccessChannel(currentUser(c), ch) {
		fail(c, http.StatusForbidden, auth.ErrForbidden.Error())
		return
	}
	list, err := s.Repos.Tests.ListByChannel(ctx, ch.Id, 20)
	if err != nil {
		failErr(c, err)
		return
	}
	ok(c, gin.H{"items": list})
}

func (s *Server) pushChannel(c *gin.Context) {
	// 提交主站仅管理员可操作，供应商（一级/二级）不允许
	if !requireSuperAdmin(c) {
		return
	}
	id, okID := pathID(c)
	if !okID {
		return
	}
	ctx := c.Request.Context()
	ch, err := s.Repos.Channels.GetByID(ctx, id)
	if err != nil {
		fail(c, http.StatusNotFound, "渠道不存在")
		return
	}
	u := currentUser(c)
	if !s.canAccessChannel(u, ch) {
		fail(c, http.StatusForbidden, auth.ErrForbidden.Error())
		return
	}
	var req struct {
		HumanConfirmed bool `json:"human_confirmed"`
	}
	_ = c.ShouldBindJSON(&req)
	job, err := s.Channel.EnqueuePush(ctx, ch, "", u.Id, req.HumanConfirmed)
	if err != nil {
		failErr(c, err)
		return
	}
	// 未通过自动测试但不支持测试的类型，标记为推送中
	if ch.Status == model.ChannelTested || ch.Status == model.ChannelPushFailed {
		ch.Status = model.ChannelPushing
		ch.UpdatedAt = time.Now().Unix()
		_ = s.Repos.Channels.Update(ctx, ch)
	}
	ok(c, gin.H{"job_id": job.Id, "action": job.Action})
}

func (s *Server) setChannelStatus(c *gin.Context) {
	id, okID := pathID(c)
	if !okID {
		return
	}
	ctx := c.Request.Context()
	ch, err := s.Repos.Channels.GetByID(ctx, id)
	if err != nil {
		fail(c, http.StatusNotFound, "渠道不存在")
		return
	}
	u := currentUser(c)
	if !s.canAccessChannel(u, ch) {
		fail(c, http.StatusForbidden, auth.ErrForbidden.Error())
		return
	}
	var req struct {
		Status int `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || (req.Status != 1 && req.Status != 2) {
		fail(c, http.StatusBadRequest, "status 只能为 1 或 2")
		return
	}
	if ch.RemoteChannelId <= 0 {
		// 尚未推送主站：仅改本地状态
		if req.Status == 2 {
			ch.Status = model.ChannelDisabled
		} else if ch.LastTestOk == 1 {
			ch.Status = model.ChannelTested
		} else {
			ch.Status = model.ChannelDraft
		}
		ch.UpdatedAt = time.Now().Unix()
		if err := s.Repos.Channels.Update(ctx, ch); err != nil {
			failErr(c, err)
			return
		}
		ok(c, channelViewOf(ch))
		return
	}
	job, err := s.Channel.EnqueueStatus(ctx, ch, req.Status == 1, u.Id)
	if err != nil {
		failErr(c, err)
		return
	}
	ok(c, gin.H{"job_id": job.Id})
}

func (s *Server) listChannelPushJobs(c *gin.Context) {
	id, okID := pathID(c)
	if !okID {
		return
	}
	ctx := c.Request.Context()
	ch, err := s.Repos.Channels.GetByID(ctx, id)
	if err != nil {
		fail(c, http.StatusNotFound, "渠道不存在")
		return
	}
	if !s.canAccessChannel(currentUser(c), ch) {
		fail(c, http.StatusForbidden, auth.ErrForbidden.Error())
		return
	}
	list, err := s.Repos.PushJobs.ListByChannel(ctx, ch.Id, 20)
	if err != nil {
		failErr(c, err)
		return
	}
	ok(c, gin.H{"items": list})
}

func (s *Server) retryPushJob(c *gin.Context) {
	// 重试推送任务等同提交主站，仅管理员可操作
	if !requireSuperAdmin(c) {
		return
	}
	id, okID := pathID(c)
	if !okID {
		return
	}
	ctx := c.Request.Context()
	job, err := s.Repos.PushJobs.GetByID(ctx, id)
	if err != nil {
		fail(c, http.StatusNotFound, "任务不存在")
		return
	}
	ch, err := s.Repos.Channels.GetByID(ctx, job.ChannelId)
	if err != nil {
		fail(c, http.StatusNotFound, "渠道不存在")
		return
	}
	u := currentUser(c)
	if !s.canAccessChannel(u, ch) {
		fail(c, http.StatusForbidden, auth.ErrForbidden.Error())
		return
	}
	if err := s.Channel.RetryJob(ctx, job, u.Id); err != nil {
		failErr(c, err)
		return
	}
	ok(c, job)
}

// channelTypeModels 代理由主站 GET /api/models 提供的「按渠道类型分组的模型候选」。
// 主站该接口要求管理员/用户 token（UserAuth），故由 hub 后端用已配置的主站管理员凭证转发，
// 前端不接触主站 token。返回 data: { "<type>": ["model", ...] }，仅保留供新建/编辑渠道时点选，
// 用户仍可自由输入任意模型名。
func (s *Server) channelTypeModels(c *gin.Context) {
	if s.ClientForMainSite == nil {
		fail(c, http.StatusServiceUnavailable, "主站客户端未配置")
		return
	}
	cli, err := s.ClientForMainSite(c.Request.Context())
	if err != nil {
		failErr(c, err)
		return
	}
	models, err := cli.ChannelModels(c.Request.Context())
	if err != nil {
		fail(c, http.StatusBadGateway, "获取主站模型候选失败: "+err.Error())
		return
	}
	// 主站返回 map[int][]string，JSON key 为字符串；原样透传，前端按 type 取用。
	ok(c, models)
}
