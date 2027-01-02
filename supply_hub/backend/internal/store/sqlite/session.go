package sqlite

import (
	"context"

	"api-supply-hub/backend/internal/model"
)

// SessionRepo 实现 model.SessionRepo。
type SessionRepo struct{ s *Store }

func (r *SessionRepo) Create(ctx context.Context, sess *model.Session) error {
	return r.s.DB.WithContext(ctx).Create(sess).Error
}

func (r *SessionRepo) GetByTokenHash(ctx context.Context, hash string) (*model.Session, error) {
	var sess model.Session
	if err := r.s.DB.WithContext(ctx).Where("token_hash = ?", hash).First(&sess).Error; err != nil {
		return nil, err
	}
	return &sess, nil
}

func (r *SessionRepo) Delete(ctx context.Context, id int64) error {
	return r.s.DB.WithContext(ctx).Delete(&model.Session{}, id).Error
}

func (r *SessionRepo) DeleteByUserId(ctx context.Context, userId int64) error {
	return r.s.DB.WithContext(ctx).Where("user_id = ?", userId).Delete(&model.Session{}).Error
}

func (r *SessionRepo) DeleteExpired(ctx context.Context, now int64) error {
	return r.s.DB.WithContext(ctx).Where("expires_at < ?", now).Delete(&model.Session{}).Error
}
