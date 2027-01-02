package controller

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/service/supply"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ---- 公共辅助 ----

func supplyParseIdParam(c *gin.Context, name string) (int64, bool) {
	raw := c.Param(name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "无效的 id 参数")
		return 0, false
	}
	return id, true
}

func supplyActorId(c *gin.Context) int64 {
	return int64(c.GetInt("id"))
}

func supplyPage(c *gin.Context) (offset, limit int) {
	pageInfo := common.GetPageQuery(c)
	if pageInfo.PageSize <= 0 {
		pageInfo.PageSize = 20
	}
	if pageInfo.PageSize > 100 {
		pageInfo.PageSize = 100
	}
	return pageInfo.GetStartIdx(), pageInfo.PageSize
}

func supplyPageResult(c *gin.Context, items any, total int64) {
	pageInfo := common.GetPageQuery(c)
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(items)
	common.ApiSuccess(c, pageInfo)
}

// ---- 上游连接 ----

type supplyUpstreamView struct {
	*model.SupplyUpstream
	OpenIssues   int64 `json:"open_issues"`
	BindingCount int64 `json:"binding_count"`
	EncryptReady bool  `json:"encrypt_ready"`
}

func buildUpstreamView(u *model.SupplyUpstream) *supplyUpstreamView {
	v := &supplyUpstreamView{SupplyUpstream: u, EncryptReady: supply.CredentialKeyConfigured()}
	if issues, err := model.CountOpenSupplyIssues(u.Id); err == nil {
		v.OpenIssues = issues
	}
	if count, err := model.CountSupplyBindingsByUpstream(u.Id, false); err == nil {
		v.BindingCount = count
	}
	return v
}

// GetSupplyUpstreams 列出上游连接（仅返回 token_hint，不返回凭据）。
func GetSupplyUpstreams(c *gin.Context) {
	list, err := model.ListSupplyUpstreams()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	views := make([]*supplyUpstreamView, 0, len(list))
	for _, u := range list {
		views = append(views, buildUpstreamView(u))
	}
	common.ApiSuccess(c, views)
}

// GetSupplyUpstream 上游详情。
func GetSupplyUpstream(c *gin.Context) {
	id, ok := supplyParseIdParam(c, "id")
	if !ok {
		return
	}
	u, err := model.GetSupplyUpstreamById(id)
	if err != nil {
		common.ApiErrorMsg(c, "上游不存在")
		return
	}
	view := buildUpstreamView(u)
	phases, _ := model.CountSupplyBindingsByPhase(u.Id)
	common.ApiSuccess(c, gin.H{
		"upstream":        view,
		"phase_counts":    phases,
		"has_credentials": u.TokenEnc != "" || u.PasswordEnc != "",
	})
}

type supplyUpstreamUpsertRequest struct {
	Name               string  `json:"name"`
	Endpoint           string  `json:"endpoint"`
	AuthType           string  `json:"auth_type"`
	Token              string  `json:"token"`
	UserIdHeader       int64   `json:"user_id_header"`
	MinIntervalSeconds *int    `json:"min_interval_seconds"`
	Mode               string  `json:"mode"`
	Remark             *string `json:"remark"`
	// DefaultChannelSetting 上游默认建渠道设置（白名单字段，见设计 §4.4）
	DefaultChannelSetting map[string]any `json:"default_channel_setting"`
	// SkipValidationOnUpdate 仅更新本地元数据时使用（如只改 remark/mode）
	SkipValidation bool `json:"-"`
}

func validateUpstreamMode(mode string) (string, error) {
	mode = strings.TrimSpace(strings.ToLower(mode))
	switch mode {
	case "":
		return "open", nil
	case "open", "read_only", "paused", "closed":
		return mode, nil
	default:
		return "", fmt.Errorf("无效的 mode: %s（可选 open/read_only/paused/closed）", mode)
	}
}

func probeUpstream(endpoint, token string, userIdHeader int64) (*supply.SelfInfo, *supply.StatusInfo, error) {
	st := supply.GetSupplySetting()
	client, err := supply.NewUpstreamClient(supply.UpstreamClientConfig{
		Endpoint:        endpoint,
		Token:           token,
		UserIdHeader:    userIdHeader,
		Timeout:         time.Duration(st.RequestTimeoutSeconds) * time.Second,
		AllowPrivate:    st.AllowPrivateUpstream,
		MinRequestGapMs: st.MinRequestIntervalMs,
	})
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(st.RequestTimeoutSeconds)*time.Second+5*time.Second)
	defer cancel()
	self, err := client.Self(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("校验上游访问令牌失败: %v", err)
	}
	if self.Role < common.RoleAdminUser {
		return nil, nil, fmt.Errorf("上游账号 %s 角色为 %d，需要管理员（role >= %d）", self.Username, self.Role, common.RoleAdminUser)
	}
	if self.Status != 0 && self.Status != common.UserStatusEnabled {
		return nil, nil, fmt.Errorf("上游账号 %s 已被禁用", self.Username)
	}
	statusInfo, err := client.Status(ctx)
	if err != nil {
		var unitErr *supply.UnitInvalidError
		if errors.As(err, &unitErr) {
			return nil, nil, err
		}
		return nil, nil, fmt.Errorf("读取上游状态失败: %v", err)
	}
	return self, statusInfo, nil
}

// CreateSupplyUpstream 新建上游连接：校验 Self/Status（quota_per_unit 必须为正整数）后落库。
func CreateSupplyUpstream(c *gin.Context) {
	var req supplyUpstreamUpsertRequest
	if err := common.UnmarshalBodyReusable(c, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		common.ApiErrorMsg(c, "上游名称不能为空")
		return
	}
	if len(req.Name) > 128 {
		common.ApiErrorMsg(c, "上游名称过长（最多 128 字符）")
		return
	}
	authType := strings.ToLower(strings.TrimSpace(req.AuthType))
	if authType == "" {
		authType = "token"
	}
	if authType != "token" {
		common.ApiErrorMsg(c, "一期仅支持 Access Token 接入（auth_type=token）")
		return
	}
	req.Token = strings.TrimSpace(req.Token)
	if req.Token == "" {
		common.ApiErrorMsg(c, "访问令牌不能为空")
		return
	}
	if !supply.CredentialKeyConfigured() {
		common.ApiErrorMsg(c, "未配置凭据加密密钥：请设置环境变量 SUPPLY_ENCRYPTION_KEY 或 CRYPTO_SECRET（或 SESSION_SECRET）后再保存上游凭证")
		return
	}
	if _, err := model.GetSupplyUpstreamByName(req.Name); err == nil {
		common.ApiErrorMsg(c, "上游名称已存在")
		return
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		common.ApiError(c, err)
		return
	}
	mode, err := validateUpstreamMode(req.Mode)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	if req.MinIntervalSeconds != nil && (*req.MinIntervalSeconds < 0 || *req.MinIntervalSeconds > 86400) {
		common.ApiErrorMsg(c, "最小同步间隔应在 0~86400 秒之间")
		return
	}
	allowPrivate := supply.GetSupplySetting().AllowPrivateUpstream
	endpoint, err := supply.NormalizeEndpoint(req.Endpoint, allowPrivate)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	var defaultSettingJSON string
	if len(req.DefaultChannelSetting) > 0 {
		clean, cErr := supply.ValidateChannelSetting(req.DefaultChannelSetting)
		if cErr != nil {
			common.ApiErrorMsg(c, cErr.Error())
			return
		}
		merged, _, mErr := supply.MergeChannelSetting("", clean)
		if mErr != nil {
			common.ApiErrorMsg(c, mErr.Error())
			return
		}
		defaultSettingJSON = merged
	}
	self, statusInfo, err := probeUpstream(endpoint, req.Token, req.UserIdHeader)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	encTok, err := supply.EncryptCredential(req.Token)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	minIntervalSeconds := 0
	if req.MinIntervalSeconds != nil {
		minIntervalSeconds = *req.MinIntervalSeconds
	}
	remark := ""
	if req.Remark != nil {
		remark = *req.Remark
	}
	now := common.GetTimestamp()
	u := &model.SupplyUpstream{
		Name:                  req.Name,
		Endpoint:              endpoint,
		AuthType:              authType,
		TokenEnc:              encTok,
		TokenHint:             supply.TokenHint(req.Token),
		UserIdHeader:          req.UserIdHeader,
		DefaultChannelSetting: defaultSettingJSON,
		Mode:                  mode,
		QuotaPerUnit:          statusInfo.QuotaPerUnit,
		QuotaPerUnitAt:        now,
		RemoteUserId:          self.Id,
		RemoteUsername:        self.Username,
		RemoteRole:            self.Role,
		MinIntervalSeconds:    minIntervalSeconds,
		Remark:                remark,
		CreatedBy:             supplyActorId(c),
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if err := model.CreateSupplyUpstream(u); err != nil {
		common.ApiError(c, err)
		return
	}
	supply.InsertAudit(supplyActorId(c), "upstream.create", "upstream", u.Id, map[string]any{
		"name":            u.Name,
		"endpoint":        u.Endpoint,
		"token_hint":      u.TokenHint,
		"quota_per_unit":  u.QuotaPerUnit,
		"remote_username": u.RemoteUsername,
		"remote_role":     u.RemoteRole,
		"mode":            u.Mode,
	}, c.ClientIP())
	recordManageAudit(c, "supply.upstream.create", map[string]any{"id": u.Id, "name": u.Name})
	common.ApiSuccess(c, buildUpstreamView(u))
}

// UpdateSupplyUpstream 修改上游连接；token 为空表示不变。修改端点/令牌后重新校验。
func UpdateSupplyUpstream(c *gin.Context) {
	id, ok := supplyParseIdParam(c, "id")
	if !ok {
		return
	}
	u, err := model.GetSupplyUpstreamById(id)
	if err != nil {
		common.ApiErrorMsg(c, "上游不存在")
		return
	}
	var req supplyUpstreamUpsertRequest
	if err := common.UnmarshalBodyReusable(c, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	newName := strings.TrimSpace(req.Name)
	if newName == "" {
		newName = u.Name
	}
	if len(newName) > 128 {
		common.ApiErrorMsg(c, "上游名称过长（最多 128 字符）")
		return
	}
	if newName != u.Name {
		if existing, err := model.GetSupplyUpstreamByName(newName); err == nil && existing.Id != u.Id {
			common.ApiErrorMsg(c, "上游名称已存在")
			return
		}
	}
	mode := u.Mode
	if strings.TrimSpace(req.Mode) != "" {
		m, err := validateUpstreamMode(req.Mode)
		if err != nil {
			common.ApiErrorMsg(c, err.Error())
			return
		}
		mode = m
	}
	if req.MinIntervalSeconds != nil && (*req.MinIntervalSeconds < 0 || *req.MinIntervalSeconds > 86400) {
		common.ApiErrorMsg(c, "最小同步间隔应在 0~86400 秒之间")
		return
	}
	newToken := strings.TrimSpace(req.Token)
	authType := u.AuthType
	if strings.TrimSpace(req.AuthType) != "" {
		authType = strings.ToLower(strings.TrimSpace(req.AuthType))
	}
	if authType != "token" {
		common.ApiErrorMsg(c, "一期仅支持 Access Token 接入（auth_type=token）")
		return
	}
	allowPrivate := supply.GetSupplySetting().AllowPrivateUpstream
	endpoint := u.Endpoint
	endpointChanged := false
	if strings.TrimSpace(req.Endpoint) != "" && strings.TrimSpace(req.Endpoint) != u.Endpoint {
		ep, err := supply.NormalizeEndpoint(req.Endpoint, allowPrivate)
		if err != nil {
			common.ApiErrorMsg(c, err.Error())
			return
		}
		endpoint = ep
		endpointChanged = true
	}
	userIdHeader := u.UserIdHeader
	if req.UserIdHeader > 0 {
		userIdHeader = req.UserIdHeader
	}
	defaultSettingJSON := u.DefaultChannelSetting
	if req.DefaultChannelSetting != nil {
		clean, cErr := supply.ValidateChannelSetting(req.DefaultChannelSetting)
		if cErr != nil {
			common.ApiErrorMsg(c, cErr.Error())
			return
		}
		merged, _, mErr := supply.MergeChannelSetting("", clean)
		if mErr != nil {
			common.ApiErrorMsg(c, mErr.Error())
			return
		}
		defaultSettingJSON = merged
	}
	tokenChanged := newToken != ""
	if tokenChanged && !supply.CredentialKeyConfigured() {
		common.ApiErrorMsg(c, "未配置凭据加密密钥：请设置环境变量 SUPPLY_ENCRYPTION_KEY 或 CRYPTO_SECRET（或 SESSION_SECRET）后再保存上游凭证")
		return
	}
	if endpointChanged || tokenChanged || userIdHeader != u.UserIdHeader {
		// 重新校验连通性与 quota_per_unit
		tokenToProbe := newToken
		if tokenToProbe == "" {
			tokenToProbe, err = supply.DecryptCredential(u.TokenEnc)
			if err != nil {
				common.ApiError(c, err)
				return
			}
		}
		self, statusInfo, err := probeUpstream(endpoint, tokenToProbe, userIdHeader)
		if err != nil {
			common.ApiErrorMsg(c, err.Error())
			return
		}
		u.RemoteUserId = self.Id
		u.RemoteUsername = self.Username
		u.RemoteRole = self.Role
		if u.QuotaPerUnit != statusInfo.QuotaPerUnit {
			// 改端点/令牌后发现单位不同：记录待确认异常，不直接改基准
			if u.QuotaPerUnit != 0 {
				_ = supply.RecordUnitChangeIssueForController(u, statusInfo.QuotaPerUnit, statusInfo.QuotaPerUnitRaw)
			} else {
				u.QuotaPerUnit = statusInfo.QuotaPerUnit
				u.QuotaPerUnitAt = common.GetTimestamp()
			}
		}
	}
	if endpointChanged {
		u.Endpoint = endpoint
	}
	if userIdHeader != u.UserIdHeader {
		u.UserIdHeader = userIdHeader
	}
	if tokenChanged {
		encTok, err := supply.EncryptCredential(newToken)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		u.TokenEnc = encTok
		u.TokenHint = supply.TokenHint(newToken)
	}
	u.Name = newName
	u.AuthType = authType
	u.Mode = mode
	if req.MinIntervalSeconds != nil {
		u.MinIntervalSeconds = *req.MinIntervalSeconds
	}
	if req.Remark != nil {
		u.Remark = *req.Remark
	}
	u.DefaultChannelSetting = defaultSettingJSON
	if err := model.UpdateSupplyUpstream(u); err != nil {
		common.ApiError(c, err)
		return
	}
	detail := map[string]any{
		"name":              u.Name,
		"endpoint_changed":  endpointChanged,
		"token_rotated":     tokenChanged,
		"mode":              u.Mode,
		"min_interval_secs": u.MinIntervalSeconds,
		"token_hint":        u.TokenHint,
	}
	supply.InsertAudit(supplyActorId(c), "upstream.update", "upstream", u.Id, detail, c.ClientIP())
	recordManageAudit(c, "supply.upstream.update", map[string]any{"id": u.Id, "name": u.Name})
	common.ApiSuccess(c, buildUpstreamView(u))
}

// DeleteSupplyUpstream 删除上游：仅当没有未归档绑定时允许。
func DeleteSupplyUpstream(c *gin.Context) {
	id, ok := supplyParseIdParam(c, "id")
	if !ok {
		return
	}
	u, err := model.GetSupplyUpstreamById(id)
	if err != nil {
		common.ApiErrorMsg(c, "上游不存在")
		return
	}
	count, err := model.CountSupplyBindingsByUpstream(id, true)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if count > 0 {
		common.ApiErrorMsg(c, fmt.Sprintf("该上游仍有 %d 个未归档绑定，请先归档后再删除", count))
		return
	}
	if err := model.DeleteSupplyUpstreamById(id); err != nil {
		common.ApiError(c, err)
		return
	}
	// 清理快照与无绑定账本（保留审计）
	_ = model.DB.Where("upstream_id = ?", id).Delete(&model.SupplyUpstreamGroup{}).Error
	_ = model.DB.Where("upstream_id = ?", id).Delete(&model.SupplyUpstreamModel{}).Error
	_ = model.DB.Where("upstream_id = ?", id).Delete(&model.SupplyUpstreamChannel{}).Error
	supply.InsertAudit(supplyActorId(c), "upstream.delete", "upstream", u.Id, map[string]any{
		"name": u.Name, "endpoint": u.Endpoint,
	}, c.ClientIP())
	recordManageAudit(c, "supply.upstream.delete", map[string]any{"id": u.Id, "name": u.Name})
	common.ApiSuccess(c, gin.H{"id": id})
}

// TestSupplyUpstream 实时校验连通性（不落库）：优先使用请求体内的 endpoint/token，否则用已保存配置。
func TestSupplyUpstream(c *gin.Context) {
	// 注意：该接口通常无请求体，解析失败时保持空结构即可（后续回退到已保存配置）。
	var req struct {
		UpstreamId   int64  `json:"upstream_id"`
		Endpoint     string `json:"endpoint"`
		Token        string `json:"token"`
		UserIdHeader int64  `json:"user_id_header"`
	}
	if c.Request.Body != nil && c.Request.ContentLength != 0 {
		_ = common.UnmarshalBodyReusable(c, &req)
	}
	var id int64
	if raw := c.Param("id"); raw != "" && raw != "test" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err == nil && parsed > 0 {
			id = parsed
		}
	}
	if id == 0 {
		id = req.UpstreamId
	}
	if id > 0 {
		u, err := model.GetSupplyUpstreamById(id)
		if err != nil {
			common.ApiErrorMsg(c, "上游不存在")
			return
		}
		if strings.TrimSpace(req.Endpoint) == "" {
			req.Endpoint = u.Endpoint
		}
		if strings.TrimSpace(req.Token) == "" {
			req.Token, err = supply.DecryptCredential(u.TokenEnc)
			if err != nil {
				common.ApiError(c, err)
				return
			}
		}
		if req.UserIdHeader == 0 {
			req.UserIdHeader = u.UserIdHeader
		}
	}
	req.Token = strings.TrimSpace(req.Token)
	if req.Token == "" {
		common.ApiErrorMsg(c, "访问令牌不能为空")
		return
	}
	allowPrivate := supply.GetSupplySetting().AllowPrivateUpstream
	endpoint, err := supply.NormalizeEndpoint(req.Endpoint, allowPrivate)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	self, statusInfo, err := probeUpstream(endpoint, req.Token, req.UserIdHeader)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	common.ApiSuccess(c, gin.H{
		"connected":          true,
		"remote_user_id":     self.Id,
		"remote_username":    self.Username,
		"remote_role":        self.Role,
		"remote_status":      self.Status,
		"quota_per_unit":     statusInfo.QuotaPerUnit,
		"quota_per_unit_raw": statusInfo.QuotaPerUnitRaw,
		"upstream_version":   statusInfo.Version,
		"token_hint":         supply.TokenHint(req.Token),
	})
}

// SyncSupplyUpstream 创建手动同步 job 并唤醒 supply_sync 系统任务。
func SyncSupplyUpstream(c *gin.Context) {
	id, ok := supplyParseIdParam(c, "id")
	if !ok {
		return
	}
	u, err := model.GetSupplyUpstreamById(id)
	if err != nil {
		common.ApiErrorMsg(c, "上游不存在")
		return
	}
	if u.Mode != "open" && u.Mode != "read_only" {
		common.ApiErrorMsg(c, fmt.Sprintf("上游当前模式为 %s，不能手动同步（需为 open 或 read_only）", u.Mode))
		return
	}
	var req struct {
		Kind string `json:"kind"`
	}
	_ = common.UnmarshalBodyReusable(c, &req)
	kind := strings.TrimSpace(strings.ToLower(req.Kind))
	if kind == "" {
		kind = model.SupplyJobKindAll
	}
	switch kind {
	case model.SupplyJobKindAll, model.SupplyJobKindCatalog, model.SupplyJobKindUsage:
	default:
		common.ApiErrorMsg(c, "无效的 kind（可选 all/catalog/usage）")
		return
	}
	job := &model.SupplySyncJob{
		UpstreamId: u.Id,
		Kind:       kind,
		Trigger:    model.SupplyJobTriggerManual,
		State:      model.SupplyJobStatePending,
		CreatedAt:  common.GetTimestamp(),
	}
	if err := model.CreateSupplySyncJob(job); err != nil {
		common.ApiError(c, err)
		return
	}
	if _, _, err := service.EnqueueSystemTask(model.SystemTaskTypeSupplySync, nil); err != nil {
		common.SysLog("supply sync: enqueue system task failed: " + err.Error())
	}
	supply.InsertAudit(supplyActorId(c), "upstream.sync", "upstream", u.Id, map[string]any{
		"job_id": job.Id, "kind": kind,
	}, c.ClientIP())
	common.ApiSuccess(c, gin.H{"job_id": job.Id})
}

// GetSupplyUpstreamCatalog 返回分组、模型、渠道快照与未绑定计数。
func GetSupplyUpstreamCatalog(c *gin.Context) {
	id, ok := supplyParseIdParam(c, "id")
	if !ok {
		return
	}
	result, err := supply.GetCatalog(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

// GetSupplySyncJobs 同步任务列表。
func GetSupplySyncJobs(c *gin.Context) {
	upstreamId, _ := strconv.ParseInt(c.Query("upstream_id"), 10, 64)
	state := c.Query("state")
	offset, limit := supplyPage(c)
	list, total, err := model.ListSupplySyncJobs(upstreamId, state, offset, limit)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	supplyPageResult(c, list, total)
}

// ---- 绑定 ----

// GetSupplyBindings 绑定列表（筛选 upstream_id/phase/supplier_user_id/keyword，分页）。
func GetSupplyBindings(c *gin.Context) {
	upstreamId, _ := strconv.ParseInt(c.Query("upstream_id"), 10, 64)
	supplierId, _ := strconv.ParseInt(c.Query("supplier_user_id"), 10, 64)
	phase := strings.TrimSpace(c.Query("phase"))
	keyword := strings.TrimSpace(c.Query("keyword"))
	offset, limit := supplyPage(c)
	list, total, err := supply.ListBindings(supply.BindingFilter{
		UpstreamId:     upstreamId,
		SupplierUserId: supplierId,
		Phase:          phase,
		Keyword:        keyword,
		Offset:         offset,
		Limit:          limit,
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	supplyPageResult(c, list, total)
}

type supplyBindRequest struct {
	UpstreamId     int64 `json:"upstream_id"`
	RemoteId       int64 `json:"remote_id"`
	LocalChannelId int64 `json:"local_channel_id"`
	SupplierUserId int64 `json:"supplier_user_id"`
}

// CreateSupplyBinding 绑定已有上游渠道。
func CreateSupplyBinding(c *gin.Context) {
	var req supplyBindRequest
	if err := common.UnmarshalBodyReusable(c, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	if req.UpstreamId <= 0 || req.RemoteId <= 0 {
		common.ApiErrorMsg(c, "缺少 upstream_id 或 remote_id")
		return
	}
	b, err := supply.BindExisting(supply.BindExistingRequest{
		UpstreamId:     req.UpstreamId,
		RemoteId:       req.RemoteId,
		LocalChannelId: req.LocalChannelId,
		SupplierUserId: req.SupplierUserId,
		ActorId:        supplyActorId(c),
		ActorIp:        c.ClientIP(),
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "supply.binding.create", map[string]any{"id": b.Id, "upstream_id": b.UpstreamId, "remote_id": b.RemoteId})
	common.ApiSuccess(c, b)
}

type supplyProvisionRequest struct {
	UpstreamId     int64          `json:"upstream_id"`
	Name           string         `json:"name"`
	Key            string         `json:"key"`
	Type           int            `json:"type"`
	Models         string         `json:"models"`
	Group          string         `json:"group"`
	Priority       *int64         `json:"priority"`
	Weight         *uint          `json:"weight"`
	ChannelSetting map[string]any `json:"channel_setting"`
	SupplierUserId int64          `json:"supplier_user_id"`
	LocalChannelId int64          `json:"local_channel_id"`
}

// ProvisionSupplyBinding 在上游创建渠道并绑定。
func ProvisionSupplyBinding(c *gin.Context) {
	var req supplyProvisionRequest
	if err := common.UnmarshalBodyReusable(c, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	pr := supply.ProvisionRequest{
		UpstreamId:     req.UpstreamId,
		Name:           req.Name,
		Key:            req.Key,
		Type:           req.Type,
		Models:         req.Models,
		Group:          req.Group,
		ChannelSetting: req.ChannelSetting,
		SupplierUserId: req.SupplierUserId,
		LocalChannelId: req.LocalChannelId,
		ActorId:        supplyActorId(c),
		ActorIp:        c.ClientIP(),
	}
	if req.Priority != nil {
		pr.Priority = *req.Priority
	}
	if req.Weight != nil {
		pr.Weight = *req.Weight
	}
	res, err := supply.ProvisionBinding(pr)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "supply.binding.provision", map[string]any{
		"id": pr2Id(res.Binding), "upstream_id": req.UpstreamId, "phase": res.Phase,
	})
	common.ApiSuccess(c, res)
}

func pr2Id(b *model.SupplyBinding) int64 {
	if b == nil {
		return 0
	}
	return b.Id
}

// SwitchSupplyBinding 启停绑定上游渠道。
func SwitchSupplyBinding(c *gin.Context) {
	id, ok := supplyParseIdParam(c, "id")
	if !ok {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := common.UnmarshalBodyReusable(c, &req); err != nil || req.Enabled == nil {
		common.ApiErrorMsg(c, "缺少 enabled 参数")
		return
	}
	b, err := supply.SwitchBinding(id, *req.Enabled, supplyActorId(c), c.ClientIP())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "supply.binding.switch", map[string]any{"id": id, "enabled": *req.Enabled})
	common.ApiSuccess(c, b)
}

// AssignSupplyBindingSupplier 修改绑定供应商归属。
func AssignSupplyBindingSupplier(c *gin.Context) {
	id, ok := supplyParseIdParam(c, "id")
	if !ok {
		return
	}
	var req struct {
		SupplierUserId int64 `json:"supplier_user_id"`
	}
	if err := common.UnmarshalBodyReusable(c, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	b, err := supply.AssignBindingSupplier(id, req.SupplierUserId, supplyActorId(c), c.ClientIP())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "supply.binding.assign", map[string]any{"id": id, "supplier_user_id": req.SupplierUserId})
	common.ApiSuccess(c, b)
}

// ArchiveSupplyBinding 归档绑定（继续抄表）。
func ArchiveSupplyBinding(c *gin.Context) {
	id, ok := supplyParseIdParam(c, "id")
	if !ok {
		return
	}
	b, err := supply.ArchiveBinding(id, supplyActorId(c), c.ClientIP())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "supply.binding.archive", map[string]any{"id": id})
	common.ApiSuccess(c, b)
}

// RestoreSupplyBinding 恢复归档/封账绑定。
func RestoreSupplyBinding(c *gin.Context) {
	id, ok := supplyParseIdParam(c, "id")
	if !ok {
		return
	}
	b, err := supply.RestoreBinding(id, supplyActorId(c), c.ClientIP())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "supply.binding.restore", map[string]any{"id": id})
	common.ApiSuccess(c, b)
}

// ReconcileSupplyBinding 对 unknown 绑定按名称补查。
func ReconcileSupplyBinding(c *gin.Context) {
	id, ok := supplyParseIdParam(c, "id")
	if !ok {
		return
	}
	b, err := supply.ReconcileBinding(id, supplyActorId(c), c.ClientIP())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "supply.binding.reconcile", map[string]any{"id": id, "remote_id": b.RemoteId})
	common.ApiSuccess(c, b)
}

// ---- 用量 / 异常 ----

// GetSupplyUsageSummary 汇总（group_by=day|upstream|supplier|binding）。
func GetSupplyUsageSummary(c *gin.Context) {
	upstreamId, _ := strconv.ParseInt(c.Query("upstream_id"), 10, 64)
	supplierId, _ := strconv.ParseInt(c.Query("supplier_user_id"), 10, 64)
	bindingId, _ := strconv.ParseInt(c.Query("binding_id"), 10, 64)
	result, err := supply.QueryUsageSummary(c.Query("group_by"), c.Query("from"), c.Query("to"), upstreamId, supplierId, bindingId)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	common.ApiSuccess(c, result)
}

// GetSupplyUsageDeltas 增量流水（分页）。
func GetSupplyUsageDeltas(c *gin.Context) {
	upstreamId, _ := strconv.ParseInt(c.Query("upstream_id"), 10, 64)
	bindingId, _ := strconv.ParseInt(c.Query("binding_id"), 10, 64)
	from, _ := strconv.ParseInt(c.Query("from"), 10, 64)
	to, _ := strconv.ParseInt(c.Query("to"), 10, 64)
	offset, limit := supplyPage(c)
	list, total, err := model.ListSupplyDeltas(bindingId, upstreamId, from, to, offset, limit)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	supplyPageResult(c, list, total)
}

// GetSupplyUsageReadings 读数（分页）。
func GetSupplyUsageReadings(c *gin.Context) {
	upstreamId, _ := strconv.ParseInt(c.Query("upstream_id"), 10, 64)
	bindingId, _ := strconv.ParseInt(c.Query("binding_id"), 10, 64)
	offset, limit := supplyPage(c)
	list, total, err := model.ListSupplyReadings(bindingId, upstreamId, offset, limit)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	supplyPageResult(c, list, total)
}

// GetSupplyUsageIssues 异常列表（默认 state=open）。
func GetSupplyUsageIssues(c *gin.Context) {
	state := c.Query("state")
	if state == "" {
		state = model.SupplyIssueStateOpen
	}
	if state == "all" {
		state = ""
	}
	upstreamId, _ := strconv.ParseInt(c.Query("upstream_id"), 10, 64)
	bindingId, _ := strconv.ParseInt(c.Query("binding_id"), 10, 64)
	kind := c.Query("kind")
	offset, limit := supplyPage(c)
	list, total, err := model.ListSupplyIssues(state, upstreamId, bindingId, kind, offset, limit)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	supplyPageResult(c, list, total)
}

// ResolveSupplyUsageIssue 人工确认异常。
func ResolveSupplyUsageIssue(c *gin.Context) {
	id, ok := supplyParseIdParam(c, "id")
	if !ok {
		return
	}
	var req struct {
		Action string `json:"action"`
		Note   string `json:"note"`
	}
	if err := common.UnmarshalBodyReusable(c, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	res, err := supply.ResolveUsageIssue(id, strings.TrimSpace(strings.ToLower(req.Action)), req.Note, supplyActorId(c), c.ClientIP())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "supply.issue."+res.Action, map[string]any{"id": id, "binding_id": res.BindingId})
	common.ApiSuccess(c, res)
}

// ---- 供应商 ----

// GetSupplySuppliers 列出供应商标记。
func GetSupplySuppliers(c *gin.Context) {
	list, err := supply.ListSuppliers()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, list)
}

// UpsertSupplySupplier 新增/更新供应商标记。
func UpsertSupplySupplier(c *gin.Context) {
	var req struct {
		UserId int64  `json:"user_id"`
		Remark string `json:"remark"`
	}
	if err := common.UnmarshalBodyReusable(c, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	if req.UserId <= 0 {
		common.ApiErrorMsg(c, "缺少 user_id")
		return
	}
	profile, err := supply.UpsertSupplier(req.UserId, req.Remark, supplyActorId(c), c.ClientIP())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "supply.supplier.upsert", map[string]any{"user_id": req.UserId})
	common.ApiSuccess(c, profile)
}

// DeleteSupplySupplier 删除供应商标记（query: user_id）。
func DeleteSupplySupplier(c *gin.Context) {
	userId, _ := strconv.ParseInt(c.Query("user_id"), 10, 64)
	if userId <= 0 {
		userId, _ = strconv.ParseInt(c.Param("id"), 10, 64)
	}
	if userId <= 0 {
		common.ApiErrorMsg(c, "缺少 user_id")
		return
	}
	if err := supply.DeleteSupplier(userId, supplyActorId(c), c.ClientIP()); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "supply.supplier.delete", map[string]any{"user_id": userId})
	common.ApiSuccess(c, gin.H{"user_id": userId})
}

// ---- 配置 ----

func supplySettingView() map[string]any {
	st := supply.GetSupplySetting()
	return map[string]any{
		"sync_enabled":             st.SyncEnabled,
		"sync_interval_seconds":    st.SyncIntervalSeconds,
		"tick_interval_seconds":    st.TickIntervalSeconds,
		"min_request_interval_ms":  st.MinRequestIntervalMs,
		"request_timeout_seconds":  st.RequestTimeoutSeconds,
		"page_size":                st.PageSize,
		"allow_private_upstream":   st.AllowPrivateUpstream,
		"max_consecutive_failures": st.MaxConsecutiveFailures,
		"encrypt_ready":            supply.CredentialKeyConfigured(),
		"sync_enabled_effective":   st.SyncEnabled,
		"runtime_note":             "tick_interval_seconds 的变更在下一次系统任务调度检查时生效（需重启或等待当前任务结束）；允许内网端点受环境变量 SUPPLY_ALLOW_PRIVATE_UPSTREAM 约束",
	}
}

// GetSupplySettings 读取 supply_setting。
func GetSupplySettings(c *gin.Context) {
	common.ApiSuccess(c, supplySettingView())
}

// UpdateSupplySettings 更新 supply_setting（写 options 并写审计）。
func UpdateSupplySettings(c *gin.Context) {
	var req map[string]any
	if err := common.UnmarshalBodyReusable(c, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	if len(req) == 0 {
		common.ApiErrorMsg(c, "没有需要更新的配置项")
		return
	}
	allowed := map[string]string{
		"sync_enabled":             "bool",
		"sync_interval_seconds":    "int",
		"tick_interval_seconds":    "int",
		"min_request_interval_ms":  "int",
		"request_timeout_seconds":  "int",
		"page_size":                "int",
		"allow_private_upstream":   "bool",
		"max_consecutive_failures": "int",
	}
	updates := map[string]string{}
	normalized := map[string]any{}
	for k, v := range req {
		typ, ok := allowed[k]
		if !ok {
			common.ApiErrorMsg(c, fmt.Sprintf("不支持的配置项: %s", k))
			return
		}
		switch typ {
		case "bool":
			b, ok := v.(bool)
			if !ok {
				common.ApiErrorMsg(c, fmt.Sprintf("%s 必须是布尔值", k))
				return
			}
			updates["supply_setting."+k] = strconv.FormatBool(b)
			normalized[k] = b
		case "int":
			f, ok := v.(float64)
			if !ok {
				common.ApiErrorMsg(c, fmt.Sprintf("%s 必须是数字", k))
				return
			}
			if f != float64(int64(f)) {
				common.ApiErrorMsg(c, fmt.Sprintf("%s 必须是整数", k))
				return
			}
			iv := int64(f)
			switch k {
			case "sync_interval_seconds":
				if iv < 30 || iv > 86400 {
					common.ApiErrorMsg(c, "sync_interval_seconds 应在 30~86400 之间")
					return
				}
			case "tick_interval_seconds":
				if iv < 10 || iv > 3600 {
					common.ApiErrorMsg(c, "tick_interval_seconds 应在 10~3600 之间")
					return
				}
			case "min_request_interval_ms":
				if iv < 0 || iv > 10000 {
					common.ApiErrorMsg(c, "min_request_interval_ms 应在 0~10000 之间")
					return
				}
			case "request_timeout_seconds":
				if iv < 1 || iv > 300 {
					common.ApiErrorMsg(c, "request_timeout_seconds 应在 1~300 之间")
					return
				}
			case "page_size":
				if iv < 1 || iv > 100 {
					common.ApiErrorMsg(c, "page_size 应在 1~100 之间")
					return
				}
			case "max_consecutive_failures":
				if iv < 1 || iv > 100 {
					common.ApiErrorMsg(c, "max_consecutive_failures 应在 1~100 之间")
					return
				}
			}
			updates["supply_setting."+k] = strconv.FormatInt(iv, 10)
			normalized[k] = iv
		}
	}
	if err := model.UpdateOptionsBulk(updates); err != nil {
		common.ApiError(c, err)
		return
	}
	supply.InsertAudit(supplyActorId(c), "settings.update", "settings", 0, normalized, c.ClientIP())
	recordManageAudit(c, "supply.settings.update", normalized)
	common.ApiSuccess(c, supplySettingView())
}

// ---- 模型缺口 / 审计 ----

// GetSupplyModelGaps 模型缺口。
func GetSupplyModelGaps(c *gin.Context) {
	upstreamId, _ := strconv.ParseInt(c.Query("upstream_id"), 10, 64)
	gaps, err := supply.ComputeModelGaps(upstreamId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"items": gaps, "total": len(gaps)})
}

// GetSupplyAuditLogs 审计日志。
func GetSupplyAuditLogs(c *gin.Context) {
	targetType := c.Query("target_type")
	targetId, _ := strconv.ParseInt(c.Query("target_id"), 10, 64)
	action := c.Query("action")
	offset, limit := supplyPage(c)
	list, total, err := model.ListSupplyAuditLogs(targetType, targetId, action, offset, limit)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	supplyPageResult(c, list, total)
}

var _ = time.Second
