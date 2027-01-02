package jsplugin

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
)

func measureReferenceVideos(ctx context.Context, probe func(context.Context, string) (float64, error), urls []string, maxPerClip, maxTotal float64) (float64, error) {
	if len(urls) == 0 {
		return 0, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if probe == nil {
		probe = service.ReferenceVideoDuration
	}
	var total float64
	cache := make(map[string]float64)
	for i, address := range urls {
		seconds, ok := cache[address]
		if !ok {
			var err error
			seconds, err = probe(ctx, address)
			if err != nil {
				return 0, fmt.Errorf("reference video %d: %w", i+1, err)
			}
			cache[address] = seconds
		}
		if math.IsNaN(seconds) || seconds <= 0 || seconds > maxPerClip {
			return 0, fmt.Errorf("reference video %d exceeds %.0f seconds", i+1, maxPerClip)
		}
		total += seconds
		if total > maxTotal {
			return 0, fmt.Errorf("reference videos exceed %.0f seconds total", maxTotal)
		}
	}
	return total, nil
}

const seedance720pBase = 0.2312

// The price anchor is the official 5-second 720p example ($1.156).
// The per-tier estimates use the corresponding official five-second examples.
func seedanceVideoCharge(resolution string, outputSeconds int, referenceSeconds float64) (estimateMultiplier, tokenRate float64) {
	estimate, withoutVideo, withVideo := 1.156, 10.70, 6.40
	switch resolution {
	case "480p":
		estimate = 0.514
	case "1080p":
		estimate, withoutVideo, withVideo = 2.843, 11.70, 7.00
	case "4k":
		estimate, withoutVideo, withVideo = 4.568, 4.70, 2.90
	}
	seconds := float64(outputSeconds)
	tokenRate = withoutVideo
	if referenceSeconds > 0 {
		// Four seconds is the floor in the public examples. The final
		// completion-token count includes the provider's actual minimum.
		seconds += math.Max(4, referenceSeconds)
		tokenRate = withVideo
	}
	return (estimate / 5 / seedance720pBase) * seconds * (tokenRate / withoutVideo), tokenRate
}

// One attempt owns both the outbound parameters and the reservation inputs.
// A retry may select a provider with a different wire format.
type mediaSubmission struct {
	body                        map[string]any
	ratios                      map[string]float64
	tokenRate, referenceSeconds float64
	standardSecondUSD           float64
}

func (m *mediaSubmission) estimate(info *relaycommon.RelayInfo) map[string]float64 {
	if info.PriceData.ModelPrice > 0 {
		if m.tokenRate > 0 {
			info.VideoTokenUSDPerMillion = m.tokenRate * info.PriceData.ModelPrice / seedance720pBase
		} else {
			info.VideoSecondUSD = info.PriceData.ModelPrice * m.ratios["resolution"]
			info.ReferenceVideoSeconds = m.referenceSeconds
			info.VideoStandardSecondUSD = m.standardSecondUSD
		}
	}
	return m.ratios
}

func prepareVideoSubmission(c *gin.Context, info *relaycommon.RelayInfo, probe func(context.Context, string) (float64, error)) (*mediaSubmission, error) {
	arts := constant.IsArtsMCPResource(info.ChannelBaseUrl)
	japan := info.ChannelType == constant.ChannelTypeAli && constant.IsWanJapanResource(info.ChannelBaseUrl)
	if !arts && !japan && !constant.IsWanAPIResource(info.ChannelBaseUrl) {
		return nil, nil
	}
	name := info.OriginModelName
	prime, wan := wanPricingTier(name)
	seedance := arts && name == artsSeedance25
	if (!wan && !seedance) || info.Action == constant.TaskActionRemix {
		return nil, nil
	}
	// Use the decoded payload for shared plugin protocols. Legacy video routes
	// have no decoder, so read the gateway's reusable (potentially rewritten) body.
	var body map[string]any
	if decoded, ok := c.Get("task_request"); ok && !isBasicTaskRequest(decoded) {
		raw, err := common.Marshal(decoded)
		if err != nil {
			return nil, err
		}
		if err = common.Unmarshal(raw, &body); err != nil {
			return nil, err
		}
	} else if err := common.UnmarshalBodyReusable(c, &body); err != nil {
		return nil, err
	}
	if body == nil {
		return nil, fmt.Errorf("expected a video request object")
	}
	if strings.HasPrefix(c.ContentType(), "multipart/") {
		return nil, fmt.Errorf("use a JSON request with media URLs for this model")
	}
	if c.Request.URL.Path == constant.ArkVideoTaskPath {
		if err := unpackArkMedia(body); err != nil {
			return nil, err
		}
	}
	for _, key := range []string{"metadata", "parameters", "input", "content"} {
		if body[key] != nil {
			return nil, fmt.Errorf("use top-level video fields instead of %s", key)
		}
	}
	if prompt, _ := body["prompt"].(string); strings.TrimSpace(prompt) == "" {
		return nil, fmt.Errorf("prompt is required")
	}
	if japan {
		expected := "wan3.0-video"
		if prime {
			expected += "-prime"
		}
		if info.UpstreamModelName != expected {
			return nil, fmt.Errorf("Wan channel must map this model to %s", expected)
		}
		if body["auto_duration"] == true || body["media"] != nil {
			return nil, fmt.Errorf("use fixed duration and top-level reference fields")
		}
	}
	body["model"] = name
	var req relaycommon.TaskSubmitReq
	var err error
	var media mediaSubmission
	if seedance {
		body, req, err = parseArtsSeedance(body)
		if err != nil {
			return nil, err
		}
		videos, _ := body["videos"].([]seedanceMedia)
		urls := make([]string, len(videos))
		for i, v := range videos {
			urls[i] = v.URL
		}
		seconds, err := measureReferenceVideos(c.Request.Context(), probe, urls, 30, 30)
		if err != nil {
			return nil, err
		}
		resolution, _ := body["resolution"].(string)
		estimate, rate := seedanceVideoCharge(resolution, req.Duration, seconds)
		media.ratios = map[string]float64{"video_estimate": estimate}
		media.tokenRate = rate
	} else {
		if value, exists := body["seconds"]; exists {
			body["seconds"] = fmt.Sprint(value)
		}
		if value, exists := body["duration"]; exists {
			n, err := strconv.Atoi(fmt.Sprint(value))
			if err != nil || n < 2 || n > 30 {
				return nil, fmt.Errorf("Wan duration must be 2 to 30 seconds")
			}
			body["duration"] = n
		}
		raw, err := common.Marshal(body)
		if err != nil {
			return nil, err
		}
		if err = common.Unmarshal(raw, &req); err != nil {
			return nil, err
		}
		for _, image := range []string{req.InputReference, req.Image} {
			if image != "" {
				if len(req.Images) > 0 {
					return nil, fmt.Errorf("use only one image field")
				}
				req.Images = []string{image}
			}
		}
		terms, err := resolveWanVideoTerms(req, body)
		if err != nil {
			return nil, err
		}
		inputs, err := normalizeWanInputs(req, body)
		if err != nil {
			return nil, err
		}
		urls, _ := inputs["reference_videos"].([]string)
		seconds, err := measureReferenceVideos(c.Request.Context(), probe, urls, 15, min(15, float64(30-terms.duration)))
		if err != nil {
			return nil, err
		}
		media.ratios = terms.billingRatios(prime)
		media.ratios["seconds"] += seconds
		media.referenceSeconds = seconds
		if japan {
			body = dashScopeWanBody(body, inputs)
			if prime {
				standard := "wan3.0"
				if strings.HasSuffix(name, "-nsfw") {
					standard = "wan3.0-video-nsfw"
				}
				if base, ok := ratio_setting.GetModelPrice(standard, false); ok && base > 0 {
					media.standardSecondUSD = base * terms.billingRatios(false)["resolution"]
				}
			}
		} else if arts {
			applyArtsMCPWanInputs(body, inputs)
			delete(body, "seconds")
			delete(body, "size")
		} else {
			body = inputs
			body["prompt"] = req.Prompt
		}
		terms.apply(body)
	}
	if constant.IsVideoTaskSubmissionPath(c.Request.URL.Path) {
		switch {
		case media.referenceSeconds > 0 || body["videos"] != nil || body["reference_images"] != nil || body["omni_reference_task_type"] != nil:
			info.Action = constant.TaskActionReferenceToVideo
		case len(req.Images) == 2 || body["last_frame"] != nil:
			info.Action = constant.TaskActionFirstTailToVideo
		case len(req.Images) > 0 || body["first_frame"] != nil || body["images"] != nil:
			info.Action = constant.TaskActionImageToVideo
		default:
			info.Action = constant.TaskActionTextToVideo
		}
	}
	delete(body, "callback_url")
	media.body = body
	c.Set("task_request", req)
	return &media, nil
}

// The Ark middleware has already combined the text items into the prompt.
func unpackArkMedia(body map[string]any) error {
	meta, ok := body["metadata"].(map[string]any)
	if !ok {
		return fmt.Errorf("expected Ark metadata")
	}
	for _, name := range []string{"duration", "resolution", "ratio", "generate_audio"} {
		if v, found := meta[name]; found {
			body[name] = v
		}
	}
	content, ok := meta["content"].([]any)
	if !ok {
		return fmt.Errorf("expected Ark content")
	}
	for _, item := range content {
		part, _ := item.(map[string]any)
		kind, _ := part["type"].(string)
		if kind == "text" {
			continue
		}
		field := map[string]string{"image_url": "images", "video_url": "videos", "audio_url": "audios"}[kind]
		if field == "" {
			return fmt.Errorf("unsupported Ark media")
		}
		ref, _ := part[kind].(map[string]any)
		role, _ := part["role"].(string)
		if role == "" {
			role = "reference_" + strings.TrimSuffix(kind, "_url")
		}
		list, _ := body[field].([]any)
		body[field] = append(list, map[string]any{"url": ref["url"], "role": role})
	}
	delete(body, "metadata")
	return nil
}
