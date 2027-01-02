package sqlite

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"api-supply-hub/backend/internal/model"
)

// UserRepo 实现 model.UserRepo。
type UserRepo struct{ s *Store }

func (r *UserRepo) Create(ctx context.Context, u *model.User) error {
	return r.s.DB.WithContext(ctx).Create(u).Error
}

func (r *UserRepo) GetByID(ctx context.Context, id int64) (*model.User, error) {
	var u model.User
	if err := r.s.DB.WithContext(ctx).First(&u, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

// GetByUsername 未找到时返回 (nil, nil)。
func (r *UserRepo) GetByUsername(ctx context.Context, username string) (*model.User, error) {
	var u model.User
	if err := r.s.DB.WithContext(ctx).Where("username = ?", username).First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

func (r *UserRepo) List(ctx context.Context, f model.UserFilter) ([]*model.User, int64, error) {
	q := r.s.DB.WithContext(ctx).Model(&model.User{})
	if f.Role != "" {
		q = q.Where("role = ?", f.Role)
	}
	if f.ParentId > 0 {
		q = q.Where("parent_id = ?", f.ParentId)
	}
	if f.RootL1Id > 0 {
		q = q.Where("root_l1_id = ?", f.RootL1Id)
	}
	if f.Status > 0 {
		q = q.Where("status = ?", f.Status)
	}
	if f.Keyword != "" {
		kw := "%" + strings.TrimSpace(f.Keyword) + "%"
		q = q.Where("username LIKE ? OR display_name LIKE ?", kw, kw)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*model.User
	if f.Limit > 0 {
		q = q.Limit(f.Limit)
	}
	if err := q.Order("id ASC").Offset(f.Offset).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (r *UserRepo) Update(ctx context.Context, u *model.User) error {
	return r.s.DB.WithContext(ctx).Model(&model.User{}).Where("id = ?", u.Id).Updates(map[string]any{
		"display_name": u.DisplayName,
		"remark":       u.Remark,
		"updated_at":   u.UpdatedAt,
	}).Error
}

func (r *UserRepo) SetPassword(ctx context.Context, id int64, hash string, updatedAt int64) error {
	return r.s.DB.WithContext(ctx).Model(&model.User{}).Where("id = ?", id).Updates(map[string]any{
		"password_hash": hash, "updated_at": updatedAt,
	}).Error
}

func (r *UserRepo) SetStatus(ctx context.Context, id int64, status int, updatedAt int64) error {
	return r.s.DB.WithContext(ctx).Model(&model.User{}).Where("id = ?", id).Updates(map[string]any{
		"status": status, "updated_at": updatedAt,
	}).Error
}

func (r *UserRepo) CountByUsername(ctx context.Context, username string) (int64, error) {
	var n int64
	err := r.s.DB.WithContext(ctx).Model(&model.User{}).Where("username = ?", username).Count(&n).Error
	return n, err
}
