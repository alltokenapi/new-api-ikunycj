package jsplugin

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
)

// normalizeWanInputs gives both providers the same frame and reference semantics.
func normalizeWanInputs(req relaycommon.TaskSubmitReq, input map[string]any) (map[string]any, error) {
	out := make(map[string]any)
	for _, key := range []string{"first_frame", "last_frame", "file", "link"} {
		if value, exists := input[key]; exists {
			address, ok := value.(string)
			if !ok || !wanMediaURL(address) {
				return nil, fmt.Errorf("%s must be an HTTP(S) URL", key)
			}
			out[key] = address
		}
	}
	for _, field := range []struct {
		name, alias string
		max         int
	}{
		{"reference_images", "", 10}, {"reference_videos", "videos", 5}, {"reference_audios", "audios", 5},
	} {
		value, exists := input[field.name]
		if alias, present := input[field.alias]; field.alias != "" && present {
			if exists {
				return nil, fmt.Errorf("use either %s or %s", field.name, field.alias)
			}
			value, exists = alias, true
		}
		if !exists {
			continue
		}
		array, ok := value.([]any)
		if !ok || len(array) > field.max {
			return nil, fmt.Errorf("%s must be an array of up to %d HTTP(S) URLs", field.name, field.max)
		}
		urls := make([]string, 0, len(array))
		for _, value := range array {
			address, ok := value.(string)
			if !ok || !wanMediaURL(address) {
				return nil, fmt.Errorf("%s must contain HTTP(S) URLs", field.name)
			}
			urls = append(urls, address)
		}
		if len(urls) > 0 {
			out[field.name] = urls
		}
	}
	if len(req.Images) != 0 {
		if out["first_frame"] != nil || out["last_frame"] != nil || out["reference_images"] != nil {
			return nil, fmt.Errorf("images cannot be combined with frame or reference image fields")
		}
		for _, image := range req.Images {
			if !wanMediaURL(image) {
				return nil, fmt.Errorf("images must contain HTTP(S) URLs")
			}
		}
		switch len(req.Images) {
		case 1:
			out["first_frame"] = req.Images[0]
		case 2:
			out["first_frame"], out["last_frame"] = req.Images[0], req.Images[1]
		default:
			if len(req.Images) > 10 {
				return nil, fmt.Errorf("at most 10 reference images are allowed")
			}
			out["reference_images"] = req.Images
		}
	}
	if out["last_frame"] != nil && out["first_frame"] == nil {
		return nil, fmt.Errorf("last_frame requires first_frame")
	}
	if out["first_frame"] != nil && (out["reference_images"] != nil || out["reference_videos"] != nil || out["reference_audios"] != nil || out["file"] != nil || out["link"] != nil) {
		return nil, fmt.Errorf("frame inputs cannot be combined with reference inputs")
	}
	if out["file"] != nil && out["link"] != nil {
		return nil, fmt.Errorf("use either file or link")
	}

	for _, key := range []string{"audio", "generate_audio", "prompt_extend"} {
		if value, exists := input[key]; exists {
			flag, ok := value.(bool)
			if !ok {
				return nil, fmt.Errorf("%s must be a boolean", key)
			}
			target := key
			if key == "generate_audio" {
				target = "audio"
			}
			if previous, present := out[target]; present && previous != flag {
				return nil, fmt.Errorf("audio and generate_audio must agree")
			}
			out[target] = flag
		}
	}
	if value, exists := input["ratio"]; exists {
		ratio, _ := value.(string)
		switch ratio {
		case "adaptive", "16:9", "9:16", "4:3", "3:4", "1:1":
			out["ratio"] = value
		default:
			return nil, fmt.Errorf("unsupported Wan aspect ratio")
		}
	}
	if value, exists := input["seed"]; exists {
		number, ok := value.(float64)
		if !ok || number < 0 || number > 2147483647 || number != float64(int64(number)) {
			return nil, fmt.Errorf("seed must be an integer from 0 to 2147483647")
		}
		out["seed"] = number
	}
	return out, nil
}

func wanMediaURL(address string) bool {
	u, err := url.Parse(address)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
}

func applyArtsMCPWanInputs(body, input map[string]any) {
	for _, key := range []string{"images", "image", "input_reference", "first_frame", "last_frame", "reference_images", "reference_videos", "reference_audios", "videos", "audios", "file", "link", "audio", "generate_audio", "nsfw_checker"} {
		delete(body, key)
	}

	type media struct {
		URL  string `json:"url"`
		Role string `json:"role"`
	}
	for _, field := range []struct{ target, key, role string }{
		{"images", "first_frame", "first_frame"}, {"images", "last_frame", "last_frame"},
		{"images", "reference_images", "reference_image"}, {"videos", "reference_videos", "reference_video"},
		{"audios", "reference_audios", "reference_audio"}, {"files", "file", "file"}, {"links", "link", "link"},
	} {
		items, _ := body[field.target].([]media)
		switch value := input[field.key].(type) {
		case string:
			items = append(items, media{value, field.role})
		case []string:
			for _, address := range value {
				items = append(items, media{address, field.role})
			}
		}
		if len(items) > 0 {
			body[field.target] = items
		}
	}
	if audio, present := input["audio"]; present {
		body["generate_audio"] = audio
	}
}

type wanVideoTerms struct {
	duration   int
	resolution string
	ratio      string
}

func wanPricingTier(model string) (prime, supported bool) {
	switch model {
	case "wan3.0", "wan3.0-video", "wan3.0-video-nsfw":
		return false, true
	case "wan3.0-video-prime", "wan3.0-video-prime-nsfw":
		return true, true
	default:
		return false, false
	}
}

func resolveWanVideoTerms(req relaycommon.TaskSubmitReq, input map[string]any) (wanVideoTerms, error) {
	terms := wanVideoTerms{duration: req.Duration}
	if req.Seconds != "" {
		seconds, err := strconv.Atoi(req.Seconds)
		if err != nil || seconds < 2 || seconds > 30 || (req.Duration != 0 && req.Duration != seconds) {
			return terms, fmt.Errorf("seconds and duration must agree and be between 2 and 30")
		}
		terms.duration = seconds
	}
	if terms.duration == 0 {
		terms.duration = 5
	}
	if terms.duration < 2 || terms.duration > 30 {
		return terms, fmt.Errorf("Wan video duration must be between 2 and 30 seconds")
	}
	if value, exists := input["resolution"]; exists {
		resolution, ok := value.(string)
		if !ok || strings.TrimSpace(resolution) == "" {
			return terms, fmt.Errorf("resolution must be 480p, 720p or 1080p")
		}
		terms.resolution = strings.ToLower(strings.TrimSpace(resolution))
	} else {
		switch strings.ToLower(strings.TrimSpace(req.Size)) {
		case "":
			terms.resolution = "1080p"
		case "1280x720":
			terms.resolution, terms.ratio = "720p", "16:9"
		case "720x1280":
			terms.resolution, terms.ratio = "720p", "9:16"
		case "1920x1080":
			terms.resolution, terms.ratio = "1080p", "16:9"
		case "1080x1920":
			terms.resolution, terms.ratio = "1080p", "9:16"
		default:
			terms.resolution = strings.ToLower(strings.TrimSpace(req.Size))
		}
	}
	switch terms.resolution {
	case "480p", "720p", "1080p":
		return terms, nil
	default:
		return terms, fmt.Errorf("resolution must be 480p, 720p or 1080p")
	}
}

func (t wanVideoTerms) apply(body map[string]any) {
	body["duration"] = t.duration
	body["resolution"] = t.resolution
	if t.ratio != "" && body["ratio"] == nil {
		body["ratio"] = t.ratio
	}
}

func (t wanVideoTerms) billingRatios(prime bool) map[string]float64 {
	ratio := 1.0
	switch t.resolution {
	case "720p":
		ratio = 2
		if prime {
			ratio = 140.0 / 68
		}
	case "1080p":
		ratio = 4
		if prime {
			ratio = 280.0 / 68
		}
	}
	return map[string]float64{"seconds": float64(t.duration), "resolution": ratio}
}

// Project only validated gateway fields into the Alibaba plugin. In particular,
// a client cannot replace media or duration via vendor metadata after pricing.
func dashScopeWanBody(request, inputs map[string]any) map[string]any {
	body := map[string]any{"prompt": request["prompt"], "model": request["model"]}
	for _, key := range []string{"negative_prompt", "watermark"} {
		if v, ok := request[key]; ok {
			body[key] = v
		}
	}
	for _, key := range []string{"seed", "ratio", "prompt_extend", "audio"} {
		if v, ok := inputs[key]; ok {
			body[key] = v
		}
	}
	var media []map[string]string
	for _, key := range []string{"first_frame", "last_frame", "reference_images", "reference_videos", "reference_audios", "file", "link"} {
		role := strings.TrimSuffix(key, "s")
		switch v := inputs[key].(type) {
		case string:
			media = append(media, map[string]string{"type": role, "url": v})
		case []string:
			for _, address := range v {
				media = append(media, map[string]string{"type": role, "url": address})
			}
		}
	}
	if len(media) > 0 {
		body["media"] = media
	}
	return body
}
