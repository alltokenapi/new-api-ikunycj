package sqlite

import "api-supply-hub/backend/internal/model"

// Repos 汇总所有 DAO 实现，便于装配。
type Repos struct {
	Users    *UserRepo
	Sessions *SessionRepo
	MainSite *MainSiteRepo
	Channels *ChannelRepo
	Tests    *ChannelTestRepo
	PushJobs *PushJobRepo
	Usage    *UsageRepo
	SyncJobs *SyncJobRepo
	Settings *SettingRepo
	Audits   *AuditRepo
}

func NewRepos(s *Store) *Repos {
	return &Repos{
		Users:    &UserRepo{s: s},
		Sessions: &SessionRepo{s: s},
		MainSite: &MainSiteRepo{s: s},
		Channels: &ChannelRepo{s: s},
		Tests:    &ChannelTestRepo{s: s},
		PushJobs: &PushJobRepo{s: s},
		Usage:    &UsageRepo{s: s},
		SyncJobs: &SyncJobRepo{s: s},
		Settings: &SettingRepo{s: s},
		Audits:   &AuditRepo{s: s},
	}
}

// 编译期接口断言。
var (
	_ model.UserRepo        = (*UserRepo)(nil)
	_ model.SessionRepo     = (*SessionRepo)(nil)
	_ model.MainSiteRepo    = (*MainSiteRepo)(nil)
	_ model.ChannelRepo     = (*ChannelRepo)(nil)
	_ model.ChannelTestRepo = (*ChannelTestRepo)(nil)
	_ model.PushJobRepo     = (*PushJobRepo)(nil)
	_ model.UsageRepo       = (*UsageRepo)(nil)
	_ model.SyncJobRepo     = (*SyncJobRepo)(nil)
	_ model.SettingRepo     = (*SettingRepo)(nil)
	_ model.AuditRepo       = (*AuditRepo)(nil)
)
