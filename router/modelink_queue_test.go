package router

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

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
	require.NoError(t, model.DB.AutoMigrate(&model.Channel{}, &model.Ability{}, &model.User{}, &model.Token{}, &model.Task{}, &model.Log{}, &model.UserSubscription{}))
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"google/nano-banana-2.1":0.01}`))
	service.InitHttpClient()
	service.GetTaskAdaptorFunc = func(platform constant.TaskPlatform) service.TaskPollingAdaptor {
		return relay.GetTaskAdaptor(platform)
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	ch := model.Channel{Type: constant.ChannelTypeModelink, Key: "providerkey", Name: "Modelink test", Status: common.ChannelStatusEnabled, Group: "default", Models: name, BaseURL: &upstream.URL}
	require.NoError(t, ch.Insert())
	for _, fixture := range []struct{ user, key string }{{"owner", "ownerkey"}, {"other", "otherkey"}} {
		user := model.User{Username: fixture.user, AffCode: fixture.user, Status: common.UserStatusEnabled, Group: "default", Role: common.RoleCommonUser, Quota: 100000}
		require.NoError(t, model.DB.Create(&user).Error)
		token := model.Token{UserId: user.Id, Key: fixture.key, Status: common.TokenStatusEnabled, RemainQuota: 100000, ModelLimitsEnabled: fixture.user == "owner", ModelLimits: name}
		require.NoError(t, token.Insert())
	}

	gin.SetMode(gin.TestMode)
	engine := gin.New()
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
}
