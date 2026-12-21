package modelink

import (
	"slices"
	"strings"
)

type profile struct {
	image                  bool
	minSeconds, maxSeconds int
	resolutions            []string
	references             int
	queryRoot              string
	dashscope, seedance    bool
}

var profiles = map[string]profile{
	"google/nano-banana-2.1":       {image: true, resolutions: []string{"1K", "2K", "4K"}, references: 14},
	"google/nano-banana-3":         {image: true, resolutions: []string{"1K", "2K", "4K"}},
	"openai/gpt-image-2.5/flare":   {image: true, queryRoot: "openai/gpt-image-2.5"},
	"openai/gpt-image-2.6/flare":   {image: true, queryRoot: "openai/gpt-image-2.6", references: 16},
	"bytedance/seedance-2.0":       {minSeconds: 4, maxSeconds: 15, resolutions: []string{"480p", "720p", "1080p", "4k"}, references: 9, seedance: true},
	"bytedance/seedance-2.5":       {minSeconds: 4, maxSeconds: 30, resolutions: []string{"480p", "720p", "1080p", "4k"}, seedance: true},
	"bytedance/seedance-2.5/flash": {minSeconds: 4, maxSeconds: 30, resolutions: []string{"480p", "720p"}, queryRoot: "bytedance/seedance-2.5", seedance: true},
	"kling/v4":                     {minSeconds: 3, maxSeconds: 30, resolutions: []string{"1080p", "720p", "4k"}},
	"minimax/h3":                   {minSeconds: 4, maxSeconds: 15, resolutions: []string{"2K", "768P"}},
	"alibaba/happywan":             {minSeconds: 2, maxSeconds: 45, resolutions: []string{"1080P", "480P", "720P"}, dashscope: true},
}

func (p profile) root(model string) string {
	if p.queryRoot != "" {
		return p.queryRoot
	}
	return model
}

func (p profile) supports(model, suffix string) bool {
	if p.image {
		if suffix == "/edit" {
			return p.references > 0
		}
		if strings.HasPrefix(model, "google/") {
			return suffix == ""
		}
		return suffix == "/text-to-image"
	}
	return suffix == "/text-to-video" || (suffix == "/reference-to-video" && p.references > 0)
}

func Submission(path string) (model, suffix string, ok bool) {
	path = strings.TrimPrefix(path, "/")
	for model, p := range profiles {
		suffix, found := strings.CutPrefix(path, model)
		if found && p.supports(model, suffix) {
			return model, suffix, true
		}
	}
	return "", "", false
}

func (a *TaskAdaptor) GetModelList() []string {
	models := make([]string, 0, len(profiles))
	for model := range profiles {
		models = append(models, model)
	}
	slices.Sort(models)
	return models
}
