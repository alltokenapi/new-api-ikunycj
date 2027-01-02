package model

import "context"

// ---- 过滤条件 ----

type UserFilter struct {
	Role     string
	ParentId int64
	RootL1Id int64
	Status   int
	Keyword  string
	Offset   int
	Limit    int
}

type ChannelFilter struct {
	OwnerIds []int64 // 允许可见的归属 id；空表示不过滤（超管）
	Role     string
	RootL1Id int64 // >0 时按所属一级过滤（含下属）
	Status   string
	Keyword  string
	Offset   int
	Limit    int
}

type SummaryFilter struct {
	From      string // UTC YYYY-MM-DD，含
	To        string // UTC YYYY-MM-DD，含
	GroupBy   string // day / channel / supplier / owner
	OwnerId   int64  // >0：仅该归属（self）
	RootL1Id  int64  // >0：该一级及其下属（tree）
	ChannelId int64
}

type DeltaFilter struct {
	ChannelId int64
	OwnerIds  []int64
	RootL1Id  int64
	FromUnix  int64
	ToUnix    int64
	Offset    int
	Limit     int
}

type AuditFilter struct {
	ActorId int64
	Action  string
	Offset  int
	Limit   int
}

// ---- DAO 接口 ----

type UserRepo interface {
	Create(ctx context.Context, u *User) error
	GetByID(ctx context.Context, id int64) (*User, error)
	GetByUsername(ctx context.Context, username string) (*User, error)
	List(ctx context.Context, f UserFilter) ([]*User, int64, error)
	Update(ctx context.Context, u *User) error
	SetPassword(ctx context.Context, id int64, hash string, updatedAt int64) error
	SetStatus(ctx context.Context, id int64, status int, updatedAt int64) error
	CountByUsername(ctx context.Context, username string) (int64, error)
}

type SessionRepo interface {
	Create(ctx context.Context, s *Session) error
	GetByTokenHash(ctx context.Context, hash string) (*Session, error)
	Delete(ctx context.Context, id int64) error
	DeleteByUserId(ctx context.Context, userId int64) error
	DeleteExpired(ctx context.Context, now int64) error
}

type MainSiteRepo interface {
	Get(ctx context.Context) (*MainSite, error)
	Save(ctx context.Context, m *MainSite) error
}

type ChannelRepo interface {
	Create(ctx context.Context, c *Channel) error
	Update(ctx context.Context, c *Channel) error
	GetByID(ctx context.Context, id int64) (*Channel, error)
	GetByOwnerAndName(ctx context.Context, ownerId int64, name string) (*Channel, error)
	List(ctx context.Context, f ChannelFilter) ([]*Channel, int64, error)
	ListActive(ctx context.Context) ([]*Channel, error)
	Delete(ctx context.Context, id int64) error
	CountByStatus(ctx context.Context, ownerIds []int64, status string) (int64, error)
}

type ChannelTestRepo interface {
	Insert(ctx context.Context, t *ChannelTest) error
	ListByChannel(ctx context.Context, channelId int64, limit int) ([]*ChannelTest, error)
}

type PushJobRepo interface {
	Create(ctx context.Context, j *PushJob) error
	Update(ctx context.Context, j *PushJob) error
	GetByID(ctx context.Context, id int64) (*PushJob, error)
	ClaimDue(ctx context.Context, now int64, limit int) ([]*PushJob, error)
	ListByChannel(ctx context.Context, channelId int64, limit int) ([]*PushJob, error)
	ListByChannels(ctx context.Context, channelIds []int64, limit int) ([]*PushJob, error)
	CancelPending(ctx context.Context, channelId int64, now int64) error
}

type UsageRepo interface {
	GetState(ctx context.Context, channelId int64) (*UsageChannelState, error)
	SaveState(ctx context.Context, s *UsageChannelState) error
	InsertSnapshot(ctx context.Context, s *UsageSnapshot) error
	InsertDelta(ctx context.Context, d *UsageDelta) (bool, error)
	UpsertDaily(ctx context.Context, day string, channelId, ownerId, rootL1Id, deltaUnits, deltaMicro int64, now int64) error
	Summarize(ctx context.Context, f SummaryFilter) ([]*SummaryRow, error)
	ListDeltas(ctx context.Context, f DeltaFilter) ([]*UsageDelta, int64, error)
	InsertIssue(ctx context.Context, i *UsageIssue) error
	ListIssues(ctx context.Context, channelIds []int64, state string, offset, limit int) ([]*UsageIssue, int64, error)
	GetIssue(ctx context.Context, id int64) (*UsageIssue, error)
	ResolveIssue(ctx context.Context, id int64, by int64, now int64) error
}

// SummaryRow 汇总结果行（已按 groupBy 聚合）。
type SummaryRow struct {
	Key        string `json:"key"`
	Label      string `json:"label,omitempty"`
	DeltaUnits int64  `json:"delta_units"`
	DeltaMicro int64  `json:"delta_micro"`
	Readings   int64  `json:"readings"`
}

type SyncJobRepo interface {
	Create(ctx context.Context, j *SyncJob) error
	Update(ctx context.Context, j *SyncJob) error
	List(ctx context.Context, typ, state string, offset, limit int) ([]*SyncJob, int64, error)
}

type SettingRepo interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string, now int64) error
	List(ctx context.Context) (map[string]string, error)
}

type AuditRepo interface {
	Insert(ctx context.Context, a *AuditLog) error
	List(ctx context.Context, f AuditFilter) ([]*AuditLog, int64, error)
}
