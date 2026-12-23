package doubao

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/base"
)

type seedanceAssetPool struct {
	ProjectName   string   `json:"project_name"`
	AssetGroupID  string   `json:"asset_group_id"`
	CredentialEnv string   `json:"credential_env_prefix"`
	Endpoints     []string `json:"inference_endpoints"`
	SourceHosts   []string `json:"source_hosts"`
}

type AssetDispatchError struct {
	Status int
	Code   string
}

func (e *AssetDispatchError) Error() string { return e.Code }

type seedanceAsset struct {
	ID     string `json:"Id"`
	Status string `json:"Status"`
}

func dispatchSeedanceAssets(ctx context.Context, info *relaycommon.RelayInfo, payload *requestPayload, requested *bool) error {
	var pool seedanceAssetPool
	ravenzone := constant.IsRavenzoneVideoResource(info.ChannelType, info.ChannelBaseUrl)
	poolEnv := "BYTEPLUS_ASSET_POOLS_FILE"
	region, assetURL := "ap-southeast-1", "https://ark.ap-southeast-1.byteplusapi.com/"
	switch {
	case ravenzone:
		poolEnv = "RAVENZONE_ASSET_POOLS_FILE"
		assetURL = "https://assets.ravenzone.cn/"
	case isVolcengineAssetResource(info.ChannelBaseUrl):
		poolEnv = "VOLCENGINE_ASSET_POOLS_FILE"
		region, assetURL = "cn-beijing", "https://ark.cn-beijing.volcengineapi.com/"
	}
	if path := os.Getenv(poolEnv); path != "" {
		data, err := os.ReadFile(path)
		var pools map[string]map[string]seedanceAssetPool
		if err != nil || common.Unmarshal(data, &pools) != nil {
			return &AssetDispatchError{http.StatusServiceUnavailable, "asset_pool_unavailable"}
		}
		pool = pools[strconv.Itoa(info.ChannelId)][info.UsingGroup]
	}
	automatic := pool.AssetGroupID != ""
	if requested != nil {
		automatic = *requested
	}
	type source struct {
		media *MediaURL
		kind  string
		id    string
	}
	var sources []source
	for _, content := range payload.Content {
		for _, item := range []source{{media: content.ImageURL, kind: "Image"}, {media: content.VideoURL, kind: "Video"}, {media: content.AudioURL, kind: "Audio"}} {
			if item.media == nil {
				continue
			}
			uri, err := url.Parse(item.media.URL)
			if err != nil || strings.EqualFold(uri.Scheme, "asset") {
				return &AssetDispatchError{http.StatusBadRequest, "use_managed_asset_sources"}
			}
			if !automatic {
				continue
			}
			if !strings.EqualFold(uri.Scheme, "https") || uri.User != nil || uri.Hostname() == "" {
				return &AssetDispatchError{http.StatusBadRequest, "asset_source_must_be_https"}
			}
			if pool.AssetGroupID == "" || pool.ProjectName == "" || !slices.Contains(pool.Endpoints, payload.Model) ||
				(!ravenzone && (pool.CredentialEnv == "" || !strings.HasPrefix(payload.Model, "ep-"))) {
				return &AssetDispatchError{http.StatusBadRequest, "asset_pool_not_configured_for_endpoint"}
			}
			if (uri.Port() != "" && uri.Port() != "443") || !slices.Contains(pool.SourceHosts, strings.ToLower(uri.Hostname())) {
				return &AssetDispatchError{http.StatusBadRequest, "asset_source_host_not_allowed"}
			}
			sources = append(sources, item)
		}
	}
	if len(sources) == 0 {
		return nil
	}
	if len(sources) > 50 {
		return &AssetDispatchError{http.StatusBadRequest, "too_many_assets"}
	}

	credentials := base.Credentials{
		AccessKeyID:     os.Getenv(pool.CredentialEnv + "_ACCESS_KEY_ID"),
		SecretAccessKey: os.Getenv(pool.CredentialEnv + "_SECRET_ACCESS_KEY"),
		SessionToken:    os.Getenv(pool.CredentialEnv + "_SESSION_TOKEN"),
		Region:          region,
		Service:         "ark",
	}
	sign := credentials.Sign
	if ravenzone {
		if strings.TrimSpace(info.ApiKey) == "" {
			return &AssetDispatchError{http.StatusServiceUnavailable, "asset_pool_unavailable"}
		}
		sign = func(req *http.Request) *http.Request {
			req.Header.Set("Authorization", "Bearer "+info.ApiKey)
			return req
		}
	} else if credentials.AccessKeyID == "" || credentials.SecretAccessKey == "" {
		return &AssetDispatchError{http.StatusServiceUnavailable, "asset_pool_unavailable"}
	}

	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for i := range sources {
		item := &sources[i]
		scope := []any{info.UserId, info.ChannelId, info.UsingGroup, pool.ProjectName, pool.AssetGroupID, item.kind, item.media.URL}
		if poolEnv != "BYTEPLUS_ASSET_POOLS_FILE" {
			scope = append(scope, assetURL)
		}
		identity, err := common.Marshal(scope)
		if err != nil {
			return &AssetDispatchError{http.StatusServiceUnavailable, "asset_pool_unavailable"}
		}
		sum := sha256.Sum256(identity)
		key := hex.EncodeToString(sum[:])
		asset, claimed, err := model.ClaimSeedanceAsset(ctx, key)
		if err != nil {
			return &AssetDispatchError{http.StatusServiceUnavailable, "asset_pool_unavailable"}
		}
		item.id = asset.AssetID
		if claimed {
			created, err := callSeedanceAsset(ctx, assetURL, sign, "CreateAsset", map[string]string{
				"GroupId": pool.AssetGroupID, "ProjectName": pool.ProjectName, "AssetType": item.kind, "URL": item.media.URL,
			})
			if err != nil || !validArkAssetID(created.ID) {
				// The import may have succeeded upstream. Never repeat its creation
				// automatically when the outcome is unknown.
				return &AssetDispatchError{http.StatusServiceUnavailable, "asset_import_unconfirmed"}
			}
			saveCtx, cancelSave := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			err = model.SetSeedanceAssetID(saveCtx, key, created.ID)
			cancelSave()
			if err != nil {
				return &AssetDispatchError{http.StatusServiceUnavailable, "asset_import_unconfirmed"}
			}
			item.id = created.ID
		}
		if !validArkAssetID(item.id) {
			return &AssetDispatchError{http.StatusConflict, "asset_import_pending"}
		}
	}

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		pending := false
		for i := range sources {
			item := &sources[i]
			if item.media == nil {
				continue
			}
			asset, err := callSeedanceAsset(ctx, assetURL, sign, "GetAsset", map[string]string{"Id": item.id, "ProjectName": pool.ProjectName})
			switch {
			case ctx.Err() != nil:
				return &AssetDispatchError{http.StatusConflict, "asset_review_pending"}
			case err != nil:
				return &AssetDispatchError{http.StatusServiceUnavailable, "asset_review_unavailable"}
			case asset.Status == "Active":
				item.media.URL = "asset://" + item.id
				item.media = nil
			case asset.Status == "Failed":
				return &AssetDispatchError{http.StatusUnprocessableEntity, "asset_review_failed"}
			case asset.Status == "Processing":
				pending = true
			default:
				return &AssetDispatchError{http.StatusServiceUnavailable, "asset_review_unavailable"}
			}
		}
		if !pending {
			return nil
		}
		select {
		case <-ctx.Done():
			return &AssetDispatchError{http.StatusConflict, "asset_review_pending"}
		case <-ticker.C:
		}
	}
}

func validArkAssetID(id string) bool {
	return strings.HasPrefix(id, "asset-") && strings.IndexFunc(id, func(c rune) bool {
		return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-')
	}) < 0
}

var seedanceAssetClient = &http.Client{
	Timeout:       13 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func callSeedanceAsset(ctx context.Context, endpoint string, authenticate func(*http.Request) *http.Request, action string, body map[string]string) (seedanceAsset, error) {
	data, err := common.Marshal(body)
	if err != nil {
		return seedanceAsset{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"?Action="+action+"&Version=2024-01-01", bytes.NewReader(data))
	if err != nil {
		return seedanceAsset{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := seedanceAssetClient.Do(authenticate(req))
	if err != nil {
		return seedanceAsset{}, err
	}
	defer resp.Body.Close()
	var envelope struct {
		Result           seedanceAsset
		ResponseMetadata struct {
			Error any
		}
	}
	if resp.StatusCode != http.StatusOK || common.DecodeJson(io.LimitReader(resp.Body, 1<<20), &envelope) != nil || envelope.ResponseMetadata.Error != nil {
		return seedanceAsset{}, errors.New("asset API rejected the request")
	}
	return envelope.Result, nil
}

// ResolveLibraryMedia resolves a customer's local IDs before any upstream asset import.
func ResolveLibraryMedia(ctx context.Context, userID int, content []ContentItem) (bool, error) {
	managed := false
	for _, item := range content {
		for kind, media := range map[string]*MediaURL{"image": item.ImageURL, "video": item.VideoURL, "audio": item.AudioURL} {
			if media == nil {
				continue
			}
			url, err := model.ResolveSeedanceLibraryURL(ctx, userID, kind, media.URL)
			if errors.Is(err, model.ErrSeedanceLibraryAssetUnavailable) {
				return false, &AssetDispatchError{http.StatusNotFound, "asset_not_found"}
			}
			if err != nil {
				return false, &AssetDispatchError{http.StatusServiceUnavailable, "asset_library_unavailable"}
			}
			managed = managed || url != media.URL
			media.URL = url
		}
	}
	return managed, nil
}

func isVolcengineAssetResource(baseURL string) bool {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	return err == nil && u.Scheme == "https" && strings.EqualFold(u.Host, "ark.cn-beijing.volces.com") && u.User == nil
}
