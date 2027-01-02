package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"api-supply-hub/backend/internal/channel"
	"api-supply-hub/backend/internal/model"
	"api-supply-hub/backend/internal/usage"
)

// Scheduler 后台任务：推送任务执行与重试、用量拉取。
type Scheduler struct {
	Channel  *channel.Service
	Usage    *usage.Service
	Jobs     model.PushJobRepo
	Channels model.ChannelRepo
	Settings model.SettingRepo

	PullInterval time.Duration
	RetryMax     int
	RetryBaseSec int
	TickInterval time.Duration
}

// Run 阻塞运行直到 ctx 取消。
func (s *Scheduler) Run(ctx context.Context) {
	if s.TickInterval <= 0 {
		s.TickInterval = 15 * time.Second
	}
	if s.PullInterval <= 0 {
		s.PullInterval = 5 * time.Minute
	}
	retryTicker := time.NewTicker(s.TickInterval)
	defer retryTicker.Stop()
	// 用量拉取间隔可在设置页修改（usage_pull_interval_seconds），每次拉取后重新计算。
	pullTimer := time.NewTimer(s.pullInterval(ctx))
	defer pullTimer.Stop()
	// 启动即先跑一轮推送重试（重启恢复），用量拉取等一个周期再跑。
	s.runPushJobs(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-retryTicker.C:
			s.runPushJobs(ctx)
		case <-pullTimer.C:
			if _, err := s.Usage.PullAll(ctx, "schedule"); err != nil {
				if !errors.Is(err, usage.ErrMainSiteNotConfigured) {
					log.Printf("usage pull failed: %v", err)
				}
			}
			pullTimer.Reset(s.pullInterval(ctx))
		}
	}
}

// pullInterval 优先读取设置表中的 usage_pull_interval_seconds，非法则回退配置值。
func (s *Scheduler) pullInterval(ctx context.Context) time.Duration {
	if s.Settings != nil {
		if v, err := s.Settings.Get(ctx, "usage_pull_interval_seconds"); err == nil && v != "" {
			var n int
			if _, serr := fmt.Sscanf(v, "%d", &n); serr == nil && n >= 30 {
				return time.Duration(n) * time.Second
			}
		}
	}
	return s.PullInterval
}

// runPushJobs 领取到期任务并执行；失败按指数退避重排或标记 failed。
func (s *Scheduler) runPushJobs(ctx context.Context) {
	now := time.Now().Unix()
	jobs, err := s.Jobs.ClaimDue(ctx, now, 20)
	if err != nil {
		log.Printf("claim push jobs failed: %v", err)
		return
	}
	for _, job := range jobs {
		if ctx.Err() != nil {
			return
		}
		s.runOne(ctx, job)
	}
}

func (s *Scheduler) runOne(ctx context.Context, job *model.PushJob) {
	now := time.Now().Unix()
	job.StartedAt = now
	err := s.Channel.ExecuteJob(ctx, job)
	job.UpdatedAt = now
	job.Attempts++
	if err == nil {
		job.State = model.PushStateSucceeded
		job.FinishedAt = now
		job.LastError = ""
		_ = s.Jobs.Update(ctx, job)
		return
	}
	job.LastError = truncate(err.Error(), 512)
	if channel.IsRetryable(err) && job.Attempts < s.RetryMax {
		delay := channel.NextRetryDelay(job.Attempts, s.RetryBaseSec)
		job.State = model.PushStatePending
		job.NextRetryAt = now + int64(delay.Seconds())
	} else {
		job.State = model.PushStateFailed
		job.FinishedAt = now
	}
	_ = s.Jobs.Update(ctx, job)
	// 渠道状态：标记 push_failed（已有 remote id 的保留 active，仅记录错误）。
	if c, cerr := s.Channels.GetByID(ctx, job.ChannelId); cerr == nil && c != nil && c.Status != model.ChannelActive {
		c.Status = model.ChannelPushFailed
		c.RemoteSyncError = job.LastError
		c.UpdatedAt = now
		_ = s.Channels.Update(ctx, c)
	}
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
