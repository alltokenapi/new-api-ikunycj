package modelink

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel/task/doubao"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
)

func (a *TaskAdaptor) validateUnifiedVideo(c *gin.Context, info *relaycommon.RelayInfo) *dto.TaskError {
	origin := info.OriginModelName
	queueModel, ok := unifiedSeedanceModels[origin]
	if !ok || c.Query("fal_webhook") != "" || c.ContentType() != "application/json" {
		return service.TaskErrorWrapperLocal(errors.New("use a supported Seedance model and a JSON request without a webhook"), "invalid_request", http.StatusBadRequest)
	}
	if _, ok := ratio_setting.GetModelPrice(origin, false); !ok {
		return service.TaskErrorWrapperLocal(errors.New("configure a fixed price for this unified video model"), "model_price_error", http.StatusBadRequest)
	}
	if taskErr := relaycommon.ValidateBasicTaskRequest(c, info, constant.TaskActionImageToVideo); taskErr != nil {
		return taskErr
	}
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	fields, suffix, err := seedanceVideoFields(c.Request.Context(), info.UserId, req)
	if err != nil {
		var assetErr *doubao.AssetDispatchError
		if errors.As(err, &assetErr) {
			return service.TaskErrorWrapperLocal(err, assetErr.Code, assetErr.Status)
		}
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	body, _, err := buildBody(profiles[queueModel], suffix, fields)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	a.queueModel, a.suffix, a.body, a.unifiedVideo = queueModel, suffix, body, true
	return nil
}

func seedanceVideoFields(ctx context.Context, userID int, req relaycommon.TaskSubmitReq) (map[string]json.RawMessage, string, error) {
	if req.InputReference != "" || req.Size != "" {
		return nil, "", errors.New("use HTTPS images or metadata.content for media and metadata.resolution for output size")
	}

	fields := map[string]any{"prompt": req.Prompt, "resolution": "720p"}
	for key, value := range req.Metadata {
		switch key {
		case "resolution", "duration", "generate_audio", "auto_create_assets":
			fields[key] = value
		case "ratio":
			if value != "adaptive" {
				fields["aspect_ratio"] = value
			}
		case "content":
			// Handled below, along with the top-level images.
		default:
			return nil, "", fmt.Errorf("unsupported video metadata: %s", key)
		}
	}
	if req.Seconds != "" {
		fields["duration"] = req.Seconds
	} else if req.Duration != 0 {
		fields["duration"] = req.Duration
	}

	var images, videos, audio []string
	var first, last string
	if raw, ok := req.Metadata["content"]; ok {
		data, err := common.Marshal(raw)
		if err != nil {
			return nil, "", err
		}
		var content []doubao.ContentItem
		if err := common.Unmarshal(data, &content); err != nil {
			return nil, "", err
		}
		for _, item := range content {
			switch {
			case item.Type == "text":
				// As with the native adapter, the top-level prompt is authoritative.
			case item.Type == "image_url" && item.ImageURL != nil && item.ImageURL.URL != "":
				switch item.Role {
				case "first_frame":
					if first != "" {
						return nil, "", errors.New("only one first frame is supported")
					}
					first = item.ImageURL.URL
				case "last_frame":
					if last != "" {
						return nil, "", errors.New("only one last frame is supported")
					}
					last = item.ImageURL.URL
				case "", "reference_image":
					images = append(images, item.ImageURL.URL)
				default:
					return nil, "", errors.New("unsupported image role")
				}
			case item.Type == "video_url" && item.VideoURL != nil && (item.Role == "" || item.Role == "reference_video"):
				videos = append(videos, item.VideoURL.URL)
			case item.Type == "audio_url" && item.AudioURL != nil && (item.Role == "" || item.Role == "reference_audio"):
				audio = append(audio, item.AudioURL.URL)
			default:
				return nil, "", errors.New("unsupported media in metadata.content")
			}
		}
	} else if len(req.Images) == 1 {
		first = req.Images[0]
		if first == "" {
			return nil, "", errors.New("image reference must be an HTTPS URL")
		}
	} else {
		images = req.Images
	}

	suffix := "/text-to-video"
	switch {
	case first != "" || last != "":
		if first == "" || len(images)+len(videos)+len(audio) != 0 {
			return nil, "", errors.New("first/last frames require a first frame and cannot be mixed with reference media")
		}
		suffix = "/image-to-video"
		fields["image_url"] = first
		if last != "" {
			fields["end_image_url"] = last
		}
	case len(images)+len(videos)+len(audio) > 0:
		suffix = "/reference-to-video"
		if len(images) > 0 {
			fields["image_urls"] = images
		}
		if len(videos) > 0 {
			fields["video_urls"] = videos
		}
		if len(audio) > 0 {
			fields["audio_urls"] = audio
		}
	}
	if suffix == "/text-to-video" {
		delete(fields, "auto_create_assets")
	} else if _, set := fields["auto_create_assets"]; !set {
		fields["auto_create_assets"] = true
	}

	managed := false
	resolve := func(kind, value string) (string, error) {
		resolved, err := model.ResolveSeedanceLibraryURL(ctx, userID, kind, value)
		if errors.Is(err, model.ErrSeedanceLibraryAssetUnavailable) {
			return "", &doubao.AssetDispatchError{Status: http.StatusNotFound, Code: "asset_not_found"}
		}
		if err != nil {
			return "", &doubao.AssetDispatchError{Status: http.StatusServiceUnavailable, Code: "asset_library_unavailable"}
		}
		managed = managed || resolved != value
		return resolved, nil
	}
	result := make(map[string]json.RawMessage, len(fields))
	for key, value := range fields {
		switch key {
		case "image_url", "end_image_url":
			resolved, err := resolve("image", value.(string))
			if err != nil {
				return nil, "", err
			}
			value = resolved
		case "image_urls", "video_urls", "audio_urls":
			kind := strings.TrimSuffix(key, "_urls")
			refs := value.([]string)
			resolved := make([]string, 0, len(refs))
			for _, ref := range refs {
				source, err := resolve(kind, ref)
				if err != nil {
					return nil, "", err
				}
				resolved = append(resolved, source)
			}
			value = resolved
		}
		data, err := common.Marshal(value)
		if err != nil {
			return nil, "", err
		}
		result[key] = data
	}
	if managed {
		result["auto_create_assets"] = json.RawMessage("true")
	}
	return result, suffix, nil
}

func (a *TaskAdaptor) unifiedVideoBilling(modelName string) map[string]float64 {
	resolution, _ := a.body["resolution"].(string)
	videos, _ := a.body["video_urls"].([]string)
	ratio, ok := doubao.GetVideoInputRatio(modelName, resolution, len(videos) != 0)
	if !ok || ratio == 1 {
		return nil
	}
	return map[string]float64{"video_input": ratio}
}
