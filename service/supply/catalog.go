package supply

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/model"
)

const (
	channelFetchMaxPages = 200
)

// ClientForUpstream 根据上游配置构造客户端（解密 Access Token）。
func ClientForUpstream(u *model.SupplyUpstream) (*UpstreamClient, error) {
	if u == nil {
		return nil, errors.New("上游不存在")
	}
	if strings.EqualFold(u.AuthType, "login") {
		return nil, errors.New("一期仅支持 Access Token 接入，账号密码登录暂未启用")
	}
	if u.AuthType != "" && !strings.EqualFold(u.AuthType, "token") {
		return nil, fmt.Errorf("不支持的接入方式: %s", u.AuthType)
	}
	token, err := DecryptCredential(u.TokenEnc)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("上游未保存访问令牌")
	}
	st := GetSupplySetting()
	return NewUpstreamClient(UpstreamClientConfig{
		Endpoint:        u.Endpoint,
		Token:           token,
		UserIdHeader:    u.UserIdHeader,
		Timeout:         time.Duration(st.RequestTimeoutSeconds) * time.Second,
		AllowPrivate:    st.AllowPrivateUpstream,
		MinRequestGapMs: st.MinRequestIntervalMs,
	})
}

// FetchAllChannels 分页拉取上游全量渠道（每页 pageSize，最多 200 页）。
func FetchAllChannels(ctx context.Context, client *UpstreamClient, pageSize int) ([]RemoteChannel, error) {
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 100
	}
	all := make([]RemoteChannel, 0, pageSize)
	seen := make(map[int64]struct{})
	for page := 1; page <= channelFetchMaxPages; page++ {
		items, total, err := client.SearchChannels(ctx, page, pageSize, "")
		if err != nil {
			return nil, err
		}
		for _, ch := range items {
			if ch.Id <= 0 {
				continue
			}
			if _, dup := seen[ch.Id]; dup {
				continue
			}
			seen[ch.Id] = struct{}{}
			all = append(all, ch)
		}
		if len(items) < pageSize {
			break
		}
		if total > 0 && len(all) >= total {
			break
		}
		if len(all) >= channelFetchMaxPages*pageSize {
			break
		}
	}
	return all, nil
}

func remoteChannelToRow(upstreamId int64, ch RemoteChannel) *model.SupplyUpstreamChannel {
	return &model.SupplyUpstreamChannel{
		UpstreamId: upstreamId,
		RemoteId:   ch.Id,
		Name:       ch.Name,
		Type:       ch.Type,
		Status:     ch.Status,
		Models:     ch.Models,
		GroupName:  ch.Group,
		UsedQuota:  ch.UsedQuota,
		Priority:   ch.Priority,
		Weight:     ch.Weight,
		Tag:        ch.Tag,
		Remark:     ch.Remark,
	}
}

// SaveChannelSnapshot 全量替换某上游的渠道快照（事务内）。
func SaveChannelSnapshot(upstreamId int64, channels []RemoteChannel) error {
	rows := make([]*model.SupplyUpstreamChannel, 0, len(channels))
	for _, ch := range channels {
		rows = append(rows, remoteChannelToRow(upstreamId, ch))
	}
	return model.ReplaceSupplyUpstreamChannels(upstreamId, rows)
}

// SaveGroupSnapshot 全量替换分组快照。
func SaveGroupSnapshot(upstreamId int64, groups []GroupInfo) error {
	rows := make([]*model.SupplyUpstreamGroup, 0, len(groups))
	seen := make(map[string]struct{}, len(groups))
	for _, g := range groups {
		name := strings.TrimSpace(g.Name)
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		rows = append(rows, &model.SupplyUpstreamGroup{
			UpstreamId:  upstreamId,
			GroupName:   name,
			Description: g.Description,
		})
	}
	return model.ReplaceSupplyUpstreamGroups(upstreamId, rows)
}

// SaveModelSnapshot 全量替换模型清单快照。source 标记为 list（来自 models_enabled）。
func SaveModelSnapshot(upstreamId int64, names []string, source string) error {
	rows := make([]*model.SupplyUpstreamModel, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	for _, n := range names {
		name := strings.TrimSpace(n)
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		rows = append(rows, &model.SupplyUpstreamModel{
			UpstreamId: upstreamId,
			ModelName:  name,
			Source:     source,
		})
	}
	return model.ReplaceSupplyUpstreamModels(upstreamId, rows)
}

// CatalogChannel 渠道快照 + 绑定状态（供 catalog 页面使用）。
type CatalogChannel struct {
	model.SupplyUpstreamChannel
	BindingId int64  `json:"binding_id"`
	Phase     string `json:"phase"`
}

// CatalogResult 上游目录快照视图。
type CatalogResult struct {
	Groups       []*model.SupplyUpstreamGroup `json:"groups"`
	Models       []*model.SupplyUpstreamModel `json:"models"`
	Channels     []CatalogChannel             `json:"channels"`
	UnboundCount int                          `json:"unbound_count"`
}

// GetCatalog 返回上游的分组、模型、渠道快照以及绑定情况。
func GetCatalog(upstreamId int64) (*CatalogResult, error) {
	if _, err := model.GetSupplyUpstreamById(upstreamId); err != nil {
		return nil, err
	}
	groups, err := model.ListSupplyUpstreamGroups(upstreamId)
	if err != nil {
		return nil, err
	}
	models, err := model.ListSupplyUpstreamModels(upstreamId)
	if err != nil {
		return nil, err
	}
	channels, err := model.ListSupplyUpstreamChannels(upstreamId)
	if err != nil {
		return nil, err
	}
	bindings, err := model.ListSupplyBindings(upstreamId, nil)
	if err != nil {
		return nil, err
	}
	bindingByRemote := make(map[int64]*model.SupplyBinding, len(bindings))
	for _, b := range bindings {
		bindingByRemote[b.RemoteId] = b
	}
	out := &CatalogResult{
		Groups:   groups,
		Models:   models,
		Channels: make([]CatalogChannel, 0, len(channels)),
	}
	for _, ch := range channels {
		view := CatalogChannel{SupplyUpstreamChannel: *ch}
		if b, ok := bindingByRemote[ch.RemoteId]; ok {
			view.BindingId = b.Id
			view.Phase = b.Phase
		} else {
			out.UnboundCount++
		}
		out.Channels = append(out.Channels, view)
	}
	return out, nil
}

// ModelGapChannel 上游某条包含该模型的渠道。
type ModelGapChannel struct {
	RemoteId int64  `json:"remote_id"`
	Name     string `json:"name"`
	Group    string `json:"group_name"`
	Status   int    `json:"status"`
	Bound    bool   `json:"bound"`
}

// ModelGapSource 模型缺口的上游来源。
type ModelGapSource struct {
	UpstreamId   int64             `json:"upstream_id"`
	UpstreamName string            `json:"upstream_name"`
	InModelList  bool              `json:"in_model_list"`
	Channels     []ModelGapChannel `json:"channels"`
}

// ModelGap 本实例未启用、但上游有提供的模型。
type ModelGap struct {
	Model   string           `json:"model"`
	Sources []ModelGapSource `json:"sources"`
}

// ComputeModelGaps 计算模型缺口：上游快照（模型清单 + 渠道 models 字段）有而本地未启用的模型。
// upstreamId 为 0 时合并全部活跃上游，否则只计算指定上游。
func ComputeModelGaps(upstreamId int64) ([]ModelGap, error) {
	upstreams, err := model.ListSupplyUpstreams()
	if err != nil {
		return nil, err
	}
	var targets []*model.SupplyUpstream
	for _, u := range upstreams {
		if upstreamId > 0 && u.Id != upstreamId {
			continue
		}
		if u.Mode == "closed" {
			continue
		}
		targets = append(targets, u)
	}
	if upstreamId > 0 && len(targets) == 0 {
		return nil, errors.New("上游不存在")
	}
	local := make(map[string]struct{})
	for _, m := range model.GetEnabledModels() {
		local[m] = struct{}{}
	}
	gapMap := make(map[string]map[int64]*ModelGapSource)

	for _, u := range targets {
		models, err := model.ListSupplyUpstreamModels(u.Id)
		if err != nil {
			return nil, err
		}
		channels, err := model.ListSupplyUpstreamChannels(u.Id)
		if err != nil {
			return nil, err
		}
		bindings, err := model.ListSupplyBindings(u.Id, nil)
		if err != nil {
			return nil, err
		}
		bound := make(map[int64]struct{}, len(bindings))
		for _, b := range bindings {
			bound[b.RemoteId] = struct{}{}
		}
		inList := make(map[string]struct{}, len(models))
		for _, m := range models {
			if _, ok := local[m.ModelName]; ok {
				continue
			}
			if _, exists := inList[m.ModelName]; exists {
				continue
			}
			inList[m.ModelName] = struct{}{}
			addGapSource(gapMap, m.ModelName, u, true)
		}
		for _, ch := range channels {
			for _, m := range splitModels(ch.Models) {
				if _, ok := local[m]; ok {
					continue
				}
				src := addGapSource(gapMap, m, u, false)
				if _, ok := inList[m]; ok {
					src.InModelList = true
				}
				src.Channels = append(src.Channels, ModelGapChannel{
					RemoteId: ch.RemoteId,
					Name:     ch.Name,
					Group:    ch.GroupName,
					Status:   ch.Status,
					Bound:    hasKey(bound, ch.RemoteId),
				})
			}
		}
	}

	keys := make([]string, 0, len(gapMap))
	for k := range gapMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]ModelGap, 0, len(keys))
	for _, k := range keys {
		sources := make([]ModelGapSource, 0, len(gapMap[k]))
		for _, src := range gapMap[k] {
			sources = append(sources, *src)
		}
		sort.Slice(sources, func(i, j int) bool { return sources[i].UpstreamId < sources[j].UpstreamId })
		out = append(out, ModelGap{Model: k, Sources: sources})
	}
	return out, nil
}

func addGapSource(gapMap map[string]map[int64]*ModelGapSource, modelName string, u *model.SupplyUpstream, inList bool) *ModelGapSource {
	byUpstream, ok := gapMap[modelName]
	if !ok {
		byUpstream = make(map[int64]*ModelGapSource)
		gapMap[modelName] = byUpstream
	}
	src, ok := byUpstream[u.Id]
	if !ok {
		src = &ModelGapSource{UpstreamId: u.Id, UpstreamName: u.Name}
		byUpstream[u.Id] = src
	}
	if inList {
		src.InModelList = true
	}
	return src
}

func splitModels(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func hasKey[V any](m map[int64]V, k int64) bool {
	_, ok := m[k]
	return ok
}
