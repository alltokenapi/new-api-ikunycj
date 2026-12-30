package sora

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
)

func wanGenerationURL(base, upstreamModel string) (string, error) {
	switch upstreamModel {
	case "wan3.0-video", "wan3.0-video-prime":
		return strings.TrimRight(base, "/") + "/wan/v1/" + upstreamModel + "/generation", nil
	default:
		return "", fmt.Errorf("unsupported WanAPI upstream model %q", upstreamModel)
	}
}

func buildWanBody(c *gin.Context, info *relaycommon.RelayInfo) (io.Reader, error) {
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return nil, err
	}
	var input map[string]any
	if err := common.UnmarshalBodyReusable(c, &input); err != nil {
		return nil, err
	}
	body := map[string]any{"prompt": req.Prompt, "nsfw_checker": true}
	for _, field := range []string{"first_frame", "last_frame", "reference_images", "reference_videos", "reference_audios", "resolution", "ratio", "audio", "seed", "prompt_extend", "file", "link"} {
		if value, ok := input[field]; ok {
			body[field] = value
		}
	}
	if len(req.Images) != 0 {
		if _, specified := body["first_frame"]; specified || body["reference_images"] != nil {
			return nil, fmt.Errorf("use either images or native image fields")
		}
		body["reference_images"] = req.Images
	}
	duration := req.Duration
	if req.Seconds != "" {
		duration, err = strconv.Atoi(req.Seconds)
		if err != nil {
			return nil, fmt.Errorf("invalid video duration")
		}
	}
	if duration == 0 {
		duration = 5
	}
	if duration < 2 || duration > 30 {
		return nil, fmt.Errorf("WanAPI duration must be between 2 and 30 seconds")
	}
	body["duration"] = duration
	if req.Size != "" && body["resolution"] == nil {
		switch req.Size {
		case "480p", "720p", "1080p":
			body["resolution"] = req.Size
		case "1280x720", "720x1280":
			body["resolution"] = "720p"
			if body["ratio"] == nil {
				body["ratio"] = "16:9"
				if req.Size == "720x1280" {
					body["ratio"] = "9:16"
				}
			}
		default:
			return nil, fmt.Errorf("unsupported WanAPI video size %q", req.Size)
		}
	}
	switch info.OriginModelName {
	case "wan3.0-video-nsfw", "wan3.0-video-prime-nsfw":
		body["nsfw_checker"] = false
	}
	data, err := common.Marshal(body)
	return bytes.NewReader(data), err
}

type wanResponse struct {
	TaskInfo struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	} `json:"task_info"`
	Videos []string `json:"videos"`
}

func parseWanResponse(data []byte) (wanResponse, error) {
	var payload wanResponse
	if err := common.Unmarshal(data, &payload); err != nil {
		return payload, err
	}
	if payload.TaskInfo.ID == "" {
		return payload, fmt.Errorf("missing WanAPI task ID")
	}
	return payload, nil
}

func parseWanResult(data []byte) (*relaycommon.TaskInfo, error) {
	payload, err := parseWanResponse(data)
	if err != nil {
		return nil, err
	}
	result := &relaycommon.TaskInfo{TaskID: payload.TaskInfo.ID}
	switch payload.TaskInfo.Status {
	case "pending":
		result.Status = model.TaskStatusQueued
	case "processing":
		result.Status = model.TaskStatusInProgress
	case "completed":
		if len(payload.Videos) == 0 || payload.Videos[0] == "" {
			return nil, fmt.Errorf("missing WanAPI video URL")
		}
		result.Status, result.Url = model.TaskStatusSuccess, payload.Videos[0]
	case "failed":
		result.Status, result.Reason = model.TaskStatusFailure, "upstream video generation failed"
	default:
		return nil, fmt.Errorf("unknown WanAPI task status %q", payload.TaskInfo.Status)
	}
	return result, nil
}
