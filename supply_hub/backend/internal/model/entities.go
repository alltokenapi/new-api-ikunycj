package model

// 角色
const (
	RoleSuperAdmin = "super_admin"
	RoleSupplierL1 = "supplier_l1"
	RoleSupplierL2 = "supplier_l2"
)

// 账号状态
const (
	StatusEnabled  = 1
	StatusDisabled = 2
)

// 渠道状态机
const (
	ChannelDraft      = "draft"
	ChannelTesting    = "testing"
	ChannelTested     = "tested"
	ChannelFailedTest = "failed_test"
	ChannelPushing    = "pushing"
	ChannelPushFailed = "push_failed"
	ChannelActive     = "active"
	ChannelDisabled   = "disabled"
)

// 推送动作
const (
	PushActionCreate = "create"
	PushActionUpdate = "update"
	PushActionStatus = "status"
	PushActionDelete = "delete"
)

// 推送任务状态
const (
	PushStatePending   = "pending"
	PushStateRunning   = "running"
	PushStateSucceeded = "succeeded"
	PushStateFailed    = "failed"
)

// 抄表异常
const (
	IssueRegress    = "regress"
	IssueUnitChange = "unit_change"
	IssueAbsent     = "absent"

	IssueStateOpen     = "open"
	IssueStateResolved = "resolved"
)

// 任务记录类型
const (
	SyncTypeUsagePull     = "usage_pull"
	SyncTypePushRetry     = "push_retry"
	SyncTypeMainSiteCheck = "main_site_check"
	SyncTypeManualPush    = "manual_push"
)

type User struct {
	Id           int64  `json:"id" gorm:"primaryKey"`
	Username     string `json:"username" gorm:"size:64;uniqueIndex"`
	PasswordHash string `json:"-" gorm:"size:255"`
	DisplayName  string `json:"display_name" gorm:"size:128"`
	Role         string `json:"role" gorm:"size:24;index"`
	ParentId     int64  `json:"parent_id" gorm:"index;default:0"`
	RootL1Id     int64  `json:"root_l1_id" gorm:"index;default:0"`
	Status       int    `json:"status" gorm:"default:1"`
	Remark       string `json:"remark" gorm:"size:255"`
	CreatedBy    int64  `json:"created_by" gorm:"default:0"`
	CreatedAt    int64  `json:"created_at"`
	UpdatedAt    int64  `json:"updated_at"`
}

type Session struct {
	Id        int64  `json:"id" gorm:"primaryKey"`
	UserId    int64  `json:"user_id" gorm:"index"`
	TokenHash string `json:"-" gorm:"size:64;uniqueIndex"`
	Ip        string `json:"ip" gorm:"size:64"`
	UserAgent string `json:"user_agent" gorm:"size:255"`
	ExpiresAt int64  `json:"expires_at" gorm:"index"`
	CreatedAt int64  `json:"created_at"`
}

// MainSite 主站连接配置（单行，id=1）。
type MainSite struct {
	Id             int64  `json:"id" gorm:"primaryKey"`
	Endpoint       string `json:"endpoint" gorm:"size:255"`
	AdminTokenEnc  string `json:"-" gorm:"type:text"`
	AdminTokenHint string `json:"admin_token_hint" gorm:"size:16"`
	AdminUserId    int64  `json:"admin_user_id" gorm:"default:0"`
	QuotaPerUnit   int64  `json:"quota_per_unit" gorm:"default:0"`
	LastCheckedAt  int64  `json:"last_checked_at" gorm:"default:0"`
	LastCheckOk    int    `json:"last_check_ok" gorm:"default:0"`
	LastCheckError string `json:"last_check_error" gorm:"type:text"`
	UpdatedAt      int64  `json:"updated_at"`
}

type Channel struct {
	Id                 int64  `json:"id" gorm:"primaryKey"`
	OwnerId            int64  `json:"owner_id" gorm:"index:idx_channel_owner_name,priority:1;uniqueIndex:idx_channel_owner_name,priority:1"`
	RootL1Id           int64  `json:"root_l1_id" gorm:"index;default:0"`
	Name               string `json:"name" gorm:"size:128;index:idx_channel_owner_name,priority:2;uniqueIndex:idx_channel_owner_name,priority:2"`
	Type               int    `json:"type" gorm:"default:1"`
	BaseUrl            string `json:"base_url" gorm:"size:255"`
	KeyEnc             string `json:"-" gorm:"type:text"`
	KeyHint            string `json:"key_hint" gorm:"size:16"`
	KeyVersion         int    `json:"key_version" gorm:"default:0"`
	OpenAIOrganization string `json:"openai_organization" gorm:"size:128"`
	Models             string `json:"models" gorm:"type:text"`
	GroupName          string `json:"group" gorm:"size:128;default:default"`
	Priority           int64  `json:"priority" gorm:"default:0"`
	Weight             int64  `json:"weight" gorm:"default:0"`
	ModelMapping       string `json:"model_mapping" gorm:"type:text"`
	StatusCodeMapping  string `json:"status_code_mapping" gorm:"type:text"`
	ParamOverride      string `json:"param_override" gorm:"type:text"`
	HeaderOverride     string `json:"header_override" gorm:"type:text"`
	// Setting 对应 new-api 渠道 setting（force_format / thinking_to_content / proxy 等，JSON 对象）。
	Setting string `json:"setting" gorm:"type:text"`
	// Settings 对应 new-api 渠道 settings（按类型的额外设置：vertex_key_type / aws_key_type / advanced_custom 等，JSON 对象）。
	Settings string `json:"settings" gorm:"type:text"`
	// Other 对应 new-api 渠道 other（Azure API 版本、Xunfei 版本、Vertex 部署地区 JSON 等）。
	Other            string `json:"other" gorm:"type:text"`
	Tag              string `json:"tag" gorm:"size:128"`
	AutoBan          int    `json:"auto_ban" gorm:"default:1"`
	AddMode          string `json:"add_mode" gorm:"size:24;default:single"`
	IsMultiKey       int    `json:"is_multi_key" gorm:"default:0"`
	MultiKeyStrategy string `json:"multi_key_strategy" gorm:"size:16"`
	MultiKeySize     int    `json:"multi_key_size" gorm:"default:0"`
	BatchKeyPrefix   int    `json:"batch_key_prefix" gorm:"default:0"`
	TestModel        string `json:"test_model" gorm:"size:128"`
	EndpointType     string `json:"endpoint_type" gorm:"size:32"`
	Remark           string `json:"remark" gorm:"size:255"`
	Status           string `json:"status" gorm:"size:24;index;default:draft"`
	TestSupported    int    `json:"test_supported" gorm:"default:1"`
	LastTestOk       int    `json:"last_test_ok" gorm:"default:0"`
	LastTestError    string `json:"last_test_error" gorm:"type:text"`
	LastTestAt       int64  `json:"last_test_at" gorm:"default:0"`
	ResponseTimeMs   int    `json:"response_time_ms" gorm:"default:0"`
	RemoteChannelId  int64  `json:"remote_channel_id" gorm:"default:0;index"`
	RemoteKeyVersion int    `json:"remote_key_version" gorm:"default:0"`
	RemoteSyncedAt   int64  `json:"remote_synced_at" gorm:"default:0"`
	RemoteSyncError  string `json:"remote_sync_error" gorm:"type:text"`
	CreatedBy        int64  `json:"created_by" gorm:"default:0"`
	CreatedAt        int64  `json:"created_at"`
	UpdatedAt        int64  `json:"updated_at"`
}

type ChannelTest struct {
	Id             int64  `json:"id" gorm:"primaryKey"`
	ChannelId      int64  `json:"channel_id" gorm:"index"`
	Ok             int    `json:"ok" gorm:"default:0"`
	Model          string `json:"model" gorm:"size:128"`
	RequestPath    string `json:"request_path" gorm:"size:128"`
	HttpStatus     int    `json:"http_status" gorm:"default:0"`
	ResponseTimeMs int    `json:"response_time_ms" gorm:"default:0"`
	Error          string `json:"error" gorm:"type:text"`
	CreatedAt      int64  `json:"created_at"`
}

type PushJob struct {
	Id          int64  `json:"id" gorm:"primaryKey"`
	ChannelId   int64  `json:"channel_id" gorm:"index"`
	Action      string `json:"action" gorm:"size:16"`
	Payload     string `json:"payload" gorm:"type:text"`
	State       string `json:"state" gorm:"size:16;index;default:pending"`
	Attempts    int    `json:"attempts" gorm:"default:0"`
	StartedAt   int64  `json:"started_at" gorm:"default:0"`
	NextRetryAt int64  `json:"next_retry_at" gorm:"index;default:0"`
	LastError   string `json:"last_error" gorm:"type:text"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
	FinishedAt  int64  `json:"finished_at" gorm:"default:0"`
}

type UsageChannelState struct {
	ChannelId      int64  `json:"channel_id" gorm:"primaryKey"`
	LastUsedQuota  int64  `json:"last_used_quota" gorm:"default:0"`
	LastObservedAt int64  `json:"last_observed_at" gorm:"default:0"`
	BaselineSet    int    `json:"baseline_set" gorm:"default:0"`
	LastPerUnit    int64  `json:"last_per_unit" gorm:"default:0"`
	IssueKind      string `json:"issue_kind" gorm:"size:24"`
	UpdatedAt      int64  `json:"updated_at"`
}

type UsageSnapshot struct {
	Id         int64 `json:"id" gorm:"primaryKey"`
	ChannelId  int64 `json:"channel_id" gorm:"index"`
	UsedQuota  int64 `json:"used_quota"`
	ObservedAt int64 `json:"observed_at"`
}

type UsageDelta struct {
	Id          int64 `json:"id" gorm:"primaryKey"`
	ChannelId   int64 `json:"channel_id" gorm:"index;uniqueIndex:uk_delta_channel_to_end,priority:1"`
	OwnerId     int64 `json:"owner_id" gorm:"index"`
	RootL1Id    int64 `json:"root_l1_id" gorm:"index"`
	FromUnits   int64 `json:"from_units"`
	ToUnits     int64 `json:"to_units" gorm:"uniqueIndex:uk_delta_channel_to_end,priority:2"`
	DeltaUnits  int64 `json:"delta_units"`
	DeltaMicro  int64 `json:"delta_micro"`
	PerUnit     int64 `json:"per_unit"`
	PeriodStart int64 `json:"period_start"`
	PeriodEnd   int64 `json:"period_end" gorm:"uniqueIndex:uk_delta_channel_to_end,priority:3"`
	CreatedAt   int64 `json:"created_at"`
}

type UsageDaily struct {
	Id         int64  `json:"id" gorm:"primaryKey"`
	Day        string `json:"day" gorm:"size:10;index;uniqueIndex:uk_daily_day_channel,priority:1"`
	ChannelId  int64  `json:"channel_id" gorm:"uniqueIndex:uk_daily_day_channel,priority:2"`
	OwnerId    int64  `json:"owner_id" gorm:"index"`
	RootL1Id   int64  `json:"root_l1_id" gorm:"index"`
	DeltaUnits int64  `json:"delta_units" gorm:"default:0"`
	DeltaMicro int64  `json:"delta_micro" gorm:"default:0"`
	Readings   int64  `json:"readings" gorm:"default:0"`
	UpdatedAt  int64  `json:"updated_at"`
}

type UsageIssue struct {
	Id         int64  `json:"id" gorm:"primaryKey"`
	ChannelId  int64  `json:"channel_id" gorm:"index"`
	Kind       string `json:"kind" gorm:"size:24"`
	State      string `json:"state" gorm:"size:16;index;default:open"`
	Detail     string `json:"detail" gorm:"type:text"`
	PrevUnits  int64  `json:"prev_units" gorm:"default:0"`
	CurUnits   int64  `json:"cur_units" gorm:"default:0"`
	CreatedAt  int64  `json:"created_at"`
	ResolvedAt int64  `json:"resolved_at" gorm:"default:0"`
	ResolvedBy int64  `json:"resolved_by" gorm:"default:0"`
}

type SyncJob struct {
	Id         int64  `json:"id" gorm:"primaryKey"`
	Type       string `json:"type" gorm:"size:24;index"`
	Trigger    string `json:"trigger" gorm:"size:16;default:schedule"`
	State      string `json:"state" gorm:"size:16;index"`
	Summary    string `json:"summary" gorm:"type:text"`
	Error      string `json:"error" gorm:"type:text"`
	StartedAt  int64  `json:"started_at" gorm:"default:0"`
	FinishedAt int64  `json:"finished_at" gorm:"default:0"`
	CreatedAt  int64  `json:"created_at" gorm:"index"`
}

type Setting struct {
	Key       string `json:"key" gorm:"primaryKey;size:64"`
	Value     string `json:"value" gorm:"type:text"`
	UpdatedAt int64  `json:"updated_at"`
}

type AuditLog struct {
	Id         int64  `json:"id" gorm:"primaryKey"`
	ActorId    int64  `json:"actor_id" gorm:"index"`
	Action     string `json:"action" gorm:"size:48;index"`
	TargetType string `json:"target_type" gorm:"size:32"`
	TargetId   int64  `json:"target_id" gorm:"default:0"`
	Detail     string `json:"detail" gorm:"type:text"`
	Ip         string `json:"ip" gorm:"size:64"`
	CreatedAt  int64  `json:"created_at" gorm:"index"`
}
