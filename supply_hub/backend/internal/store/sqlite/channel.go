package sqlite

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"api-supply-hub/backend/internal/model"
)

// ChannelRepo 实现 model.ChannelRepo。
type ChannelRepo struct{ s *Store }

func (r *ChannelRepo) Create(ctx context.Context, c *model.Channel) error {
	return r.s.DB.WithContext(ctx).Create(c).Error
}

func (r *ChannelRepo) Update(ctx context.Context, c *model.Channel) error {
	return r.s.DB.WithContext(ctx).Save(c).Error
}

func (r *ChannelRepo) GetByID(ctx context.Context, id int64) (*model.Channel, error) {
	var c model.Channel
	if err := r.s.DB.WithContext(ctx).First(&c, id).Error; err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *ChannelRepo) GetByOwnerAndName(ctx context.Context, ownerId int64, name string) (*model.Channel, error) {
	var c model.Channel
	if err := r.s.DB.WithContext(ctx).Where("owner_id = ? AND name = ?", ownerId, name).First(&c).Error; err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *ChannelRepo) List(ctx context.Context, f model.ChannelFilter) ([]*model.Channel, int64, error) {
	q := r.s.DB.WithContext(ctx).Model(&model.Channel{})
	if f.OwnerIds != nil {
		if len(f.OwnerIds) == 0 {
			return []*model.Channel{}, 0, nil
		}
		q = q.Where("owner_id IN ?", f.OwnerIds)
	}
	if f.RootL1Id > 0 {
		q = q.Where("root_l1_id = ?", f.RootL1Id)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Keyword != "" {
		q = q.Where("name LIKE ?", "%"+strings.TrimSpace(f.Keyword)+"%")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*model.Channel
	if f.Limit > 0 {
		q = q.Limit(f.Limit)
	}
	if err := q.Order("id DESC").Offset(f.Offset).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (r *ChannelRepo) ListActive(ctx context.Context) ([]*model.Channel, error) {
	var list []*model.Channel
	err := r.s.DB.WithContext(ctx).Where("status = ?", model.ChannelActive).Order("id ASC").Find(&list).Error
	return list, err
}

func (r *ChannelRepo) Delete(ctx context.Context, id int64) error {
	return r.s.DB.WithContext(ctx).Delete(&model.Channel{}, id).Error
}

func (r *ChannelRepo) CountByStatus(ctx context.Context, ownerIds []int64, status string) (int64, error) {
	q := r.s.DB.WithContext(ctx).Model(&model.Channel{})
	if ownerIds != nil {
		if len(ownerIds) == 0 {
			return 0, nil
		}
		q = q.Where("owner_id IN ?", ownerIds)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var n int64
	err := q.Count(&n).Error
	return n, err
}

// ChannelTestRepo 实现 model.ChannelTestRepo。
type ChannelTestRepo struct{ s *Store }

func (r *ChannelTestRepo) Insert(ctx context.Context, t *model.ChannelTest) error {
	return r.s.DB.WithContext(ctx).Create(t).Error
}

func (r *ChannelTestRepo) ListByChannel(ctx context.Context, channelId int64, limit int) ([]*model.ChannelTest, error) {
	var list []*model.ChannelTest
	if limit <= 0 {
		limit = 20
	}
	err := r.s.DB.WithContext(ctx).Where("channel_id = ?", channelId).Order("id DESC").Limit(limit).Find(&list).Error
	return list, err
}

// PushJobRepo 实现 model.PushJobRepo。
type PushJobRepo struct{ s *Store }

func (r *PushJobRepo) Create(ctx context.Context, j *model.PushJob) error {
	return r.s.DB.WithContext(ctx).Create(j).Error
}

func (r *PushJobRepo) Update(ctx context.Context, j *model.PushJob) error {
	return r.s.DB.WithContext(ctx).Model(&model.PushJob{}).Where("id = ?", j.Id).Updates(map[string]any{
		"state":         j.State,
		"attempts":      j.Attempts,
		"started_at":    j.StartedAt,
		"next_retry_at": j.NextRetryAt,
		"last_error":    j.LastError,
		"updated_at":    j.UpdatedAt,
		"finished_at":   j.FinishedAt,
		"payload":       j.Payload,
	}).Error
}

func (r *PushJobRepo) GetByID(ctx context.Context, id int64) (*model.PushJob, error) {
	var j model.PushJob
	if err := r.s.DB.WithContext(ctx).First(&j, id).Error; err != nil {
		return nil, err
	}
	return &j, nil
}

func (r *PushJobRepo) ClaimDue(ctx context.Context, now int64, limit int) ([]*model.PushJob, error) {
	if limit <= 0 {
		limit = 20
	}
	var list []*model.PushJob
	err := r.s.DB.WithContext(ctx).
		Where("state = ? AND next_retry_at <= ?", model.PushStatePending, now).
		Order("id ASC").Limit(limit).Find(&list).Error
	if err != nil {
		return nil, err
	}
	for _, j := range list {
		res := r.s.DB.WithContext(ctx).Model(&model.PushJob{}).
			Where("id = ? AND state = ?", j.Id, model.PushStatePending).
			Updates(map[string]any{"state": model.PushStateRunning, "updated_at": now})
		if res.Error != nil {
			return nil, res.Error
		}
		if res.RowsAffected > 0 {
			j.State = model.PushStateRunning
		}
	}
	return list, nil
}

func (r *PushJobRepo) ListByChannel(ctx context.Context, channelId int64, limit int) ([]*model.PushJob, error) {
	if limit <= 0 {
		limit = 20
	}
	var list []*model.PushJob
	err := r.s.DB.WithContext(ctx).Where("channel_id = ?", channelId).Order("id DESC").Limit(limit).Find(&list).Error
	return list, err
}

func (r *PushJobRepo) ListByChannels(ctx context.Context, channelIds []int64, limit int) ([]*model.PushJob, error) {
	if len(channelIds) == 0 {
		return []*model.PushJob{}, nil
	}
	if limit <= 0 {
		limit = 100
	}
	var list []*model.PushJob
	err := r.s.DB.WithContext(ctx).Where("channel_id IN ?", channelIds).Order("id DESC").Limit(limit).Find(&list).Error
	return list, err
}

func (r *PushJobRepo) CancelPending(ctx context.Context, channelId int64, now int64) error {
	return r.s.DB.WithContext(ctx).Model(&model.PushJob{}).
		Where("channel_id = ? AND state = ?", channelId, model.PushStatePending).
		Updates(map[string]any{"state": model.PushStateFailed, "last_error": "cancelled", "finished_at": now, "updated_at": now}).Error
}

var _ = gorm.ErrRecordNotFound
