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
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/base"
)

type bytePlusPool struct {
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

type bytePlusAsset struct {
	ID     string `json:"Id"`
	Status string `json:"Status"`
}

func dispatchBytePlusAssets(ctx context.Context, info *relaycommon.RelayInfo, payload *requestPayload, requested *bool) error {
	var pool bytePlusPool
	if path := os.Getenv("BYTEPLUS_ASSET_POOLS_FILE"); path != "" {
		data, err := os.ReadFile(path)
		var pools map[string]map[string]bytePlusPool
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
			if pool.AssetGroupID == "" || pool.ProjectName == "" || pool.CredentialEnv == "" ||
				!strings.HasPrefix(payload.Model, "ep-") || !slices.Contains(pool.Endpoints, payload.Model) {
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
		Region:          "ap-southeast-1",
		Service:         "ark",
	}
	if credentials.AccessKeyID == "" || credentials.SecretAccessKey == "" {
		return &AssetDispatchError{http.StatusServiceUnavailable, "asset_pool_unavailable"}
	}

	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for i := range sources {
		item := &sources[i]
		identity, err := common.Marshal([]any{info.UserId, info.ChannelId, info.UsingGroup, pool.ProjectName, pool.AssetGroupID, item.kind, item.media.URL})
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
			created, err := callBytePlusAsset(ctx, credentials, "CreateAsset", map[string]string{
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
			asset, err := callBytePlusAsset(ctx, credentials, "GetAsset", map[string]string{"Id": item.id, "ProjectName": pool.ProjectName})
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

var bytePlusAssetClient = &http.Client{
	Timeout:       7 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func callBytePlusAsset(ctx context.Context, credentials base.Credentials, action string, body map[string]string) (bytePlusAsset, error) {
	data, err := common.Marshal(body)
	if err != nil {
		return bytePlusAsset{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://ark.ap-southeast-1.byteplusapi.com/?Action="+action+"&Version=2024-01-01", bytes.NewReader(data))
	if err != nil {
		return bytePlusAsset{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := bytePlusAssetClient.Do(credentials.Sign(req))
	if err != nil {
		return bytePlusAsset{}, err
	}
	defer resp.Body.Close()
	var envelope struct {
		Result           bytePlusAsset
		ResponseMetadata struct {
			Error any
		}
	}
	if resp.StatusCode != http.StatusOK || common.DecodeJson(io.LimitReader(resp.Body, 1<<20), &envelope) != nil || envelope.ResponseMetadata.Error != nil {
		return bytePlusAsset{}, errors.New("asset API rejected the request")
	}
	return envelope.Result, nil
}
