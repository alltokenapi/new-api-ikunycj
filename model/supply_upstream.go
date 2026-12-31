package model

import (
	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

// SupplyUpstream 表示一个被本实例采购/同步的上游 new-api 连接。
// 凭证字段只保存 AES-GCM 密文，不参与 JSON 输出；token_hint 仅用于界面展示尾号。
type SupplyUpstream struct {
	Id                    int64  `json:"id" gorm:"primaryKey"`
	Name                  string `json:"name" gorm:"type:varchar(128);not null;uniqueIndex:uk_supply_upstream_name"`
	Endpoint              string `json:"endpoint" gorm:"type:varchar(255);not null"`
	AuthType              string `json:"auth_type" gorm:"type:varchar(16);not null;default:token"`
	TokenEnc              string `json:"-" gorm:"type:text"`
	TokenHint             string `json:"token_hint" gorm:"type:varchar(16)"`
	UserIdHeader          int64  `json:"user_id_header" gorm:"bigint;default:0"`
	UsernameEnc           string `json:"-" gorm:"type:text"`
	PasswordEnc           string `json:"-" gorm:"type:text"`
	DefaultChannelSetting string `json:"default_channel_setting" gorm:"type:text"`
	Mode                  string `json:"mode" gorm:"type:varchar(16);not null;default:open"`
	QuotaPerUnit          int64  `json:"quota_per_unit" gorm:"bigint;default:0"`
	QuotaPerUnitAt        int64  `json:"quota_per_unit_at" gorm:"bigint;default:0"`
	RemoteUserId          int64  `json:"remote_user_id" gorm:"bigint;default:0"`
	RemoteUsername        string `json:"remote_username" gorm:"type:varchar(128)"`
	RemoteRole            int    `json:"remote_role" gorm:"default:0"`
	MinIntervalSeconds    int    `json:"min_interval_seconds" gorm:"default:0"`
	LastSyncAt            int64  `json:"last_sync_at" gorm:"bigint;default:0"`
	LastSyncState         string `json:"last_sync_state" gorm:"type:varchar(16)"`
	LastError             string `json:"last_error" gorm:"type:text"`
	ConsecutiveFailures   int    `json:"consecutive_failures" gorm:"default:0"`
	Remark                string `json:"remark" gorm:"type:varchar(255)"`
	CreatedBy             int64  `json:"created_by" gorm:"bigint;default:0"`
	CreatedAt             int64  `json:"created_at" gorm:"bigint;index"`
	UpdatedAt             int64  `json:"updated_at" gorm:"bigint"`
}

func (SupplyUpstream) TableName() string { return "supply_upstreams" }

// SupplyUpstreamGroup 上游分组快照。
type SupplyUpstreamGroup struct {
	Id          int64  `json:"id" gorm:"primaryKey"`
	UpstreamId  int64  `json:"upstream_id" gorm:"bigint;not null;index;uniqueIndex:uk_supply_ugroup,priority:1"`
	GroupName   string `json:"group_name" gorm:"type:varchar(128);not null;uniqueIndex:uk_supply_ugroup,priority:2"`
	Description string `json:"description" gorm:"type:text"`
	SyncedAt    int64  `json:"synced_at" gorm:"bigint"`
}

func (SupplyUpstreamGroup) TableName() string { return "supply_upstream_groups" }

// SupplyUpstreamModel 上游模型清单快照。
type SupplyUpstreamModel struct {
	Id         int64  `json:"id" gorm:"primaryKey"`
	UpstreamId int64  `json:"upstream_id" gorm:"bigint;not null;index;uniqueIndex:uk_supply_umodel,priority:1"`
	ModelName  string `json:"model_name" gorm:"type:varchar(255);not null;uniqueIndex:uk_supply_umodel,priority:2"`
	Source     string `json:"source" gorm:"type:varchar(16)"`
	SyncedAt   int64  `json:"synced_at" gorm:"bigint"`
}

func (SupplyUpstreamModel) TableName() string { return "supply_upstream_models" }

// SupplyUpstreamChannel 上游渠道清单快照。
type SupplyUpstreamChannel struct {
	Id         int64  `json:"id" gorm:"primaryKey"`
	UpstreamId int64  `json:"upstream_id" gorm:"bigint;not null;index;uniqueIndex:uk_supply_uchan,priority:1"`
	RemoteId   int64  `json:"remote_id" gorm:"bigint;not null;uniqueIndex:uk_supply_uchan,priority:2"`
	Name       string `json:"name" gorm:"type:varchar(255)"`
	Type       int    `json:"type" gorm:"default:0"`
	Status     int    `json:"status" gorm:"default:0"`
	Models     string `json:"models" gorm:"type:text"`
	GroupName  string `json:"group_name" gorm:"type:varchar(64)"`
	UsedQuota  int64  `json:"used_quota" gorm:"bigint;default:0"`
	Priority   int64  `json:"priority" gorm:"bigint;default:0"`
	Weight     int64  `json:"weight" gorm:"bigint;default:0"`
	Tag        string `json:"tag" gorm:"type:varchar(128)"`
	Remark     string `json:"remark" gorm:"type:varchar(255)"`
	SyncedAt   int64  `json:"synced_at" gorm:"bigint"`
}

func (SupplyUpstreamChannel) TableName() string { return "supply_upstream_channels" }

// ---- 上游访问方法 ----

func CreateSupplyUpstream(u *SupplyUpstream) error {
	now := common.GetTimestamp()
	if u.CreatedAt == 0 {
		u.CreatedAt = now
	}
	u.UpdatedAt = now
	return DB.Create(u).Error
}

func UpdateSupplyUpstream(u *SupplyUpstream) error {
	u.UpdatedAt = common.GetTimestamp()
	return DB.Save(u).Error
}

func DeleteSupplyUpstreamById(id int64) error {
	return DB.Delete(&SupplyUpstream{}, id).Error
}

func GetSupplyUpstreamById(id int64) (*SupplyUpstream, error) {
	var u SupplyUpstream
	if err := DB.First(&u, id).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

func GetSupplyUpstreamByName(name string) (*SupplyUpstream, error) {
	var u SupplyUpstream
	if err := DB.Where("name = ?", name).First(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

func ListSupplyUpstreams() ([]*SupplyUpstream, error) {
	var list []*SupplyUpstream
	if err := DB.Order("id ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func ListSupplyUpstreamsByMode(modes ...string) ([]*SupplyUpstream, error) {
	var list []*SupplyUpstream
	if err := DB.Where("mode IN ?", modes).Order("id ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

// ReplaceSupplyUpstreamGroups 在一个事务里重建某上游的分组快照。
func ReplaceSupplyUpstreamGroups(upstreamId int64, groups []*SupplyUpstreamGroup) error {
	now := common.GetTimestamp()
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("upstream_id = ?", upstreamId).Delete(&SupplyUpstreamGroup{}).Error; err != nil {
			return err
		}
		if len(groups) == 0 {
			return nil
		}
		for _, g := range groups {
			g.Id = 0
			g.UpstreamId = upstreamId
			g.SyncedAt = now
		}
		return tx.CreateInBatches(groups, 200).Error
	})
}

func ListSupplyUpstreamGroups(upstreamId int64) ([]*SupplyUpstreamGroup, error) {
	var list []*SupplyUpstreamGroup
	if err := DB.Where("upstream_id = ?", upstreamId).Order("group_name ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func ReplaceSupplyUpstreamModels(upstreamId int64, models []*SupplyUpstreamModel) error {
	now := common.GetTimestamp()
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("upstream_id = ?", upstreamId).Delete(&SupplyUpstreamModel{}).Error; err != nil {
			return err
		}
		if len(models) == 0 {
			return nil
		}
		for _, m := range models {
			m.Id = 0
			m.UpstreamId = upstreamId
			if m.SyncedAt == 0 {
				m.SyncedAt = now
			}
		}
		return tx.CreateInBatches(models, 500).Error
	})
}

func ListSupplyUpstreamModels(upstreamId int64) ([]*SupplyUpstreamModel, error) {
	var list []*SupplyUpstreamModel
	query := DB.Model(&SupplyUpstreamModel{})
	if upstreamId > 0 {
		query = query.Where("upstream_id = ?", upstreamId)
	}
	if err := query.Order("model_name ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

// ReplaceSupplyUpstreamChannels 在一个事务里重建某上游的渠道快照。
func ReplaceSupplyUpstreamChannels(upstreamId int64, channels []*SupplyUpstreamChannel) error {
	now := common.GetTimestamp()
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("upstream_id = ?", upstreamId).Delete(&SupplyUpstreamChannel{}).Error; err != nil {
			return err
		}
		if len(channels) == 0 {
			return nil
		}
		for _, ch := range channels {
			ch.Id = 0
			ch.UpstreamId = upstreamId
			ch.SyncedAt = now
		}
		// 分块写入，避免单条 SQL 参数过多（SQLite 变量上限较低）
		return tx.CreateInBatches(channels, 100).Error
	})
}

func ListSupplyUpstreamChannels(upstreamId int64) ([]*SupplyUpstreamChannel, error) {
	var list []*SupplyUpstreamChannel
	if err := DB.Where("upstream_id = ?", upstreamId).Order("remote_id ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func GetSupplyUpstreamChannel(upstreamId, remoteId int64) (*SupplyUpstreamChannel, error) {
	var ch SupplyUpstreamChannel
	if err := DB.Where("upstream_id = ? AND remote_id = ?", upstreamId, remoteId).First(&ch).Error; err != nil {
		return nil, err
	}
	return &ch, nil
}

func UpsertSupplyUpstreamChannel(ch *SupplyUpstreamChannel) error {
	ch.SyncedAt = common.GetTimestamp()
	var existing SupplyUpstreamChannel
	err := DB.Where("upstream_id = ? AND remote_id = ?", ch.UpstreamId, ch.RemoteId).First(&existing).Error
	if err == nil {
		ch.Id = existing.Id
		return DB.Save(ch).Error
	}
	return DB.Create(ch).Error
}
