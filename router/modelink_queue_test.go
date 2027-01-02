package router

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestModelinkQueueSubmitPollAndRead(t *testing.T) {
	const name = "google/nano-banana-2.1"
	const videoModel = "dreamina-seedance-2-5-flash-261115"
	previousDB, previousLogDB, previousPath := model.DB, model.LOG_DB, common.SQLitePath
	previousMaster, previousMemory, previousRedis := common.IsMasterNode, common.MemoryCacheEnabled, common.RedisEnabled
	previousMainType, previousLogType := common.MainDatabaseType(), common.LogDatabaseType()
	previousPrices := ratio_setting.ModelPrice2JSONString()
	previousFactory := service.GetTaskAdaptorFunc
	t.Cleanup(func() {
		model.DB, model.LOG_DB, common.SQLitePath = previousDB, previousLogDB, previousPath
		common.IsMasterNode, common.MemoryCacheEnabled, common.RedisEnabled = previousMaster, previousMemory, previousRedis
		common.SetDatabaseTypes(previousMainType, previousLogType)
		service.GetTaskAdaptorFunc = previousFactory
		require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(previousPrices))
	})
	t.Setenv("SQL_DSN", "")
	t.Setenv("LOG_SQL_DSN", "")
	common.SQLitePath = filepath.Join(t.TempDir(), "queue.db")
	common.IsMasterNode, common.MemoryCacheEnabled, common.RedisEnabled = false, false, false
	require.NoError(t, model.InitDB())
	db, err := model.DB.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	model.LOG_DB = model.DB
	require.NoError(t, model.DB.AutoMigrate(&model.Channel{}, &model.Ability{}, &model.User{}, &model.Token{}, &model.Task{}, &model.Log{}, &model.UserSubscription{}, &model.SeedanceLibraryAsset{}, &model.SeedanceLibraryGroup{}))
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"google/nano-banana-2.1":0.01,"dreamina-seedance-2-5-flash-261115":0.03}`))
	service.InitHttpClient()
	service.GetTaskAdaptorFunc = func(platform constant.TaskPlatform) service.TaskPollingAdaptor {
		return relay.GetTaskAdaptor(platform)
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v3/contents/generations/tasks" {
			assert.Equal(t, "Bearer nativekey", r.Header.Get("Authorization"))
			assert.Equal(t, http.MethodPost, r.Method)
			var requestBody map[string]any
			assert.NoError(t, common.DecodeJson(r.Body, &requestBody))
			assert.Equal(t, videoModel, requestBody["model"])
			_, _ = w.Write([]byte(`{"id":"native-video"}`))
			return
		}
		assert.Equal(t, "Bearer providerkey", r.Header.Get("Authorization"))
		switch r.URL.Path {
		case "/queue/" + name:
			assert.Equal(t, http.MethodPost, r.Method)
			var requestBody map[string]any
			assert.NoError(t, common.DecodeJson(r.Body, &requestBody))
			assert.Equal(t, "an image", requestBody["prompt"])
			_, _ = w.Write([]byte(`{"request_id":"provider-job"}`))
		case "/queue/" + name + "/requests/provider-job/status":
			_, _ = w.Write([]byte(`{"status":"COMPLETED"}`))
		case "/queue/" + name + "/requests/provider-job":
			_, _ = w.Write([]byte(`{"images":[{"url":"https://example.test/image"}]}`))
		case "/queue/byteplus/seedance-2.5/flash/image-to-video":
			assert.Equal(t, http.MethodPost, r.Method)
			var requestBody map[string]any
			assert.NoError(t, common.DecodeJson(r.Body, &requestBody))
			assert.Equal(t, map[string]any{
				"duration": "6", "resolution": "720p", "prompt": "video prompt",
				"image_url": "https://example.test/reference.jpg", "auto_create_assets": true,
			}, requestBody)
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"request_id":"provider-video"}`))
		case "/queue/byteplus/seedance-2.5/requests/provider-video/status":
			_, _ = w.Write([]byte(`{"status":"COMPLETED","result":{"video":{"url":"https://example.test/video.mp4"},"usage":{"total_tokens":12}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	ch := model.Channel{Type: constant.ChannelTypeModelink, Key: "providerkey", Name: "Modelink test", Status: common.ChannelStatusEnabled, Group: "default", Models: name + "," + videoModel, BaseURL: &upstream.URL}
	require.NoError(t, ch.Insert())
	native := model.Channel{Type: constant.ChannelTypeBytePlusVideo, Key: "nativekey", Name: "Native test", Status: common.ChannelStatusEnabled, Group: "native", Models: videoModel, BaseURL: &upstream.URL}
	require.NoError(t, native.Insert())
	for _, fixture := range []struct{ user, key, group string }{{"owner", "ownerkey", "default"}, {"other", "otherkey", "native"}} {
		user := model.User{Username: fixture.user, AffCode: fixture.user, Status: common.UserStatusEnabled, Group: fixture.group, Role: common.RoleCommonUser, Quota: 100000}
		require.NoError(t, model.DB.Create(&user).Error)
		token := model.Token{UserId: user.Id, Key: fixture.key, Status: common.TokenStatusEnabled, RemainQuota: 100000, ModelLimitsEnabled: fixture.user == "owner", ModelLimits: name + "," + videoModel}
		require.NoError(t, token.Insert())
	}

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	SetTaskPluginProtocolRouter(engine)
	SetVideoRouter(engine)
	call := func(method, path, key, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		return w
	}
	path := constant.ModelinkQueuePrefix + "/" + name
	bad := call(http.MethodPost, path, "ownerkey", `{"prompt":"an image","num_images":2}`)
	require.Equal(t, http.StatusBadRequest, bad.Code, bad.Body.String())
	submit := call(http.MethodPost, path, "ownerkey", `{"prompt":"an image"}`)
	require.Equal(t, http.StatusOK, submit.Code, submit.Body.String())
	var queued struct {
		ID     string `json:"request_id"`
		Result string `json:"response_url"`
	}
	require.NoError(t, common.Unmarshal(submit.Body.Bytes(), &queued))
	require.NotEmpty(t, queued.ID)
	var task model.Task
	require.NoError(t, model.DB.Where("task_id = ?", queued.ID).First(&task).Error)
	assert.Positive(t, task.Quota)
	assert.Equal(t, "provider-job", task.GetUpstreamTaskID())
	notReady := call(http.MethodGet, queued.Result, "ownerkey", "")
	assert.Equal(t, http.StatusConflict, notReady.Code, notReady.Body.String())
	require.NoError(t, service.UpdateVideoTasks(t.Context(), task.Platform,
		map[int][]string{ch.Id: {"provider-job"}}, map[string]*model.Task{"provider-job": &task}))
	complete := call(http.MethodGet, queued.Result, "ownerkey", "")
	assert.Equal(t, http.StatusOK, complete.Code, complete.Body.String())
	assert.JSONEq(t, `{"images":[{"url":"https://example.test/image"}]}`, complete.Body.String())
	other := call(http.MethodGet, queued.Result, "otherkey", "")
	assert.Equal(t, http.StatusNotFound, other.Code, other.Body.String())

	videoRequest := `{"model":"dreamina-seedance-2-5-flash-261115","prompt":"video prompt","seconds":"6","image":"https://example.test/reference.jpg"}`
	video := call(http.MethodPost, "/v1/videos", "ownerkey", videoRequest)
	require.Equal(t, http.StatusOK, video.Code, video.Body.String())
	var submitted struct {
		ID     string `json:"id"`
		Model  string `json:"model"`
		Status string `json:"status"`
	}
	require.NoError(t, common.Unmarshal(video.Body.Bytes(), &submitted))
	assert.Equal(t, videoModel, submitted.Model)
	assert.Equal(t, "queued", submitted.Status)
	require.NotEmpty(t, submitted.ID)
	var videoTask model.Task
	require.NoError(t, model.DB.Where("task_id = ?", submitted.ID).First(&videoTask).Error)
	assert.Equal(t, "provider-video", videoTask.GetUpstreamTaskID())
	assert.Equal(t, "byteplus/seedance-2.5/flash", videoTask.Properties.UpstreamModelName)
	assert.Equal(t, int(0.03*common.QuotaPerUnit), videoTask.Quota)
	require.NoError(t, service.UpdateVideoTasks(t.Context(), videoTask.Platform,
		map[int][]string{ch.Id: {"provider-video"}}, map[string]*model.Task{"provider-video": &videoTask}))
	result := call(http.MethodGet, "/v1/videos/"+submitted.ID, "ownerkey", "")
	require.Equal(t, http.StatusOK, result.Code, result.Body.String())
	var videoResult struct {
		VideoURL string         `json:"video_url"`
		Status   string         `json:"status"`
		Model    string         `json:"model"`
		Metadata map[string]any `json:"metadata"`
	}
	require.NoError(t, common.Unmarshal(result.Body.Bytes(), &videoResult))
	assert.Equal(t, "completed", videoResult.Status)
	assert.Equal(t, videoModel, videoResult.Model)
	assert.Equal(t, "https://example.test/video.mp4", videoResult.VideoURL)
	assert.Equal(t, "https://example.test/video.mp4", videoResult.Metadata["url"])

	foreign := call(http.MethodGet, "/v1/videos/"+submitted.ID, "otherkey", "")
	assert.Equal(t, http.StatusBadRequest, foreign.Code, foreign.Body.String())
	assert.NotContains(t, foreign.Body.String(), "example.test/video.mp4")

	sameModelOnNative := call(http.MethodPost, "/v1/videos", "otherkey", videoRequest)
	require.Equal(t, http.StatusOK, sameModelOnNative.Code, sameModelOnNative.Body.String())
	require.NoError(t, common.Unmarshal(sameModelOnNative.Body.Bytes(), &submitted))
	var nativeTask model.Task
	require.NoError(t, model.DB.Where("task_id = ?", submitted.ID).First(&nativeTask).Error)
	assert.Equal(t, native.Id, nativeTask.ChannelId)
	assert.Equal(t, "native-video", nativeTask.GetUpstreamTaskID())
	assert.Equal(t, videoTask.Quota, nativeTask.Quota)

	library := call(http.MethodPost, "/v1/assets", "ownerkey",
		`{"type":"image","name":"reference","url":"https://example.test/reference.jpg"}`)
	require.Equal(t, http.StatusCreated, library.Code, library.Body.String())
	require.NotContains(t, library.Body.String(), "https://example.test/reference.jpg")
	var asset struct {
		ID  string `json:"id"`
		URI string `json:"uri"`
	}
	require.NoError(t, common.Unmarshal(library.Body.Bytes(), &asset))
	require.Equal(t, "asset://"+asset.ID, asset.URI)
	lookup := call(http.MethodGet, "/v1/assets/"+asset.ID, "otherkey", "")
	require.Equal(t, http.StatusNotFound, lookup.Code)

	arkRequest := `{"model":"dreamina-seedance-2-5-flash-261115","duration":6,"content":[{"type":"text","text":"video prompt"},{"type":"image_url","role":"first_frame","image_url":{"url":"` + asset.URI + `"}}]}`
	arkPath := constant.ArkVideoTaskPath
	wrongOwner := call(http.MethodPost, arkPath, "otherkey", arkRequest)
	require.Equal(t, http.StatusNotFound, wrongOwner.Code, wrongOwner.Body.String())
	require.Eventually(t, func() bool {
		var token model.Token
		return model.DB.Where("key = ?", "otherkey").First(&token).Error == nil &&
			token.RemainQuota == 100000-nativeTask.Quota
	}, time.Second, 10*time.Millisecond, "rejected cross-account reference must be refunded")
	ark := call(http.MethodPost, arkPath, "ownerkey", arkRequest)
	require.Equal(t, http.StatusOK, ark.Code, ark.Body.String())
	var arkSubmitted struct {
		ID string `json:"id"`
	}
	require.NoError(t, common.Unmarshal(ark.Body.Bytes(), &arkSubmitted))
	assert.JSONEq(t, `{"id":"`+arkSubmitted.ID+`"}`, ark.Body.String())
	var arkTask model.Task
	require.NoError(t, model.DB.Where("task_id = ?", arkSubmitted.ID).First(&arkTask).Error)
	require.NoError(t, service.UpdateVideoTasks(t.Context(), arkTask.Platform,
		map[int][]string{ch.Id: {"provider-video"}}, map[string]*model.Task{"provider-video": &arkTask}))
	arkResult := call(http.MethodGet, arkPath+"/"+arkSubmitted.ID, "ownerkey", "")
	require.Equal(t, http.StatusOK, arkResult.Code, arkResult.Body.String())
	assert.Contains(t, arkResult.Body.String(), `"status":"succeeded"`)
	assert.Contains(t, arkResult.Body.String(), `"video_url":"https://example.test/video.mp4"`)
	assert.Contains(t, arkResult.Body.String(), `"total_tokens":12`)

	compat := call(http.MethodPost, "/ark/assets?Action=GetAsset&Version=2024-01-01",
		"ownerkey", `{"Id":"`+asset.ID+`","ProjectName":"default"}`)
	require.Equal(t, http.StatusOK, compat.Code, compat.Body.String())
	assert.Contains(t, compat.Body.String(), `"Status":"Registered"`)
	deleted := call(http.MethodDelete, "/v1/assets/"+asset.ID, "ownerkey", "")
	require.Equal(t, http.StatusNoContent, deleted.Code, deleted.Body.String())
	revoked := call(http.MethodPost, arkPath, "ownerkey", arkRequest)
	assert.Equal(t, http.StatusNotFound, revoked.Code, revoked.Body.String())
}
