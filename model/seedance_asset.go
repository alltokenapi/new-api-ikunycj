package model

import (
	"context"

	"gorm.io/gorm/clause"
)

// SeedanceAsset records a single import into a specific customer's resource pool.
type SeedanceAsset struct {
	ImportKey string `gorm:"primaryKey;size:64"`
	AssetID   string `gorm:"size:128"`
	CreatedAt int64
}

func ClaimSeedanceAsset(ctx context.Context, key string) (SeedanceAsset, bool, error) {
	asset := SeedanceAsset{ImportKey: key}
	result := DB.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&asset)
	if result.Error != nil || result.RowsAffected == 1 {
		return asset, result.RowsAffected == 1, result.Error
	}
	err := DB.WithContext(ctx).Where("import_key = ?", key).First(&asset).Error
	return asset, false, err
}

func SetSeedanceAssetID(ctx context.Context, key, assetID string) error {
	return DB.WithContext(ctx).Model(&SeedanceAsset{}).Where("import_key = ?", key).
		Update("asset_id", assetID).Error
}
