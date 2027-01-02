package jsplugin

import (
	"fmt"
	"slices"
	"strconv"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
)

const artsSeedance25 = "dreamina-seedance-2-5-260628"

type seedanceMedia struct {
	URL  string `json:"url"`
	Role string `json:"role"`
}

func parseArtsSeedance(body map[string]any) (map[string]any, relaycommon.TaskSubmitReq, error) {
	var req relaycommon.TaskSubmitReq
	req.Model, _ = body["model"].(string)
	req.Prompt, _ = body["prompt"].(string)
	req.CallbackURL, _ = body["callback_url"].(string)
	if body["draft_task_id"] != nil || body["size"] != nil {
		return nil, req, fmt.Errorf("use resolution and reference media instead of size or draft_task_id")
	}
	for _, field := range []string{"generate_audio", "watermark", "return_last_frame", "web_search", "draft", "camera_fixed"} {
		if val, exists := body[field]; exists {
			if _, ok := val.(bool); !ok {
				return nil, req, fmt.Errorf("%s must be a boolean", field)
			}
		}
	}
	for field, choices := range map[string][]string{
		"resolution":               {"480p", "720p", "1080p", "4k"},
		"ratio":                    {"adaptive", "16:9", "9:16", "21:9", "4:3", "3:4", "1:1"},
		"output_format":            {"mp4", "mov"},
		"omni_reference_task_type": {"auto", "reference", "extend"},
	} {
		if val, exists := body[field]; exists {
			value, ok := val.(string)
			if !ok || !slices.Contains(choices, value) {
				return nil, req, fmt.Errorf("invalid %s", field)
			}
		}
	}
	for _, alias := range []string{"image", "input_reference"} {
		if value, ok := body[alias]; ok {
			if body["first_frame"] != nil {
				return nil, req, fmt.Errorf("use only one first frame field")
			}
			body["first_frame"] = value
			delete(body, alias)
		}
	}
	duration := 5
	for _, field := range []string{"duration", "seconds"} {
		if val, exists := body[field]; exists {
			n, err := strconv.Atoi(fmt.Sprint(val))
			if err != nil || n < 4 || n > 30 || (field == "seconds" && body["duration"] != nil && n != duration) {
				return nil, req, fmt.Errorf("duration must be 4 to 30 seconds and agree with seconds")
			}
			duration = n
		}
	}
	req.Duration = duration
	body["duration"] = duration
	delete(body, "seconds")

	frames := map[string]bool{}
	referenceCount := 0
	for _, spec := range []struct {
		target, alias, role string
		max                 int
	}{
		{"images", "reference_images", "reference_image", 30},
		{"videos", "reference_videos", "reference_video", 10},
		{"audios", "reference_audios", "reference_audio", 10},
	} {
		list, err := seedanceMediaList(body, spec.target, spec.alias, spec.role, spec.max)
		if err != nil {
			return nil, req, err
		}
		if spec.target == "images" {
			for _, role := range []string{"first_frame", "last_frame"} {
				if value, ok := body[role]; ok {
					address, ok := value.(string)
					if !ok || !wanMediaURL(address) {
						return nil, req, fmt.Errorf("%s must be an HTTP(S) URL", role)
					}
					list = append(list, seedanceMedia{address, role})
					delete(body, role)
				}
			}
		}
		for _, media := range list {
			switch media.Role {
			case "first_frame", "last_frame":
				if frames[media.Role] {
					return nil, req, fmt.Errorf("duplicate %s", media.Role)
				}
				frames[media.Role] = true
			default:
				referenceCount++
			}
		}
		if len(list) > 0 {
			body[spec.target] = list
		} else {
			delete(body, spec.target)
		}
		delete(body, spec.alias)
	}
	if frames["last_frame"] && !frames["first_frame"] {
		return nil, req, fmt.Errorf("last_frame requires first_frame")
	}
	if frames["first_frame"] {
		if referenceCount > 0 || (body["ratio"] != nil && body["ratio"] != "adaptive") {
			return nil, req, fmt.Errorf("first-frame generation requires adaptive ratio and no reference media")
		}
		body["ratio"] = "adaptive"
	}
	mode, _ := body["omni_reference_task_type"].(string)
	switch mode {
	case "", "auto", "reference":
	case "extend":
		if body["videos"] == nil || (body["ratio"] != nil && body["ratio"] != "adaptive") {
			return nil, req, fmt.Errorf("extend requires a reference video and adaptive ratio")
		}
		body["ratio"] = "adaptive"
	default:
		return nil, req, fmt.Errorf("only auto, reference and fixed-duration extend are supported")
	}
	if mode == "" && referenceCount > 0 {
		body["omni_reference_task_type"] = "reference"
	}
	if value, exists := body["audio"]; exists {
		flag, ok := value.(bool)
		if !ok || (body["generate_audio"] != nil && body["generate_audio"] != flag) {
			return nil, req, fmt.Errorf("audio must be a boolean and agree with generate_audio")
		}
		body["generate_audio"] = flag
		delete(body, "audio")
	}
	if body["draft"] == true {
		if body["resolution"] != nil && body["resolution"] != "480p" {
			return nil, req, fmt.Errorf("draft requires 480p resolution")
		}
		body["resolution"] = "480p"
	}
	if body["resolution"] == nil {
		body["resolution"] = "720p"
	}
	return body, req, nil
}

func seedanceMediaList(body map[string]any, field, alias, defaultRole string, limit int) ([]seedanceMedia, error) {
	value, exists := body[field]
	fromReference := false
	for _, name := range []string{alias, "image_urls"} {
		if name == "image_urls" && field != "images" {
			continue
		}
		if alternative, present := body[name]; present {
			if exists {
				return nil, fmt.Errorf("use only one input field for %s", field)
			}
			value, exists, fromReference = alternative, true, name == alias
			delete(body, name)
		}
	}
	if !exists {
		return nil, nil
	}
	list, ok := value.([]any)
	if !ok || len(list) > limit {
		return nil, fmt.Errorf("%s must be an array of up to %d items", field, limit)
	}
	out := make([]seedanceMedia, 0, len(list))
	for i, item := range list {
		media := seedanceMedia{Role: defaultRole}
		switch v := item.(type) {
		case string:
			media.URL = v
			if field == "images" && !fromReference && len(list) <= 2 {
				media.Role = []string{"first_frame", "last_frame"}[i]
			}
		case map[string]any:
			media.URL, _ = v["url"].(string)
			if role, ok := v["role"].(string); ok {
				media.Role = role
			} else if role, ok := v["type"].(string); ok {
				media.Role = role
			}
		}
		if !wanMediaURL(media.URL) || (media.Role != defaultRole &&
			(field != "images" || fromReference || (media.Role != "first_frame" && media.Role != "last_frame"))) {
			return nil, fmt.Errorf("%s contains an invalid URL or media role", field)
		}
		out = append(out, media)
	}
	return out, nil
}
