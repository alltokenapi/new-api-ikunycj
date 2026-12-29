package modelink

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/relay/channel"
	"github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
)

type TaskAdaptor struct {
	taskcommon.BaseBilling
	path         string
	queueModel   string
	unifiedVideo bool
	suffix       string
	body         map[string]any
	seconds      int
	dashscope    bool
}

func (*TaskAdaptor) Init(*relaycommon.RelayInfo) {}
func (*TaskAdaptor) GetChannelName() string      { return "Modelink" }

func (a *TaskAdaptor) ValidateRequestAndSetAction(c *gin.Context, info *relaycommon.RelayInfo) *dto.TaskError {
	if constant.IsVideoTaskSubmissionPath(c.Request.URL.Path) {
		return a.validateUnifiedVideo(c, info)
	}
	modelName, suffix, ok := Submission(c.Param("queue_path"))
	if !ok || modelName != info.OriginModelName || c.Query("fal_webhook") != "" || c.ContentType() != "application/json" {
		return service.TaskErrorWrapperLocal(errors.New("use a supported Modelink queue route with JSON and without a webhook"), "invalid_request", http.StatusBadRequest)
	}
	if _, ok := ratio_setting.GetModelPrice(modelName, true); !ok {
		return service.TaskErrorWrapperLocal(errors.New("configure a Modelink model price before enabling this route"), "model_price_error", http.StatusBadRequest)
	}
	var fields map[string]json.RawMessage
	if err := common.UnmarshalBodyReusable(c, &fields); err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	body, seconds, err := buildBody(profiles[modelName], suffix, fields)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	a.body, a.seconds, a.suffix, a.queueModel = body, seconds, suffix, modelName
	info.Action = constant.TaskActionImageToVideo
	return nil
}

func buildBody(p profile, suffix string, fields map[string]json.RawMessage) (map[string]any, int, error) {
	body := make(map[string]any)
	stringField := func(key string) (string, error) {
		var value string
		err := common.Unmarshal(fields[key], &value)
		return value, err
	}
	prompt, err := stringField("prompt")
	if err != nil || strings.TrimSpace(prompt) == "" {
		return nil, 0, errors.New("prompt is required")
	}
	body["prompt"] = strings.TrimSpace(prompt)
	seconds := 0
	if p.image {
		body["num_images"] = 1
	} else {
		seconds = 5
	}
	if len(p.resolutions) > 0 {
		body["resolution"] = p.resolutions[0]
	}
	for key, raw := range fields {
		switch {
		case key == "prompt":
		case key == "num_images" && p.image:
			n, err := parseInt(raw)
			if err != nil || (n != 1 && !(n == 0 && len(p.resolutions) > 0)) {
				return nil, 0, errors.New("this model supports one image per task")
			}
		case key == "duration" && !p.image:
			seconds, err = parseInt(raw)
			if err != nil || seconds < p.minSeconds || seconds > p.maxSeconds {
				return nil, 0, fmt.Errorf("duration must be between %d and %d seconds", p.minSeconds, p.maxSeconds)
			}
		case key == "resolution" && len(p.resolutions) > 0:
			value, err := stringField(key)
			idx := -1
			for i, resolution := range p.resolutions {
				if strings.EqualFold(value, resolution) {
					idx = i
					break
				}
			}
			if err != nil || idx < 0 {
				return nil, 0, errors.New("unsupported resolution")
			}
			body[key] = p.resolutions[idx]
		case key == "aspect_ratio" && (!p.image || len(p.resolutions) > 0):
			value, err := stringField(key)
			if err != nil || value == "" {
				return nil, 0, errors.New("invalid aspect_ratio")
			}
			body[key] = value
		case key == "generate_audio" && (p.seedance || p.dashscope):
			var value *bool
			if err := common.Unmarshal(raw, &value); err != nil || value == nil {
				return nil, 0, errors.New("generate_audio must be boolean")
			}
			body[key] = *value
		case key == "auto_create_assets" && p.seedance && (suffix == "/reference-to-video" || suffix == "/image-to-video"):
			var value *bool
			if err := common.Unmarshal(raw, &value); err != nil || value == nil {
				return nil, 0, errors.New("auto_create_assets must be boolean")
			}
			body[key] = *value
		case suffix == "/image-to-video" && (key == "image_url" || key == "end_image_url"):
			ref, err := stringField(key)
			if err != nil || !httpsURL(ref) {
				return nil, 0, errors.New("image references must be HTTPS URLs")
			}
			body[key] = ref
		case (key == "image_urls" && suffix == "/edit") ||
			(suffix == "/reference-to-video" && (key == "image_urls" || key == "video_urls" || key == "audio_urls")):
			max := p.references
			if key != "image_urls" && p.references == 9 {
				max = 3
			} else if key != "image_urls" && p.references == 30 {
				max = 10
			} else if key != "image_urls" {
				max = 5
			}
			var refs []string
			if err := common.Unmarshal(raw, &refs); err != nil || len(refs) > max {
				return nil, 0, errors.New("invalid number of media references")
			}
			for _, ref := range refs {
				if !httpsURL(ref) {
					return nil, 0, errors.New("media references must be HTTPS URLs")
				}
			}
			body[key] = refs
		default:
			return nil, 0, fmt.Errorf("unsupported field: %s", key)
		}
	}
	images, _ := body["image_urls"].([]string)
	videos, _ := body["video_urls"].([]string)
	audio, _ := body["audio_urls"].([]string)
	if suffix == "/edit" && len(images) == 0 {
		return nil, 0, errors.New("image_urls is required")
	}
	if suffix == "/image-to-video" && body["image_url"] == nil {
		return nil, 0, errors.New("image_url is required")
	}
	if suffix == "/reference-to-video" {
		if len(images)+len(videos) == 0 {
			return nil, 0, errors.New("image_urls or video_urls is required")
		}
		if p.references == 9 && len(images)+len(videos)+len(audio) > 12 {
			return nil, 0, errors.New("too many media references")
		}
	}
	if !p.image {
		body["duration"] = seconds
		if p.seedance {
			body["duration"] = strconv.Itoa(seconds)
		}
	}
	return body, seconds, nil
}

func parseInt(raw json.RawMessage) (int, error) {
	var text string
	if err := common.Unmarshal(raw, &text); err == nil {
		return strconv.Atoi(text)
	}
	return strconv.Atoi(string(raw))
}

func httpsURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && strings.EqualFold(u.Scheme, "https") && u.Hostname() != "" && u.User == nil
}

func (a *TaskAdaptor) EstimateBilling(_ *gin.Context, info *relaycommon.RelayInfo) map[string]float64 {
	if a.unifiedVideo {
		return a.unifiedVideoBilling(info.OriginModelName)
	}
	if a.seconds == 0 {
		return nil
	}
	return map[string]float64{"seconds": float64(a.seconds)}
}

func (a *TaskAdaptor) BuildRequestURL(info *relaycommon.RelayInfo) (string, error) {
	return strings.TrimRight(info.ChannelBaseUrl, "/") + a.path, nil
}

func (a *TaskAdaptor) BuildRequestHeader(_ *gin.Context, req *http.Request, info *relaycommon.RelayInfo) error {
	req.Header.Set("Authorization", "Bearer "+info.ApiKey)
	req.Header.Set("Content-Type", "application/json")
	if a.dashscope {
		req.Header.Set("X-DashScope-Async", "enable")
	}
	return nil
}

func (a *TaskAdaptor) BuildRequestBody(_ *gin.Context, info *relaycommon.RelayInfo) (io.Reader, error) {
	// Allow an explicit mapping to the same queue, without changing edition or tiers.
	if info.UpstreamModelName != info.OriginModelName && info.UpstreamModelName != a.queueModel {
		return nil, errors.New("Modelink mapping must match the validated model")
	}
	info.UpstreamModelName = a.queueModel
	p := profiles[a.queueModel]
	a.dashscope = p.dashscope
	a.path = "/queue/" + a.queueModel + a.suffix
	body := a.body
	if a.dashscope {
		a.path = "/dashscope/api/v1/services/aigc/video-generation/video-synthesis"
		parameters := map[string]any{"duration": body["duration"], "resolution": body["resolution"]}
		if ratio, ok := body["aspect_ratio"]; ok {
			parameters["ratio"] = ratio
		}
		if audio, ok := body["generate_audio"]; ok {
			parameters["audio"] = audio
		}
		body = map[string]any{"model": info.UpstreamModelName, "input": map[string]any{"prompt": body["prompt"]}, "parameters": parameters}
	}
	data, err := common.Marshal(body)
	return bytes.NewReader(data), err
}

func (a *TaskAdaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, body io.Reader) (*http.Response, error) {
	resp, err := channel.DoTaskApiRequest(a, c, info, body)
	if err == nil && resp != nil && resp.StatusCode == http.StatusAccepted {
		resp.StatusCode = http.StatusOK
	}
	return resp, err
}

func (a *TaskAdaptor) ParseResponse(_ *gin.Context, resp *http.Response, _ *relaycommon.RelayInfo) (*channel.TaskSubmitResponse, *dto.TaskError) {
	defer resp.Body.Close()
	var submitted struct {
		ID     string `json:"request_id"`
		Output struct {
			ID string `json:"task_id"`
		} `json:"output"`
	}
	err := common.DecodeJson(resp.Body, &submitted)
	id := submitted.ID
	if a.dashscope {
		id = submitted.Output.ID
	}
	if err != nil || !validTaskID(id) {
		return nil, service.TaskErrorWrapper(errors.New("upstream did not return a valid task ID"), "invalid_response", http.StatusBadGateway)
	}
	return &channel.TaskSubmitResponse{UpstreamTaskID: id, TaskData: []byte("{}")}, nil
}

func validTaskID(id string) bool {
	return id != "" && id != "." && id != ".." && !strings.ContainsAny(id, "/\\?# \r\n\t")
}
