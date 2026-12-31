package model

import (
	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

const (
	SupplyPhaseQueued   = "queued"
	SupplyPhaseSending  = "sending"
	SupplyPhaseUnknown  = "unknown"
	SupplyPhaseActive   = "active"
	SupplyPhaseRejected = "rejected"
	SupplyPhaseStopped  = "stopped"
	SupplyPhaseArchived = "archived"
)

const (
	SupplyReadIssueRegress    = "regress"
	SupplyReadIssueAbsent     = "absent"
	SupplyReadIssueUnitChange = "unit_change"
)

// SupplyBinding 表示「本实例的账本对象 ↔ 上游渠道」的绑定，是抄表与账本归属的基础。
type SupplyBinding struct {
	Id               int64  `json:"id" gorm:"primaryKey"`
	UpstreamId       int64  `json:"upstream_id" gorm:"bigint;not null;index;uniqueIndex:uk_supply_binding_remote,priority:1"`
	RemoteId         int64  `json:"remote_id" gorm:"bigint;not null;uniqueIndex:uk_supply_binding_remote,priority:2"`
	RemoteName       string `json:"remote_name" gorm:"type:varchar(255)"`
	LocalChannelId   int64  `json:"local_channel_id" gorm:"bigint;default:0;index"`
	SupplierUserId   int64  `json:"supplier_user_id" gorm:"bigint;default:0;index"`
	TaskId           int64  `json:"task_id" gorm:"bigint;default:0"`
	Phase            string `json:"phase" gorm:"type:varchar(16);not null;default:active;index"`
	ReadIssue        string `json:"read_issue" gorm:"type:varchar(24);default:''"`
	BaselineSet      int    `json:"baseline_set" gorm:"default:0"`
	LastRawUnits     int64  `json:"last_raw_units" gorm:"bigint;default:0"`
	LastPerUnit      int64  `json:"last_per_unit" gorm:"bigint;default:0"`
	LastObservedAt   int64  `json:"last_observed_at" gorm:"bigint;default:0"`
	LastRemoteStatus int    `json:"last_remote_status" gorm:"default:0"`
	TrackedFrom      int64  `json:"tracked_from" gorm:"bigint;default:0"`
	TrackedUntil     int64  `json:"tracked_until" gorm:"bigint;default:0"`
	ArchivedAt       int64  `json:"archived_at" gorm:"bigint;default:0"`
	Version          int    `json:"version" gorm:"default:0"`
	CreatedBy        int64  `json:"created_by" gorm:"bigint;default:0"`
	CreatedAt        int64  `json:"created_at" gorm:"bigint"`
	UpdatedAt        int64  `json:"updated_at" gorm:"bigint"`
}

func (SupplyBinding) TableName() string { return "supply_bindings" }

func CreateSupplyBinding(b *SupplyBinding) error {
	now := common.GetTimestamp()
	if b.CreatedAt == 0 {
		b.CreatedAt = now
	}
	b.UpdatedAt = now
	return DB.Create(b).Error
}

func GetSupplyBindingById(id int64) (*SupplyBinding, error) {
	var b SupplyBinding
	if err := DB.First(&b, id).Error; err != nil {
		return nil, err
	}
	return &b, nil
}

func GetSupplyBindingByRemote(upstreamId, remoteId int64) (*SupplyBinding, error) {
	var b SupplyBinding
	if err := DB.Where("upstream_id = ? AND remote_id = ?", upstreamId, remoteId).First(&b).Error; err != nil {
		return nil, err
	}
	return &b, nil
}

func ListSupplyBindings(upstreamId int64, phases []string) ([]*SupplyBinding, error) {
	query := DB.Model(&SupplyBinding{})
	if upstreamId > 0 {
		query = query.Where("upstream_id = ?", upstreamId)
	}
	if len(phases) > 0 {
		query = query.Where("phase IN ?", phases)
	}
	var list []*SupplyBinding
	if err := query.Order("id ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

// ListTrackedSupplyBindings 返回仍在跟踪（未封账）的绑定。
// 归档绑定按需求仍继续抄表入账，因此包含所有 tracked_until = 0 的记录；
// 只有「封账」动作（记录 tracked_until）才停止跟踪。
func ListTrackedSupplyBindings(upstreamId int64) ([]*SupplyBinding, error) {
	var list []*SupplyBinding
	err := DB.Where("upstream_id = ? AND tracked_until = 0", upstreamId).
		Order("id ASC").Find(&list).Error
	return list, err
}

func CountSupplyBindingsByUpstream(upstreamId int64, excludeArchived bool) (int64, error) {
	query := DB.Model(&SupplyBinding{}).Where("upstream_id = ?", upstreamId)
	if excludeArchived {
		query = query.Where("phase <> ?", SupplyPhaseArchived)
	}
	var count int64
	err := query.Count(&count).Error
	return count, err
}

func CountSupplyBindingsByPhase(upstreamId int64) (map[string]int64, error) {
	type row struct {
		Phase string
		Count int64
	}
	var rows []row
	query := DB.Model(&SupplyBinding{}).Select("phase, count(*) as count")
	if upstreamId > 0 {
		query = query.Where("upstream_id = ?", upstreamId)
	}
	if err := query.Group("phase").Scan(&rows).Error; err != nil {
		return nil, err
	}
	result := make(map[string]int64, len(rows))
	for _, r := range rows {
		result[r.Phase] = r.Count
	}
	return result, nil
}

// SaveSupplyBinding 保存绑定的全部字段并刷新 updated_at。
func SaveSupplyBinding(b *SupplyBinding) error {
	b.UpdatedAt = common.GetTimestamp()
	return DB.Save(b).Error
}

// TxGetSupplyBindingForUpdate 在事务中读取并锁定绑定行（MySQL/PostgreSQL 生效，SQLite 退化为普通读取）。
func TxGetSupplyBindingForUpdate(tx *gorm.DB, id int64) (*SupplyBinding, error) {
	var b SupplyBinding
	if err := lockForUpdate(tx).First(&b, id).Error; err != nil {
		return nil, err
	}
	return &b, nil
}

// DeleteSupplyBindingById 物理删除（仅用于取消尚未建立账本的绑定，如建渠道失败）。
func DeleteSupplyBindingById(id int64) error {
	return DB.Delete(&SupplyBinding{}, id).Error
}

func UpdateSupplyBindingFields(id int64, fields map[string]any) error {
	fields["updated_at"] = common.GetTimestamp()
	return DB.Model(&SupplyBinding{}).Where("id = ?", id).Updates(fields).Error
}
