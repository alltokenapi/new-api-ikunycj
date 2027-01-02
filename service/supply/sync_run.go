package supply

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const (
	upstreamSyncLockTTL    = 600 // 10 分钟
	upstreamSyncLockPrefix = "upstream-sync:"
)

// SyncSummary 一轮上游同步的摘要（写入手动 job 的 summary / 系统任务结果）。
type SyncSummary struct {
	UpstreamId    int64    `json:"upstream_id"`
	UpstreamName  string   `json:"upstream_name"`
	JobIds        []int64  `json:"job_ids,omitempty"`
	Channels      int      `json:"channels"`
	CatalogSynced bool     `json:"catalog_synced"`
	Bindings      int      `json:"bindings"`
	Deltas        int      `json:"deltas"`
	IssuesCreated int      `json:"issues_created"`
	Warnings      []string `json:"warnings,omitempty"`
	Error         string   `json:"error,omitempty"`
	DurationMs    int64    `json:"duration_ms"`
	Skipped       string   `json:"skipped,omitempty"`
}

// TickSummary 一次 tick 的汇总。
type TickSummary struct {
	Synced int           `json:"synced"`
	Failed int           `json:"failed"`
	Runs   []SyncSummary `json:"runs,omitempty"`
}

func upstreamSyncLockKey(upstreamId int64) string {
	return fmt.Sprintf("%s%d", upstreamSyncLockPrefix, upstreamId)
}

func upstreamMinInterval(u *model.SupplyUpstream) time.Duration {
	cfg := GetSupplySetting().SyncIntervalSeconds
	if u.MinIntervalSeconds > 0 && u.MinIntervalSeconds > cfg {
		cfg = u.MinIntervalSeconds
	}
	if cfg < 30 {
		cfg = 30
	}
	return time.Duration(cfg) * time.Second
}

// RunSyncTick 调度入口：处理 manual pending job，并同步到期上游。
func RunSyncTick(ctx context.Context) *TickSummary {
	summary := &TickSummary{}
	pending, err := model.FindPendingSupplySyncJobs(0)
	if err != nil {
		common.SysLog("supply sync: query pending jobs failed: " + err.Error())
		return summary
	}
	queued := make(map[int64]bool)
	for _, job := range pending {
		if ctx.Err() != nil {
			break
		}
		id := job.UpstreamId
		queued[id] = true
		if _, ok := summariesSeen(summary, id); ok {
			continue
		}
		res := syncUpstream(ctx, id, true)
		recordRun(summary, res)
	}
	if ctx.Err() != nil {
		return summary
	}
	upstreams, err := model.ListSupplyUpstreams()
	if err != nil {
		common.SysLog("supply sync: list upstreams failed: " + err.Error())
		return summary
	}
	now := time.Now().Unix()
	for _, u := range upstreams {
		if ctx.Err() != nil {
			break
		}
		if u.Mode != "open" && u.Mode != "read_only" {
			continue
		}
		if queued[u.Id] {
			continue
		}
		interval := upstreamMinInterval(u)
		if u.LastSyncAt > 0 && now-u.LastSyncAt < int64(interval.Seconds()) {
			continue
		}
		res := syncUpstream(ctx, u.Id, false)
		recordRun(summary, res)
	}
	return summary
}

func summariesSeen(s *TickSummary, upstreamId int64) (*SyncSummary, bool) {
	for i := range s.Runs {
		if s.Runs[i].UpstreamId == upstreamId {
			return &s.Runs[i], true
		}
	}
	return nil, false
}

func recordRun(s *TickSummary, res SyncSummary) {
	if res.Skipped != "" && res.Error == "" && res.Bindings == 0 && res.Channels == 0 {
		// 抢锁失败等跳过不计入失败
		if res.Skipped == "lock_busy" {
			return
		}
	}
	s.Runs = append(s.Runs, res)
	if res.Error != "" {
		s.Failed++
	} else if res.Skipped == "" {
		s.Synced++
	}
}

// syncUpstream 对单个上游执行一轮同步（catalog 快照 + 抄表）。
// force 表示由手动 job 触发（至少有一项要跑）。
func syncUpstream(ctx context.Context, upstreamId int64, force bool) SyncSummary {
	start := time.Now()
	res := SyncSummary{UpstreamId: upstreamId}
	defer func() { res.DurationMs = time.Since(start).Milliseconds() }()

	up, err := model.GetSupplyUpstreamById(upstreamId)
	if err != nil {
		res.Error = "上游不存在"
		return res
	}
	res.UpstreamName = up.Name
	if up.Mode == "closed" || up.Mode == "paused" {
		res.Skipped = "upstream_" + up.Mode
		// 上游已暂停/关闭：把手动 job 置为失败，避免每轮 tick 反复重试
		if pendingJobs, jerr := model.FindPendingSupplySyncJobs(upstreamId); jerr == nil {
			for _, j := range pendingJobs {
				_ = model.UpdateSupplySyncJob(j.Id, map[string]any{
					"state":       model.SupplyJobStateFailed,
					"finished_at": common.GetTimestamp(),
					"error":       "上游当前模式为 " + up.Mode + "，无法同步",
				})
			}
		}
		return res
	}

	holder := fmt.Sprintf("sync-%d-%s", upstreamId, common.GetRandomString(12))
	now := time.Now().Unix()
	acquired, err := model.AcquireSupplyLock(upstreamSyncLockKey(upstreamId), holder, now, now+upstreamSyncLockTTL)
	if err != nil {
		res.Error = "获取同步锁失败: " + RedactError(err)
		return res
	}
	if !acquired {
		res.Skipped = "lock_busy"
		return res
	}
	defer func() {
		if rerr := model.ReleaseSupplyLock(upstreamSyncLockKey(upstreamId), holder); rerr != nil {
			common.SysLog("supply sync: release lock failed: " + rerr.Error())
		}
	}()

	// 汇总本轮要做的内容
	jobs, err := model.FindPendingSupplySyncJobs(upstreamId)
	if err != nil {
		res.Error = "读取同步任务失败: " + RedactError(err)
		return res
	}
	wantCatalog := false
	wantUsage := false
	if force || len(jobs) > 0 {
		for _, j := range jobs {
			res.JobIds = append(res.JobIds, j.Id)
			switch j.Kind {
			case model.SupplyJobKindAll:
				wantCatalog = true
				wantUsage = true
			case model.SupplyJobKindCatalog:
				wantCatalog = true
			case model.SupplyJobKindUsage:
				wantUsage = true
			default:
				wantCatalog = true
				wantUsage = true
			}
		}
	}
	if !wantCatalog && !wantUsage {
		// 定时轮：catalog 每轮刷新（快照成本低），usage 抄表
		wantCatalog = true
		wantUsage = true
	}
	if wantCatalog {
		for _, jid := range res.JobIds {
			_ = model.UpdateSupplySyncJob(jid, map[string]any{
				"state":      model.SupplyJobStateRunning,
				"started_at": common.GetTimestamp(),
			})
		}
	}

	fail := func(msg string) SyncSummary {
		nowTs := common.GetTimestamp()
		res.Error = msg
		fields := map[string]any{
			"last_sync_state":      "failed",
			"last_error":           truncate(msg, 2048),
			"consecutive_failures": up.ConsecutiveFailures + 1,
			"updated_at":           nowTs,
		}
		if err := model.DB.Model(&model.SupplyUpstream{}).Where("id = ?", up.Id).Updates(fields).Error; err != nil {
			common.SysLog("supply sync: update upstream failure state failed: " + err.Error())
		}
		for _, jid := range res.JobIds {
			_ = model.UpdateSupplySyncJob(jid, map[string]any{
				"state":       model.SupplyJobStateFailed,
				"finished_at": nowTs,
				"error":       truncate(msg, 2048),
			})
		}
		return res
	}

	client, err := ClientForUpstream(up)
	if err != nil {
		return fail("构造上游客户端失败: " + RedactError(err))
	}

	// 1. 拉取 /api/status 校验 quota_per_unit
	statusInfo, err := client.Status(ctx)
	if err != nil {
		var unitErr *UnitInvalidError
		if errors.As(err, &unitErr) {
			// 单位无效：记录上游级 unit_change 异常并暂停入账，但继续更新清单快照
			if uerr := recordUnitChangeIssue(up, 0, "invalid_value", unitErr.Raw, 0); uerr != nil {
				common.SysLog("supply sync: record invalid unit issue failed: " + uerr.Error())
			}
			msg := unitErr.Error()
			res.Error = msg
			return fail(truncate(msg, 512))
		}
		return fail("读取上游状态失败: " + RedactError(err))
	}
	perUnit := statusInfo.QuotaPerUnit
	unitChanged := false
	if up.QuotaPerUnit != 0 && up.QuotaPerUnit != perUnit {
		unitChanged = true
		if err := recordUnitChangeIssue(up, up.QuotaPerUnit, "changed", statusInfo.QuotaPerUnitRaw, perUnit); err != nil {
			common.SysLog("supply sync: record unit change issue failed: " + err.Error())
		}
	} else if up.QuotaPerUnit == perUnit {
		// 单位与已确认值一致：若此前因 invalid_value 留存了上游级异常，自动关闭
		if err := autoCloseInvalidUnitIssue(up); err != nil {
			common.SysLog("supply sync: auto close unit issue failed: " + err.Error())
		}
	}
	if up.QuotaPerUnit == 0 {
		// 首次接入：缓存当前单位
		if err := model.DB.Model(&model.SupplyUpstream{}).Where("id = ?", up.Id).Updates(map[string]any{
			"quota_per_unit":    perUnit,
			"quota_per_unit_at": common.GetTimestamp(),
			"updated_at":        common.GetTimestamp(),
		}).Error; err != nil {
			common.SysLog("supply sync: cache quota_per_unit failed: " + err.Error())
		}
	}

	// 2. 全量分页拉取渠道清单
	pageSize := GetSupplySetting().PageSize
	remotes, err := FetchAllChannels(ctx, client, pageSize)
	if err != nil {
		return fail("拉取上游渠道列表失败: " + RedactError(err))
	}
	res.Channels = len(remotes)
	if unitChanged {
		// 清单快照仍更新，但本轮暂停用量入账
		if err := SaveChannelSnapshot(up.Id, remotes); err != nil {
			return fail("保存渠道快照失败: " + RedactError(err))
		}
		res.Skipped = "unit_change_pending"
		unitErr := "quota_per_unit 已变化（原值 " + fmt.Sprintf("%d", up.QuotaPerUnit) + "，新值 " + fmt.Sprintf("%d", perUnit) + "），等待人工确认后恢复入账"
		updateUpstreamAfterRun(up, res, "partial", unitErr, 0, true)
		// 手动 job 必须收尾，否则会一直停留在 running
		nowTs := common.GetTimestamp()
		for _, jid := range res.JobIds {
			_ = model.UpdateSupplySyncJob(jid, map[string]any{
				"state":       model.SupplyJobStateFailed,
				"finished_at": nowTs,
				"error":       unitErr,
				"summary":     summarized(res),
			})
		}
		res.Warnings = append(res.Warnings, "unit_change_pending")
		return res
	}

	// 3. 清单快照
	if err := SaveChannelSnapshot(up.Id, remotes); err != nil {
		return fail("保存渠道快照失败: " + RedactError(err))
	}

	// 4. 目录（分组/模型）快照：失败仅记 warning
	warnings := make([]string, 0, 2)
	if wantCatalog {
		res.CatalogSynced = true
		groups, gerr := client.UserGroups(ctx)
		if gerr != nil {
			warnings = append(warnings, "分组同步失败: "+RedactError(gerr))
		} else if serr := SaveGroupSnapshot(up.Id, groups); serr != nil {
			warnings = append(warnings, "分组快照保存失败: "+RedactError(serr))
		}
		modelNames, merr := client.ModelsEnabled(ctx)
		if merr != nil {
			warnings = append(warnings, "模型同步失败: "+RedactError(merr))
		} else if serr := SaveModelSnapshot(up.Id, modelNames, "list"); serr != nil {
			warnings = append(warnings, "模型快照保存失败: "+RedactError(serr))
		}
	}
	res.Warnings = warnings

	// 5. 抄表
	if wantUsage {
		bindings, err := model.ListTrackedSupplyBindings(up.Id)
		if err != nil {
			return fail("加载绑定列表失败: " + RedactError(err))
		}
		remoteById := make(map[int64]RemoteChannel, len(remotes))
		for _, ch := range remotes {
			remoteById[ch.Id] = ch
		}
		observedAt := time.Now().Unix()
		for _, b := range bindings {
			if ctx.Err() != nil {
				return fail("同步已取消")
			}
			res.Bindings++
			var mr *MeterRemote
			if ch, ok := remoteById[b.RemoteId]; ok {
				mr = &MeterRemote{Name: ch.Name, Status: ch.Status, UsedQuota: ch.UsedQuota}
			}
			outcome, err := ApplyMeterReading(MeterInput{
				BindingId:       b.Id,
				ExpectedVersion: -1,
				Remote:          mr,
				PerUnit:         perUnit,
				Now:             observedAt,
			})
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("绑定 %d 抄表失败: %s", b.Id, RedactError(err)))
				continue
			}
			if outcome != nil {
				switch outcome.Action {
				case MeterActionDelta:
					res.Deltas++
				case MeterActionAbsent, MeterActionRegress, MeterActionUnitChange:
					res.IssuesCreated++
				}
			}
			// 刷新远端名称
			if mr != nil && mr.Name != "" && mr.Name != b.RemoteName {
				_ = model.UpdateSupplyBindingFields(b.Id, map[string]any{"remote_name": mr.Name})
			}
		}
	}

	// 6. 更新上游状态与 job
	state := "ok"
	lastErr := ""
	if len(warnings) > 0 {
		state = "partial"
		lastErr = truncate(strings.Join(warnings, "; "), 2048)
	}
	res.Warnings = warnings
	updateUpstreamAfterRun(up, res, state, lastErr, res.IssuesCreated, false)
	nowTs := common.GetTimestamp()
	for _, jid := range res.JobIds {
		_ = model.UpdateSupplySyncJob(jid, map[string]any{
			"state":       model.SupplyJobStateSucceeded,
			"finished_at": nowTs,
			"summary":     summarized(res),
		})
	}
	common.SysLog(fmt.Sprintf("supply sync upstream=%d(%s) channels=%d bindings=%d deltas=%d issues=%d warnings=%d duration=%dms",
		up.Id, up.Name, res.Channels, res.Bindings, res.Deltas, res.IssuesCreated, len(warnings), res.DurationMs))
	return res
}

func summarized(res SyncSummary) string {
	raw, _ := common.Marshal(map[string]any{
		"channels": res.Channels,
		"bindings": res.Bindings,
		"deltas":   res.Deltas,
		"issues":   res.IssuesCreated,
		"warnings": len(res.Warnings),
	})
	return string(raw)
}

func updateUpstreamAfterRun(up *model.SupplyUpstream, res SyncSummary, state, lastErr string, issues int, keepFailures bool) {
	nowTs := common.GetTimestamp()
	fields := map[string]any{
		"last_sync_state": state,
		"last_error":      lastErr,
		"updated_at":      nowTs,
	}
	if state == "ok" {
		fields["last_sync_at"] = nowTs
		fields["consecutive_failures"] = 0
	} else if state == "partial" {
		fields["last_sync_at"] = nowTs
		if !keepFailures {
			fields["consecutive_failures"] = 0
		}
	}
	if err := model.DB.Model(&model.SupplyUpstream{}).Where("id = ?", up.Id).Updates(fields).Error; err != nil {
		common.SysLog("supply sync: update upstream state failed: " + err.Error())
	}
}

// recordUnitChangeIssue 为上游级 unit_change 创建/更新唯一 open 异常。
// prevPerUnit 为上游已确认的旧值（0 表示未知，用于 invalid_value）。
func recordUnitChangeIssue(up *model.SupplyUpstream, prevPerUnit int64, reason, raw string, curPerUnit int64) error {
	detail, _ := common.Marshal(map[string]any{
		"reason":        reason,
		"prev_per_unit": prevPerUnit,
		"cur_per_unit":  curPerUnit,
		"raw":           raw,
		"upstream_id":   up.Id,
	})
	issue := &model.SupplyUsageIssue{
		UpstreamId:  up.Id,
		BindingId:   0,
		Kind:        model.SupplyIssueUnitChange,
		Detail:      string(detail),
		PrevPerUnit: prevPerUnit,
		CurPerUnit:  curPerUnit,
	}
	_, _, err := model.CreateOrTouchSupplyIssue(nil, issue, map[string]any{
		"detail":        string(detail),
		"prev_per_unit": prevPerUnit,
		"cur_per_unit":  curPerUnit,
	})
	return err
}

// RunSyncForUpstreamNow 供测试或同步接口使用：立即同步一个上游（忽略间隔）。
func RunSyncForUpstreamNow(ctx context.Context, upstreamId int64) SyncSummary {
	return syncUpstream(ctx, upstreamId, true)
}

// 防止并发 tick（系统任务本身有锁，这里兜底同进程重入）
var tickMu sync.Mutex

// RunSyncTickSafe 串行化 tick 调用。
func RunSyncTickSafe(ctx context.Context) *TickSummary {
	tickMu.Lock()
	defer tickMu.Unlock()
	return RunSyncTick(ctx)
}

// autoCloseInvalidUnitIssue 当上游 quota_per_unit 恢复为与已确认基准一致的正整数时，
// 自动关闭此前因 invalid_value 建立的 open 上游级 unit_change 异常。
func autoCloseInvalidUnitIssue(up *model.SupplyUpstream) error {
	existing, err := model.FindOpenSupplyIssue(up.Id, 0, model.SupplyIssueUnitChange)
	if err != nil || existing == nil {
		return err
	}
	if existing.CurPerUnit != 0 {
		return nil
	}
	now := common.GetTimestamp()
	return model.DB.Model(&model.SupplyUsageIssue{}).Where("id = ? AND state = ?", existing.Id, model.SupplyIssueStateOpen).
		Updates(map[string]any{
			"state":       model.SupplyIssueStateClosed,
			"note":        "自动恢复：上游 quota_per_unit 已恢复为合法正整数",
			"resolved_at": now,
			"updated_at":  now,
		}).Error
}

// RecordUnitChangeIssueForController 当通过接口修改端点/令牌后发现 quota_per_unit 发生变化时，
// 为该上游记录一条待确认的 unit_change 异常（不直接改动已确认的基准值）。
func RecordUnitChangeIssueForController(up *model.SupplyUpstream, curPerUnit int64, raw string) error {
	return recordUnitChangeIssue(up, up.QuotaPerUnit, "changed", raw, curPerUnit)
}
