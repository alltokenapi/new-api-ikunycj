package supply

import (
	"errors"
	"math"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"gorm.io/gorm"
)

const (
	ReadIssueFirstSeen = "first_seen"
)

// MeterRemote 是一轮观测到的上游渠道状态（nil 表示远端渠道不存在）。
type MeterRemote struct {
	Name      string
	Status    int
	UsedQuota int64
}

// MeterInput 一次抄表输入。
type MeterInput struct {
	BindingId       int64
	ExpectedVersion int // >=0 时校验乐观锁版本，不一致则跳过本轮
	Remote          *MeterRemote
	PerUnit         int64
	Now             int64
	JobId           int64
}

const (
	MeterActionSkipped    = "skipped"
	MeterActionBaseline   = "baseline"
	MeterActionDelta      = "delta"
	MeterActionNoChange   = "nochange"
	MeterActionAbsent     = "absent"
	MeterActionRegress    = "regress"
	MeterActionUnitChange = "unit_change"
	MeterActionStopped    = "stopped"
)

// MeterOutcome 一次抄表结果（供同步摘要与测试断言使用）。
type MeterOutcome struct {
	BindingId      int64
	Action         string
	DeltaUnits     int64
	DeltaMicro     int64
	IssueKind      string
	ReadingWritten bool
}

// UnitsToMicro 把 quota 单位增量换算为微美元（half-up 四舍五入，整数运算）。
func UnitsToMicro(deltaUnits, perUnit int64) int64 {
	if deltaUnits <= 0 || perUnit <= 0 {
		return 0
	}
	q := deltaUnits / perUnit
	r := deltaUnits % perUnit
	if q > (math.MaxInt64-1_000_000)/1_000_000 {
		return math.MaxInt64
	}
	micro := q * 1_000_000
	// r < perUnit <= 1e12，r*1e6 <= 1e18，不会溢出 int64
	extra := (r*1_000_000 + perUnit/2) / perUnit
	if micro > math.MaxInt64-extra {
		return math.MaxInt64
	}
	return micro + extra
}

func utcDay(ts int64) string {
	return time.Unix(ts, 0).UTC().Format("2006-01-02")
}

func utcHour(ts int64) string {
	return time.Unix(ts, 0).UTC().Format("2006-01-02T15")
}

func closeOpenIssue(tx *gorm.DB, upstreamId, bindingId int64, kind, note string) error {
	existing, err := findOpenIssueTx(tx, upstreamId, bindingId, kind)
	if err != nil {
		return err
	}
	if existing == nil {
		return nil
	}
	now := common.GetTimestamp()
	return tx.Model(&model.SupplyUsageIssue{}).Where("id = ?", existing.Id).Updates(map[string]any{
		"state":       model.SupplyIssueStateClosed,
		"note":        note,
		"resolved_at": now,
		"updated_at":  now,
	}).Error
}

func findOpenIssueTx(tx *gorm.DB, upstreamId, bindingId int64, kind string) (*model.SupplyUsageIssue, error) {
	var issue model.SupplyUsageIssue
	err := tx.Where("upstream_id = ? AND binding_id = ? AND kind = ? AND state = ?", upstreamId, bindingId, kind, model.SupplyIssueStateOpen).
		Order("id DESC").First(&issue).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &issue, nil
}

type meterTxContext struct {
	tx         *gorm.DB
	b          *model.SupplyBinding
	perUnit    int64
	now        int64
	jobId      int64
	upstreamId int64
}

// saveBinding 把字段更新写入数据库，并将同一批字段（来自 map 的值）回写到内存中的 b。
func (m *meterTxContext) saveBinding(fields map[string]any) error {
	fields["updated_at"] = common.GetTimestamp()
	fields["version"] = m.b.Version + 1
	if err := m.tx.Model(&model.SupplyBinding{}).Where("id = ?", m.b.Id).Updates(fields).Error; err != nil {
		return err
	}
	m.b.Version++
	next := *m.b
	for k, v := range fields {
		switch k {
		case "read_issue":
			next.ReadIssue, _ = v.(string)
		case "baseline_set":
			next.BaselineSet, _ = v.(int)
		case "last_raw_units":
			next.LastRawUnits, _ = v.(int64)
		case "last_per_unit":
			next.LastPerUnit, _ = v.(int64)
		case "last_observed_at":
			next.LastObservedAt, _ = v.(int64)
		case "last_remote_status":
			next.LastRemoteStatus, _ = v.(int)
		case "tracked_from":
			next.TrackedFrom, _ = v.(int64)
		case "tracked_until":
			next.TrackedUntil, _ = v.(int64)
		case "phase":
			next.Phase, _ = v.(string)
		}
	}
	m.b = &next
	return nil
}

func (m *meterTxContext) writeReading(rawUnits, deltaUnits, deltaMicro int64, status int, issue string) error {
	return model.InsertSupplyUsageReading(m.tx, &model.SupplyUsageReading{
		UpstreamId:   m.upstreamId,
		BindingId:    m.b.Id,
		ObservedAt:   m.now,
		RawUnits:     rawUnits,
		PerUnit:      m.perUnit,
		DeltaUnits:   deltaUnits,
		DeltaMicro:   deltaMicro,
		RemoteStatus: status,
		Issue:        issue,
		JobId:        m.jobId,
	})
}

func (m *meterTxContext) ensureIssue(kind string, issue *model.SupplyUsageIssue, touch map[string]any) error {
	if issue.UpstreamId == 0 {
		issue.UpstreamId = m.upstreamId
	}
	if issue.BindingId == 0 {
		issue.BindingId = m.b.Id
	}
	if issue.Kind == "" {
		issue.Kind = kind
	}
	_, _, err := model.CreateOrTouchSupplyIssue(m.tx, issue, touch)
	return err
}

// ApplyMeterReading 在独立事务内处理一个绑定的一轮抄表。
func ApplyMeterReading(in MeterInput) (*MeterOutcome, error) {
	if in.PerUnit <= 0 {
		return nil, &UnitInvalidError{Raw: "0", Reason: "每美元配额单位必须为正整数"}
	}
	if in.Now == 0 {
		in.Now = common.GetTimestamp()
	}
	out := &MeterOutcome{BindingId: in.BindingId, Action: MeterActionSkipped}
	err := model.DB.Transaction(func(tx *gorm.DB) error {
		b, err := model.TxGetSupplyBindingForUpdate(tx, in.BindingId)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if in.ExpectedVersion >= 0 && b.Version != in.ExpectedVersion {
			return nil
		}
		if b.TrackedUntil != 0 {
			return nil
		}
		m := &meterTxContext{tx: tx, b: b, perUnit: in.PerUnit, now: in.Now, jobId: in.JobId, upstreamId: b.UpstreamId}
		chargeable := b.Phase == model.SupplyPhaseActive || b.Phase == model.SupplyPhaseArchived

		// 1. 远端渠道不存在
		if in.Remote == nil {
			out.Action = MeterActionAbsent
			out.IssueKind = model.SupplyReadIssueAbsent
			fields := map[string]any{"read_issue": model.SupplyReadIssueAbsent}
			if b.ReadIssue != model.SupplyReadIssueAbsent {
				if err := m.writeReading(0, 0, 0, 0, model.SupplyReadIssueAbsent); err != nil {
					return err
				}
				out.ReadingWritten = true
				fields["last_observed_at"] = in.Now
			}
			if err := m.saveBinding(fields); err != nil {
				return err
			}
			detail, _ := common.Marshal(map[string]any{
				"reason": "channel_missing",
			})
			return m.ensureIssue(model.SupplyIssueAbsent, &model.SupplyUsageIssue{
				Detail: string(detail),
			}, nil)
		}

		remote := in.Remote

		// 2. 首次建立基线
		if b.BaselineSet == 0 {
			fields := map[string]any{
				"baseline_set":       1,
				"last_raw_units":     remote.UsedQuota,
				"last_per_unit":      in.PerUnit,
				"last_observed_at":   in.Now,
				"last_remote_status": remote.Status,
				"read_issue":         "",
			}
			if b.TrackedFrom == 0 {
				fields["tracked_from"] = in.Now
			}
			if err := m.saveBinding(fields); err != nil {
				return err
			}
			if err := m.writeReading(remote.UsedQuota, 0, 0, remote.Status, ReadIssueFirstSeen); err != nil {
				return err
			}
			if b.ReadIssue == model.SupplyReadIssueAbsent {
				if err := closeOpenIssue(tx, b.UpstreamId, b.Id, model.SupplyIssueAbsent, "自动恢复：渠道重新出现并建立基线"); err != nil {
					return err
				}
			}
			out.Action = MeterActionBaseline
			out.ReadingWritten = true
			return nil
		}

		// 3. 单位变化防护
		if b.LastPerUnit != 0 && b.LastPerUnit != in.PerUnit {
			fields := map[string]any{
				"read_issue":         model.SupplyReadIssueUnitChange,
				"last_observed_at":   in.Now,
				"last_remote_status": remote.Status,
			}
			if err := m.saveBinding(fields); err != nil {
				return err
			}
			out.Action = MeterActionUnitChange
			out.IssueKind = model.SupplyIssueUnitChange
			if b.ReadIssue != model.SupplyReadIssueUnitChange {
				if err := m.writeReading(remote.UsedQuota, 0, 0, remote.Status, model.SupplyReadIssueUnitChange); err != nil {
					return err
				}
				out.ReadingWritten = true
			}
			detail, _ := common.Marshal(map[string]any{
				"reason":        "unit_mismatch",
				"prev_per_unit": b.LastPerUnit,
				"cur_per_unit":  in.PerUnit,
				"binding_id":    b.Id,
			})
			return m.ensureIssue(model.SupplyIssueUnitChange, &model.SupplyUsageIssue{
				Detail:      string(detail),
				PrevPerUnit: b.LastPerUnit,
				CurPerUnit:  in.PerUnit,
			}, map[string]any{
				"cur_per_unit":  in.PerUnit,
				"prev_per_unit": b.LastPerUnit,
				"detail":        string(detail),
			})
		}

		// 4. 回退/骤降
		if remote.UsedQuota < b.LastRawUnits {
			fields := map[string]any{
				"read_issue":         model.SupplyReadIssueRegress,
				"last_observed_at":   in.Now,
				"last_remote_status": remote.Status,
			}
			if err := m.saveBinding(fields); err != nil {
				return err
			}
			out.Action = MeterActionRegress
			out.IssueKind = model.SupplyIssueRegress
			if b.ReadIssue != model.SupplyReadIssueRegress {
				if err := m.writeReading(remote.UsedQuota, 0, 0, remote.Status, model.SupplyReadIssueRegress); err != nil {
					return err
				}
				out.ReadingWritten = true
			}
			detail, _ := common.Marshal(map[string]any{
				"reason":     "used_quota_regressed",
				"prev_units": b.LastRawUnits,
				"cur_units":  remote.UsedQuota,
			})
			return m.ensureIssue(model.SupplyIssueRegress, &model.SupplyUsageIssue{
				Detail:    string(detail),
				PrevUnits: b.LastRawUnits,
				CurUnits:  remote.UsedQuota,
			}, map[string]any{
				"cur_units": remote.UsedQuota,
				"detail":    string(detail),
			})
		}

		// 5. 无变化
		if remote.UsedQuota == b.LastRawUnits {
			fields := map[string]any{
				"last_observed_at":   in.Now,
				"last_remote_status": remote.Status,
			}
			if b.ReadIssue == model.SupplyReadIssueAbsent {
				fields["read_issue"] = ""
			}
			if err := m.saveBinding(fields); err != nil {
				return err
			}
			if b.ReadIssue == model.SupplyReadIssueAbsent {
				if err := closeOpenIssue(tx, b.UpstreamId, b.Id, model.SupplyIssueAbsent, "自动恢复：渠道重新出现"); err != nil {
					return err
				}
			}
			out.Action = MeterActionNoChange
			return nil
		}

		// 6. 正常增长
		deltaUnits := remote.UsedQuota - b.LastRawUnits
		deltaMicro := UnitsToMicro(deltaUnits, in.PerUnit)
		fields := map[string]any{
			"last_raw_units":     remote.UsedQuota,
			"last_per_unit":      in.PerUnit,
			"last_observed_at":   in.Now,
			"last_remote_status": remote.Status,
			"read_issue":         "",
		}
		if err := m.saveBinding(fields); err != nil {
			return err
		}
		if b.ReadIssue == model.SupplyReadIssueAbsent {
			if err := closeOpenIssue(tx, b.UpstreamId, b.Id, model.SupplyIssueAbsent, "自动恢复：渠道重新出现"); err != nil {
				return err
			}
		}
		out.DeltaUnits = deltaUnits
		out.DeltaMicro = deltaMicro

		if !chargeable {
			// stopped / unknown 等非计费相位：只推进水位线，不新增增量入账
			out.Action = MeterActionStopped
			return nil
		}

		inserted, err := model.InsertSupplyUsageDelta(tx, &model.SupplyUsageDelta{
			UpstreamId:     b.UpstreamId,
			BindingId:      b.Id,
			SupplierUserId: b.SupplierUserId,
			FromUnits:      b.LastRawUnits,
			ToUnits:        remote.UsedQuota,
			DeltaUnits:     deltaUnits,
			PerUnit:        in.PerUnit,
			DeltaMicro:     deltaMicro,
			PeriodStart:    b.LastObservedAt,
			PeriodEnd:      in.Now,
			Confirmed:      1,
		})
		if err != nil {
			return err
		}
		if inserted {
			day := utcDay(in.Now)
			hour := utcHour(in.Now)
			if err := model.UpsertSupplyUsageDaily(tx, day, b.Id, b.UpstreamId, b.SupplierUserId, deltaUnits, deltaMicro); err != nil {
				return err
			}
			if err := model.UpsertSupplyUsageHourly(tx, hour, b.Id, b.UpstreamId, b.SupplierUserId, deltaUnits, deltaMicro); err != nil {
				return err
			}
		}
		if err := m.writeReading(remote.UsedQuota, deltaUnits, deltaMicro, remote.Status, ""); err != nil {
			return err
		}
		out.Action = MeterActionDelta
		out.ReadingWritten = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
