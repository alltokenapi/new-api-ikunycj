package usage

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"api-supply-hub/backend/internal/mainsite"
	"api-supply-hub/backend/internal/model"
)

// Service 用量抄表与账单汇总。
type Service struct {
	Channels  model.ChannelRepo
	Usage     model.UsageRepo
	SyncJobs  model.SyncJobRepo
	Audits    model.AuditRepo
	MainSite  model.MainSiteRepo
	NewClient func(ctx context.Context) (*mainsite.Client, error)
}

// UnitsToMicro 把 quota 单位的差量换算成微美元整数（1 USD = 1,000,000 micro）。
func UnitsToMicro(units, quotaPerUnit int64) int64 {
	if quotaPerUnit <= 0 {
		return 0
	}
	// 四舍五入：units*1e6 / perUnit
	neg := units < 0 || quotaPerUnit < 0
	if units < 0 {
		units = -units
	}
	if quotaPerUnit < 0 {
		quotaPerUnit = -quotaPerUnit
	}
	res := (units*1_000_000 + quotaPerUnit/2) / quotaPerUnit
	if neg {
		return -res
	}
	return res
}

// PullSummary 一次拉取的结果。
type PullSummary struct {
	Checked  int `json:"checked"`
	Updated  int `json:"updated"`
	Deltas   int `json:"deltas"`
	Issues   int `json:"issues"`
	Baseline int `json:"baseline"`
	Failed   int `json:"failed"`
}

// PullAll 对所有 active 渠道拉取主站 used_quota 并抄表。
func (s *Service) PullAll(ctx context.Context, trigger string) (*PullSummary, error) {
	return s.pull(ctx, trigger, nil)
}

// PullScoped 按渠道过滤条件拉取（用于一级/二级供应商手动刷新自己可见的渠道）。
// filter.Status 固定为 active，OwnerIds/RootL1Id 由调用方按权限设置；空过滤等同 PullAll。
func (s *Service) PullScoped(ctx context.Context, trigger string, filter model.ChannelFilter) (*PullSummary, error) {
	filter.Status = model.ChannelActive
	return s.pull(ctx, trigger, &filter)
}

// ErrMainSiteNotConfigured 主站连接未配置（或 token 未设置）。
var ErrMainSiteNotConfigured = errors.New("主站未配置，请先在设置页完成主站连接")

func (s *Service) pull(ctx context.Context, trigger string, filter *model.ChannelFilter) (*PullSummary, error) {
	startedAt := time.Now().Unix()
	ms, err := s.MainSite.Get(ctx)
	if err != nil {
		return &PullSummary{}, err
	}
	if strings.TrimSpace(ms.Endpoint) == "" || strings.TrimSpace(ms.AdminTokenEnc) == "" {
		return &PullSummary{}, ErrMainSiteNotConfigured
	}
	job := &model.SyncJob{Type: model.SyncTypeUsagePull, Trigger: trigger, State: "running", StartedAt: startedAt, CreatedAt: startedAt}
	_ = s.SyncJobs.Create(ctx, job)

	sum := &PullSummary{}
	cli, err := s.NewClient(ctx)
	if err != nil {
		s.finishJob(ctx, job, sum, err)
		return sum, err
	}
	var channels []*model.Channel
	if filter == nil {
		channels, err = s.Channels.ListActive(ctx)
	} else {
		f := *filter
		f.Limit = 0 // 不分页：拉取全部可见 active 渠道
		channels, _, err = s.Channels.List(ctx, f)
	}
	if err != nil {
		s.finishJob(ctx, job, sum, err)
		return sum, err
	}
	perUnit := ms.QuotaPerUnit
	for _, ch := range channels {
		if ctx.Err() != nil {
			err = ctx.Err()
			break
		}
		sum.Checked++
		if err := s.PullOne(ctx, cli, ch, perUnit, sum); err != nil {
			sum.Failed++
		}
	}
	s.finishJob(ctx, job, sum, err)
	return sum, err
}

func (s *Service) finishJob(ctx context.Context, job *model.SyncJob, sum *PullSummary, jobErr error) {
	now := time.Now().Unix()
	job.FinishedAt = now
	job.State = "succeeded"
	if jobErr != nil {
		job.State = "failed"
		job.Error = jobErr.Error()
	}
	raw, _ := jsonMarshal(sum)
	job.Summary = string(raw)
	_ = s.SyncJobs.Update(ctx, job)
}

// PullOne 抄一个渠道。成功返回 nil；失败只记录到 sum 并返回 error。
func (s *Service) PullOne(ctx context.Context, cli *mainsite.Client, ch *model.Channel, quotaPerUnit int64, sum *PullSummary) error {
	now := time.Now().Unix()
	remote, err := cli.GetChannel(ctx, ch.RemoteChannelId)
	if err != nil {
		if ae, ok := err.(*mainsite.APIError); ok && ae.Status == 404 {
			if cerr := s.recordIssue(ctx, ch, model.IssueAbsent, "主站渠道不存在或已删除", 0, 0, now); cerr == nil && sum != nil {
				sum.Issues++
			}
			return nil
		}
		if sum != nil {
			sum.Failed++
		}
		return err
	}
	st, err := s.Usage.GetState(ctx, ch.Id)
	if err != nil {
		return err
	}
	if quotaPerUnit <= 0 {
		quotaPerUnit = st.LastPerUnit
	}
	// 单位变化防护
	if st.BaselineSet == 1 && st.LastPerUnit > 0 && quotaPerUnit > 0 && st.LastPerUnit != quotaPerUnit {
		st.IssueKind = model.IssueUnitChange
		st.UpdatedAt = now
		_ = s.Usage.SaveState(ctx, st)
		if cerr := s.recordIssue(ctx, ch, model.IssueUnitChange,
			fmt.Sprintf("quota_per_unit 变化: %d → %d", st.LastPerUnit, quotaPerUnit),
			st.LastUsedQuota, remote.UsedQuota, now); cerr == nil && sum != nil {
			sum.Issues++
		}
		return nil
	}
	// 首次基线
	if st.BaselineSet == 0 {
		st.BaselineSet = 1
		st.LastUsedQuota = remote.UsedQuota
		st.LastPerUnit = quotaPerUnit
		st.LastObservedAt = now
		st.IssueKind = ""
		st.UpdatedAt = now
		if err := s.Usage.SaveState(ctx, st); err != nil {
			return err
		}
		_ = s.Usage.InsertSnapshot(ctx, &model.UsageSnapshot{ChannelId: ch.Id, UsedQuota: remote.UsedQuota, ObservedAt: now})
		if sum != nil {
			sum.Baseline++
			sum.Updated++
		}
		return nil
	}
	// 回退防护
	if remote.UsedQuota < st.LastUsedQuota {
		st.IssueKind = model.IssueRegress
		st.LastObservedAt = now
		st.UpdatedAt = now
		_ = s.Usage.SaveState(ctx, st)
		if cerr := s.recordIssue(ctx, ch, model.IssueRegress,
			fmt.Sprintf("used_quota 回退: %d → %d", st.LastUsedQuota, remote.UsedQuota),
			st.LastUsedQuota, remote.UsedQuota, now); cerr == nil && sum != nil {
			sum.Issues++
		}
		return nil
	}
	// 无变化
	if remote.UsedQuota == st.LastUsedQuota {
		st.LastObservedAt = now
		st.UpdatedAt = now
		st.IssueKind = ""
		_ = s.Usage.SaveState(ctx, st)
		return nil
	}
	// 正常增长
	deltaUnits := remote.UsedQuota - st.LastUsedQuota
	deltaMicro := UnitsToMicro(deltaUnits, quotaPerUnit)
	delta := &model.UsageDelta{
		ChannelId: ch.Id, OwnerId: ch.OwnerId, RootL1Id: ch.RootL1Id,
		FromUnits: st.LastUsedQuota, ToUnits: remote.UsedQuota,
		DeltaUnits: deltaUnits, DeltaMicro: deltaMicro, PerUnit: quotaPerUnit,
		PeriodStart: st.LastObservedAt, PeriodEnd: now, CreatedAt: now,
	}
	inserted, err := s.Usage.InsertDelta(ctx, delta)
	if err != nil {
		return err
	}
	if inserted {
		day := time.Unix(now, 0).UTC().Format("2006-01-02")
		if err := s.Usage.UpsertDaily(ctx, day, ch.Id, ch.OwnerId, ch.RootL1Id, deltaUnits, deltaMicro, now); err != nil {
			return err
		}
		if sum != nil {
			sum.Deltas++
		}
	}
	st.LastUsedQuota = remote.UsedQuota
	st.LastPerUnit = quotaPerUnit
	st.LastObservedAt = now
	st.IssueKind = ""
	st.UpdatedAt = now
	if err := s.Usage.SaveState(ctx, st); err != nil {
		return err
	}
	_ = s.Usage.InsertSnapshot(ctx, &model.UsageSnapshot{ChannelId: ch.Id, UsedQuota: remote.UsedQuota, ObservedAt: now})
	if sum != nil {
		sum.Updated++
	}
	return nil
}

func (s *Service) recordIssue(ctx context.Context, ch *model.Channel, kind, detail string, prev, cur, now int64) error {
	return s.Usage.InsertIssue(ctx, &model.UsageIssue{
		ChannelId: ch.Id, Kind: kind, State: model.IssueStateOpen, Detail: detail,
		PrevUnits: prev, CurUnits: cur, CreatedAt: now,
	})
}

// ---- 账单查询 ----

type SummaryQuery struct {
	GroupBy   string
	From      string
	To        string
	Scope     string // tree / self
	ChannelId int64
	User      *model.User
}

type SummaryItem struct {
	Key        string `json:"key"`
	Label      string `json:"label,omitempty"`
	DeltaUnits int64  `json:"delta_units"`
	DeltaMicro int64  `json:"delta_micro"`
	USD        string `json:"usd"`
	Readings   int64  `json:"readings"`
}

type SummaryResult struct {
	GroupBy    string        `json:"group_by"`
	From       string        `json:"from"`
	To         string        `json:"to"`
	Scope      string        `json:"scope"`
	Items      []SummaryItem `json:"items"`
	DeltaUnits int64         `json:"delta_units"`
	DeltaMicro int64         `json:"delta_micro"`
	USD        string        `json:"usd"`
}

// Summarize 按供应商树汇总：默认含下属（tree），self 仅自身。
func (s *Service) Summarize(ctx context.Context, q SummaryQuery, userRepo model.UserRepo) (*SummaryResult, error) {
	switch q.GroupBy {
	case "", "day":
		q.GroupBy = "day"
	case "channel", "supplier", "owner":
	default:
		return nil, fmt.Errorf("不支持的 group_by: %s（可选 day/channel/supplier）", q.GroupBy)
	}
	from, err := normalizeDay(q.From)
	if err != nil {
		return nil, err
	}
	to, err := normalizeDay(q.To)
	if err != nil {
		return nil, err
	}
	f := model.SummaryFilter{From: from, To: to, GroupBy: q.GroupBy, ChannelId: q.ChannelId}
	scope := q.Scope
	if scope == "" {
		scope = "tree"
	}
	if scope != "tree" && scope != "self" {
		return nil, errors.New("scope 只能为 tree 或 self")
	}
	switch q.User.Role {
	case model.RoleSuperAdmin:
		// 超管不限制（可选择按某个一级过滤由前端传参，这里暂不限制）
	case model.RoleSupplierL1:
		if scope == "self" {
			f.OwnerId = q.User.Id
		} else {
			f.RootL1Id = q.User.Id
		}
	case model.RoleSupplierL2:
		f.OwnerId = q.User.Id
	default:
		return nil, errors.New("无权限")
	}
	// 指定 channel_id 时仍必须落在本人可见归属内（f 上的归属过滤已经限制，这里防御性校验渠道存在性）。
	if f.ChannelId > 0 && q.User.Role != model.RoleSuperAdmin {
		if ch, cerr := s.Channels.GetByID(ctx, f.ChannelId); cerr != nil || ch == nil {
			return nil, errors.New("渠道不存在")
		} else if !channelVisibleTo(q.User, ch) {
			return nil, errors.New("无权查看该渠道账单")
		}
	}
	rows, err := s.Usage.Summarize(ctx, f)
	if err != nil {
		return nil, err
	}
	out := &SummaryResult{GroupBy: q.GroupBy, From: from, To: to, Scope: scope, Items: make([]SummaryItem, 0, len(rows))}
	labels := s.resolveLabels(ctx, q.GroupBy, rows, userRepo)
	for _, r := range rows {
		item := SummaryItem{Key: r.Key, Label: labels[r.Key], DeltaUnits: r.DeltaUnits, DeltaMicro: r.DeltaMicro, USD: FormatUSD(r.DeltaMicro), Readings: r.Readings}
		out.Items = append(out.Items, item)
		out.DeltaUnits += r.DeltaUnits
		out.DeltaMicro += r.DeltaMicro
	}
	out.USD = FormatUSD(out.DeltaMicro)
	return out, nil
}

func (s *Service) resolveLabels(ctx context.Context, groupBy string, rows []*model.SummaryRow, userRepo model.UserRepo) map[string]string {
	out := make(map[string]string, len(rows))
	if groupBy != "channel" && groupBy != "supplier" && groupBy != "owner" {
		return out
	}
	for _, r := range rows {
		key := r.Key
		if groupBy == "channel" {
			if id, err := strconv.ParseInt(key, 10, 64); err == nil {
				if ch, err := s.Channels.GetByID(ctx, id); err == nil && ch != nil {
					out[key] = ch.Name
				}
			}
			continue
		}
		if id, err := strconv.ParseInt(key, 10, 64); err == nil && id > 0 && userRepo != nil {
			if u, err := userRepo.GetByID(ctx, id); err == nil && u != nil {
				if u.DisplayName != "" {
					out[key] = u.DisplayName + " (" + u.Username + ")"
				} else {
					out[key] = u.Username
				}
			}
		} else if key == "0" {
			out[key] = "未分配"
		}
	}
	return out
}

func normalizeDay(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return "", fmt.Errorf("日期格式应为 YYYY-MM-DD: %s", s)
	}
	return t.UTC().Format("2006-01-02"), nil
}

// FormatUSD 把微美元整数格式化为 6 位小数。
func FormatUSD(micro int64) string {
	sign := ""
	if micro < 0 {
		sign = "-"
		micro = -micro
	}
	return fmt.Sprintf("%s%d.%06d", sign, micro/1_000_000, micro%1_000_000)
}

// ListDeltas 增量流水（按可见范围过滤）。
func (s *Service) ListDeltas(ctx context.Context, user *model.User, channelId int64, fromUnix, toUnix int64, offset, limit int) ([]*model.UsageDelta, int64, error) {
	f := model.DeltaFilter{ChannelId: channelId, FromUnix: fromUnix, ToUnix: toUnix, Offset: offset, Limit: limit}
	switch user.Role {
	case model.RoleSuperAdmin:
	case model.RoleSupplierL1:
		f.RootL1Id = user.Id
	case model.RoleSupplierL2:
		f.OwnerIds = []int64{user.Id}
	default:
		return nil, 0, errors.New("无权限")
	}
	return s.Usage.ListDeltas(ctx, f)
}

// channelVisibleTo 渠道归属隔离：超管全部；一级：自己或下属（root_l1_id）；二级：仅自己。
func channelVisibleTo(user *model.User, ch *model.Channel) bool {
	if user == nil || ch == nil {
		return false
	}
	switch user.Role {
	case model.RoleSuperAdmin:
		return true
	case model.RoleSupplierL1:
		return ch.RootL1Id == user.Id || ch.OwnerId == user.Id
	case model.RoleSupplierL2:
		return ch.OwnerId == user.Id
	}
	return false
}

// IssueVisibleTo 校验异常对应的渠道是否对当前用户可见（用于 resolve 前鉴权）。
func (s *Service) IssueVisibleTo(ctx context.Context, user *model.User, issue *model.UsageIssue) (bool, error) {
	if user == nil || issue == nil {
		return false, nil
	}
	if user.Role == model.RoleSuperAdmin {
		return true, nil
	}
	if user.Role != model.RoleSupplierL1 {
		// 二级供应商不能处理异常
		return false, nil
	}
	ch, err := s.Channels.GetByID(ctx, issue.ChannelId)
	if err != nil || ch == nil {
		return false, err
	}
	return channelVisibleTo(user, ch), nil
}

// ListIssues 抄表异常（按可见范围过滤）。
func (s *Service) ListIssues(ctx context.Context, user *model.User, state string, offset, limit int) ([]*model.UsageIssue, int64, error) {
	channelIds, err := s.visibleChannelIds(ctx, user)
	if err != nil {
		return nil, 0, err
	}
	return s.Usage.ListIssues(ctx, channelIds, state, offset, limit)
}

func (s *Service) visibleChannelIds(ctx context.Context, user *model.User) ([]int64, error) {
	if user.Role == model.RoleSuperAdmin {
		return nil, nil
	}
	f := model.ChannelFilter{Limit: 10000}
	if user.Role == model.RoleSupplierL1 {
		f.RootL1Id = user.Id
	} else {
		f.OwnerIds = []int64{user.Id}
	}
	list, _, err := s.Channels.List(ctx, f)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(list))
	for _, c := range list {
		ids = append(ids, c.Id)
	}
	return ids, nil
}

func jsonMarshal(v any) ([]byte, error) {
	return jsonMarshalImpl(v)
}
