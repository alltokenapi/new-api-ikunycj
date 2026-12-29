package modelink

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relaydto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

type mediaURL struct {
	URL string `json:"url"`
}

type mediaResult struct {
	Images []mediaURL `json:"images,omitempty"`
	Video  *mediaURL  `json:"video,omitempty"`
}

type response struct {
	mediaResult
	Result *struct {
		mediaResult
		Usage json.RawMessage `json:"usage,omitempty"`
	} `json:"result"`
	Usage  json.RawMessage `json:"usage,omitempty"`
	Status string          `json:"status"`
	Error  any             `json:"error"`
	Detail any             `json:"detail"`
	Output struct {
		Status   string `json:"task_status"`
		VideoURL string `json:"video_url"`
	} `json:"output"`
}

func (r response) media() mediaResult {
	result := r.mediaResult
	if r.Result != nil {
		result = r.Result.mediaResult
	}
	if result.Video == nil && r.Output.VideoURL != "" {
		result.Video = &mediaURL{URL: r.Output.VideoURL}
	}
	if result.Video != nil && !httpsURL(result.Video.URL) {
		result.Video = nil
	}
	images := make([]mediaURL, 0, len(result.Images))
	for _, image := range result.Images {
		if httpsURL(image.URL) {
			images = append(images, image)
		}
	}
	result.Images = images
	return result
}

func (a *TaskAdaptor) FetchTask(baseURL, key string, task *model.Task, proxy string) (*http.Response, error) {
	if task == nil {
		return nil, fmt.Errorf("invalid Modelink query")
	}
	id := task.GetUpstreamTaskID()
	name := task.Properties.UpstreamModelName
	if name == "" {
		name = task.Properties.OriginModelName
	}
	p, ok := profiles[name]
	if !ok || !validTaskID(id) {
		return nil, fmt.Errorf("invalid Modelink query")
	}
	path := "/queue/" + p.root(name) + "/requests/" + url.PathEscape(id)
	if p.dashscope {
		path = "/dashscope/api/v1/tasks/" + url.PathEscape(id)
	}
	client, err := service.GetHttpClientWithProxy(proxy)
	if err != nil {
		return nil, err
	}
	get := func(path string) (*http.Response, error) {
		req, err := http.NewRequest(http.MethodGet, strings.TrimRight(baseURL, "/")+path, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := client.Do(req)
		if err == nil && resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
			resp.Body.Close()
			return nil, fmt.Errorf("Modelink query returned HTTP %d", resp.StatusCode)
		}
		return resp, err
	}
	if p.dashscope {
		return get(path)
	}

	resp, err := get(path + "/status")
	if err != nil {
		return nil, err
	}
	// Completed queue tasks can omit media in the status document. Preserve
	// the status body for the poller unless a separate result is needed.
	var status response
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	resp.Body.Close()
	if err != nil {
		return nil, err
	}
	if err := common.Unmarshal(data, &status); err != nil {
		return nil, err
	}
	if status.Status == "COMPLETED" && !status.failed() && !status.media().matches(p) {
		result, err := get(path)
		if err != nil {
			return nil, err
		}
		defer result.Body.Close()
		var payload response
		if err := common.DecodeJson(result.Body, &payload); err != nil {
			return nil, err
		}
		payload.Status = "COMPLETED"
		data, err = common.Marshal(payload)
		if err != nil {
			return nil, err
		}
	}
	resp.Body = io.NopCloser(bytes.NewReader(data))
	return resp, nil
}

func (r mediaResult) matches(p profile) bool {
	if p.image {
		return len(r.Images) > 0
	}
	return r.Video != nil
}

func (r response) failed() bool {
	if list, ok := r.Detail.([]any); ok {
		return r.Error != nil || len(list) > 0
	}
	return r.Error != nil || r.Detail != nil
}

func (*TaskAdaptor) ParseTaskResult(task *model.Task, resp *http.Response, data []byte) (*relaycommon.TaskInfo, error) {
	var result response
	if err := common.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	status := result.Status
	if result.Output.Status != "" {
		status = result.Output.Status
	}
	switch status {
	case "PENDING", "IN_QUEUE":
		return &relaycommon.TaskInfo{Status: model.TaskStatusQueued}, nil
	case "RUNNING", "IN_PROGRESS":
		return &relaycommon.TaskInfo{Status: model.TaskStatusInProgress}, nil
	case "COMPLETED", "SUCCEEDED":
		if !result.failed() {
			media := result.media()
			if media.Video != nil {
				return &relaycommon.TaskInfo{Status: model.TaskStatusSuccess, Url: media.Video.URL}, nil
			}
			if len(media.Images) > 0 {
				return &relaycommon.TaskInfo{Status: model.TaskStatusSuccess, Url: media.Images[0].URL}, nil
			}
			return nil, fmt.Errorf("Modelink result has no media")
		}
	case "FAILED", "ERROR", "CANCELED", "CANCELLED":
	default:
		return nil, fmt.Errorf("unexpected Modelink task status")
	}
	return &relaycommon.TaskInfo{Status: model.TaskStatusFailure, Reason: "upstream task failed"}, nil
}

func statusResponse(id, root string, status model.TaskStatus) gin.H {
	resultURL := constant.ModelinkQueuePrefix + "/" + root + "/requests/" + url.PathEscape(id)
	body := gin.H{"request_id": id, "status": "IN_QUEUE", "status_url": resultURL + "/status", "response_url": resultURL}
	switch status {
	case model.TaskStatusInProgress:
		body["status"] = "IN_PROGRESS"
	case model.TaskStatusSuccess, model.TaskStatusFailure:
		body["status"] = "COMPLETED"
	}
	if status == model.TaskStatusFailure {
		body["error"] = gin.H{"code": "task_failed", "message": "upstream task failed"}
	}
	return body
}

func WriteQuery(c *gin.Context, task *model.Task) {
	name := task.Properties.OriginModelName
	p, ok := profiles[name]
	root, tail, split := strings.Cut(strings.TrimPrefix(c.Param("queue_path"), "/"), "/requests/")
	id := strings.TrimSuffix(tail, "/status")
	if !ok || !split || root != p.root(name) || id != task.TaskID {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "task_not_found"}})
		return
	}
	switch {
	case strings.HasSuffix(tail, "/status"):
		c.JSON(http.StatusOK, statusResponse(task.TaskID, root, task.Status))
	case task.Status == model.TaskStatusFailure:
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "task_failed"}})
	case task.Status != model.TaskStatusSuccess:
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "task_not_ready"}})
	default:
		var result response
		if err := common.Unmarshal(task.Data, &result); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "invalid_result"}})
			return
		}
		c.JSON(http.StatusOK, result.media())
	}
}

func WriteSubmitted(c *gin.Context, task *model.Task) {
	name := task.Properties.OriginModelName
	if constant.IsVideoTaskSubmissionPath(c.Request.URL.Path) {
		c.JSON(http.StatusOK, openAIVideoTask(task))
		return
	}
	c.JSON(http.StatusOK, statusResponse(task.TaskID, profiles[name].root(name), model.TaskStatusQueued))
}

func openAIVideoTask(task *model.Task) *relaydto.OpenAIVideo {
	video := relaydto.NewOpenAIVideo()
	video.ID, video.TaskID = task.TaskID, task.TaskID
	video.Model = task.Properties.OriginModelName
	video.CreatedAt = task.CreatedAt
	if task.Status != model.TaskStatusNotStart {
		video.Status = task.Status.ToVideoStatus()
	}
	video.SetProgressStr(task.Progress)
	switch task.Status {
	case model.TaskStatusSuccess:
		video.CompletedAt = task.FinishTime
		video.SetMetadata("url", task.GetResultURL())
	case model.TaskStatusFailure:
		video.Error = &relaydto.OpenAIVideoError{Code: "task_failed", Message: task.FailReason}
	}
	return video
}

func (*TaskAdaptor) ConvertToOpenAIVideo(task *model.Task) ([]byte, error) {
	if _, ok := unifiedSeedanceModels[task.Properties.OriginModelName]; !ok {
		return nil, fmt.Errorf("task was submitted through the Modelink queue")
	}
	return common.Marshal(openAIVideoTask(task))
}
