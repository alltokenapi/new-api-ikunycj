package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"

	"github.com/tidwall/gjson"
)

var wanCodeNormalizer = strings.NewReplacer("_", "", "-", "", " ", "", ".", "", "：", ":")

// A channel may only be replaced on an explicit rejection, or a definitive
// failed generation. Transport errors and poll HTTP failures never qualify.
func WanFailureRetryable(status int, body []byte, reason string, terminal bool) bool {
	if len(body) > 1<<20 || status == 408 || status == 504 {
		return false
	}
	if !terminal && status < 400 {
		return false
	}
	if terminal && status/100 != 2 {
		return false
	}
	if terminal {
		for _, path := range []string{"status", "output.task_status", "task_info.status"} {
			switch strings.ToLower(gjson.GetBytes(body, path).String()) {
			case "cancelled", "canceled", "expired", "unknown":
				return false
			}
		}
	} else {
		for _, path := range []string{"id", "task_id", "taskId", "task_info.id", "output.task_id", "data.id", "data.task_id", "task.id", "request.task_id", "output.video_url", "video_url"} {
			if gjson.GetBytes(body, path).String() != "" {
				return false
			}
		}
		for _, path := range []string{"accepted", "data.accepted", "output.accepted"} {
			if gjson.GetBytes(body, path).Bool() {
				return false
			}
		}
	}
	// Allow only explicit provider failure fields. Echoed prompts, metadata,
	// and model aliases must never trigger a second generation.
	fields := []string{reason}
	for _, path := range []string{"code", "error_code", "error.code", "error.type", "error.message", "message", "error", "output.code", "output.message", "data.code", "data.error.code", "data.error.message", "data.message", "fail_reason", "failure_reason", "task_info.error_code", "task_info.error_message"} {
		if v := gjson.GetBytes(body, path); v.Type == gjson.String {
			fields = append(fields, v.Str)
		}
	}
	if !gjson.ValidBytes(body) {
		fields = append(fields, string(body))
	}
	text := strings.ToLower(strings.Join(fields, " "))
	// Policy and invalid-input signals take precedence over a retryable
	// status or an accompanying infrastructure code.
	for _, word := range []string{
		"content filter", "content_filter", "contentfilter", "moderation", "inappropriate", "sensitive", "safety", "riskcontrol", "risk_control",
		"nsfw", "blocked", "censor", "audit", "unsafe", "policy", "illegal", "prohibit", "copyright", "violation", "data_inspection", "datainspection",
		"invalidparam", "invalid_param", "invalid parameter", "bad request", "validation", "timeout", "timed out", "deadline",
		"审核", "违规", "敏感", "拦截", "内容安全", "参数错误", "超时",
	} {
		if strings.Contains(text, word) {
			return false
		}
	}
	for _, s := range fields {
		normalized := wanCodeNormalizer.Replace(strings.ToLower(strings.TrimSpace(s)))
		switch normalized {
		case "insufficientbalance", "insufficientquota", "insufficientfunds", "accountoverdue", "arrearage", "quotaexceeded", "outofquota", "balanceinsufficient", "paymentrequired", "余额不足", "账户余额不足", "额度不足",
			"invalidapikey", "apikeyinvalid", "expiredapikey", "apikeyexpired", "invalidtoken", "authenticationerror", "unauthorized", "invalidaccesskey", "invalidaccesskeyid", "invalidapikeyerror", "invalidcredentials",
			"modelnotexist", "modelnotfound", "modelunavailable", "modelnotavailable", "modelnotexistence", "modeldoesnotexist", "unsupportedmodel", "modeloffline", "模型不存在", "模型不可用",
			"ratelimit", "ratelimiterror", "ratelimitexceeded", "toomanyrequests", "concurrencylimitexceeded", "concurrencylimit", "throttling", "throttlingratelimit", "throttlingallocationquota", "queuefull", "serverbusy", "overloaded", "capacityexceeded", "insufficientcapacity", "resourceexhausted", "请求过于频繁", "并发超限":
			return true
		case "internalerror", "internalservererror", "servererror", "serviceunavailable", "systemerror", "workererror", "workerfailed", "gpuerror", "outofmemory", "inferenceerror", "系统错误", "服务不可用":
			if terminal {
				return true
			}
		}
	}
	if status >= 500 && !strings.Contains(text, "invalid_request") && gjson.GetBytes(body, "accepted").Raw == "false" {
		return true
	}
	if strings.Contains(text, "invalid_request") {
		return false
	}
	return !terminal && (status == http.StatusTooManyRequests || status == http.StatusUnauthorized || status == http.StatusPaymentRequired)
}

// The retry body may contain signed media URLs. Use the deployment secret
// and bind the ciphertext to one public task. Never persist client headers.
func wanCipher() (cipher.AEAD, error) {
	key := sha256.Sum256([]byte("wan-retry-v1\x00" + common.CryptoSecret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func SealWanRequest(id string, body []byte) ([]byte, error) {
	a, err := wanCipher()
	if err != nil {
		return nil, err
	}
	return a.Seal(nil, nil, body, []byte(id)), nil
}

func OpenWanRequest(id string, sealed []byte) ([]byte, error) {
	a, err := wanCipher()
	if err != nil {
		return nil, err
	}
	return a.Open(nil, nil, sealed, []byte(id))
}

// Wired alongside GetTaskAdaptorFunc to keep the polling service independent
// of the relay. The task is already reserved and has one durable public ID.
var RetryWanTask func(context.Context, *model.Task) (*model.Task, error)

func shouldSwitchWan(t *model.Task, status int, body []byte, result *relaycommon.TaskInfo) bool {
	p := t.PrivateData.WanRetry
	return RetryWanTask != nil && p != nil && len(p.Remaining) > 0 && len(p.Request) > 0 &&
		result.Url == "" && result.RemoteUrl == "" &&
		(result.TaskID == "" || result.TaskID == t.GetUpstreamTaskID()) &&
		WanFailureRetryable(status, body, result.Reason, true)
}

func switchWanChannel(ctx context.Context, t *model.Task, from model.TaskStatus) (bool, error) {
	// Commit a unique claim BEFORE making any network call. Avoid holding
	// database locks over HTTP. A stale poll cannot win after channel changes.
	t.Status = model.TaskStatusSwitching
	won, err := t.UpdateWithStatus(from)
	if err != nil || !won {
		return true, err
	}
	attempt, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	next, err := RetryWanTask(attempt, t)
	if err != nil || next == nil {
		logger.LogWarn(ctx, common.LogText("task %s could not switch Wan channel", t.TaskID))
		return false, nil
	}
	// Retry only the local write if MySQL briefly disconnects. The upstream
	// submission must never be replayed to repair a failed database write.
	for i := 0; i < 3; i++ {
		res := model.DB.Model(next).Where("status = ? AND channel_id = ?", model.TaskStatusSwitching, t.ChannelId).Select("*").Updates(next)
		if res.Error == nil {
			if res.RowsAffected == 1 {
				logger.LogInfo(ctx, common.LogText("task %s switched video channel %d to %d", t.TaskID, t.ChannelId, next.ChannelId))
			}
			return true, nil
		}
		err = res.Error
		time.Sleep(time.Duration(i+1) * 100 * time.Millisecond)
	}
	return true, err
}
