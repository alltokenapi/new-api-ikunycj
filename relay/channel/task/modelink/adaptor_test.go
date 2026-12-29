package modelink

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQueuePayloads(t *testing.T) {
	for _, tc := range []struct {
		path, input string
		seconds     int
		duration    any
		wantErr     string
	}{
		{path: "google/nano-banana-2.1/edit", input: `{"prompt":"edit","image_urls":["https://example.test/image"]}`},
		{path: "google/nano-banana-2.1", input: `{"prompt":"image","num_images":2}`, wantErr: "one image"},
		{path: "openai/gpt-image-2.6/flare/edit", input: `{"prompt":"edit"}`, wantErr: "image_urls"},
		{path: "bytedance/seedance-2.5/text-to-video", input: `{"prompt":"video","duration":"30","resolution":"4K"}`, seconds: 30, duration: "30"},
		{path: "bytedance/seedance-2.5/flash/text-to-video", input: `{"prompt":"video","resolution":"4K"}`, wantErr: "resolution"},
		{path: "byteplus/seedance-2.0/mini/reference-to-video", input: `{"prompt":"video","video_urls":["https://example.test/video"],"auto_create_assets":true}`, seconds: 5, duration: "5"},
		{path: "byteplus/seedance-2.5/flash/image-to-video", input: `{"prompt":"video","image_url":"https://example.test/frame","duration":"6"}`, seconds: 6, duration: "6"},
		{path: "byteplus/seedance-2.5/reference-to-video", input: `{"prompt":"video","audio_urls":["https://example.test/audio"]}`, wantErr: "image_urls or video_urls"},

		{path: "alibaba/happywan/text-to-video", input: `{"prompt":"video","duration":45,"generate_audio":false}`, seconds: 45, duration: 45},
		{path: "alibaba/happywan/text-to-video", input: `{"prompt":"video","duration":46}`, wantErr: "duration"},
	} {
		t.Run(tc.path+tc.wantErr, func(t *testing.T) {
			name, action, ok := Submission(tc.path)
			require.True(t, ok)
			var fields map[string]json.RawMessage
			require.NoError(t, common.Unmarshal([]byte(tc.input), &fields))
			body, seconds, err := buildBody(profiles[name], action, fields)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.seconds, seconds)
			assert.Equal(t, tc.duration, body["duration"])
		})
	}
}

func TestQueuePollingFetchesMediaAfterCompletion(t *testing.T) {
	service.InitHttpClient()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer upstream-key", r.Header.Get("Authorization"))
		switch r.URL.Path {
		case "/queue/openai/gpt-image-2.6/requests/provider-id/status":
			_, _ = w.Write([]byte(`{"status":"COMPLETED"}`))
		case "/queue/openai/gpt-image-2.6/requests/provider-id":
			_, _ = w.Write([]byte(`{"images":[{"url":"https://example.test/image"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	adaptor := &TaskAdaptor{}
	res, err := adaptor.FetchTask(server.URL, "upstream-key", &model.Task{
		Properties: model.Properties{OriginModelName: "openai/gpt-image-2.6/flare", UpstreamModelName: "openai/gpt-image-2.6/flare"},
		PrivateData: model.TaskPrivateData{UpstreamTaskID: "provider-id"},
	}, "")
	require.NoError(t, err)
	defer res.Body.Close()
	var data json.RawMessage
	require.NoError(t, common.DecodeJson(res.Body, &data))
	result, err := adaptor.ParseTaskResult(nil, res, data)
	require.NoError(t, err)
	assert.Equal(t, string(model.TaskStatusSuccess), result.Status)
	assert.Equal(t, "https://example.test/image", result.Url)
}

func TestTaskFailureAndDashScopeResult(t *testing.T) {
	adaptor := &TaskAdaptor{}
	failed, err := adaptor.ParseTaskResult(nil, nil, []byte(`{"status":"COMPLETED","detail":[{"msg":"failed"}]}`))
	require.NoError(t, err)
	assert.Equal(t, string(model.TaskStatusFailure), failed.Status)
	video, err := adaptor.ParseTaskResult(nil, nil, []byte(`{"output":{"task_status":"SUCCEEDED","video_url":"https://example.test/video"}}`))
	require.NoError(t, err)
	assert.Equal(t, string(model.TaskStatusSuccess), video.Status)
	assert.Equal(t, "https://example.test/video", video.Url)
}
