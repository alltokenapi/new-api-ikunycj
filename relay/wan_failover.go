package relay

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	pluginruntime "github.com/QuantumNous/new-api/pkg/jsplugin"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/requestplugin"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func IsWanSubmission(c *gin.Context, name string) bool {
	if c.Request == nil || c.Request.Method != http.MethodPost || !constant.IsVideoTaskSubmissionPath(c.Request.URL.Path) {
		return false
	}
	switch name {
	case "wan3.0", "wan3.0-video", "wan3.0-video-prime", "wan3.0-video-nsfw", "wan3.0-video-prime-nsfw":
		return true
	}
	return false
}

// The normal selector owns the first attempt. Keep a finite list of the
// other eligible IDs, including peers of the same priority, in this group.
func WanFallbackPlan(c *gin.Context, info *relaycommon.RelayInfo, first int) *model.WanRetry {
	constraints := service.GetChannelConstraints(c)
	if len(constraints.Pins) > 0 || info.LockedChannel != nil || info.OriginTaskID != "" || len(info.OriginTasks) > 0 ||
		service.ShouldSkipRetryAfterChannelAffinityFailure(c) || info.UsingGroup == "" || first == 0 {
		return nil
	}
	plan := &model.WanRetry{Tried: []int{first}, UserGroup: info.UserGroup, Path: c.Request.URL.Path}
	var abilities []model.Ability
	err := model.DB.WithContext(c.Request.Context()).Where(map[string]any{"group": info.UsingGroup, "model": info.OriginModelName, "enabled": true}).
		Order("priority DESC, weight DESC, channel_id ASC").Find(&abilities).Error
	if err != nil {
		return nil
	}
	for _, a := range abilities {
		if a.Group != info.UsingGroup || a.Model != info.OriginModelName || a.ChannelId == first {
			continue
		}
		ch, err := model.CacheGetChannel(a.ChannelId)
		if err != nil || ch == nil || ch.Status != common.ChannelStatusEnabled || !constant.ChannelSupportsTaskPath(ch.Type, plan.Path) {
			continue
		}
		if ok, _ := model.ChannelSatisfiesFilters(ch, info.OriginModelName, constraints.Filters); ok {
			plan.Remaining = append(plan.Remaining, a.ChannelId)
		}
	}
	if len(plan.Remaining) == 0 {
		return nil
	}
	return plan
}

// Reload membership and channel status immediately before each new attempt.
func NextWanChannel(c *gin.Context, plan *model.WanRetry, group, name string) *model.Channel {
	for plan != nil && len(plan.Remaining) > 0 {
		id := plan.Remaining[0]
		plan.Remaining = plan.Remaining[1:]
		if slices.Contains(plan.Tried, id) {
			continue
		}
		var ability model.Ability
		db := model.DB.WithContext(c.Request.Context())
		if err := db.Where(map[string]any{"group": group, "model": name, "enabled": true, "channel_id": id}).Take(&ability).Error; err != nil || ability.Group != group || ability.Model != name {
			continue
		}
		ch, err := model.GetChannelById(id, true)
		if err != nil || ch == nil || ch.Status != common.ChannelStatusEnabled || !constant.ChannelSupportsTaskPath(ch.Type, plan.Path) {
			continue
		}
		if ok, _ := model.ChannelSatisfiesFilters(ch, name, service.GetChannelConstraints(c).Filters); !ok {
			continue
		}
		// The legacy generations endpoint caches the adaptor selected for the
		// previous channel. Shared protocol endpoints instead rebind candidates
		// in SetupContextForSelectedChannel and must keep their route pins.
		legacy := c.GetString("expected_task_plugin_key") == ""
		if legacy {
			c.Set("platform", "")
			c.Set("task_plugin_key", "")
		}
		if apiErr := middleware.SetupContextForSelectedChannel(c, ch, name); apiErr != nil {
			continue
		}
		if previous, ok := common.GetContextKeyType[pluginruntime.PinnedPlugin](c, pluginruntime.ContextKeyPinnedPlugin); legacy && ok {
			plugin, found := ResolveTaskPluginForPlatform(previous.Generation, GetTaskPlatform(c))
			if !found {
				continue
			}
			c.Set(pluginruntime.ContextKeyPinnedPlugin, pluginruntime.PinnedPlugin{Generation: previous.Generation, Plugin: plugin})
		}
		plan.Tried = append(plan.Tried, id)
		return ch
	}
	return nil
}

func CanRetryWan(err *dto.TaskError) bool {
	return err != nil && err.WanRejected && !err.NoRetry && !err.LocalError && !requestplugin.Stopped(err)
}

// Store only the validated submission body. An installed request plugin
// may require the live request, so a background switch fails closed there.
func RetainWanRetry(c *gin.Context, task *model.Task, plan *model.WanRetry) {
	if plan == nil || len(plan.Remaining) == 0 || task.PrivateData.BillingContext == nil ||
		task.PrivateData.BillingContext.VideoSecondUSD <= 0 || task.Quota <= 0 ||
		c.ContentType() != "application/json" || requestplugin.NewPlan() != nil {
		return
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil || storage.Size() > 1<<20 {
		return
	}
	body, err := storage.Bytes()
	if err != nil || !common.Valid(body) {
		return
	}
	plan.Request, err = service.SealWanRequest(task.TaskID, body)
	if err == nil {
		task.PrivateData.WanRetry = plan
	}
}

func RetryWanTask(ctx context.Context, t *model.Task) (*model.Task, error) {
	plan := t.PrivateData.WanRetry
	if plan == nil || requestplugin.NewPlan() != nil {
		return nil, errors.New("no replayable Wan request")
	}
	body, err := service.OpenWanRequest(t.TaskID, plan.Request)
	if err != nil {
		return nil, err
	}
	name := t.Properties.OriginModelName
	for len(plan.Remaining) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, plan.Path, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.RequestURI = plan.Path
		req.Header.Set("Content-Type", "application/json")
		c := &gin.Context{Request: req}
		if !IsWanSubmission(c, name) {
			return nil, errors.New("invalid Wan retry path")
		}
		c.Set("id", t.UserId)
		c.Set("token_id", t.PrivateData.TokenId)
		c.Set("group", plan.UserGroup)
		c.Set("using_group", t.Group)
		if ex := t.PrivateData.Execution; ex != nil {
			c.Set(common.RequestIdKey, ex.RequestID)
		}
		ch := NextWanChannel(c, plan, t.Group, name)
		if ch == nil {
			break
		}
		info := &relaycommon.RelayInfo{UserId: t.UserId, TokenId: t.PrivateData.TokenId, UserGroup: plan.UserGroup,
			UsingGroup: t.Group, TokenGroup: t.Group, OriginModelName: name, StartTime: time.Now(),
			TaskRelayInfo: &relaycommon.TaskRelayInfo{PublicTaskID: t.TaskID, Action: t.Action}}
		res, failure := submitTask(c, info, t)
		common.CleanupBodyStorage(c)
		if failure != nil {
			if CanRetryWan(failure) {
				continue
			}
			return nil, errors.New("Wan fallback submission failed or acceptance unknown")
		}
		if res == nil || res.UpstreamTaskID == "" || res.Immediate != nil {
			return nil, errors.New("unexpected Wan fallback response")
		}
		if pluginKey := c.GetString("task_plugin_key"); pluginKey != "" {
			res.Platform = constant.TaskPlatform(pluginKey)
		}
		replacement := model.InitTask(res.Platform, info)
		next := *t
		next.ChannelId, next.Platform, next.Properties = ch.Id, res.Platform, replacement.Properties
		next.Status, next.Progress, next.StartTime, next.FinishTime, next.FailReason = model.TaskStatusNotStart, "0%", 0, 0, ""
		next.Data = res.TaskData
		next.PrivateData.Key = replacement.PrivateData.Key
		next.PrivateData.CredentialAccount = replacement.PrivateData.CredentialAccount
		next.PrivateData.UpstreamTaskID = res.UpstreamTaskID
		next.PrivateData.ResultURL = ""
		next.PrivateData.PollFailures = 0
		next.PrivateData.Execution = service.TaskExecutionSnapshotFromContext(c)
		next.PrivateData.PluginState = res.PluginState
		rates := *t.PrivateData.BillingContext
		rates.VideoRates = info.VideoRates
		next.PrivateData.BillingContext = &rates
		if len(plan.Remaining) == 0 {
			plan.Request = nil
		}
		return &next, nil
	}
	return nil, errors.New("no remaining Wan channel")
}
