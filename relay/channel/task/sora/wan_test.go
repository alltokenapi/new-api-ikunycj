package sora

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestWanRequestMapping(t *testing.T) {
	for _, tc := range []struct {
		public, upstream string
		checker          bool
	}{
		{"wan3.0", "wan3.0-video", true},
		{"wan3.0-video-prime", "wan3.0-video-prime", true},
		{"wan3.0-video-nsfw", "wan3.0-video", false},
		{"wan3.0-video-prime-nsfw", "wan3.0-video-prime", false},
	} {
		t.Run(tc.public, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/videos", strings.NewReader(`{"model":"`+tc.public+`","prompt":"A rolling ball","seconds":"2","size":"720x1280","callback_url":"https://example.com/hook","nsfw_checker":false}`))
			c.Request.Header.Set("Content-Type", "application/json")
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: tc.upstream}, TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
			info.OriginModelName = tc.public
			a := TaskAdaptor{baseURL: "https://api.wanapi.app/"}
			require.Nil(t, a.ValidateRequestAndSetAction(c, info))
			endpoint, err := a.BuildRequestURL(info)
			require.NoError(t, err)
			require.Equal(t, "https://api.wanapi.app/wan/v1/"+tc.upstream+"/generation", endpoint)
			body, err := a.BuildRequestBody(c, info)
			require.NoError(t, err)
			raw, err := io.ReadAll(body)
			require.NoError(t, err)
			var got map[string]any
			require.NoError(t, common.Unmarshal(raw, &got))
			require.Equal(t, tc.checker, got["nsfw_checker"])
			require.Equal(t, float64(2), got["duration"])
			require.Equal(t, "720p", got["resolution"])
			require.Equal(t, "9:16", got["ratio"])
			require.NotContains(t, got, "callback_url")
			require.NotContains(t, got, "model")
		})
	}
}

func TestWanResult(t *testing.T) {
	for _, tc := range []struct{ status, expected string }{
		{"pending", model.TaskStatusQueued}, {"processing", model.TaskStatusInProgress},
		{"completed", model.TaskStatusSuccess}, {"failed", model.TaskStatusFailure},
	} {
		got, err := parseWanResult([]byte(`{"task_info":{"id":"upstream-id","status":"` + tc.status + `"},"videos":["https://media.example/video.mp4"]}`))
		require.NoError(t, err)
		require.Equal(t, tc.expected, got.Status)
		if tc.status == "completed" {
			require.Equal(t, "https://media.example/video.mp4", got.Url)
		}
	}
	_, err := parseWanResult([]byte(`{"task_info":{"id":"upstream-id","status":"completed"}}`))
	require.Error(t, err)
}

func TestArtsMCPVideoProtocol(t *testing.T) {
	a := TaskAdaptor{baseURL: "https://ai.artsmcp.com/"}
	endpoint, err := a.BuildRequestURL(&relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}})
	require.NoError(t, err)
	require.Equal(t, "https://ai.artsmcp.com/v1/video/generations", endpoint)
	result, err := a.ParseTaskResult([]byte(`{"id":"upstream-id","status":"completed","video_url":"https://media.example/video.mp4"}`))
	require.NoError(t, err)
	require.Equal(t, "https://media.example/video.mp4", result.Url)
}

func TestArtsMCPCompletedResultWithNestedVideoURL(t *testing.T) {
	a := TaskAdaptor{baseURL: "https://ai.artsmcp.com"}
	result, err := a.ParseTaskResult([]byte(`{
		"id":"upstream-id",
		"status":"completed",
		"data":[{"url":"https://media.example/video.mp4?token=test&expires=123"}]
	}`))
	require.NoError(t, err)
	require.Equal(t, model.TaskStatusSuccess, result.Status)
	require.Equal(t, "https://media.example/video.mp4?token=test&expires=123", result.Url)
}
