package doubao

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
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
	previousDB, previousClient := model.DB, bytePlusAssetClient
	t.Cleanup(func() {
		model.DB, bytePlusAssetClient = previousDB, previousClient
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
	bytePlusAssetClient = &http.Client{Transport: assetRoundTripper(func(req *http.Request) (*http.Response, error) {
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
		require.NoError(t, dispatchBytePlusAssets(t.Context(), info, payload, nil))
		assert.Equal(t, "asset://asset-example", payload.Content[0].ImageURL.URL)
	}
	assert.Equal(t, 2, creates, "same tenant reuses the import and a different tenant gets a separate import")
	assert.Equal(t, 3, polls)

	enabled := true
	info.UsingGroup = "customer-b"
	payload := &requestPayload{Model: "ep-a", Content: []ContentItem{{
		Type: "image_url", ImageURL: &MediaURL{URL: "https://media.example.test/reference.png"},
	}}}
	require.ErrorContains(t, dispatchBytePlusAssets(t.Context(), info, payload, &enabled), "asset_pool_not_configured_for_endpoint")
	payload.Content[0].ImageURL.URL = "asset://asset-other-customer"
	require.ErrorContains(t, dispatchBytePlusAssets(t.Context(), info, payload, nil), "use_managed_asset_sources")
	assert.Equal(t, 2, creates)
}

func TestArkTaskURLSupportsDocumentedBytePlusBaseURL(t *testing.T) {
	assert.Equal(t, "https://ark.ap-southeast.bytepluses.com/api/v3/contents/generations/tasks",
		arkTaskURL("https://ark.ap-southeast.bytepluses.com/api/v3/"))
}
