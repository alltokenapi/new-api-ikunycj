package service

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/require"
)

func TestWanRejectionPolicy(t *testing.T) {
	for _, tc := range []struct {
		status         int
		body           string
		terminal, want bool
	}{
		{401, `{"code":"InvalidApiKey"}`, false, true},
		{403, `{"error":{"code":"insufficient_balance"}}`, false, true},
		{402, "", false, true},
		{404, `{"message":"Model not exist"}`, false, true},
		{400, `{"error":{"type":"invalid_request_error","code":"model_not_found"}}`, false, true},
		{429, `{"model":"wan3.0-video-nsfw","message":"rate limit"}`, false, true},
		{429, `{"code":"ContentPolicyViolation"}`, false, false},
		{429, `{"code":"rate_limit","message":"内容审核未通过"}`, false, false},
		{429, `{"task_info":{"id":"queued"}}`, false, false},
		{429, `{"accepted":true}`, false, false},
		{403, `{"error":{"code":"DataInspectionFailed"}}`, false, false},
		{400, `{"code":"InvalidParameter"}`, false, false},
		{503, `{"code":"ServiceUnavailable","accepted":false}`, false, true},
		{503, `{"code":"ServiceUnavailable"}`, false, false},
		{502, `{"message":"Bad Gateway"}`, false, false},
		{503, `{"message":"rate limit","task_id":"accepted"}`, false, false},
		{408, "", false, false}, {504, "", false, false},
		{200, `{"status":"FAILED","error":{"code":"worker_failed"}}`, true, true},
		{200, `{"status":"FAILED","model":"wan3.0-video-nsfw","output":{"code":"InternalError"}}`, true, true},
		{200, `{"status":"failed","error":{"code":"worker_failed","message":"inappropriate content"}}`, true, false},
		{200, `{"status":"failed","prompt":"server_error"}`, true, false},
		{200, `{"status":"failed","error":{"message":"unknown error"}}`, true, false},
		{200, `{"status":"failed","output":{"code":"ModelUnavailable","message":"RiskControl"}}`, true, false},
		{429, `{"code":"rate_limit"}`, true, false},
		{200, `{"code":"worker_failed"}`, false, false},
	} {
		require.Equal(t, tc.want, WanFailureRetryable(tc.status, []byte(tc.body), "", tc.terminal), "%d %s", tc.status, tc.body)
	}
}

func TestWanRequestSealedToOneTask(t *testing.T) {
	b := []byte(`{"prompt":"a lake by the mountains"}`)
	sealed, err := SealWanRequest("task_a", b)
	require.NoError(t, err)
	require.False(t, bytes.Contains(sealed, b))
	got, err := OpenWanRequest("task_a", sealed)
	require.NoError(t, err)
	require.Equal(t, b, got)
	_, err = OpenWanRequest("task_b", sealed)
	require.Error(t, err)
}

func TestWanPollingSwitchCASAndRefund(t *testing.T) {
	previous := RetryWanTask
	t.Cleanup(func() { RetryWanTask = previous })
	for _, tc := range []string{"success", "exhausted", "policy"} {
		t.Run(tc, func(t *testing.T) {
			truncate(t)
			seedUser(t, 510, 10000)
			seedToken(t, 510, 510, "sk-wan", 7000)
			task := makeTask(510, 3, 4000, 510, BillingSourceWallet, 0)
			task.Status = model.TaskStatusNotStart
			task.PrivateData.UpstreamTaskID = "up1"
			task.PrivateData.WanRetry = &model.WanRetry{Tried: []int{3}, Remaining: []int{6}, Request: []byte("sealed")}
			task.PrivateData.BillingContext.VideoSecondUSD = 0.05
			task.Properties.OriginModelName = "wan3.0"
			require.NoError(t, model.DB.Create(task).Error)
			load := func() *model.Task {
				var saved model.Task
				require.NoError(t, model.DB.First(&saved, task.ID).Error)
				return &saved
			}
			calls := 0
			RetryWanTask = func(ctx context.Context, current *model.Task) (*model.Task, error) {
				calls++
				require.EqualValues(t, model.TaskStatusSwitching, load().Status)
				if tc == "exhausted" {
					return nil, errors.New("exhausted")
				}
				next := *current
				next.ChannelId = 6
				next.Status = model.TaskStatusNotStart
				next.PrivateData.UpstreamTaskID = "up2"
				return &next, nil
			}
			reason := "worker_failed"
			if tc == "policy" {
				reason = "content_policy_violation"
			}
			failed := &scriptedPollingAdaptor{parse: &relaycommon.TaskInfo{TaskID: "up1", Status: model.TaskStatusFailure, Reason: reason}}
			stale := load()
			for _, snapshot := range []*model.Task{load(), stale} {
				require.NoError(t, updateVideoSingleTask(t.Context(), failed, &model.Channel{Id: 3}, "up1", map[string]*model.Task{"up1": snapshot}))
			}
			saved := load()
			require.Equal(t, task.TaskID, saved.TaskID)
			if tc == "policy" {
				require.Zero(t, calls)
			} else {
				require.Equal(t, 1, calls)
			}
			if tc == "success" {
				require.Equal(t, 6, saved.ChannelId)
				require.Equal(t, 4000, saved.Quota)
				require.Equal(t, "up2", saved.GetUpstreamTaskID())
				completed := &scriptedPollingAdaptor{parse: &relaycommon.TaskInfo{TaskID: "up2", Status: model.TaskStatusSuccess, Url: "https://example.org/video.mp4"}}
				require.NoError(t, updateVideoSingleTask(t.Context(), completed, &model.Channel{Id: 6}, "up2", map[string]*model.Task{"up2": saved}))
				require.EqualValues(t, model.TaskStatusSuccess, load().Status)
				require.Equal(t, 10000, getUserQuota(t, 510))
				require.Equal(t, 7000, getTokenRemainQuota(t, 510))
			} else {
				require.EqualValues(t, model.TaskStatusFailure, saved.Status)
				require.Zero(t, saved.Quota)
				require.Equal(t, 14000, getUserQuota(t, 510))
				require.Equal(t, 11000, getTokenRemainQuota(t, 510))
			}
			require.Empty(t, load().PrivateData.WanRetry.Request)
		})
	}
}

func TestWanInterruptedSwitchNeverResubmits(t *testing.T) {
	prevLimit := constant.TaskQueryLimit
	constant.TaskQueryLimit = 100
	t.Cleanup(func() { constant.TaskQueryLimit = prevLimit })
	truncate(t)
	previous := GetTaskAdaptorFunc
	t.Cleanup(func() { GetTaskAdaptorFunc = previous })
	GetTaskAdaptorFunc = func(constant.TaskPlatform) TaskPollingAdaptor { return &scriptedPollingAdaptor{} }
	seedUser(t, 510, 10000)
	seedToken(t, 510, 510, "sk-wan", 7000)
	task := makeTask(510, 3, 4000, 510, BillingSourceWallet, 0)
	task.Status = model.TaskStatusSwitching
	task.SubmitTime = time.Now().Unix()
	task.PrivateData.WanRetry = &model.WanRetry{Remaining: []int{6}, Request: []byte("sealed")}
	task.PrivateData.BillingContext.VideoSecondUSD = 0.05
	require.NoError(t, model.DB.Create(task).Error)
	RunTaskPollingOnce(t.Context(), nil)
	require.Equal(t, 10000, getUserQuota(t, 510))
	require.NoError(t, model.DB.Model(task).UpdateColumn("updated_at", time.Now().Add(-4*time.Minute).Unix()).Error)
	RunTaskPollingOnce(t.Context(), nil)
	RunTaskPollingOnce(t.Context(), nil)
	require.Equal(t, 14000, getUserQuota(t, 510))
	require.Equal(t, 11000, getTokenRemainQuota(t, 510))
}
