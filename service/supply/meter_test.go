package supply

import (
	"fmt"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestBinding(t *testing.T, upstreamId, remoteId, supplierId int64, phase string) *model.SupplyBinding {
	t.Helper()
	now := common.GetTimestamp()
	b := &model.SupplyBinding{
		UpstreamId:     upstreamId,
		RemoteId:       remoteId,
		RemoteName:     "ch",
		SupplierUserId: supplierId,
		Phase:          phase,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	require.NoError(t, model.CreateSupplyBinding(b))
	return b
}

func uid(ts int64) string { return utcDay(ts) }
func uh(ts int64) string  { return utcHour(ts) }

func TestUnitsToMicro(t *testing.T) {
	assert.Equal(t, int64(1_000_000), UnitsToMicro(500_000, 500_000))
	assert.Equal(t, int64(1), UnitsToMicro(1, 1_000_000)) // 0.000001
	assert.Equal(t, int64(0), UnitsToMicro(1, 2_000_001)) // 四舍五入为 0
	assert.Equal(t, int64(3), UnitsToMicro(5, 2_000_000)) // 2.5 -> 3（half-up）
	assert.Equal(t, int64(0), UnitsToMicro(0, 500_000))
	assert.Equal(t, int64(2), UnitsToMicro(1, 500_000)) // 2
	// 极小增量：3/2e6 -> 2 micro（向下）
	assert.Equal(t, int64(2), UnitsToMicro(3, 2_000_000))
	// half-up 边界：1/2e6 = 0.5 micro -> 1
	assert.Equal(t, int64(1), UnitsToMicro(1, 2_000_000))
	assert.Equal(t, int64(1_000_000), UnitsToMicro(1_000_000, 1_000_000))
	// 极小增量不产生金额但水位线推进
	out := int64(0)
	assert.Equal(t, out, UnitsToMicro(1, 10_000_000))
}

func TestMeterLifecycle(t *testing.T) {
	truncateSupplyTables(t)
	now := int64(1_700_000_000)
	b := newTestBinding(t, 1, 100, 7, model.SupplyPhaseActive)
	perUnit := int64(500_000)

	// 1. 首见建基线
	out, err := ApplyMeterReading(MeterInput{
		BindingId: b.Id, ExpectedVersion: -1, Now: now, PerUnit: perUnit,
		Remote: &MeterRemote{Name: "ch", Status: 1, UsedQuota: 1000},
	})
	require.NoError(t, err)
	assert.Equal(t, MeterActionBaseline, out.Action)
	got, _ := model.GetSupplyBindingById(b.Id)
	assert.Equal(t, 1, got.BaselineSet)
	assert.Equal(t, int64(1000), got.LastRawUnits)
	assert.Equal(t, perUnit, got.LastPerUnit)

	// 2. 正常增长：1000 -> 501000 共 500000 -> 1 USD
	out, err = ApplyMeterReading(MeterInput{
		BindingId: b.Id, ExpectedVersion: -1, Now: now + 300, PerUnit: perUnit,
		Remote: &MeterRemote{Name: "ch", Status: 1, UsedQuota: 501000},
	})
	require.NoError(t, err)
	assert.Equal(t, MeterActionDelta, out.Action)
	assert.Equal(t, int64(500000), out.DeltaUnits)
	assert.Equal(t, int64(1_000_000), out.DeltaMicro)

	got, _ = model.GetSupplyBindingById(b.Id)
	assert.Equal(t, int64(501000), got.LastRawUnits)
	assert.Equal(t, 2, got.Version) // 基线 +1，增量 +1

	var deltas []model.SupplyUsageDelta
	require.NoError(t, model.DB.Where("binding_id = ?", b.Id).Find(&deltas).Error)
	require.Len(t, deltas, 1)
	assert.Equal(t, int64(1000), deltas[0].FromUnits)
	assert.Equal(t, int64(501000), deltas[0].ToUnits)
	assert.Equal(t, int64(7), deltas[0].SupplierUserId)
	assert.Equal(t, 1, deltas[0].Confirmed)

	var daily model.SupplyUsageDaily
	require.NoError(t, model.DB.Where("binding_id = ? AND day = ?", b.Id, uid(now+300)).First(&daily).Error)
	assert.Equal(t, int64(500000), daily.DeltaUnits)
	assert.Equal(t, int64(1_000_000), daily.DeltaMicro)
	assert.Equal(t, 1, daily.Readings)
	var hourly model.SupplyUsageHourly
	require.NoError(t, model.DB.Where("binding_id = ? AND hour = ?", b.Id, uh(now+300)).First(&hourly).Error)
	assert.Equal(t, int64(1_000_000), hourly.DeltaMicro)

	// 3. 无变化
	out, err = ApplyMeterReading(MeterInput{
		BindingId: b.Id, ExpectedVersion: -1, Now: now + 600, PerUnit: perUnit,
		Remote: &MeterRemote{Status: 1, UsedQuota: 501000},
	})
	require.NoError(t, err)
	assert.Equal(t, MeterActionNoChange, out.Action)
	assert.False(t, out.ReadingWritten)

	// 4. 极小增量：delta_units>0 但 delta_micro=0
	out, err = ApplyMeterReading(MeterInput{
		BindingId: b.Id, ExpectedVersion: -1, Now: now + 900, PerUnit: perUnit,
		Remote: &MeterRemote{Status: 1, UsedQuota: 501001},
	})
	require.NoError(t, err)
	assert.Equal(t, MeterActionDelta, out.Action)
	assert.Equal(t, int64(1), out.DeltaUnits)
	assert.Equal(t, int64(2), out.DeltaMicro) // 1/500000*1e6 = 2
	got, _ = model.GetSupplyBindingById(b.Id)
	assert.Equal(t, int64(501001), got.LastRawUnits)

	// 5. 回退：不产生负增量、不改水位线、建异常
	out, err = ApplyMeterReading(MeterInput{
		BindingId: b.Id, ExpectedVersion: -1, Now: now + 1200, PerUnit: perUnit,
		Remote: &MeterRemote{Status: 1, UsedQuota: 100},
	})
	require.NoError(t, err)
	assert.Equal(t, MeterActionRegress, out.Action)
	got, _ = model.GetSupplyBindingById(b.Id)
	assert.Equal(t, int64(501001), got.LastRawUnits)
	assert.Equal(t, model.SupplyReadIssueRegress, got.ReadIssue)
	issue, err := model.FindOpenSupplyIssue(1, b.Id, model.SupplyIssueRegress)
	require.NoError(t, err)
	require.NotNil(t, issue)
	assert.Equal(t, int64(501001), issue.PrevUnits)
	assert.Equal(t, int64(100), issue.CurUnits)

	// 4. 同一异常再次触发不重复建单，只更新 cur_units
	out, err = ApplyMeterReading(MeterInput{
		BindingId: b.Id, ExpectedVersion: -1, Now: now + 1500, PerUnit: perUnit,
		Remote: &MeterRemote{Status: 1, UsedQuota: 50},
	})
	require.NoError(t, err)
	assert.Equal(t, MeterActionRegress, out.Action)
	var issueCount int64
	require.NoError(t, model.DB.Model(&model.SupplyUsageIssue{}).Where("upstream_id = 1 AND binding_id = ? AND kind = ? AND state = ?", b.Id, model.SupplyIssueRegress, model.SupplyIssueStateOpen).Count(&issueCount).Error)
	assert.Equal(t, int64(1), issueCount)
	issue, _ = model.GetSupplyUsageIssueById(issue.Id)
	assert.Equal(t, int64(50), issue.CurUnits)

	// 5. confirm：以 cur_units 为新基线
	res, err := ResolveUsageIssue(issue.Id, IssueActionConfirm, "ok", 1, "127.0.0.1")
	require.NoError(t, err)
	assert.Equal(t, model.SupplyIssueStateConfirmed, res.Issue.State)
	got, _ = model.GetSupplyBindingById(b.Id)
	assert.Equal(t, int64(50), got.LastRawUnits)
	assert.Equal(t, "", got.ReadIssue)
	assert.Equal(t, 1, got.BaselineSet)
	// 账本中没有负增量
	var negDeltas int64
	model.DB.Model(&model.SupplyUsageDelta{}).Where("binding_id = ? AND delta_units < 0", b.Id).Count(&negDeltas)
	assert.Zero(t, negDeltas)
}

func TestMeterAbsentAndRecovery(t *testing.T) {
	truncateSupplyTables(t)
	now := int64(1_700_000_000)
	b := newTestBinding(t, 2, 100, 0, model.SupplyPhaseActive)
	perUnit := int64(500_000)
	_, err := ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 1000}})
	require.NoError(t, err)

	// 远端不存在 -> absent 读数、不入账、不改水位线
	out, err := ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now + 60, PerUnit: perUnit, Remote: nil})
	require.NoError(t, err)
	assert.Equal(t, MeterActionAbsent, out.Action)
	got, _ := model.GetSupplyBindingById(b.Id)
	assert.Equal(t, int64(1000), got.LastRawUnits)
	assert.Equal(t, model.SupplyReadIssueAbsent, got.ReadIssue)
	issue, _ := model.FindOpenSupplyIssue(2, b.Id, model.SupplyIssueAbsent)
	require.NotNil(t, issue)

	// 重复 absent 不重复建单、不重复写读数
	out, _ = ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now + 120, PerUnit: perUnit, Remote: nil})
	assert.Equal(t, MeterActionAbsent, out.Action)
	assert.False(t, out.ReadingWritten)
	var rcount int64
	model.DB.Model(&model.SupplyUsageReading{}).Where("binding_id = ? AND issue = ?", b.Id, model.SupplyReadIssueAbsent).Count(&rcount)
	assert.Equal(t, int64(1), rcount)

	// 恢复：渠道重新出现且累计值增长 -> 包含消失期间增量，自动关闭 absent 异常
	out, err = ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now + 180, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 101000}})
	require.NoError(t, err)
	assert.Equal(t, MeterActionDelta, out.Action)
	assert.Equal(t, int64(100000), out.DeltaUnits)
	got, _ = model.GetSupplyBindingById(b.Id)
	assert.Equal(t, "", got.ReadIssue)
	issue, _ = model.GetSupplyUsageIssueById(issue.Id)
	assert.Equal(t, model.SupplyIssueStateClosed, issue.State)
}

func TestMeterAbsentThenEqualRecovery(t *testing.T) {
	truncateSupplyTables(t)
	now := int64(1_700_000_000)
	b := newTestBinding(t, 2, 100, 0, model.SupplyPhaseActive)
	perUnit := int64(500_000)
	_, _ = ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 1000}})
	_, _ = ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now + 60, PerUnit: perUnit, Remote: nil})
	// 渠道出现但累计值不变 -> 关闭 absent 并清空 read_issue
	out, err := ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now + 120, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 1000}})
	require.NoError(t, err)
	assert.Equal(t, MeterActionNoChange, out.Action)
	got, _ := model.GetSupplyBindingById(b.Id)
	assert.Equal(t, "", got.ReadIssue)
	issue, _ := model.FindOpenSupplyIssue(2, b.Id, model.SupplyIssueAbsent)
	assert.Nil(t, issue)
}

func TestMeterAbsentConfirmClosesTracking(t *testing.T) {
	truncateSupplyTables(t)
	now := int64(1_700_000_000)
	b := newTestBinding(t, 2, 100, 0, model.SupplyPhaseActive)
	_, _ = ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now, PerUnit: 500_000, Remote: &MeterRemote{Status: 1, UsedQuota: 10}})
	_, _ = ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now + 60, PerUnit: 500_000, Remote: nil})
	issue, _ := model.FindOpenSupplyIssue(2, b.Id, model.SupplyIssueAbsent)
	require.NotNil(t, issue)
	_, err := ResolveUsageIssue(issue.Id, IssueActionConfirm, "", 1, "ip")
	require.NoError(t, err)
	got, _ := model.GetSupplyBindingById(b.Id)
	assert.Equal(t, model.SupplyPhaseStopped, got.Phase)
	assert.NotZero(t, got.TrackedUntil)
	assert.Equal(t, "", got.ReadIssue)
	// 之后不再作为 tracked 绑定返回
	tracked, _ := model.ListTrackedSupplyBindings(2)
	assert.Empty(t, tracked)
}

func TestMeterUnitChangeGuard(t *testing.T) {
	truncateSupplyTables(t)
	now := int64(1_700_000_000)
	b := newTestBinding(t, 3, 100, 0, model.SupplyPhaseActive)
	_, _ = ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now, PerUnit: 500_000, Remote: &MeterRemote{Status: 1, UsedQuota: 1000}})
	// 单位变化 -> 防护
	out, err := ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now + 60, PerUnit: 1_000_000, Remote: &MeterRemote{Status: 1, UsedQuota: 2_000_000}})
	require.NoError(t, err)
	assert.Equal(t, MeterActionUnitChange, out.Action)
	got, _ := model.GetSupplyBindingById(b.Id)
	assert.Equal(t, model.SupplyReadIssueUnitChange, got.ReadIssue)
	assert.Equal(t, int64(1000), got.LastRawUnits)
	var deltas int64
	model.DB.Model(&model.SupplyUsageDelta{}).Where("binding_id = ?", b.Id).Count(&deltas)
	assert.Zero(t, deltas)
}

func TestMeterStoppedAndArchived(t *testing.T) {
	truncateSupplyTables(t)
	now := int64(1_700_000_000)
	perUnit := int64(500_000)

	// stopped：观测并推进水位线，但不入账
	stopped := newTestBinding(t, 4, 101, 0, model.SupplyPhaseStopped)
	_, _ = ApplyMeterReading(MeterInput{BindingId: stopped.Id, ExpectedVersion: -1, Now: now, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 1000}})
	out, err := ApplyMeterReading(MeterInput{BindingId: stopped.Id, ExpectedVersion: -1, Now: now + 60, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 601000}})
	require.NoError(t, err)
	assert.Equal(t, MeterActionStopped, out.Action)
	got, _ := model.GetSupplyBindingById(stopped.Id)
	assert.Equal(t, int64(601000), got.LastRawUnits)
	var cnt int64
	model.DB.Model(&model.SupplyUsageDelta{}).Where("binding_id = ?", stopped.Id).Count(&cnt)
	assert.Zero(t, cnt)

	// archived：继续抄表入账
	archived := newTestBinding(t, 4, 102, 0, model.SupplyPhaseArchived)
	_, _ = ApplyMeterReading(MeterInput{BindingId: archived.Id, ExpectedVersion: -1, Now: now, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 1000}})
	out, err = ApplyMeterReading(MeterInput{BindingId: archived.Id, ExpectedVersion: -1, Now: now + 60, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 501000}})
	require.NoError(t, err)
	assert.Equal(t, MeterActionDelta, out.Action)
	model.DB.Model(&model.SupplyUsageDelta{}).Where("binding_id = ?", archived.Id).Count(&cnt)
	assert.Equal(t, int64(1), cnt)
}

func TestMeterIdempotentRepeatAndVersion(t *testing.T) {
	truncateSupplyTables(t)
	now := int64(1_700_000_000)
	perUnit := int64(500_000)
	b := newTestBinding(t, 5, 100, 0, model.SupplyPhaseActive)
	_, _ = ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 1000}})
	// 重复执行同一观测：第二次无变化，不重复入账
	_, err := ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now + 60, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 101000}})
	require.NoError(t, err)
	out, err := ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now + 60, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 101000}})
	require.NoError(t, err)
	assert.Equal(t, MeterActionNoChange, out.Action)
	var cnt int64
	model.DB.Model(&model.SupplyUsageDelta{}).Where("binding_id = ?", b.Id).Count(&cnt)
	assert.Equal(t, int64(1), cnt)

	// 同一目标相同 period_end 的流水被唯一键拦截（幂等）
	inserted, err := model.InsertSupplyUsageDelta(nil, &model.SupplyUsageDelta{
		UpstreamId: 5, BindingId: b.Id, FromUnits: 0, ToUnits: 101000, DeltaUnits: 100000, PerUnit: perUnit, DeltaMicro: 200000, PeriodEnd: now + 60,
	})
	require.NoError(t, err)
	assert.False(t, inserted)

	// 乐观锁版本不一致则跳过
	out, err = ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: 0, Now: now + 120, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 201000}})
	require.NoError(t, err)
	assert.Equal(t, MeterActionSkipped, out.Action)

	// 汇总按 UTC 日/小时累加
	_, err = ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now + 3600, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 201000}})
	require.NoError(t, err)
	var daily model.SupplyUsageDaily
	require.NoError(t, model.DB.Where("binding_id = ? AND day = ?", b.Id, uid(now+3600)).First(&daily).Error)
	assert.Equal(t, int64(200000), daily.DeltaUnits) // 两次增量都落在同一 UTC 日
	assert.Equal(t, 2, daily.Readings)
}

func TestMeterRegressResetAndClose(t *testing.T) {
	truncateSupplyTables(t)
	now := int64(1_700_000_000)
	perUnit := int64(500_000)

	b := newTestBinding(t, 6, 100, 0, model.SupplyPhaseActive)
	_, _ = ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 100000}})
	_, _ = ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now + 60, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 10}})
	issue, _ := model.FindOpenSupplyIssue(6, b.Id, model.SupplyIssueRegress)
	require.NotNil(t, issue)
	res, err := ResolveUsageIssue(issue.Id, IssueActionReset, "", 1, "ip")
	require.NoError(t, err)
	assert.Equal(t, model.SupplyIssueStateReset, res.Issue.State)
	got, _ := model.GetSupplyBindingById(b.Id)
	assert.Equal(t, int64(10), got.LastRawUnits)

	// 再次回退并 close -> 绑定 stopped + tracked_until
	_, _ = ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now + 120, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 5}})
	issue2, _ := model.FindOpenSupplyIssue(6, b.Id, model.SupplyIssueRegress)
	require.NotNil(t, issue2)
	_, err = ResolveUsageIssue(issue2.Id, IssueActionClose, "", 1, "ip")
	require.NoError(t, err)
	got, _ = model.GetSupplyBindingById(b.Id)
	assert.Equal(t, model.SupplyPhaseStopped, got.Phase)
	assert.NotZero(t, got.TrackedUntil)
	assert.Equal(t, "", got.ReadIssue)

	// 重复确认被拒绝
	_, err = ResolveUsageIssue(issue2.Id, IssueActionConfirm, "", 1, "ip")
	assert.Error(t, err)
	// 操作留痕
	var audits int64
	model.DB.Model(&model.SupplyAuditLog{}).Where("target_type = ? AND target_id = ?", "issue", issue2.Id).Count(&audits)
	assert.Equal(t, int64(1), audits)
}

func TestResolveUnitChangeIssueModes(t *testing.T) {
	truncateSupplyTables(t)
	now := common.GetTimestamp()
	up := &model.SupplyUpstream{Name: "u", Endpoint: "https://x", AuthType: "token", Mode: "open", QuotaPerUnit: 500_000}
	require.NoError(t, model.CreateSupplyUpstream(up))
	b := newTestBinding(t, up.Id, 100, 0, model.SupplyPhaseActive)
	require.NoError(t, model.UpdateSupplyBindingFields(b.Id, map[string]any{"last_per_unit": int64(500_000), "baseline_set": 1, "last_raw_units": int64(1000)}))

	// 单位变更：建上游级异常
	require.NoError(t, recordUnitChangeIssue(up, 500_000, "changed", "1000000", 1_000_000))
	issue, err := model.FindOpenSupplyIssue(up.Id, 0, model.SupplyIssueUnitChange)
	require.NoError(t, err)
	require.NotNil(t, issue)

	// confirm：上游采用新单位，绑定保持水位线
	_, err = ResolveUsageIssue(issue.Id, IssueActionConfirm, "采用", 1, "ip")
	require.NoError(t, err)
	up2, _ := model.GetSupplyUpstreamById(up.Id)
	assert.Equal(t, int64(1_000_000), up2.QuotaPerUnit)
	b2, _ := model.GetSupplyBindingById(b.Id)
	assert.Equal(t, int64(1_000_000), b2.LastPerUnit)
	assert.Equal(t, int64(1000), b2.LastRawUnits)
	_ = now

	// 再次变更后 close -> 上游 paused
	require.NoError(t, recordUnitChangeIssue(up2, 1_000_000, "changed", "2000000", 2_000_000))
	issue2, _ := model.FindOpenSupplyIssue(up.Id, 0, model.SupplyIssueUnitChange)
	require.NotNil(t, issue2)
	res, err := ResolveUsageIssue(issue2.Id, IssueActionClose, "关闭", 1, "ip")
	require.NoError(t, err)
	assert.Equal(t, "paused", res.UpstreamMode)
	up3, _ := model.GetSupplyUpstreamById(up.Id)
	assert.Equal(t, "paused", up3.Mode)
}

func TestMeterDeltaPeriodDedupOnReplay(t *testing.T) {
	truncateSupplyTables(t)
	now := int64(1_700_000_000)
	perUnit := int64(500_000)
	b := newTestBinding(t, 7, 100, 0, model.SupplyPhaseActive)
	_, _ = ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 1000}})
	// 模拟同类事务内：先写 delta 已存在，则汇总不重复累加
	_, err := model.InsertSupplyUsageDelta(nil, &model.SupplyUsageDelta{
		UpstreamId: 7, BindingId: b.Id, ToUnits: 101000, DeltaUnits: 100000, PerUnit: perUnit, DeltaMicro: 200000, PeriodEnd: now + 60,
	})
	require.NoError(t, err)
	out, err := ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now + 60, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 101000}})
	require.NoError(t, err)
	assert.Equal(t, MeterActionDelta, out.Action)
	var dailyCount int64
	model.DB.Model(&model.SupplyUsageDaily{}).Where("binding_id = ?", b.Id).Count(&dailyCount)
	assert.Zero(t, dailyCount) // 唯一键拦截：未重复汇总
}

func TestQueryUsageSummary(t *testing.T) {
	truncateSupplyTables(t)
	now := int64(1_700_000_000)
	perUnit := int64(500_000)
	b1 := newTestBinding(t, 8, 100, 0, model.SupplyPhaseActive)
	b2 := newTestBinding(t, 8, 101, 5, model.SupplyPhaseActive)
	for _, b := range []*model.SupplyBinding{b1, b2} {
		_, _ = ApplyMeterReading(MeterInput{BindingId: b.Id, ExpectedVersion: -1, Now: now, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 0}})
	}
	_, _ = ApplyMeterReading(MeterInput{BindingId: b1.Id, ExpectedVersion: -1, Now: now + 60, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 500_000}})
	_, _ = ApplyMeterReading(MeterInput{BindingId: b2.Id, ExpectedVersion: -1, Now: now + 120, PerUnit: perUnit, Remote: &MeterRemote{Status: 1, UsedQuota: 1_000_000}})

	sum, err := QueryUsageSummary("day", uid(now), uid(now), 0, 0, 0)
	require.NoError(t, err)
	require.Len(t, sum.Items, 1)
	assert.Equal(t, uid(now), sum.Items[0].Key)
	assert.Equal(t, uid(now), sum.Items[0].Label)
	assert.Equal(t, int64(1_500_000), sum.Items[0].DeltaUnits)
	assert.Equal(t, int64(3_000_000), sum.Items[0].DeltaMicro)
	assert.Equal(t, int64(2), sum.Items[0].Readings)
	assert.Equal(t, "3.000000", sum.USD)

	bySupplier, err := QueryUsageSummary("supplier", "", "", 8, 0, 0)
	require.NoError(t, err)
	require.Len(t, bySupplier.Items, 2)
	assert.Equal(t, "0", bySupplier.Items[0].Key)
	assert.Equal(t, "", bySupplier.Items[0].Label) // 未分配供应商留空
	assert.Equal(t, "5", bySupplier.Items[1].Key)
	assert.Equal(t, "#5", bySupplier.Items[1].Label) // 找不到用户时回退为 #<key>

	byBinding, err := QueryUsageSummary("binding", "", "", 0, 0, b2.Id)
	require.NoError(t, err)
	require.Len(t, byBinding.Items, 1)
	assert.Equal(t, fmt.Sprintf("%d", b2.Id), byBinding.Items[0].Key)
	assert.Equal(t, "ch", byBinding.Items[0].Label)

	_, err = QueryUsageSummary("weird", "", "", 0, 0, 0)
	assert.Error(t, err)
}
