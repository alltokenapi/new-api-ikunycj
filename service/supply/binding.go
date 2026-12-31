package supply

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"gorm.io/gorm"
)

const (
	ChannelSettingProxy                  = "proxy"
	ChannelSettingForceFormat            = "force_format"
	ChannelSettingThinkingToContent      = "thinking_to_content"
	ChannelSettingPassThroughBodyEnabled = "pass_through_body_enabled"
)

// allowedChannelSettingKeys 建渠道 setting 透传白名单（见设计 §4.4）。
var allowedChannelSettingKeys = map[string]struct{}{
	ChannelSettingProxy:                  {},
	ChannelSettingForceFormat:            {},
	ChannelSettingThinkingToContent:      {},
	ChannelSettingPassThroughBodyEnabled: {},
}

// InsertAudit 写入供货审计日志。
func InsertAudit(actorId int64, action, targetType string, targetId int64, detail map[string]any, ip string) {
	if detail == nil {
		detail = map[string]any{}
	}
	raw, _ := common.Marshal(detail)
	entry := &model.SupplyAuditLog{
		ActorId:    actorId,
		Action:     action,
		TargetType: targetType,
		TargetId:   targetId,
		Detail:     string(raw),
		Ip:         ip,
		CreatedAt:  common.GetTimestamp(),
	}
	if err := model.InsertSupplyAuditLog(entry); err != nil {
		common.SysLog("supply audit log write failed: " + err.Error())
	}
}

// ValidateChannelSetting 校验并清洗建渠道 setting 白名单字段。
// 输入可为 nil、map[string]any 或 JSON 字符串（default_channel_setting）。
func ValidateChannelSetting(raw any) (map[string]any, error) {
	if raw == nil {
		return map[string]any{}, nil
	}
	var src map[string]any
	switch v := raw.(type) {
	case map[string]any:
		src = v
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" || trimmed == "null" {
			return map[string]any{}, nil
		}
		if err := common.UnmarshalJsonStr(trimmed, &src); err != nil {
			return nil, errors.New("channel_setting 必须是 JSON 对象")
		}
	case map[string]bool:
		src = make(map[string]any, len(v))
		for k, b := range v {
			src[k] = b
		}
	default:
		rawBytes, err := common.Marshal(raw)
		if err != nil {
			return nil, errors.New("channel_setting 格式无效")
		}
		if err := common.Unmarshal(rawBytes, &src); err != nil {
			return nil, errors.New("channel_setting 必须是 JSON 对象")
		}
	}
	out := make(map[string]any, len(src))
	for k, v := range src {
		if _, ok := allowedChannelSettingKeys[k]; !ok {
			return nil, fmt.Errorf("channel_setting 含不支持的字段: %s（允许: proxy/force_format/thinking_to_content/pass_through_body_enabled）", k)
		}
		switch k {
		case ChannelSettingProxy:
			s, ok := v.(string)
			if !ok {
				if v == nil {
					s = ""
				} else {
					return nil, errors.New("channel_setting.proxy 必须是字符串")
				}
			}
			s = strings.TrimSpace(s)
			if s != "" {
				if err := validateProxyURL(s); err != nil {
					return nil, err
				}
				out[k] = s
			}
		case ChannelSettingForceFormat, ChannelSettingThinkingToContent, ChannelSettingPassThroughBodyEnabled:
			b, ok := v.(bool)
			if !ok {
				return nil, fmt.Errorf("channel_setting.%s 必须是布尔值", k)
			}
			out[k] = b
		}
	}
	return out, nil
}

func validateProxyURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("channel_setting.proxy 不是合法的 URL")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
	default:
		return errors.New("channel_setting.proxy 仅支持 http/https/socks5/socks5h 协议")
	}
	if u.Host == "" {
		return errors.New("channel_setting.proxy 缺少主机地址")
	}
	return nil
}

// MergeChannelSetting 合并上游默认模板与本次覆盖（后者优先）。
func MergeChannelSetting(defaultJSON string, override any) (string, map[string]any, error) {
	merged := map[string]any{}
	if strings.TrimSpace(defaultJSON) != "" {
		base, err := ValidateChannelSetting(defaultJSON)
		if err != nil {
			return "", nil, fmt.Errorf("上游默认渠道设置无效: %v", err)
		}
		for k, v := range base {
			merged[k] = v
		}
	}
	if override != nil {
		ov, err := ValidateChannelSetting(override)
		if err != nil {
			return "", nil, err
		}
		for k, v := range ov {
			merged[k] = v
		}
	}
	if len(merged) == 0 {
		return "", merged, nil
	}
	raw, err := common.Marshal(merged)
	if err != nil {
		return "", nil, err
	}
	return string(raw), merged, nil
}

// SanitizeChannelSettingForAudit 返回可写审计的摘要（不含代理 userinfo）。
func SanitizeChannelSettingForAudit(setting map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range setting {
		if k == ChannelSettingProxy {
			if s, ok := v.(string); ok && s != "" {
				if u, err := url.Parse(s); err == nil {
					out["proxy_scheme"] = u.Scheme
					out["proxy_host"] = u.Host
				}
				out["proxy_set"] = true
			}
			continue
		}
		out[k] = v
	}
	return out
}

// ---- 供应商校验 ----

func validateSupplierUser(supplierUserId int64) error {
	if supplierUserId <= 0 {
		return nil
	}
	user, err := model.GetUserById(int(supplierUserId), false)
	if err != nil || user == nil {
		return fmt.Errorf("供应商用户不存在: %d", supplierUserId)
	}
	return nil
}

func validateLocalChannel(localChannelId int64) error {
	if localChannelId <= 0 {
		return nil
	}
	if _, err := model.GetChannelById(int(localChannelId), false); err != nil {
		return fmt.Errorf("本地渠道不存在: %d", localChannelId)
	}
	return nil
}

// ---- 绑定已有渠道 ----

// BindExistingRequest 绑定已有上游渠道。
type BindExistingRequest struct {
	UpstreamId     int64
	RemoteId       int64
	LocalChannelId int64
	SupplierUserId int64
	ActorId        int64
	ActorIp        string
}

// BindExisting 把已存在的上游渠道加入账本跟踪。
func BindExisting(req BindExistingRequest) (*model.SupplyBinding, error) {
	up, err := model.GetSupplyUpstreamById(req.UpstreamId)
	if err != nil {
		return nil, errors.New("上游不存在")
	}
	if req.RemoteId <= 0 {
		return nil, errors.New("缺少上游渠道 id")
	}
	if err := validateLocalChannel(req.LocalChannelId); err != nil {
		return nil, err
	}
	if err := validateSupplierUser(req.SupplierUserId); err != nil {
		return nil, err
	}
	// 已绑定则拒绝（避免双份账本）
	if existing, err := model.GetSupplyBindingByRemote(req.UpstreamId, req.RemoteId); err == nil && existing != nil {
		return nil, fmt.Errorf("该上游渠道已绑定（binding_id=%d, phase=%s）", existing.Id, existing.Phase)
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	// 快照中查找，否则实时回读
	snap, err := model.GetSupplyUpstreamChannel(req.UpstreamId, req.RemoteId)
	if err != nil || snap == nil {
		client, cerr := ClientForUpstream(up)
		if cerr != nil {
			return nil, cerr
		}
		remote, rerr := client.GetChannel(context.Background(), req.RemoteId)
		if rerr != nil {
			return nil, fmt.Errorf("上游渠道不存在或读取失败: %v", rerr)
		}
		if err := model.UpsertSupplyUpstreamChannel(remoteChannelToRow(req.UpstreamId, *remote)); err != nil {
			return nil, err
		}
		snap = &model.SupplyUpstreamChannel{UpstreamId: req.UpstreamId, RemoteId: remote.Id, Name: remote.Name, Status: remote.Status}
	}
	now := common.GetTimestamp()
	b := &model.SupplyBinding{
		UpstreamId:       req.UpstreamId,
		RemoteId:         req.RemoteId,
		RemoteName:       snap.Name,
		LocalChannelId:   req.LocalChannelId,
		SupplierUserId:   req.SupplierUserId,
		Phase:            model.SupplyPhaseActive,
		BaselineSet:      0,
		LastRemoteStatus: snap.Status,
		CreatedBy:        req.ActorId,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := model.CreateSupplyBinding(b); err != nil {
		return nil, err
	}
	InsertAudit(req.ActorId, "binding.create", "binding", b.Id, map[string]any{
		"upstream_id":      req.UpstreamId,
		"remote_id":        req.RemoteId,
		"remote_name":      b.RemoteName,
		"local_channel_id": req.LocalChannelId,
		"supplier_user_id": req.SupplierUserId,
	}, req.ActorIp)
	return b, nil
}

// ---- 在上游建渠道并绑定 ----

// ProvisionRequest 在上游创建渠道并建立绑定。
type ProvisionRequest struct {
	UpstreamId     int64
	Name           string
	Key            string
	Type           int
	Models         string
	Group          string
	Priority       int64
	Weight         uint
	ChannelSetting map[string]any
	SupplierUserId int64
	LocalChannelId int64
	ActorId        int64
	ActorIp        string
}

// ProvisionResult 建渠道结果；Phase=unknown 表示上游已调用但未能确认 remote_id。
type ProvisionResult struct {
	Binding *model.SupplyBinding `json:"binding"`
	Phase   string               `json:"phase"`
}

// ProvisionBinding 在上游 new-api 创建渠道并绑定到账本。
func ProvisionBinding(req ProvisionRequest) (*ProvisionResult, error) {
	if req.Type != 0 && req.Type != 1 {
		return nil, errors.New("一期建渠道 type 固定为 1（OpenAI 兼容），不支持其他类型")
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return nil, errors.New("渠道名称不能为空")
	}
	if strings.TrimSpace(req.Key) == "" {
		return nil, errors.New("渠道密钥不能为空")
	}
	req.Models = strings.TrimSpace(req.Models)
	if req.Models == "" {
		return nil, errors.New("模型列表不能为空")
	}
	req.Group = strings.TrimSpace(req.Group)
	if req.Group == "" {
		return nil, errors.New("分组不能为空")
	}
	up, err := model.GetSupplyUpstreamById(req.UpstreamId)
	if err != nil {
		return nil, errors.New("上游不存在")
	}
	if up.Mode != "open" {
		return nil, fmt.Errorf("上游当前模式为 %s，仅 open 模式允许在上游创建渠道", up.Mode)
	}
	if err := validateLocalChannel(req.LocalChannelId); err != nil {
		return nil, err
	}
	if err := validateSupplierUser(req.SupplierUserId); err != nil {
		return nil, err
	}
	// 名称不得与快照中的已有渠道重名（建渠道后的回读依赖名称唯一）
	if snapChannels, err := model.ListSupplyUpstreamChannels(up.Id); err == nil {
		for _, ch := range snapChannels {
			if ch.Name == req.Name {
				return nil, fmt.Errorf("上游已存在同名渠道（remote_id=%d），请换一个名称", ch.RemoteId)
			}
		}
	}
	settingJSON, settingMap, err := MergeChannelSetting(up.DefaultChannelSetting, req.ChannelSetting)
	if err != nil {
		return nil, err
	}
	client, err := ClientForUpstream(up)
	if err != nil {
		return nil, err
	}
	startedAt := common.GetTimestamp()
	createReq := CreateChannelRequest{
		Name:     req.Name,
		Key:      req.Key,
		Type:     1,
		Models:   req.Models,
		Group:    req.Group,
		Priority: req.Priority,
		Weight:   req.Weight,
		Setting:  settingJSON,
	}
	if err := client.CreateChannel(context.Background(), createReq); err != nil {
		InsertAudit(req.ActorId, "binding.provision", "upstream", up.Id, map[string]any{
			"name":    req.Name,
			"result":  "failed",
			"error":   RedactError(err),
			"setting": SanitizeChannelSettingForAudit(settingMap),
		}, req.ActorIp)
		return nil, fmt.Errorf("上游创建渠道失败: %v", err)
	}

	// 回读：按名称匹配创建时间窗口内的唯一渠道
	remoteId, ambiguous, readErr := resolveCreatedChannel(up, req.Name, startedAt)
	now := common.GetTimestamp()
	b := &model.SupplyBinding{
		UpstreamId:     up.Id,
		RemoteName:     req.Name,
		LocalChannelId: req.LocalChannelId,
		SupplierUserId: req.SupplierUserId,
		Phase:          model.SupplyPhaseActive,
		BaselineSet:    0,
		CreatedBy:      req.ActorId,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if remoteId > 0 {
		// 确认渠道存在并回读状态
		if remote, getErr := client.GetChannel(context.Background(), remoteId); getErr == nil && remote != nil {
			b.RemoteId = remote.Id
			b.RemoteName = remote.Name
			b.LastRemoteStatus = remote.Status
			_ = model.UpsertSupplyUpstreamChannel(remoteChannelToRow(up.Id, *remote))
		} else {
			b.RemoteId = remoteId
			b.LastRemoteStatus = common.ChannelStatusEnabled
		}
	} else {
		// 无法唯一确认：写入负占位 remote_id 以避免唯一键冲突，phase=unknown 等待 reconcile
		b.RemoteId = provisionalRemoteId()
		b.Phase = model.SupplyPhaseUnknown
	}
	if err := model.CreateSupplyBinding(b); err != nil {
		return nil, err
	}
	detail := map[string]any{
		"upstream_id": up.Id,
		"name":        req.Name,
		"remote_id":   b.RemoteId,
		"phase":       b.Phase,
		"group":       req.Group,
		"setting":     SanitizeChannelSettingForAudit(settingMap),
	}
	if readErr != nil {
		detail["lookup_error"] = RedactError(readErr)
	} else if ambiguous {
		detail["lookup"] = "ambiguous"
	}
	InsertAudit(req.ActorId, "binding.provision", "binding", b.Id, detail, req.ActorIp)
	return &ProvisionResult{Binding: b, Phase: b.Phase}, nil
}

func provisionalRemoteId() int64 {
	return -time.Now().UnixNano()
}

// resolveCreatedChannel 按名称 + 时间窗口在上游搜索新建渠道。
// 返回 remoteId（唯一确认时 >0）、ambiguous（多个候选）、err。
func resolveCreatedChannel(up *model.SupplyUpstream, name string, startedAt int64) (int64, bool, error) {
	client, err := ClientForUpstream(up)
	if err != nil {
		return 0, false, err
	}
	items, _, err := client.SearchChannels(context.Background(), 1, 20, name)
	if err != nil {
		return 0, false, err
	}
	var candidates []RemoteChannel
	for _, it := range items {
		if it.Name != name {
			continue
		}
		if startedAt > 0 && it.CreatedTime > 0 && it.CreatedTime < startedAt-120 {
			continue
		}
		candidates = append(candidates, it)
	}
	if len(candidates) == 1 {
		return candidates[0].Id, false, nil
	}
	if len(candidates) > 1 {
		return 0, true, nil
	}
	return 0, false, errors.New("上游回读未找到新建渠道")
}

// ReconcileBinding 对 phase=unknown 的绑定按名称重新匹配上游渠道。
func ReconcileBinding(id, actorId int64, actorIp string) (*model.SupplyBinding, error) {
	b, err := model.GetSupplyBindingById(id)
	if err != nil {
		return nil, errors.New("绑定不存在")
	}
	if b.Phase != model.SupplyPhaseUnknown && b.RemoteId > 0 {
		return nil, fmt.Errorf("绑定当前 phase=%s，remote_id=%d，无需补查", b.Phase, b.RemoteId)
	}
	up, err := model.GetSupplyUpstreamById(b.UpstreamId)
	if err != nil {
		return nil, errors.New("上游不存在")
	}
	client, err := ClientForUpstream(up)
	if err != nil {
		return nil, err
	}
	items, _, err := client.SearchChannels(context.Background(), 1, 50, b.RemoteName)
	if err != nil {
		return nil, err
	}
	bound, err := model.ListSupplyBindings(b.UpstreamId, nil)
	if err != nil {
		return nil, err
	}
	boundMap := make(map[int64]int64, len(bound))
	for _, ob := range bound {
		if ob.Id != b.Id && ob.RemoteId > 0 {
			boundMap[ob.RemoteId] = ob.Id
		}
	}
	var matches []RemoteChannel
	for _, it := range items {
		if it.Name != b.RemoteName {
			continue
		}
		if _, used := boundMap[it.Id]; used {
			continue
		}
		matches = append(matches, it)
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("上游未找到名称匹配的渠道: %s", b.RemoteName)
	}
	if len(matches) > 1 {
		ids := make([]string, 0, len(matches))
		for _, m := range matches {
			ids = append(ids, fmt.Sprintf("%d", m.Id))
		}
		sort.Strings(ids)
		return nil, fmt.Errorf("上游存在多个同名候选渠道（%s），请人工确认后改用绑定已有渠道", strings.Join(ids, ","))
	}
	remote := matches[0]
	if remote.Id <= 0 {
		return nil, errors.New("上游渠道响应缺少 id，无法补查")
	}
	now := common.GetTimestamp()
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		locked, err := model.TxGetSupplyBindingForUpdate(tx, b.Id)
		if err != nil {
			return err
		}
		if err := tx.Model(&model.SupplyBinding{}).Where("id = ?", locked.Id).Updates(map[string]any{
			"remote_id":          remote.Id,
			"remote_name":        remote.Name,
			"phase":              model.SupplyPhaseActive,
			"baseline_set":       0,
			"last_remote_status": remote.Status,
			"version":            locked.Version + 1,
			"updated_at":         now,
		}).Error; err != nil {
			return err
		}
		b.RemoteId = remote.Id
		b.RemoteName = remote.Name
		b.Phase = model.SupplyPhaseActive
		b.BaselineSet = 0
		b.LastRemoteStatus = remote.Status
		b.Version = locked.Version + 1
		b.UpdatedAt = now
		return nil
	})
	if err != nil {
		return nil, err
	}
	_ = model.UpsertSupplyUpstreamChannel(remoteChannelToRow(up.Id, remote))
	InsertAudit(actorId, "binding.reconcile", "binding", b.Id, map[string]any{
		"remote_id": remote.Id,
		"name":      remote.Name,
	}, actorIp)
	return b, nil
}

// ---- 启停 / 归档 / 恢复 / 归属 ----

// SwitchBinding 启停上游渠道（POST /api/supply/bindings/:id/switch）。
func SwitchBinding(id int64, enabled bool, actorId int64, actorIp string) (*model.SupplyBinding, error) {
	b, err := model.GetSupplyBindingById(id)
	if err != nil {
		return nil, errors.New("绑定不存在")
	}
	if b.Phase == model.SupplyPhaseArchived {
		return nil, errors.New("已归档的绑定不允许启停")
	}
	if b.RemoteId <= 0 {
		return nil, errors.New("该绑定尚未确认上游渠道 id，请先补查（reconcile）")
	}
	up, err := model.GetSupplyUpstreamById(b.UpstreamId)
	if err != nil {
		return nil, errors.New("上游不存在")
	}
	if up.Mode == "closed" || up.Mode == "paused" {
		return nil, fmt.Errorf("上游当前模式为 %s，不允许操作渠道", up.Mode)
	}
	client, err := ClientForUpstream(up)
	if err != nil {
		return nil, err
	}
	target := common.ChannelStatusManuallyDisabled
	if enabled {
		target = common.ChannelStatusEnabled
	}
	if err := client.SetChannelStatus(context.Background(), b.RemoteId, target); err != nil {
		InsertAudit(actorId, "binding.switch", "binding", b.Id, map[string]any{
			"enabled": enabled, "result": "failed", "error": RedactError(err),
		}, actorIp)
		return nil, fmt.Errorf("上游启停渠道失败: %v", err)
	}
	// 回读确认
	remote, err := client.GetChannel(context.Background(), b.RemoteId)
	if err != nil {
		return nil, fmt.Errorf("上游已返回成功但回读渠道状态失败: %v", err)
	}
	if remote.Status != target {
		return nil, fmt.Errorf("上游回读状态不一致（期望 %d，实际 %d）", target, remote.Status)
	}
	now := common.GetTimestamp()
	if err := model.UpdateSupplyBindingFields(b.Id, map[string]any{
		"last_remote_status": remote.Status,
		"version":            b.Version + 1,
	}); err != nil {
		return nil, err
	}
	b.LastRemoteStatus = remote.Status
	b.Version++
	b.UpdatedAt = now
	InsertAudit(actorId, "binding.switch", "binding", b.Id, map[string]any{
		"enabled": enabled, "remote_id": b.RemoteId, "status": remote.Status,
	}, actorIp)
	return b, nil
}

// ArchiveBinding 归档：停用启停操作，但继续抄表入账。
func ArchiveBinding(id, actorId int64, actorIp string) (*model.SupplyBinding, error) {
	b, err := model.GetSupplyBindingById(id)
	if err != nil {
		return nil, errors.New("绑定不存在")
	}
	if b.Phase == model.SupplyPhaseArchived {
		return b, nil
	}
	now := common.GetTimestamp()
	if err := model.UpdateSupplyBindingFields(b.Id, map[string]any{
		"phase":       model.SupplyPhaseArchived,
		"archived_at": now,
		"version":     b.Version + 1,
	}); err != nil {
		return nil, err
	}
	b.Phase = model.SupplyPhaseArchived
	b.ArchivedAt = now
	b.Version++
	b.UpdatedAt = now
	InsertAudit(actorId, "binding.archive", "binding", b.Id, map[string]any{"remote_id": b.RemoteId}, actorIp)
	return b, nil
}

// RestoreBinding 恢复：归档或封账（stopped/tracked_until!=0）的绑定恢复 active。
// 若此前已封账，则重置基线，下一次抄表以当前值重新建基线，不补算停用期间增量。
func RestoreBinding(id, actorId int64, actorIp string) (*model.SupplyBinding, error) {
	b, err := model.GetSupplyBindingById(id)
	if err != nil {
		return nil, errors.New("绑定不存在")
	}
	fields := map[string]any{
		"phase":       model.SupplyPhaseActive,
		"archived_at": 0,
		"version":     b.Version + 1,
	}
	if b.TrackedUntil != 0 {
		fields["tracked_until"] = 0
		fields["baseline_set"] = 0
		fields["read_issue"] = ""
	}
	if err := model.UpdateSupplyBindingFields(b.Id, fields); err != nil {
		return nil, err
	}
	b.Phase = model.SupplyPhaseActive
	b.ArchivedAt = 0
	if b.TrackedUntil != 0 {
		b.TrackedUntil = 0
		b.BaselineSet = 0
		b.ReadIssue = ""
	}
	b.Version++
	b.UpdatedAt = common.GetTimestamp()
	InsertAudit(actorId, "binding.restore", "binding", b.Id, map[string]any{"remote_id": b.RemoteId}, actorIp)
	return b, nil
}

// AssignBindingSupplier 修改绑定的供应商归属；supplierUserId=0 表示清空。
// 历史增量流水保留入账时快照，不改写。
func AssignBindingSupplier(id, supplierUserId, actorId int64, actorIp string) (*model.SupplyBinding, error) {
	b, err := model.GetSupplyBindingById(id)
	if err != nil {
		return nil, errors.New("绑定不存在")
	}
	if err := validateSupplierUser(supplierUserId); err != nil {
		return nil, err
	}
	if err := model.UpdateSupplyBindingFields(b.Id, map[string]any{
		"supplier_user_id": supplierUserId,
		"version":          b.Version + 1,
	}); err != nil {
		return nil, err
	}
	b.SupplierUserId = supplierUserId
	b.Version++
	b.UpdatedAt = common.GetTimestamp()
	InsertAudit(actorId, "binding.assign", "binding", b.Id, map[string]any{
		"supplier_user_id": supplierUserId,
	}, actorIp)
	return b, nil
}

// ---- 供应商 profiles ----

// ListSuppliersView 返回供应商 profile 及用户基础信息。
type SupplierView struct {
	model.SupplySupplierProfile
	Username    string `json:"username,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
	UserStatus  int    `json:"user_status,omitempty"`
}

// ListSuppliers 返回简化后的供应商列表。
func ListSuppliers() ([]SupplierView, error) {
	profiles, err := model.ListSupplySuppliers()
	if err != nil {
		return nil, err
	}
	out := make([]SupplierView, 0, len(profiles))
	for _, p := range profiles {
		v := SupplierView{SupplySupplierProfile: *p}
		if u, err := model.GetUserById(int(p.UserId), false); err == nil && u != nil {
			v.Username = u.Username
			v.DisplayName = u.DisplayName
			v.UserStatus = u.Status
		}
		out = append(out, v)
	}
	return out, nil
}

// UpsertSupplier 新增/更新供应商标记。
func UpsertSupplier(userId int64, remark string, actorId int64, actorIp string) (*model.SupplySupplierProfile, error) {
	if userId <= 0 {
		return nil, errors.New("缺少用户 id")
	}
	if err := validateSupplierUser(userId); err != nil {
		return nil, err
	}
	profile := &model.SupplySupplierProfile{
		UserId:    userId,
		Enabled:   1,
		Remark:    truncate(remark, 255),
		CreatedBy: actorId,
	}
	if err := model.UpsertSupplySupplier(profile); err != nil {
		return nil, err
	}
	InsertAudit(actorId, "supplier.upsert", "supplier", userId, map[string]any{
		"remark": profile.Remark,
	}, actorIp)
	return profile, nil
}

// DeleteSupplier 删除供应商标记。
func DeleteSupplier(userId, actorId int64, actorIp string) error {
	if _, err := model.GetSupplySupplierByUserId(userId); err != nil {
		return errors.New("供应商不存在")
	}
	// 仍有关联绑定的供应商不允许直接删除
	var bound int64
	if err := model.DB.Model(&model.SupplyBinding{}).Where("supplier_user_id = ? AND phase <> ?", userId, model.SupplyPhaseArchived).Count(&bound).Error; err != nil {
		return err
	}
	if bound > 0 {
		return fmt.Errorf("该供应商仍关联 %d 个未归档绑定，请先调整归属后再删除", bound)
	}
	if err := model.DeleteSupplySupplierByUserId(userId); err != nil {
		return err
	}
	InsertAudit(actorId, "supplier.delete", "supplier", userId, nil, actorIp)
	return nil
}

// maskProxyForDisplay 防止在接口响应中回显带密码的代理地址。
func maskProxyForDisplay(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return raw
	}
	u.User = url.User(u.User.Username())
	return u.String()
}

// BindingFilter 绑定列表筛选条件。
type BindingFilter struct {
	UpstreamId     int64
	SupplierUserId int64
	Phase          string
	Keyword        string
	Offset         int
	Limit          int
}

// ListBindings 分页查询绑定列表。
func ListBindings(f BindingFilter) ([]*model.SupplyBinding, int64, error) {
	query := model.DB.Model(&model.SupplyBinding{})
	if f.UpstreamId > 0 {
		query = query.Where("upstream_id = ?", f.UpstreamId)
	}
	if f.SupplierUserId > 0 {
		query = query.Where("supplier_user_id = ?", f.SupplierUserId)
	}
	if f.Phase != "" {
		query = query.Where("phase = ?", f.Phase)
	}
	if f.Keyword != "" {
		like := "%" + f.Keyword + "%"
		if id, err := strconv.ParseInt(f.Keyword, 10, 64); err == nil {
			query = query.Where("remote_name LIKE ? OR remote_id = ?", like, id)
		} else {
			query = query.Where("remote_name LIKE ?", like)
		}
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if f.Limit <= 0 {
		f.Limit = 20
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	var list []*model.SupplyBinding
	if err := query.Order("id DESC").Offset(f.Offset).Limit(f.Limit).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}
