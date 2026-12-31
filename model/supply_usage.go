package model

import (
	"errors"
	"strconv"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	SupplyIssueRegress    = "regress"
	SupplyIssueAbsent     = "absent"
	SupplyIssueUnitChange = "unit_change"
	SupplyIssueUnbound    = "unbound"

	SupplyIssueStateOpen      = "open"
	SupplyIssueStateConfirmed = "confirmed"
	SupplyIssueStateReset     = "reset"
	SupplyIssueStateClosed    = "closed"
)

// SupplyUsageReading 抄表读数快照（仅在有增量或异常时写入）。
type SupplyUsageReading struct {
	Id           int64  `json:"id" gorm:"primaryKey"`
	UpstreamId   int64  `json:"upstream_id" gorm:"bigint;not null;index"`
	BindingId    int64  `json:"binding_id" gorm:"bigint;not null;index:idx_supply_reading_binding_time,priority:1"`
	ObservedAt   int64  `json:"observed_at" gorm:"bigint;not null;index:idx_supply_reading_binding_time,priority:2"`
	RawUnits     int64  `json:"raw_units" gorm:"bigint;default:0"`
	PerUnit      int64  `json:"per_unit" gorm:"bigint;default:0"`
	DeltaUnits   int64  `json:"delta_units" gorm:"bigint;default:0"`
	DeltaMicro   int64  `json:"delta_micro" gorm:"bigint;default:0"`
	RemoteStatus int    `json:"remote_status" gorm:"default:0"`
	Issue        string `json:"issue" gorm:"type:varchar(24);default:''"`
	JobId        int64  `json:"job_id" gorm:"bigint;default:0"`
	CreatedAt    int64  `json:"created_at" gorm:"bigint"`
}

func (SupplyUsageReading) TableName() string { return "supply_usage_readings" }

// SupplyUsageDelta 增量入账流水。
type SupplyUsageDelta struct {
	Id             int64 `json:"id" gorm:"primaryKey"`
	UpstreamId     int64 `json:"upstream_id" gorm:"bigint;not null;index:idx_supply_delta_upstream_time,priority:1"`
	BindingId      int64 `json:"binding_id" gorm:"bigint;not null;uniqueIndex:uk_supply_delta,priority:1;index:idx_supply_delta_binding_time,priority:1"`
	SupplierUserId int64 `json:"supplier_user_id" gorm:"bigint;default:0"`
	FromUnits      int64 `json:"from_units" gorm:"bigint;default:0"`
	ToUnits        int64 `json:"to_units" gorm:"bigint;not null;uniqueIndex:uk_supply_delta,priority:2"`
	DeltaUnits     int64 `json:"delta_units" gorm:"bigint;not null"`
	PerUnit        int64 `json:"per_unit" gorm:"bigint;not null"`
	DeltaMicro     int64 `json:"delta_micro" gorm:"bigint;not null"`
	PeriodStart    int64 `json:"period_start" gorm:"bigint;default:0"`
	PeriodEnd      int64 `json:"period_end" gorm:"bigint;not null;uniqueIndex:uk_supply_delta,priority:3;index:idx_supply_delta_binding_time,priority:2;index:idx_supply_delta_upstream_time,priority:2"`
	Confirmed      int   `json:"confirmed" gorm:"default:1"`
	CreatedAt      int64 `json:"created_at" gorm:"bigint"`
}

func (SupplyUsageDelta) TableName() string { return "supply_usage_deltas" }

// SupplyUsageDaily 按 UTC 日汇总。
type SupplyUsageDaily struct {
	Id             int64  `json:"id" gorm:"primaryKey"`
	Day            string `json:"day" gorm:"type:varchar(10);not null;uniqueIndex:uk_supply_daily,priority:1;index"`
	BindingId      int64  `json:"binding_id" gorm:"bigint;not null;uniqueIndex:uk_supply_daily,priority:2"`
	UpstreamId     int64  `json:"upstream_id" gorm:"bigint;not null;index:idx_supply_daily_upstream_day,priority:1"`
	SupplierUserId int64  `json:"supplier_user_id" gorm:"bigint;default:0"`
	DeltaUnits     int64  `json:"delta_units" gorm:"bigint;default:0"`
	DeltaMicro     int64  `json:"delta_micro" gorm:"bigint;default:0"`
	Readings       int    `json:"readings" gorm:"default:0"`
	UpdatedAt      int64  `json:"updated_at" gorm:"bigint;index:idx_supply_daily_upstream_day,priority:2"`
}

func (SupplyUsageDaily) TableName() string { return "supply_usage_daily" }

// SupplyUsageHourly 按 UTC 小时汇总。
type SupplyUsageHourly struct {
	Id             int64  `json:"id" gorm:"primaryKey"`
	Hour           string `json:"hour" gorm:"type:varchar(13);not null;uniqueIndex:uk_supply_hourly,priority:1;index"`
	BindingId      int64  `json:"binding_id" gorm:"bigint;not null;uniqueIndex:uk_supply_hourly,priority:2"`
	UpstreamId     int64  `json:"upstream_id" gorm:"bigint;not null"`
	SupplierUserId int64  `json:"supplier_user_id" gorm:"bigint;default:0"`
	DeltaUnits     int64  `json:"delta_units" gorm:"bigint;default:0"`
	DeltaMicro     int64  `json:"delta_micro" gorm:"bigint;default:0"`
	Readings       int    `json:"readings" gorm:"default:0"`
	UpdatedAt      int64  `json:"updated_at" gorm:"bigint"`
}

func (SupplyUsageHourly) TableName() string { return "supply_usage_hourly" }

// SupplyUsageIssue 异常/待确认项。
type SupplyUsageIssue struct {
	Id          int64  `json:"id" gorm:"primaryKey"`
	UpstreamId  int64  `json:"upstream_id" gorm:"bigint;not null;index:idx_supply_issue_upstream_state,priority:1"`
	BindingId   int64  `json:"binding_id" gorm:"bigint;default:0;index"`
	Kind        string `json:"kind" gorm:"type:varchar(24);not null;index"`
	State       string `json:"state" gorm:"type:varchar(16);not null;index;index:idx_supply_issue_upstream_state,priority:2"`
	Detail      string `json:"detail" gorm:"type:text"`
	PrevUnits   int64  `json:"prev_units" gorm:"bigint;default:0"`
	CurUnits    int64  `json:"cur_units" gorm:"bigint;default:0"`
	PrevPerUnit int64  `json:"prev_per_unit" gorm:"bigint;default:0"`
	CurPerUnit  int64  `json:"cur_per_unit" gorm:"bigint;default:0"`
	Note        string `json:"note" gorm:"type:varchar(512)"`
	ResolvedBy  int64  `json:"resolved_by" gorm:"bigint;default:0"`
	ResolvedAt  int64  `json:"resolved_at" gorm:"bigint;default:0"`
	CreatedAt   int64  `json:"created_at" gorm:"bigint"`
	UpdatedAt   int64  `json:"updated_at" gorm:"bigint"`
}

func (SupplyUsageIssue) TableName() string { return "supply_usage_issues" }

// ---- 读数与流水 ----

func InsertSupplyUsageReading(tx *gorm.DB, r *SupplyUsageReading) error {
	if r.CreatedAt == 0 {
		r.CreatedAt = common.GetTimestamp()
	}
	if tx == nil {
		tx = DB
	}
	return tx.Create(r).Error
}

// InsertSupplyUsageDelta 写入增量流水；唯一键冲突时视为已入账（幂等）。
// 返回值 inserted 表示是否真正写入了新行。
func InsertSupplyUsageDelta(tx *gorm.DB, d *SupplyUsageDelta) (bool, error) {
	if d.CreatedAt == 0 {
		d.CreatedAt = common.GetTimestamp()
	}
	if tx == nil {
		tx = DB
	}
	result := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "binding_id"}, {Name: "to_units"}, {Name: "period_end"}},
		DoNothing: true,
	}).Create(d)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

// UpsertSupplyUsageDaily 累加按日汇总（不存在则插入）。
func UpsertSupplyUsageDaily(tx *gorm.DB, day string, bindingId, upstreamId, supplierUserId, deltaUnits, deltaMicro int64) error {
	if tx == nil {
		tx = DB
	}
	now := common.GetTimestamp()
	row := SupplyUsageDaily{
		Day:            day,
		BindingId:      bindingId,
		UpstreamId:     upstreamId,
		SupplierUserId: supplierUserId,
		DeltaUnits:     deltaUnits,
		DeltaMicro:     deltaMicro,
		Readings:       1,
		UpdatedAt:      now,
	}
	// 先尝试插入；唯一键冲突时更新累加。
	res := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "day"}, {Name: "binding_id"}},
		DoNothing: true,
	}).Create(&row)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		return nil
	}
	return tx.Model(&SupplyUsageDaily{}).
		Where("day = ? AND binding_id = ?", day, bindingId).
		Updates(map[string]any{
			"delta_units":      gorm.Expr("delta_units + ?", deltaUnits),
			"delta_micro":      gorm.Expr("delta_micro + ?", deltaMicro),
			"readings":         gorm.Expr("readings + ?", 1),
			"supplier_user_id": supplierUserId,
			"updated_at":       now,
		}).Error
}

// UpsertSupplyUsageHourly 累加按小时汇总。
func UpsertSupplyUsageHourly(tx *gorm.DB, hour string, bindingId, upstreamId, supplierUserId, deltaUnits, deltaMicro int64) error {
	if tx == nil {
		tx = DB
	}
	now := common.GetTimestamp()
	row := SupplyUsageHourly{
		Hour:           hour,
		BindingId:      bindingId,
		UpstreamId:     upstreamId,
		SupplierUserId: supplierUserId,
		DeltaUnits:     deltaUnits,
		DeltaMicro:     deltaMicro,
		Readings:       1,
		UpdatedAt:      now,
	}
	res := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "hour"}, {Name: "binding_id"}},
		DoNothing: true,
	}).Create(&row)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		return nil
	}
	return tx.Model(&SupplyUsageHourly{}).
		Where("hour = ? AND binding_id = ?", hour, bindingId).
		Updates(map[string]any{
			"delta_units":      gorm.Expr("delta_units + ?", deltaUnits),
			"delta_micro":      gorm.Expr("delta_micro + ?", deltaMicro),
			"readings":         gorm.Expr("readings + ?", 1),
			"supplier_user_id": supplierUserId,
			"updated_at":       now,
		}).Error
}

// ---- 异常项 ----

func GetSupplyUsageIssueById(id int64) (*SupplyUsageIssue, error) {
	var issue SupplyUsageIssue
	if err := DB.First(&issue, id).Error; err != nil {
		return nil, err
	}
	return &issue, nil
}

// FindOpenSupplyIssue 查找某目标（绑定 + 类型，或上游 + 类型）上仍处于 open 的异常。
func FindOpenSupplyIssue(upstreamId, bindingId int64, kind string) (*SupplyUsageIssue, error) {
	return findOpenSupplyIssue(DB, upstreamId, bindingId, kind)
}

func findOpenSupplyIssue(db *gorm.DB, upstreamId, bindingId int64, kind string) (*SupplyUsageIssue, error) {
	var issue SupplyUsageIssue
	err := db.Where("upstream_id = ? AND binding_id = ? AND kind = ? AND state = ?", upstreamId, bindingId, kind, SupplyIssueStateOpen).
		Order("id DESC").First(&issue).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &issue, nil
}

// CreateOrTouchSupplyIssue 如已有 open 异常则更新当前值并返回（created=false），否则新建。
func CreateOrTouchSupplyIssue(tx *gorm.DB, issue *SupplyUsageIssue, touch map[string]any) (*SupplyUsageIssue, bool, error) {
	if tx == nil {
		tx = DB
	}
	existing, err := findOpenSupplyIssue(tx, issue.UpstreamId, issue.BindingId, issue.Kind)
	if err != nil {
		return nil, false, err
	}
	now := common.GetTimestamp()
	if existing != nil {
		if touch == nil {
			touch = map[string]any{}
		}
		touch["updated_at"] = now
		if err := tx.Model(&SupplyUsageIssue{}).Where("id = ?", existing.Id).Updates(touch).Error; err != nil {
			return nil, false, err
		}
		existing.UpdatedAt = now
		return existing, false, nil
	}
	issue.State = SupplyIssueStateOpen
	issue.CreatedAt = now
	issue.UpdatedAt = now
	if err := tx.Create(issue).Error; err != nil {
		return nil, false, err
	}
	return issue, true, nil
}

func ListSupplyIssues(state string, upstreamId, bindingId int64, kind string, offset, limit int) ([]*SupplyUsageIssue, int64, error) {
	query := DB.Model(&SupplyUsageIssue{})
	if state != "" {
		query = query.Where("state = ?", state)
	}
	if upstreamId > 0 {
		query = query.Where("upstream_id = ?", upstreamId)
	}
	if bindingId > 0 {
		query = query.Where("binding_id = ?", bindingId)
	}
	if kind != "" {
		query = query.Where("kind = ?", kind)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*SupplyUsageIssue
	if err := query.Order("id DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func CountOpenSupplyIssues(upstreamId int64) (int64, error) {
	query := DB.Model(&SupplyUsageIssue{}).Where("state = ?", SupplyIssueStateOpen)
	if upstreamId > 0 {
		query = query.Where("upstream_id = ?", upstreamId)
	}
	var count int64
	err := query.Count(&count).Error
	return count, err
}

func ResolveSupplyIssue(id int64, state string, note string, resolvedBy int64) error {
	now := common.GetTimestamp()
	return DB.Model(&SupplyUsageIssue{}).Where("id = ?", id).Updates(map[string]any{
		"state":       state,
		"note":        note,
		"resolved_by": resolvedBy,
		"resolved_at": now,
		"updated_at":  now,
	}).Error
}

// ---- 查询辅助 ----

func ListSupplyReadings(bindingId, upstreamId int64, offset, limit int) ([]*SupplyUsageReading, int64, error) {
	query := DB.Model(&SupplyUsageReading{})
	if bindingId > 0 {
		query = query.Where("binding_id = ?", bindingId)
	}
	if upstreamId > 0 {
		query = query.Where("upstream_id = ?", upstreamId)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*SupplyUsageReading
	if err := query.Order("observed_at DESC, id DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func ListSupplyDeltas(bindingId, upstreamId int64, fromUnix, toUnix int64, offset, limit int) ([]*SupplyUsageDelta, int64, error) {
	query := DB.Model(&SupplyUsageDelta{})
	if bindingId > 0 {
		query = query.Where("binding_id = ?", bindingId)
	}
	if upstreamId > 0 {
		query = query.Where("upstream_id = ?", upstreamId)
	}
	if fromUnix > 0 {
		query = query.Where("period_end >= ?", fromUnix)
	}
	if toUnix > 0 {
		query = query.Where("period_end < ?", toUnix)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*SupplyUsageDelta
	if err := query.Order("period_end DESC, id DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// SupplyUsageSummaryRow 汇总查询结果行。
type SupplyUsageSummaryRow struct {
	Key        string `json:"key" gorm:"column:summary_key"`
	NumKey     int64  `json:"-" gorm:"column:summary_num_key"`
	DeltaUnits int64  `json:"delta_units" gorm:"column:delta_units"`
	DeltaMicro int64  `json:"delta_micro" gorm:"column:delta_micro"`
	Readings   int64  `json:"readings" gorm:"column:readings"`
}

// SumSupplyUsageDaily 按指定维度（day/upstream/binding/supplier）汇总日表。
// 不依赖数据库的 CAST 语法：按原始列 GROUP BY，数字维度在 Go 侧转成字符串 key。
func SumSupplyUsageDaily(groupBy string, fromDay, toDay string, upstreamId, supplierUserId, bindingId int64) ([]SupplyUsageSummaryRow, error) {
	dimCol := "day"
	isText := true
	switch groupBy {
	case "upstream":
		dimCol, isText = "upstream_id", false
	case "binding":
		dimCol, isText = "binding_id", false
	case "supplier":
		dimCol, isText = "supplier_user_id", false
	}
	selectClause := dimCol + " AS summary_num_key, COALESCE(SUM(delta_units),0) AS delta_units, COALESCE(SUM(delta_micro),0) AS delta_micro, COALESCE(SUM(readings),0) AS readings"
	if isText {
		selectClause = dimCol + " AS summary_key, COALESCE(SUM(delta_units),0) AS delta_units, COALESCE(SUM(delta_micro),0) AS delta_micro, COALESCE(SUM(readings),0) AS readings"
	}
	query := DB.Model(&SupplyUsageDaily{}).Select(selectClause)
	if fromDay != "" {
		query = query.Where("day >= ?", fromDay)
	}
	if toDay != "" {
		query = query.Where("day <= ?", toDay)
	}
	if upstreamId > 0 {
		query = query.Where("upstream_id = ?", upstreamId)
	}
	if supplierUserId > 0 {
		query = query.Where("supplier_user_id = ?", supplierUserId)
	}
	if bindingId > 0 {
		query = query.Where("binding_id = ?", bindingId)
	}
	var rows []SupplyUsageSummaryRow
	if err := query.Group(dimCol).Order(dimCol + " ASC").Scan(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		if !isText {
			rows[i].Key = strconv.FormatInt(rows[i].NumKey, 10)
		}
	}
	return rows, nil
}
