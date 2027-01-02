package plugins_test

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	builtinplugins "github.com/QuantumNous/new-api/plugins"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newSoraPlugin(t *testing.T) *jsplugin.LoadedPlugin {
	t.Helper()
	source, err := builtinplugins.Source("sora")
	require.NoError(t, err)
	registry := jsplugin.NewRegistry()
	plugin, err := registry.RegisterFactory(source, jsplugin.Options{Key: "sora"})
	require.NoError(t, err)
	return plugin
}

func TestSoraResponsesProtocol(t *testing.T) {
	testVideoResponsesProtocol(t, videoResponsesTestCase{
		pluginKey: "sora",
		model:     "sora-2-pro",
		requestBody: map[string]any{
			"model":   "sora-2-pro",
			"input":   "waves at sunset",
			"seconds": 8,
			"size":    "1792x1024",
		},
		wantAction: "text_to_video",
		wantRequest: map[string]any{
			"model":   "sora-2-pro",
			"prompt":  "waves at sunset",
			"seconds": float64(8),
			"size":    "1792x1024",
		},
		wantUsageKeys:  []string{"seconds", "size"},
		wantVendorName: "sora",
	})
}

func TestSoraWanRequestBody(t *testing.T) {
	plugin := newSoraPlugin(t)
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
			value, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
				"baseUrl":       "https://api.wanapi.app/",
				"model":         tc.public,
				"upstreamModel": tc.upstream,
				"apiKey":        "key",
				"requestBody": map[string]any{
					"model":        tc.public,
					"prompt":       "A rolling ball",
					"seconds":      "2",
					"size":         "720x1280",
					"callback_url": "https://example.com/hook",
				},
			})
			require.NoError(t, err)
			encoded, err := common.Marshal(value)
			require.NoError(t, err)
			var got map[string]any
			require.NoError(t, common.Unmarshal(encoded, &got))
			assert.Equal(t, "https://api.wanapi.app/wan/v1/"+tc.upstream+"/generation", got["url"])
			body := got["body"].(map[string]any)
			assert.Equal(t, tc.checker, body["nsfw_checker"])
			assert.Equal(t, float64(2), body["duration"])
			assert.Equal(t, "720p", body["resolution"])
			assert.Equal(t, "9:16", body["ratio"])
			assert.NotContains(t, body, "callback_url")
			assert.NotContains(t, body, "model")
		})
	}
}

func TestSoraWanResult(t *testing.T) {
	plugin := newSoraPlugin(t)
	for _, tc := range []struct{ status, expected string }{
		{"pending", "QUEUED"},
		{"processing", "IN_PROGRESS"},
		{"completed", "SUCCESS"},
		{"failed", "FAILURE"},
	} {
		value, err := plugin.Engine.Call(t.Context(), "parseTaskResult", map[string]any{
			"baseUrl": "https://api.wanapi.app",
		}, map[string]any{
			"task_info": map[string]any{"id": "upstream-id", "status": tc.status},
			"videos":    []any{"https://media.example/video.mp4"},
		})
		require.NoError(t, err)
		encoded, err := common.Marshal(value)
		require.NoError(t, err)
		var got map[string]any
		require.NoError(t, common.Unmarshal(encoded, &got))
		assert.Equal(t, tc.expected, got["status"])
		if tc.status == "completed" {
			assert.Equal(t, "https://media.example/video.mp4", got["url"])
		}
	}
	_, err := plugin.Engine.Call(t.Context(), "parseTaskResult", map[string]any{
		"baseUrl": "https://api.wanapi.app",
	}, map[string]any{
		"task_info": map[string]any{"id": "upstream-id", "status": "completed"},
	})
	require.ErrorContains(t, err, "missing WanAPI video URL")
}

func TestSoraArtsMCPVideoProtocol(t *testing.T) {
	plugin := newSoraPlugin(t)
	value, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
		"baseUrl":       "https://ai.artsmcp.com/",
		"model":         "wan3.0",
		"upstreamModel": "wan3.0-video",
		"apiKey":        "key",
		"requestBody":   map[string]any{"model": "wan3.0", "prompt": "a cat", "callback_url": "https://example.com/hook"},
	})
	require.NoError(t, err)
	encoded, err := common.Marshal(value)
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, common.Unmarshal(encoded, &got))
	assert.Equal(t, "https://ai.artsmcp.com/v1/video/generations", got["url"])
	assert.Equal(t, "wan3.0-video", got["body"].(map[string]any)["model"])
	assert.NotContains(t, got["body"].(map[string]any), "callback_url")

	for _, name := range []string{"wan3.0-video-nsfw", "wan3.0-video-prime-nsfw"} {
		request, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"baseUrl": "https://ai.artsmcp.com", "model": name, "upstreamModel": name,
			"requestBody": map[string]any{"prompt": "a cat"},
		})
		require.NoError(t, err)
		raw, err := common.Marshal(request)
		require.NoError(t, err)
		var output struct {
			Body struct {
				Model string `json:"model"`
			} `json:"body"`
		}
		require.NoError(t, common.Unmarshal(raw, &output))
		assert.Equal(t, name, output.Body.Model)
	}

	for _, tc := range []struct {
		name    string
		body    map[string]any
		wantURL string
	}{
		{"video_url", map[string]any{"status": "completed", "video_url": "https://media.example/video.mp4"}, "https://media.example/video.mp4"},
		{"nested data", map[string]any{
			"status": "completed",
			"data":   []any{map[string]any{"url": "https://media.example/video.mp4?token=test&expires=123"}},
		}, "https://media.example/video.mp4?token=test&expires=123"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := plugin.Engine.Call(t.Context(), "parseTaskResult", map[string]any{
				"baseUrl": "https://ai.artsmcp.com",
			}, tc.body)
			require.NoError(t, err)
			encoded, err := common.Marshal(result)
			require.NoError(t, err)
			var parsed map[string]any
			require.NoError(t, common.Unmarshal(encoded, &parsed))
			assert.Equal(t, "SUCCESS", parsed["status"])
			assert.Equal(t, tc.wantURL, parsed["url"])
		})
	}
}
