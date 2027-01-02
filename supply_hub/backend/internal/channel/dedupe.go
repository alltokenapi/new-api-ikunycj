package channel

import (
	"context"
	"fmt"
	"strings"

	"api-supply-hub/backend/internal/mainsite"
	"api-supply-hub/backend/internal/model"
)

// KeyConflictError 表示 Key 重复：hub 内已有渠道使用同一 Key，或主站已有渠道使用同一 Key。
// 属于业务错误，推送任务不自动重试（见 IsRetryable）。
type KeyConflictError struct{ Msg string }

func (e *KeyConflictError) Error() string { return e.Msg }

// channelKeys 把渠道明文 key 拆成单个 key 列表。
// 多 key 渠道（is_multi_key，即 multi_to_single）按行拆分（Vertex JSON 多 key 在主站/本地也按行存放 JSON 项）；
// 单 key 渠道整段 key 视为一个 key（含 Vertex JSON 等）。
func channelKeys(c *model.Channel, plain string) []string {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return nil
	}
	if c != nil && c.IsMultiKey == 1 {
		return splitKeyLines(plain)
	}
	return []string{plain}
}

// uniqueNonEmpty 返回去空白、去重后的 key 列表。
func uniqueNonEmpty(keys []string) []string {
	out := make([]string, 0, len(keys))
	seen := make(map[string]bool, len(keys))
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	return out
}

// checkHubKeyConflict 校验 Key 是否已被 hub 中其他渠道占用（全局唯一，跨供应商）。
// 同归属渠道在错误信息中给出名称与 ID；其他归属只说「其他渠道」，避免泄露他人渠道信息。
func (s *Service) checkHubKeyConflict(ctx context.Context, keys []string, excludeChannelId, ownerId int64) error {
	want := make(map[string]bool, len(keys))
	for _, k := range uniqueNonEmpty(keys) {
		want[k] = true
	}
	if len(want) == 0 {
		return nil
	}
	all, _, err := s.Channels.List(ctx, model.ChannelFilter{})
	if err != nil {
		return err
	}
	for _, c := range all {
		if c.Id == excludeChannelId || strings.TrimSpace(c.KeyEnc) == "" {
			continue
		}
		plain, derr := s.Cipher.Decrypt(c.KeyEnc)
		if derr != nil {
			continue
		}
		for _, k := range uniqueNonEmpty(channelKeys(c, plain)) {
			if want[k] {
				if c.OwnerId == ownerId {
					return &KeyConflictError{Msg: fmt.Sprintf("该 Key 已被渠道「%s」(ID %d) 使用，不允许重复提交", c.Name, c.Id)}
				}
				return &KeyConflictError{Msg: "该 Key 已被其他渠道使用，不允许重复提交"}
			}
		}
	}
	return nil
}

// findRemoteKeyConflicts 在主站按 Key 查重：对每个单 key 及多 key 拼接串调用主站搜索接口。
// new-api 的 /api/channel/search 对 key 列是整列精确匹配（单 key 渠道，或 key 列表完全一致的多 key
// 渠道可命中），因此主站多 key 渠道仅部分包含某个 key 时无法被该接口识别。
// excludeRemoteId 用于更新时排除渠道自身。
func (s *Service) findRemoteKeyConflicts(ctx context.Context, cli *mainsite.Client, keys []string, excludeRemoteId int64) ([]*mainsite.RemoteChannel, error) {
	probes := uniqueNonEmpty(keys)
	if len(keys) > 1 {
		if joined := strings.Join(keys, "\n"); strings.TrimSpace(joined) != "" {
			probes = uniqueNonEmpty(append(probes, joined))
		}
	}
	var hits []*mainsite.RemoteChannel
	hitIds := map[int64]bool{}
	for _, k := range probes {
		items, _, err := cli.SearchChannels(ctx, k, 1, 100)
		if err != nil {
			return nil, err
		}
		for _, rc := range items {
			if rc.Id <= 0 || rc.Id == excludeRemoteId || hitIds[rc.Id] {
				continue
			}
			hitIds[rc.Id] = true
			hits = append(hits, rc)
		}
	}
	return hits, nil
}

// resolveRemoteConflict 在主站按 Key 查重并给出提交结论。返回 (adoptRemoteId, conflictErr)。
//   - excludeRemoteId > 0（更新已有渠道）：命中任何其他渠道即为冲突；
//   - excludeRemoteId == 0（新建）：任何 Key 命中都视为冲突（主站已有渠道使用同一 Key）；
//     allowAdopt 仅用于失败重试（attempts>0）：主站存在唯一一条同名且同 Key 的渠道时，视为上次已创建
//     成功但未回查入库的结果，沿用其 id（幂等）；新提交（allowAdopt=false）不沿用，直接判冲突；
//   - 主站存在同名渠道但 Key 不同：不能按名称绑定（否则后续更新会覆盖原渠道 Key），判冲突。
func (s *Service) resolveRemoteConflict(ctx context.Context, cli *mainsite.Client, name string, keys []string, excludeRemoteId int64, allowAdopt bool) (int64, error) {
	hits, err := s.findRemoteKeyConflicts(ctx, cli, keys, excludeRemoteId)
	if err != nil {
		return 0, err
	}
	var sameName *mainsite.RemoteChannel
	for _, h := range hits {
		if !allowAdopt || h.Name != name {
			return 0, &KeyConflictError{Msg: fmt.Sprintf("该 Key 在 new-api 主站已被渠道「%s」(ID %d) 使用，不允许重复提交", h.Name, h.Id)}
		}
		if sameName != nil {
			return 0, &KeyConflictError{Msg: "该 Key 在 new-api 主站对应多个渠道，存在重复，请先人工处理"}
		}
		sameName = h
	}
	if sameName != nil {
		return sameName.Id, nil
	}
	if excludeRemoteId <= 0 {
		if id, ferr := cli.FindChannelIDByName(ctx, name); ferr == nil && id > 0 {
			return 0, &KeyConflictError{Msg: fmt.Sprintf("new-api 主站已存在同名渠道「%s」(ID %d) 且 Key 不同，不允许重复提交，请修改渠道名称", name, id)}
		}
	}
	return 0, nil
}
