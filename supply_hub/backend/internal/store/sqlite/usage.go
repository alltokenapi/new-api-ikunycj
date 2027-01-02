package sqlite

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"api-supply-hub/backend/internal/model"
)

// UsageRepo 实现 model.UsageRepo。
type UsageRepo struct{ s *Store }

func (r *UsageRepo) GetState(ctx context.Context, channelId int64) (*model.UsageChannelState, error) {
	var st model.UsageChannelState
	err := r.s.DB.WithContext(ctx).Where("channel_id = ?", channelId).First(&st).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &model.UsageChannelState{ChannelId: channelId}, nil
	}
	if err != nil {
		return nil, err
	}
	return &st, nil
}

func (r *UsageRepo) SaveState(ctx context.Context, st *model.UsageChannelState) error {
	return r.s.DB.WithContext(ctx).Save(st).Error
}

func (r *UsageRepo) InsertSnapshot(ctx context.Context, snap *model.UsageSnapshot) error {
	return r.s.DB.WithContext(ctx).Create(snap).Error
}

func (r *UsageRepo) InsertDelta(ctx context.Context, d *model.UsageDelta) (bool, error) {
	res := r.s.DB.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "channel_id"}, {Name: "to_units"}, {Name: "period_end"}},
		DoNothing: true,
	}).Create(d)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (r *UsageRepo) UpsertDaily(ctx context.Context, day string, channelId, ownerId, rootL1Id, deltaUnits, deltaMicro int64, now int64) error {
	row := model.UsageDaily{
		Day: day, ChannelId: channelId, OwnerId: ownerId, RootL1Id: rootL1Id,
		DeltaUnits: deltaUnits, DeltaMicro: deltaMicro, Readings: 1, UpdatedAt: now,
	}
	res := r.s.DB.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "day"}, {Name: "channel_id"}},
		DoNothing: true,
	}).Create(&row)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		return nil
	}
	return r.s.DB.WithContext(ctx).Model(&model.UsageDaily{}).
		Where("day = ? AND channel_id = ?", day, channelId).
		Updates(map[string]any{
			"delta_units": gorm.Expr("delta_units + ?", deltaUnits),
			"delta_micro": gorm.Expr("delta_micro + ?", deltaMicro),
			"readings":    gorm.Expr("readings + ?", 1),
			"owner_id":    ownerId,
			"root_l1_id":  rootL1Id,
			"updated_at":  now,
		}).Error
}

func (r *UsageRepo) Summarize(ctx context.Context, f model.SummaryFilter) ([]*model.SummaryRow, error) {
	dim := "day"
	isText := true
	switch f.GroupBy {
	case "channel":
		dim, isText = "channel_id", false
	case "supplier", "owner":
		dim, isText = "owner_id", false
	}
	sel := dim + " AS summary_num_key, COALESCE(SUM(delta_units),0) AS delta_units, COALESCE(SUM(delta_micro),0) AS delta_micro, COALESCE(SUM(readings),0) AS readings"
	if isText {
		sel = dim + " AS summary_key, COALESCE(SUM(delta_units),0) AS delta_units, COALESCE(SUM(delta_micro),0) AS delta_micro, COALESCE(SUM(readings),0) AS readings"
	}
	q := r.s.DB.WithContext(ctx).Model(&model.UsageDaily{}).Select(sel)
	if f.From != "" {
		q = q.Where("day >= ?", f.From)
	}
	if f.To != "" {
		q = q.Where("day <= ?", f.To)
	}
	if f.OwnerId > 0 {
		q = q.Where("owner_id = ?", f.OwnerId)
	}
	if f.RootL1Id > 0 {
		q = q.Where("root_l1_id = ?", f.RootL1Id)
	}
	if f.ChannelId > 0 {
		q = q.Where("channel_id = ?", f.ChannelId)
	}
	type row struct {
		SummaryKey string `gorm:"column:summary_key"`
		SummaryNum int64  `gorm:"column:summary_num_key"`
		DeltaUnits int64  `gorm:"column:delta_units"`
		DeltaMicro int64  `gorm:"column:delta_micro"`
		Readings   int64  `gorm:"column:readings"`
	}
	var rows []row
	if err := q.Group(dim).Order(dim + " ASC").Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*model.SummaryRow, 0, len(rows))
	for _, x := range rows {
		key := x.SummaryKey
		if !isText {
			key = strconv.FormatInt(x.SummaryNum, 10)
		}
		out = append(out, &model.SummaryRow{
			Key: key, DeltaUnits: x.DeltaUnits, DeltaMicro: x.DeltaMicro, Readings: x.Readings,
		})
	}
	return out, nil
}

func (r *UsageRepo) ListDeltas(ctx context.Context, f model.DeltaFilter) ([]*model.UsageDelta, int64, error) {
	q := r.s.DB.WithContext(ctx).Model(&model.UsageDelta{})
	if f.ChannelId > 0 {
		q = q.Where("channel_id = ?", f.ChannelId)
	}
	if f.OwnerIds != nil {
		if len(f.OwnerIds) == 0 {
			return []*model.UsageDelta{}, 0, nil
		}
		q = q.Where("owner_id IN ?", f.OwnerIds)
	}
	if f.RootL1Id > 0 {
		q = q.Where("root_l1_id = ?", f.RootL1Id)
	}
	if f.FromUnix > 0 {
		q = q.Where("period_end >= ?", f.FromUnix)
	}
	if f.ToUnix > 0 {
		q = q.Where("period_end < ?", f.ToUnix)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*model.UsageDelta
	if f.Limit > 0 {
		q = q.Limit(f.Limit)
	}
	if err := q.Order("period_end DESC, id DESC").Offset(f.Offset).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (r *UsageRepo) InsertIssue(ctx context.Context, i *model.UsageIssue) error {
	return r.s.DB.WithContext(ctx).Create(i).Error
}

func (r *UsageRepo) ListIssues(ctx context.Context, channelIds []int64, state string, offset, limit int) ([]*model.UsageIssue, int64, error) {
	q := r.s.DB.WithContext(ctx).Model(&model.UsageIssue{})
	if channelIds != nil {
		if len(channelIds) == 0 {
			return []*model.UsageIssue{}, 0, nil
		}
		q = q.Where("channel_id IN ?", channelIds)
	}
	if state != "" {
		q = q.Where("state = ?", state)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*model.UsageIssue
	if limit > 0 {
		q = q.Limit(limit)
	}
	if err := q.Order("id DESC").Offset(offset).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (r *UsageRepo) GetIssue(ctx context.Context, id int64) (*model.UsageIssue, error) {
	var it model.UsageIssue
	if err := r.s.DB.WithContext(ctx).First(&it, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &it, nil
}

func (r *UsageRepo) ResolveIssue(ctx context.Context, id int64, by int64, now int64) error {
	return r.s.DB.WithContext(ctx).Model(&model.UsageIssue{}).Where("id = ?", id).Updates(map[string]any{
		"state": model.IssueStateResolved, "resolved_by": by, "resolved_at": now,
	}).Error
}

// SyncJobRepo 实现 model.SyncJobRepo。
type SyncJobRepo struct{ s *Store }

func (r *SyncJobRepo) Create(ctx context.Context, j *model.SyncJob) error {
	return r.s.DB.WithContext(ctx).Create(j).Error
}

func (r *SyncJobRepo) Update(ctx context.Context, j *model.SyncJob) error {
	return r.s.DB.WithContext(ctx).Model(&model.SyncJob{}).Where("id = ?", j.Id).Updates(map[string]any{
		"state": j.State, "summary": j.Summary, "error": j.Error, "finished_at": j.FinishedAt,
	}).Error
}

func (r *SyncJobRepo) List(ctx context.Context, typ, state string, offset, limit int) ([]*model.SyncJob, int64, error) {
	q := r.s.DB.WithContext(ctx).Model(&model.SyncJob{})
	if typ != "" {
		q = q.Where("type = ?", typ)
	}
	if state != "" {
		q = q.Where("state = ?", state)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*model.SyncJob
	if limit > 0 {
		q = q.Limit(limit)
	}
	if err := q.Order("id DESC").Offset(offset).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// SettingRepo 实现 model.SettingRepo。
type SettingRepo struct{ s *Store }

func (r *SettingRepo) Get(ctx context.Context, key string) (string, error) {
	var st model.Setting
	err := r.s.DB.WithContext(ctx).Where("key = ?", key).First(&st).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return st.Value, nil
}

func (r *SettingRepo) Set(ctx context.Context, key, value string, now int64) error {
	return r.s.DB.WithContext(ctx).Save(&model.Setting{Key: key, Value: value, UpdatedAt: now}).Error
}

func (r *SettingRepo) List(ctx context.Context) (map[string]string, error) {
	var list []model.Setting
	if err := r.s.DB.WithContext(ctx).Find(&list).Error; err != nil {
		return nil, err
	}
	out := make(map[string]string, len(list))
	for _, x := range list {
		out[x.Key] = x.Value
	}
	return out, nil
}

// AuditRepo 实现 model.AuditRepo。
type AuditRepo struct{ s *Store }

func (r *AuditRepo) Insert(ctx context.Context, a *model.AuditLog) error {
	return r.s.DB.WithContext(ctx).Create(a).Error
}

func (r *AuditRepo) List(ctx context.Context, f model.AuditFilter) ([]*model.AuditLog, int64, error) {
	q := r.s.DB.WithContext(ctx).Model(&model.AuditLog{})
	if f.ActorId > 0 {
		q = q.Where("actor_id = ?", f.ActorId)
	}
	if f.Action != "" {
		q = q.Where("action = ?", f.Action)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*model.AuditLog
	if f.Limit > 0 {
		q = q.Limit(f.Limit)
	}
	if err := q.Order("id DESC").Offset(f.Offset).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

var _ = fmt.Sprintf
