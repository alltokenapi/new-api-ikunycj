package model

import (
	"context"
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type SeedanceLibraryAsset struct {
	ID        string `json:"id" gorm:"primaryKey;size:48"`
	UserID    int    `json:"-" gorm:"index:idx_seedance_library_owner_group,priority:1"`
	GroupID   string `json:"group_id,omitempty" gorm:"size:48;index:idx_seedance_library_owner_group,priority:2"`
	Name      string `json:"name,omitempty" gorm:"size:64"`
	Kind      string `json:"type" gorm:"size:8"`
	SourceURL string `json:"-" gorm:"type:text;not null"`
	CreatedAt int64  `json:"created_at"`
}

type SeedanceLibraryGroup struct {
	ID        string `json:"id" gorm:"primaryKey;size:48"`
	UserID    int    `json:"-" gorm:"index"`
	Name      string `json:"name" gorm:"size:64"`
	CreatedAt int64  `json:"created_at"`
}

func NewSeedanceLibraryID(prefix string) (string, error) {
	random, err := common.GenerateRandomCharsKey(32)
	if err != nil {
		return "", err
	}
	return prefix + random, nil
}

var ErrSeedanceLibraryAssetUnavailable = errors.New("seedance asset not found or media type does not match")

func ResolveSeedanceLibraryURL(ctx context.Context, userID int, kind, value string) (string, error) {
	id, found := strings.CutPrefix(value, "asset://ast_")
	if !found {
		return value, nil
	}
	if len(id) != 32 || userID <= 0 {
		return "", ErrSeedanceLibraryAssetUnavailable
	}
	var asset SeedanceLibraryAsset
	err := DB.WithContext(ctx).Where("user_id = ? AND id = ? AND kind = ?", userID, "ast_"+id, kind).First(&asset).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrSeedanceLibraryAssetUnavailable
	}
	return asset.SourceURL, err
}
