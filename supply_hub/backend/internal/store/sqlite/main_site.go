package sqlite

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"api-supply-hub/backend/internal/model"
)

// MainSiteRepo 实现 model.MainSiteRepo。
type MainSiteRepo struct{ s *Store }

func (r *MainSiteRepo) Get(ctx context.Context) (*model.MainSite, error) {
	var m model.MainSite
	err := r.s.DB.WithContext(ctx).First(&m, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &model.MainSite{Id: 1}, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *MainSiteRepo) Save(ctx context.Context, m *model.MainSite) error {
	m.Id = 1
	return r.s.DB.WithContext(ctx).Save(m).Error
}
