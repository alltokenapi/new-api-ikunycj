package doubao

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type assetRoundTripper func(*http.Request) (*http.Response, error)

func (f assetRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestDispatchBytePlusAssetsUsesCustomerPoolAndReusesReviewedAsset(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "assets.db")), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	previousDB, previousClient := model.DB, seedanceAssetClient
	t.Cleanup(func() {
		model.DB, seedanceAssetClient = previousDB, previousClient
		assert.NoError(t, sqlDB.Close())
	})
	model.DB = db
	require.NoError(t, db.AutoMigrate(&model.SeedanceAsset{}))

	config := filepath.Join(t.TempDir(), "pools.json")
	require.NoError(t, os.WriteFile(config, []byte(`{"17":{"customer-a":{
		"project_name":"customer-a-project","asset_group_id":"group-a",
		"credential_env_prefix":"BYTEPLUS_TEST_A","inference_endpoints":["ep-a"],
		"source_hosts":["media.example.test"]
	}}}`), 0600))
	t.Setenv("BYTEPLUS_ASSET_POOLS_FILE", config)
	t.Setenv("BYTEPLUS_TEST_A_ACCESS_KEY_ID", "test-access-key")
	t.Setenv("BYTEPLUS_TEST_A_SECRET_ACCESS_KEY", "test-secret-key")

	creates, polls := 0, 0
	seedanceAssetClient = &http.Client{Transport: assetRoundTripper(func(req *http.Request) (*http.Response, error) {
		assert.Equal(t, "ark.ap-southeast-1.byteplusapi.com", req.URL.Host)
		assert.Contains(t, req.Header.Get("Authorization"), "test-access-key/")
		var body map[string]string
		assert.NoError(t, common.DecodeJson(req.Body, &body))
		assert.Equal(t, "customer-a-project", body["ProjectName"])
		var data string
		switch req.URL.Query().Get("Action") {
		case "CreateAsset":
			creates++
			assert.Equal(t, "group-a", body["GroupId"])
			assert.Equal(t, "https://media.example.test/reference.png", body["URL"])
			data = `{"Result":{"Id":"asset-example"}}`
		case "GetAsset":
			polls++
			assert.Equal(t, "asset-example", body["Id"])
			data = `{"Result":{"Id":"asset-example","Status":"Active"}}`
		default:
			t.Fatal("unexpected asset API action")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}

	info := &relaycommon.RelayInfo{
		UsingGroup: "customer-a", UserId: 3,
		ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 17},
	}
	for _, user := range []int{3, 3, 4} {
		info.UserId = user
		payload := &requestPayload{Model: "ep-a", Content: []ContentItem{{
			Type: "image_url", ImageURL: &MediaURL{URL: "https://media.example.test/reference.png"},
		}}}
		require.NoError(t, dispatchSeedanceAssets(t.Context(), info, payload, nil))
		assert.Equal(t, "asset://asset-example", payload.Content[0].ImageURL.URL)
	}
	assert.Equal(t, 2, creates, "same tenant reuses the import and a different tenant gets a separate import")
	assert.Equal(t, 3, polls)

	enabled := true
	info.UsingGroup = "customer-b"
	payload := &requestPayload{Model: "ep-a", Content: []ContentItem{{
		Type: "image_url", ImageURL: &MediaURL{URL: "https://media.example.test/reference.png"},
	}}}
	require.ErrorContains(t, dispatchSeedanceAssets(t.Context(), info, payload, &enabled), "asset_pool_not_configured_for_endpoint")
	payload.Content[0].ImageURL.URL = "asset://asset-other-customer"
	require.ErrorContains(t, dispatchSeedanceAssets(t.Context(), info, payload, nil), "use_managed_asset_sources")
	assert.Equal(t, 2, creates)
}

func TestArkTaskURLSupportsDocumentedBytePlusBaseURL(t *testing.T) {
	assert.Equal(t, "https://ark.ap-southeast.bytepluses.com/api/v3/contents/generations/tasks",
		arkTaskURL("https://ark.ap-southeast.bytepluses.com/api/v3/"))
}

func TestRavenzoneVideoResourceUsesVolcanoModelAndBearerAssetPool(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "ravenzone.db")), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	previousDB, previousClient := model.DB, seedanceAssetClient
	t.Cleanup(func() {
		model.DB, seedanceAssetClient = previousDB, previousClient
		assert.NoError(t, sqlDB.Close())
	})
	model.DB = db
	require.NoError(t, db.AutoMigrate(&model.SeedanceAsset{}))

	config := filepath.Join(t.TempDir(), "pools.json")
	require.NoError(t, os.WriteFile(config, []byte(`{"36":{"customer-cn":{
		"project_name":"default","asset_group_id":"group-cn",
		"inference_endpoints":["doubao-seedance-2-5-260628"],
		"source_hosts":["media.example.test"]
	}}}`), 0600))
	t.Setenv("RAVENZONE_ASSET_POOLS_FILE", config)

	var actions []string
	seedanceAssetClient = &http.Client{Transport: assetRoundTripper(func(req *http.Request) (*http.Response, error) {
		assert.Equal(t, "assets.ravenzone.cn", req.URL.Host)
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "Bearer test-team-key", req.Header.Get("Authorization"))
		assert.Empty(t, req.Header.Get("X-Date"))
		assert.Equal(t, "2024-01-01", req.URL.Query().Get("Version"))
		var body map[string]string
		assert.NoError(t, common.DecodeJson(req.Body, &body))
		assert.Equal(t, "default", body["ProjectName"])
		action := req.URL.Query().Get("Action")
		actions = append(actions, action)
		var result string
		switch action {
		case "CreateAsset":
			assert.Equal(t, "group-cn", body["GroupId"])
			assert.Equal(t, "https://media.example.test/reference.png", body["URL"])
			result = `{"Result":{"Id":"asset-191eaf38-8af8-4686-b285-74faeb4c57a0"}}`
		case "GetAsset":
			assert.Equal(t, "asset-191eaf38-8af8-4686-b285-74faeb4c57a0", body["Id"])
			result = `{"Result":{"Id":"asset-191eaf38-8af8-4686-b285-74faeb4c57a0","Status":"Active"}}`
		default:
			t.Fatal("unexpected asset action")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(result))}, nil
	})}

	info := &relaycommon.RelayInfo{
		UsingGroup: "customer-cn", UserId: 7,
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelId: 36, ChannelType: constant.ChannelTypeDoubaoVideo,
			ChannelBaseUrl: "https://api.ravenzone.cn/v1/", ApiKey: "test-team-key",
		},
	}
	for range 2 {
		payload := &requestPayload{Model: "doubao-seedance-2-5-260628", Content: []ContentItem{{
			Type: "image_url", ImageURL: &MediaURL{URL: "https://media.example.test/reference.png"},
		}}}
		require.NoError(t, dispatchSeedanceAssets(t.Context(), info, payload, nil))
		assert.Equal(t, "asset://asset-191eaf38-8af8-4686-b285-74faeb4c57a0", payload.Content[0].ImageURL.URL)
	}
	assert.Equal(t, []string{"CreateAsset", "GetAsset", "GetAsset"}, actions)
}

func TestRavenzoneTaskEndpointAndOutput(t *testing.T) {
	for _, baseURL := range []string{"https://api.ravenzone.cn", "https://api.ravenzone.cn/v1/", "https://api.ravenzone.cn/v1/api/v3"} {
		assert.Equal(t, "https://api.ravenzone.cn/v1/api/v3/contents/generations/tasks", arkTaskURL(baseURL))
	}
	adaptor := &TaskAdaptor{}
	result, err := adaptor.ParseTaskResult(nil, nil, []byte(`{"status":"succeeded","output":{"video_url":"https://media.example.test/output.mp4"},"usage":{"total_tokens":42}}`))
	require.NoError(t, err)
	assert.Equal(t, string(model.TaskStatusSuccess), result.Status)
	assert.Equal(t, "https://media.example.test/output.mp4", result.Url)
	assert.Equal(t, 42, result.TotalTokens)

	result, err = adaptor.ParseTaskResult(nil, nil, []byte(`{"status":"cancelled"}`))
	require.NoError(t, err)
	assert.Equal(t, string(model.TaskStatusFailure), result.Status)
}
