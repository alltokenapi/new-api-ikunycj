package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/gin-gonic/gin"
)

// NormalizeArkVideoSubmit translates Ark JSON into the existing task request.
func NormalizeArkVideoSubmit(c *gin.Context) {
	fail := func(code string) {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": code, "message": code}})
	}
	var raw map[string]json.RawMessage
	if c.ContentType() != "application/json" || common.UnmarshalBodyReusable(c, &raw) != nil {
		fail("invalid_request")
		return
	}
	var name string
	if common.Unmarshal(raw["model"], &name) != nil ||
		!constant.IsSeedanceModelName(name) {
		fail("unsupported_seedance_model")
		return
	}
	var content []struct {
		Type     string                `json:"type"`
		Text     string                `json:"text"`
		ImageURL *struct{ URL string } `json:"image_url"`
		VideoURL *struct{ URL string } `json:"video_url"`
		AudioURL *struct{ URL string } `json:"audio_url"`
	}
	if common.Unmarshal(raw["content"], &content) != nil {
		fail("invalid_content")
		return
	}
	var prompts []string
	for _, item := range content {
		if item.Type == "text" && strings.TrimSpace(item.Text) != "" {
			prompts = append(prompts, item.Text)
		}
		for _, media := range []*struct{ URL string }{item.ImageURL, item.VideoURL, item.AudioURL} {
			if media != nil && strings.HasPrefix(strings.ToLower(strings.TrimSpace(media.URL)), "asset://") && !strings.HasPrefix(media.URL, "asset://ast_") {
				fail("use_gateway_asset_id")
				return
			}
		}
	}
	if len(prompts) == 0 {
		fail("prompt_is_required")
		return
	}
	metadata := make(map[string]json.RawMessage)
	for key, value := range raw {
		switch key {
		case "model":
		case "content", "duration", "ratio", "resolution", "generate_audio", "auto_create_assets":
			metadata[key] = value
		default:
			fail("unsupported_parameter_" + key)
			return
		}
	}
	body, err := common.Marshal(map[string]any{"model": name, "prompt": strings.Join(prompts, "\n"), "metadata": metadata})
	if err != nil {
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	common.CleanupBodyStorage(c)
	c.Set(common.KeyRequestBody, nil)
	c.Request.Body = io.NopCloser(bytes.NewReader(body))
	c.Request.ContentLength = int64(len(body))
	c.Request.Header.Del("Content-Length")
	c.Next()
}
