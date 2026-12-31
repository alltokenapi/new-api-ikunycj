package model

import (
	"github.com/QuantumNous/new-api/common"
)

// SupplySupplierProfile 复用 users 表的供应商标记：不改 users.role，只用独立关联表。
type SupplySupplierProfile struct {
	Id        int64  `json:"id" gorm:"primaryKey"`
	UserId    int64  `json:"user_id" gorm:"bigint;not null;uniqueIndex:uk_supply_supplier_user"`
	Enabled   int    `json:"enabled" gorm:"default:1"`
	Remark    string `json:"remark" gorm:"type:varchar(255)"`
	CreatedBy int64  `json:"created_by" gorm:"bigint;default:0"`
	CreatedAt int64  `json:"created_at" gorm:"bigint"`
	UpdatedAt int64  `json:"updated_at" gorm:"bigint"`
}

func (SupplySupplierProfile) TableName() string { return "supply_supplier_profiles" }

// SupplyPricePlan 二期定价预案（一期建表不使用）。
type SupplyPricePlan struct {
	Id            int64  `json:"id" gorm:"primaryKey"`
	ScopeType     string `json:"scope_type" gorm:"type:varchar(16);not null;index"`
	ScopeId       int64  `json:"scope_id" gorm:"bigint;not null;index"`
	Method        string `json:"method" gorm:"type:varchar(16);not null"`
	Value         int64  `json:"value" gorm:"bigint;default:0"`
	Currency      string `json:"currency" gorm:"type:varchar(8)"`
	EffectiveFrom int64  `json:"effective_from" gorm:"bigint;default:0"`
	ActorId       int64  `json:"actor_id" gorm:"bigint;default:0"`
	CreatedAt     int64  `json:"created_at" gorm:"bigint"`
}

func (SupplyPricePlan) TableName() string { return "supply_price_plans" }

// SupplyAuditLog 供货模块审计日志。
type SupplyAuditLog struct {
	Id         int64  `json:"id" gorm:"primaryKey"`
	ActorId    int64  `json:"actor_id" gorm:"bigint;default:0;index"`
	Action     string `json:"action" gorm:"type:varchar(64);not null;index"`
	TargetType string `json:"target_type" gorm:"type:varchar(32);not null;index:idx_supply_audit_target,priority:1"`
	TargetId   int64  `json:"target_id" gorm:"bigint;default:0;index:idx_supply_audit_target,priority:2"`
	Detail     string `json:"detail" gorm:"type:text"`
	Ip         string `json:"ip" gorm:"type:varchar(64)"`
	CreatedAt  int64  `json:"created_at" gorm:"bigint;index"`
}

func (SupplyAuditLog) TableName() string { return "supply_audit_logs" }

func InsertSupplyAuditLog(entry *SupplyAuditLog) error {
	if entry.CreatedAt == 0 {
		entry.CreatedAt = common.GetTimestamp()
	}
	return DB.Create(entry).Error
}

func ListSupplyAuditLogs(targetType string, targetId int64, action string, offset, limit int) ([]*SupplyAuditLog, int64, error) {
	query := DB.Model(&SupplyAuditLog{})
	if targetType != "" {
		query = query.Where("target_type = ?", targetType)
	}
	if targetId > 0 {
		query = query.Where("target_id = ?", targetId)
	}
	if action != "" {
		query = query.Where("action = ?", action)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*SupplyAuditLog
	if err := query.Order("id DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// ---- 供应商 ----

func GetSupplySupplierByUserId(userId int64) (*SupplySupplierProfile, error) {
	var p SupplySupplierProfile
	if err := DB.Where("user_id = ?", userId).First(&p).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

func ListSupplySuppliers() ([]*SupplySupplierProfile, error) {
	var list []*SupplySupplierProfile
	if err := DB.Order("id ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func UpsertSupplySupplier(p *SupplySupplierProfile) error {
	now := common.GetTimestamp()
	existing, err := GetSupplySupplierByUserId(p.UserId)
	if err == nil && existing != nil {
		p.Id = existing.Id
		p.CreatedAt = existing.CreatedAt
	}
	if p.CreatedAt == 0 {
		p.CreatedAt = now
	}
	p.UpdatedAt = now
	return DB.Save(p).Error
}

func DeleteSupplySupplierByUserId(userId int64) error {
	return DB.Where("user_id = ?", userId).Delete(&SupplySupplierProfile{}).Error
}

// ---- 同步任务与锁 ----

const (
	SupplyJobStatePending   = "pending"
	SupplyJobStateRunning   = "running"
	SupplyJobStateSucceeded = "succeeded"
	SupplyJobStateFailed    = "failed"

	SupplyJobKindAll     = "all"
	SupplyJobKindCatalog = "catalog"
	SupplyJobKindUsage   = "usage"

	SupplyJobTriggerSchedule = "schedule"
	SupplyJobTriggerManual   = "manual"
)

// SupplySyncJob 一轮同步的任务记录（手动触发时由接口插入）。
type SupplySyncJob struct {
	Id         int64  `json:"id" gorm:"primaryKey"`
	UpstreamId int64  `json:"upstream_id" gorm:"bigint;not null;index:idx_supply_job_upstream_state,priority:1"`
	Kind       string `json:"kind" gorm:"type:varchar(16);not null"`
	Trigger    string `json:"trigger" gorm:"type:varchar(16);not null"`
	State      string `json:"state" gorm:"type:varchar(16);not null;index:idx_supply_job_upstream_state,priority:2;index"`
	StartedAt  int64  `json:"started_at" gorm:"bigint;default:0"`
	FinishedAt int64  `json:"finished_at" gorm:"bigint;default:0"`
	Error      string `json:"error" gorm:"type:text"`
	Summary    string `json:"summary" gorm:"type:text"`
	CreatedAt  int64  `json:"created_at" gorm:"bigint;index"`
}

func (SupplySyncJob) TableName() string { return "supply_sync_jobs" }

func CreateSupplySyncJob(job *SupplySyncJob) error {
	if job.CreatedAt == 0 {
		job.CreatedAt = common.GetTimestamp()
	}
	return DB.Create(job).Error
}

func GetSupplySyncJobById(id int64) (*SupplySyncJob, error) {
	var job SupplySyncJob
	if err := DB.First(&job, id).Error; err != nil {
		return nil, err
	}
	return &job, nil
}

func UpdateSupplySyncJob(id int64, fields map[string]any) error {
	return DB.Model(&SupplySyncJob{}).Where("id = ?", id).Updates(fields).Error
}

func ListSupplySyncJobs(upstreamId int64, state string, offset, limit int) ([]*SupplySyncJob, int64, error) {
	query := DB.Model(&SupplySyncJob{})
	if upstreamId > 0 {
		query = query.Where("upstream_id = ?", upstreamId)
	}
	if state != "" {
		query = query.Where("state = ?", state)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*SupplySyncJob
	if err := query.Order("id DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// FindPendingSupplySyncJobs 找到某上游（0 表示全部）最早的一条 pending 手动任务。
func FindPendingSupplySyncJobs(upstreamId int64) ([]*SupplySyncJob, error) {
	query := DB.Where("state = ?", SupplyJobStatePending)
	if upstreamId > 0 {
		query = query.Where("upstream_id = ?", upstreamId)
	}
	var list []*SupplySyncJob
	if err := query.Order("id ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

// SupplyLock 轻量分布式互斥锁（CAS 占用，全库通用）。
type SupplyLock struct {
	LockKey     string `json:"lock_key" gorm:"primaryKey;type:varchar(96)"`
	Holder      string `json:"holder" gorm:"type:varchar(128)"`
	LockedUntil int64  `json:"locked_until" gorm:"bigint;index"`
	UpdatedAt   int64  `json:"updated_at" gorm:"bigint"`
}

func (SupplyLock) TableName() string { return "supply_locks" }

// AcquireSupplyLock 尝试占用锁：不存在则创建，存在且过期则 CAS 抢占。
func AcquireSupplyLock(lockKey, holder string, now, until int64) (bool, error) {
	// 先尝试 CAS 更新已存在且已过期的锁
	res := DB.Model(&SupplyLock{}).
		Where("lock_key = ? AND locked_until < ?", lockKey, now).
		Updates(map[string]any{
			"holder":       holder,
			"locked_until": until,
			"updated_at":   now,
		})
	if res.Error != nil {
		return false, res.Error
	}
	if res.RowsAffected > 0 {
		return true, nil
	}
	// 不存在则创建；唯一键冲突表示他人已持有，返回 false
	lock := &SupplyLock{LockKey: lockKey, Holder: holder, LockedUntil: until, UpdatedAt: now}
	err := DB.Create(lock).Error
	if err != nil {
		// 可能是并发创建导致的唯一键冲突，用二次 CAS 判定
		res2 := DB.Model(&SupplyLock{}).
			Where("lock_key = ? AND locked_until < ?", lockKey, now).
			Updates(map[string]any{
				"holder":       holder,
				"locked_until": until,
				"updated_at":   now,
			})
		if res2.Error != nil {
			return false, res2.Error
		}
		return res2.RowsAffected > 0, nil
	}
	return true, nil
}

// RenewSupplyLock 续锁（仅持有者可续）。
func RenewSupplyLock(lockKey, holder string, until int64) (bool, error) {
	now := common.GetTimestamp()
	res := DB.Model(&SupplyLock{}).
		Where("lock_key = ? AND holder = ?", lockKey, holder).
		Updates(map[string]any{"locked_until": until, "updated_at": now})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// ReleaseSupplyLock 释放锁（仅持有者可释放）。
func ReleaseSupplyLock(lockKey, holder string) error {
	now := common.GetTimestamp()
	return DB.Model(&SupplyLock{}).
		Where("lock_key = ? AND holder = ?", lockKey, holder).
		Updates(map[string]any{"locked_until": 0, "updated_at": now}).Error
}
