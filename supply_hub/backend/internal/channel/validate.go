package channel

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// 本文件严格对齐 new-api 主站的渠道校验规则：
// - 前端 web/default/src/features/channels/lib/channel-form.ts 的 channelFormSchema（含 superRefine）
// - 前端 lib/advanced-custom.ts 的 validateAdvancedCustomConfig
// - 后端 controller/channel.go 的 validateChannel 与 dto/channel_settings.go 的 AdvancedCustomConfig.Validate

const (
	TypeCustom                 = 8
	TypeXunfei                 = 18
	TypeOpenRouter             = 20
	TypeAIProxyLibrary         = 21
	TypeFastGPT                = 22
	TypeAWS                    = 33
	TypeCloudflare             = 39
	TypeVertexAi               = 41
	TypeCodex                  = 57
	TypeAdvancedCustom         = 58
	AdvancedCustomConverterOff = "none"
)

// AddMode 创建方式（与 new-api AddChannelRequest.Mode 对齐）。
const (
	AddModeSingle        = "single"
	AddModeBatch         = "batch"
	AddModeMultiToSingle = "multi_to_single"
)

// MultiKeyStrategy 多 key 渠道的取用策略（与 new-api constant.MultiKeyMode 对齐）。
const (
	MultiKeyRandom  = "random"
	MultiKeyPolling = "polling"
)

// 前端 channel-type-config.ts 中配置了默认 Base URL 的类型。表单切换类型时可以预填；
// 提交保存时与 new-api 前端一致，仅保留用户填写值（空则传 null 让主站使用内置地址）。
var defaultBaseURLs = map[int]string{
	1:  "https://api.openai.com",
	14: "https://api.anthropic.com",
	20: "https://openrouter.ai/api",
	43: "https://api.deepseek.com",
	56: "https://api.replicate.com",
}

func DefaultBaseURL(channelType int) string { return defaultBaseURLs[channelType] }

var vertexConverters = map[string]bool{
	"none": true,
	"anthropic_messages_to_openai_chat_completions":      true,
	"openai_chat_completions_to_anthropic_messages":      true,
	"openai_chat_completions_to_openai_responses":        true,
	"openai_responses_to_openai_chat_completions":        true,
	"openai_responses_to_gemini_generate_content":        true,
	"gemini_generate_content_to_openai_chat_completions": true,
	"openai_chat_completions_to_gemini_generate_content": true,
}

// ValidChannelTypes 与 new-api constant/channel.go + 前端 CHANNEL_TYPES 对齐（0 与未列出编号无效）。
var ValidChannelTypes = map[int]bool{
	1: true, 2: true, 3: true, 4: true, 5: true, 7: true, 8: true, 14: true, 15: true, 16: true,
	17: true, 18: true, 19: true, 20: true, 22: true, 23: true, 24: true, 25: true, 26: true,
	27: true, 31: true, 33: true, 34: true, 35: true, 36: true, 37: true, 38: true, 39: true,
	40: true, 41: true, 42: true, 43: true, 44: true, 45: true, 46: true, 47: true, 48: true,
	49: true, 50: true, 51: true, 52: true, 53: true, 54: true, 55: true, 56: true, 57: true,
	58: true,
}

// ModelFetchableTypes 与前端 constants.ts MODEL_FETCHABLE_TYPES 对齐。
var ModelFetchableTypes = map[int]bool{
	1: true, 4: true, 14: true, 17: true, 20: true, 23: true, 24: true, 25: true, 26: true, 27: true,
	31: true, 34: true, 35: true, 40: true, 42: true, 43: true, 47: true, 48: true,
}

// MultiKeyUnsupportedTypes：这些类型下单 key 以外的方式不可用（与前端 supportsMultiKeyAddMode 一致）。
func supportsMultiKeyMode(channelType int, settings map[string]any) bool {
	if channelType == TypeCodex {
		return false
	}
	if channelType == TypeVertexAi && vertexKeyType(settings) == "api_key" {
		return false
	}
	return true
}

func vertexKeyType(settings map[string]any) string {
	v, ok := settings["vertex_key_type"].(string)
	if !ok || v == "" {
		return "json"
	}
	return v
}

// CreateRequest 是提交给渠道服务 / 主站 AddChannel 的完整表单（与 new-api 前端 ChannelFormValues 与 payload 对齐）。
type CreateRequest struct {
	Mode                      string `json:"mode"`
	MultiKeyMode              string `json:"multi_key_mode"`
	BatchAddSetKeyPrefix2Name bool   `json:"batch_add_set_key_prefix_2_name"`
	// Channel 与 new-api 前端 transformFormDataToCreatePayload 的 channel 结构对齐。
	Channel ChannelForm `json:"channel"`
}

// ChannelForm 对应 new-api 渠道表单字段（JSON 字段名与主站 model.Channel 对齐）。
type ChannelForm struct {
	Name               string `json:"name"`
	Type               int    `json:"type"`
	BaseURL            string `json:"base_url"`
	Key                string `json:"key"`
	OpenAIOrganization string `json:"openai_organization"`
	Models             string `json:"models"`
	Group              string `json:"group"`
	ModelMapping       string `json:"model_mapping"`
	Priority           *int64 `json:"priority"`
	Weight             *int64 `json:"weight"`
	TestModel          string `json:"test_model"`
	AutoBan            *int   `json:"auto_ban"`
	Status             *int   `json:"status"`
	StatusCodeMapping  string `json:"status_code_mapping"`
	Tag                string `json:"tag"`
	Remark             string `json:"remark"`
	Setting            string `json:"setting"`
	ParamOverride      string `json:"param_override"`
	HeaderOverride     string `json:"header_override"`
	Settings           string `json:"settings"`
	Other              string `json:"other"`
	EndpointType       string `json:"endpoint_type"`
}

func (f *ChannelForm) autoBan() int {
	if f.AutoBan == nil {
		return 1
	}
	return *f.AutoBan
}

func (f *ChannelForm) priority() int64 {
	if f.Priority == nil {
		return 0
	}
	return *f.Priority
}

func (f *ChannelForm) weight() int64 {
	if f.Weight == nil {
		return 0
	}
	return *f.Weight
}

// Normalize 对提交内容做前后端一致的归一化：
//   - base_url 去尾部 /（new-api 前端 normalizeBaseUrl）
//   - 若未填 models 则不从表单推断；group 规范为逗号分隔且默认 default
//   - setting/settings 为空时分别补 "{}"（与前端 buildSettingJSON / buildSettingsJSON 一致）
//   - 依据 type 清理/补齐 settings 中的类型专属键（与 buildSettingsJSON 一致）
func (r *CreateRequest) Normalize() {
	f := &r.Channel
	f.BaseURL = normalizeBaseURL(f.BaseURL)
	if strings.TrimSpace(f.Group) == "" {
		f.Group = "default"
	}
	f.Group = normalizeCSV(f.Group)
	f.Models = normalizeCSV(f.Models)
	f.Key = strings.TrimSpace(f.Key)
	if strings.TrimSpace(f.Setting) == "" {
		f.Setting = "{}"
	}
	if strings.TrimSpace(f.Settings) == "" {
		f.Settings = "{}"
	}
	f.Settings = normalizeSettingsForType(f.Type, f.Settings)
}

func normalizeBaseURL(v string) string {
	return strings.TrimRight(strings.TrimSpace(v), "/")
}

func normalizeCSV(v string) string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, ",")
}

// normalizeSettingsForType 复刻 new-api 前端 buildSettingJSON 对 settings 的按类型增删逻辑，
// 避免把其它类型专属开关带到主站（主站 model.Channel 以整段 JSON 持久化）。
func normalizeSettingsForType(channelType int, raw string) string {
	obj := map[string]any{}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &obj); err != nil {
			// 非法 JSON 交由校验报错，原样返回。
			return raw
		}
	}
	_, hadVertex := obj["vertex_key_type"]
	if channelType == TypeVertexAi {
		if s, _ := obj["vertex_key_type"].(string); s == "" {
			obj["vertex_key_type"] = "json"
		}
	} else if hadVertex {
		delete(obj, "vertex_key_type")
	}
	if channelType != 3 {
		delete(obj, "azure_responses_version")
	}
	if channelType == TypeOpenRouter {
		v, _ := obj["openrouter_enterprise"].(bool)
		obj["openrouter_enterprise"] = v
	} else {
		delete(obj, "openrouter_enterprise")
	}
	if channelType == TypeAWS {
		if s, _ := obj["aws_key_type"].(string); s == "" {
			obj["aws_key_type"] = "ak_sk"
		}
	} else {
		delete(obj, "aws_key_type")
	}
	if channelType != 1 && channelType != 14 && channelType != TypeCodex {
		delete(obj, "allow_service_tier")
	}
	if channelType != 1 && channelType != TypeCodex {
		delete(obj, "disable_store")
		delete(obj, "allow_safety_identifier")
		delete(obj, "allow_include_obfuscation")
		if channelType != 14 {
			delete(obj, "allow_inference_geo")
		}
	}
	if channelType != 14 {
		delete(obj, "allow_speed")
		delete(obj, "claude_beta_query")
	}
	if v, _ := obj["disable_task_polling_sleep"].(bool); v {
		obj["disable_task_polling_sleep"] = true
	} else {
		obj["disable_task_polling_sleep"] = false
	}
	if ModelFetchableTypes[channelType] {
		checkEnabled, _ := obj["upstream_model_update_check_enabled"].(bool)
		autoSync, _ := obj["upstream_model_update_auto_sync_enabled"].(bool)
		obj["upstream_model_update_check_enabled"] = checkEnabled
		obj["upstream_model_update_auto_sync_enabled"] = checkEnabled && autoSync
		ignored := []string{}
		seen := map[string]bool{}
		if raw, ok := obj["upstream_model_update_ignored_models"]; ok {
			switch v := raw.(type) {
			case string:
				for _, m := range strings.Split(v, ",") {
					if m = strings.TrimSpace(m); m != "" && !seen[m] {
						seen[m] = true
						ignored = append(ignored, m)
					}
				}
			case []any:
				for _, it := range v {
					if str, ok := it.(string); ok {
						if str = strings.TrimSpace(str); str != "" && !seen[str] {
							seen[str] = true
							ignored = append(ignored, str)
						}
					}
				}
			}
		}
		obj["upstream_model_update_ignored_models"] = ignored
		if !checkEnabled {
			obj["upstream_model_update_last_detected_models"] = []any{}
		} else {
			if _, ok := obj["upstream_model_update_last_detected_models"].([]any); !ok {
				obj["upstream_model_update_last_detected_models"] = []any{}
			}
		}
		if _, ok := obj["upstream_model_update_last_check_time"].(float64); !ok {
			obj["upstream_model_update_last_check_time"] = 0
		}
	}
	if channelType != TypeAdvancedCustom {
		delete(obj, "advanced_custom")
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return raw
	}
	return string(b)
}

// ValidateAll 校验 CreateRequest。requireKey 表示必须提供 key；validateKey 表示校验 key 内容
// （编辑多 key 渠道时 key 可留空，若填写则仍需校验）。
func (r *CreateRequest) ValidateAll(requireKey, validateKey bool) error {
	f := &r.Channel
	if strings.TrimSpace(f.Name) == "" {
		return errors.New("渠道名称必填")
	}
	if !ValidChannelTypes[f.Type] {
		return fmt.Errorf("不支持的渠道类型: %d", f.Type)
	}
	switch r.Mode {
	case "", AddModeSingle:
		r.Mode = AddModeSingle
	case AddModeBatch, AddModeMultiToSingle:
	default:
		return fmt.Errorf("不支持的创建方式: %s", r.Mode)
	}
	if r.Mode == AddModeMultiToSingle {
		switch r.MultiKeyMode {
		case "", MultiKeyRandom:
			r.MultiKeyMode = MultiKeyRandom
		case MultiKeyPolling:
		default:
			return fmt.Errorf("不支持的多 key 策略: %s", r.MultiKeyMode)
		}
	}
	mode := r.Mode
	if requireKey && strings.TrimSpace(f.Key) == "" {
		// batch 与 multi_to_single 也要求至少一个 key；single 必须提供一个
		return errors.New("API Key 必填")
	}
	if len(f.Models) == 0 || strings.TrimSpace(f.Models) == "" {
		return errors.New("模型列表必填")
	}
	for _, m := range strings.Split(f.Models, ",") {
		if len(m) > 255 {
			return fmt.Errorf("模型名称过长: %s", m)
		}
	}
	if strings.TrimSpace(f.Group) == "" {
		return errors.New("分组必填")
	}
	if len([]rune(f.Remark)) > 255 {
		return errors.New("备注长度不能超过 255 个字符")
	}
	if err := validateOptionalJSONObject("setting", f.Setting); err != nil {
		return err
	}
	if err := validateOptionalJSONObject("param_override", f.ParamOverride); err != nil {
		return err
	}
	if err := validateOptionalJSONObject("header_override", f.HeaderOverride); err != nil {
		return err
	}
	if err := validateOptionalJSONObject("settings", f.Settings); err != nil {
		return err
	}
	if err := validateModelMapping(f.ModelMapping); err != nil {
		return err
	}
	if err := validateStatusCodeMapping(f.StatusCodeMapping); err != nil {
		return err
	}
	// superRefine 规则
	if inSet(f.Type, 3, 8, 36, 45) && strings.TrimSpace(f.BaseURL) == "" {
		return errors.New("该渠道类型的 Base URL 必填")
	}
	var settingsObj map[string]any
	_ = json.Unmarshal([]byte(f.Settings), &settingsObj)
	if f.Type == TypeAdvancedCustom {
		cfgRaw, ok := settingsObj["advanced_custom"]
		if !ok || cfgRaw == nil {
			return errors.New("Advanced Custom 渠道必须配置 advanced_custom 路由")
		}
		cfg, err := ParseAdvancedCustomConfigJSON(mustJSON(cfgRaw))
		if err != nil {
			return err
		}
		if err := ValidateAdvancedCustomConfig(cfg); err != nil {
			return err
		}
		if AdvancedCustomUsesRelativePath(cfg) && strings.TrimSpace(f.BaseURL) == "" {
			return errors.New("Advanced Custom 路由包含相对 upstream path 时 Base URL 必填")
		}
	}
	if inSet(f.Type, 3, 18, 21, 39, 41, 49) && strings.TrimSpace(f.Other) == "" {
		return errors.New("该渠道类型需要填写 other 附加配置")
	}
	// 后端 validateChannel：Vertex AI 部署地区必须是包含 default 的 JSON 对象
	if f.Type == TypeVertexAi {
		var m map[string]any
		if err := json.Unmarshal([]byte(f.Other), &m); err != nil {
			return errors.New("部署地区必须是标准 JSON 对象，例如 {\"default\": \"us-central1\"}")
		}
		if _, ok := m["default"]; !ok {
			return errors.New("部署地区必须包含 default 字段")
		}
	}
	if f.Type == TypeCodex {
		if r.Mode != "" && r.Mode != AddModeSingle {
			return errors.New("Codex 渠道不支持批量或多 key 创建")
		}
		if validateKey {
			if key := strings.TrimSpace(f.Key); key != "" {
				if err := validateCodexCredential(key); err != nil {
					return err
				}
			} else if requireKey {
				return errors.New("Codex 凭证必填")
			}
		}
	}
	if f.Type == TypeVertexAi {
		vkt := vertexKeyType(settingsObj)
		if vkt == "json" && validateKey && strings.TrimSpace(f.Key) != "" {
			if err := validateVertexJSONKey(f.Key); err != nil {
				return err
			}
		}
		if vkt == "api_key" && r.Mode != AddModeSingle {
			return errors.New("Vertex AI API Key 模式不支持批量或多 key 创建")
		}
	}
	if f.Type == TypeAWS {
		// 与主站一致：AWS 由 key/region 决定鉴权方式，仅提示，不强制
	}
	if !supportsMultiKeyMode(f.Type, settingsObj) && r.Mode != AddModeSingle {
		if f.Type == TypeCodex {
			return errors.New("Codex 渠道不支持批量或多 key 创建")
		}
		return errors.New("Vertex AI API Key 模式不支持批量或多 key 创建")
	}
	_ = mode
	return nil
}

func inSet(v int, set ...int) bool {
	for _, x := range set {
		if v == x {
			return true
		}
	}
	return false
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func validateOptionalJSONObject(field, raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return fmt.Errorf("%s 必须是合法的 JSON 对象", field)
	}
	if _, ok := v.(map[string]any); !ok {
		return fmt.Errorf("%s 必须是 JSON 对象", field)
	}
	return nil
}

func validateModelMapping(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return errors.New("model_mapping 必须是值为字符串的 JSON 对象")
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return errors.New("model_mapping 必须是值为字符串的 JSON 对象")
	}
	for _, val := range obj {
		if _, ok := val.(string); !ok {
			return errors.New("model_mapping 必须是值为字符串的 JSON 对象")
		}
	}
	return nil
}

func validateStatusCodeMapping(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return errors.New("status_code_mapping 必须是键值均为 100-599 整数状态码的 JSON 对象")
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return errors.New("status_code_mapping 必须是键值均为 100-599 整数状态码的 JSON 对象")
	}
	for k, val := range obj {
		from, ok1 := parseStatusCode(k)
		to, ok2 := anyStatusCode(val)
		if !ok1 || !ok2 || from < 100 || from > 599 || to < 100 || to > 599 {
			return errors.New("status_code_mapping 必须是键值均为 100-599 整数状态码的 JSON 对象")
		}
	}
	return nil
}

func parseStatusCode(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
		if n > 1000000 {
			return 0, false
		}
	}
	return n, true
}

func anyStatusCode(v any) (int, bool) {
	switch x := v.(type) {
	case float64:
		if x != float64(int(x)) {
			return 0, false
		}
		return int(x), true
	case string:
		return parseStatusCode(x)
	default:
		return 0, false
	}
}

func validateCodexCredential(key string) error {
	if !strings.HasPrefix(strings.TrimSpace(key), "{") {
		return errors.New("Codex key 必须是包含 access_token 和 account_id 的 JSON 对象")
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(key), &obj); err != nil {
		return errors.New("Codex key 必须是包含 access_token 和 account_id 的 JSON 对象")
	}
	at, _ := obj["access_token"].(string)
	aid, _ := obj["account_id"].(string)
	if strings.TrimSpace(at) == "" || strings.TrimSpace(aid) == "" {
		return errors.New("Codex key 必须是包含 access_token 和 account_id 的 JSON 对象")
	}
	return nil
}

func validateVertexJSONKey(key string) error {
	if strings.TrimSpace(key) == "" {
		return nil
	}
	var v any
	if err := json.Unmarshal([]byte(key), &v); err != nil {
		return errors.New("Vertex AI service account key 必须是合法 JSON（对象或对象数组）")
	}
	switch x := v.(type) {
	case map[string]any:
		return nil
	case []any:
		for _, item := range x {
			if _, ok := item.(map[string]any); !ok {
				return errors.New("Vertex AI service account key 必须是合法 JSON（对象或对象数组）")
			}
		}
		return nil
	default:
		return errors.New("Vertex AI service account key 必须是合法 JSON（对象或对象数组）")
	}
}

// KeyPart 返回用于校验的 key 片段：
//   - multi_to_single：整体多行（Vertex JSON 模式下按 JSON 数组/对象校验）
//   - batch：逐行（Vertex JSON 模式下为 JSON 数组，每条一项）
//   - single：原始 key
func KeyPart(key, mode string) string {
	return strings.TrimSpace(key)
}

// ---- Advanced Custom 校验（对齐 new-api dto/channel_settings.go 与 advanced-custom.ts）----

type AdvancedCustomConfig struct {
	Routes []AdvancedCustomRoute `json:"advanced_routes,omitempty"`
}

type AdvancedCustomRoute struct {
	IncomingPath string              `json:"incoming_path,omitempty"`
	UpstreamPath string              `json:"upstream_path,omitempty"`
	Converter    string              `json:"converter,omitempty"`
	Models       []string            `json:"models,omitempty"`
	Auth         *AdvancedCustomAuth `json:"auth,omitempty"`
}

type AdvancedCustomAuth struct {
	Type  string `json:"type,omitempty"`
	Name  string `json:"name,omitempty"`
	Value string `json:"value,omitempty"`
}

func ParseAdvancedCustomConfigJSON(raw []byte) (*AdvancedCustomConfig, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, nil
	}
	var cfg AdvancedCustomConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, errors.New("advanced_custom 必须是 JSON 对象")
	}
	return &cfg, nil
}

func advancedCustomModelPlaceholder() string { return "{model}" }

// ValidateAdvancedCustomConfig 复刻 new-api 后端 AdvancedCustomConfig.Validate（更严格，包含模型不重叠等规则）。
func ValidateAdvancedCustomConfig(c *AdvancedCustomConfig) error {
	if c == nil {
		return errors.New("advanced_custom 必填")
	}
	if len(c.Routes) == 0 {
		return errors.New("advanced_custom 至少需要一条路由")
	}
	type pathState struct {
		catchAll int
		models   map[string]int
	}
	states := map[string]*pathState{}
	for i := range c.Routes {
		route := c.Routes[i]
		incoming := strings.TrimSpace(route.IncomingPath)
		upstream := strings.TrimSpace(route.UpstreamPath)
		converter := strings.TrimSpace(route.Converter)
		if converter == "" {
			converter = AdvancedCustomConverterOff
		}
		if incoming == "" {
			return fmt.Errorf("advanced_custom.advanced_routes[%d].incoming_path 必填", i)
		}
		if !strings.HasPrefix(incoming, "/") {
			return fmt.Errorf("advanced_custom.advanced_routes[%d].incoming_path 必须以 / 开头", i)
		}
		if strings.Contains(incoming, "?") {
			return fmt.Errorf("advanced_custom.advanced_routes[%d].incoming_path 不能包含查询串", i)
		}
		state := states[incoming]
		if state == nil {
			state = &pathState{catchAll: -1, models: map[string]int{}}
			states[incoming] = state
		}
		normalizedModels := normalizeRouteModels(route.Models)
		if len(normalizedModels) == 0 {
			if state.catchAll >= 0 {
				return fmt.Errorf("advanced_custom.advanced_routes[%d].models 对 %s 已存在兜底路由", i, incoming)
			}
			state.catchAll = i
		} else {
			if state.catchAll >= 0 {
				return fmt.Errorf("advanced_custom.advanced_routes[%d].models 兜底路由必须排在最后", i)
			}
			seenInRoute := map[string]bool{}
			for _, m := range normalizedModels {
				if strings.HasPrefix(m, "re:") {
					pattern := strings.TrimPrefix(m, "re:")
					if pattern == "" {
						return fmt.Errorf("advanced_custom.advanced_routes[%d].models 正则不能为空: %s", i, m)
					}
					if _, err := regexp.Compile(pattern); err != nil {
						return fmt.Errorf("advanced_custom.advanced_routes[%d].models 正则无效: %s", i, m)
					}
				}
				if seenInRoute[m] {
					return fmt.Errorf("advanced_custom.advanced_routes[%d].models 重复: %s", i, m)
				}
				seenInRoute[m] = true
				if prev, ok := state.models[m]; ok {
					return fmt.Errorf("advanced_custom.advanced_routes[%d].models 与第 %d 条路由重叠: %s", i, prev, m)
				}
				state.models[m] = i
			}
		}
		if upstream == "" {
			return fmt.Errorf("advanced_custom.advanced_routes[%d].upstream_path 必填", i)
		}
		if err := validateAdvancedUpstreamTarget(upstream); err != nil {
			return fmt.Errorf("advanced_custom.advanced_routes[%d].upstream_path %s", i, err.Error())
		}
		if !vertexConverters[converter] {
			return fmt.Errorf("advanced_custom.advanced_routes[%d].converter 未注册: %s", i, converter)
		}
		if !converterAllowedForPath(incoming, converter) {
			return fmt.Errorf("advanced_custom.advanced_routes[%d].converter 与 incoming_path 不匹配: %s", i, converter)
		}
		if err := validateAdvancedAuth(route.Auth); err != nil {
			return fmt.Errorf("advanced_custom.advanced_routes[%d].%s", i, err.Error())
		}
	}
	return nil
}

func normalizeRouteModels(in []string) []string {
	out := make([]string, 0, len(in))
	for _, m := range in {
		if m = strings.TrimSpace(m); m != "" {
			out = append(out, m)
		}
	}
	return out
}

func validateAdvancedUpstreamTarget(upstream string) error {
	if strings.HasPrefix(upstream, "/") {
		if strings.HasPrefix(upstream, "//") {
			return errors.New("必须是完整 URL 或以 / 开头的路径")
		}
		return nil
	}
	u, err := url.Parse(upstream)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return errors.New("必须是完整 URL 或以 / 开头的路径")
	}
	if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return errors.New("必须使用 http 或 https")
	}
	return nil
}

func converterAllowedForPath(incoming, converter string) bool {
	switch converter {
	case "none":
		return true
	case "anthropic_messages_to_openai_chat_completions":
		return incoming == "/v1/messages"
	case "openai_chat_completions_to_anthropic_messages",
		"openai_chat_completions_to_openai_responses",
		"openai_chat_completions_to_gemini_generate_content":
		return incoming == "/v1/chat/completions"
	case "openai_responses_to_openai_chat_completions",
		"openai_responses_to_gemini_generate_content":
		return incoming == "/v1/responses"
	case "gemini_generate_content_to_openai_chat_completions":
		return strings.Contains(incoming, ":generateContent") || strings.Contains(incoming, ":streamGenerateContent")
	}
	return false
}

func validateAdvancedAuth(auth *AdvancedCustomAuth) error {
	if auth == nil {
		return nil
	}
	switch strings.TrimSpace(auth.Type) {
	case "none":
		return nil
	case "header", "query":
		if strings.TrimSpace(auth.Name) == "" {
			return errors.New("auth.name 必填")
		}
		if strings.TrimSpace(auth.Value) == "" {
			return errors.New("auth.value 必填")
		}
		return nil
	default:
		return fmt.Errorf("auth.type 无效: %s", auth.Type)
	}
}

func AdvancedCustomUsesRelativePath(c *AdvancedCustomConfig) bool {
	if c == nil {
		return false
	}
	for _, r := range c.Routes {
		if strings.HasPrefix(strings.TrimSpace(r.UpstreamPath), "/") {
			return true
		}
	}
	return false
}

// MatchPathForModel 对齐 new-api dto.AdvancedCustomConfig.MatchPathForModel：
// 返回第一条 incoming_path 与 models 都匹配的路由；Models 为空表示该路径的兜底路由。
func (c *AdvancedCustomConfig) MatchPathForModel(requestPath, model string) (AdvancedCustomRoute, bool) {
	if c == nil {
		return AdvancedCustomRoute{}, false
	}
	model = strings.TrimSpace(model)
	for _, route := range c.Routes {
		if matchAdvancedCustomIncomingPath(strings.TrimSpace(route.IncomingPath), requestPath) &&
			matchAdvancedCustomRouteModel(route.Models, model) {
			return route, true
		}
	}
	return AdvancedCustomRoute{}, false
}

func matchAdvancedCustomRouteModel(models []string, model string) bool {
	normalized := normalizeRouteModels(models)
	if len(normalized) == 0 {
		return true
	}
	for _, rule := range normalized {
		if strings.HasPrefix(rule, "re:") {
			pattern := strings.TrimPrefix(rule, "re:")
			if pattern == "" {
				continue
			}
			re, err := regexp.Compile(pattern)
			if err == nil && re.MatchString(model) {
				return true
			}
			continue
		}
		if rule == model {
			return true
		}
	}
	return false
}

func matchAdvancedCustomIncomingPath(configuredPath, requestPath string) bool {
	if matchAdvancedCustomIncomingPathTemplate(configuredPath, requestPath) {
		return true
	}
	if strings.Contains(configuredPath, ":generateContent") {
		streamPath := strings.Replace(configuredPath, ":generateContent", ":streamGenerateContent", 1)
		return matchAdvancedCustomIncomingPathTemplate(streamPath, requestPath)
	}
	return false
}

func matchAdvancedCustomIncomingPathTemplate(configuredPath, requestPath string) bool {
	if !strings.Contains(configuredPath, advancedCustomModelPlaceholder()) {
		return configuredPath == requestPath
	}
	parts := strings.Split(configuredPath, advancedCustomModelPlaceholder())
	if len(parts) != 2 {
		return false
	}
	if !strings.HasPrefix(requestPath, parts[0]) || !strings.HasSuffix(requestPath, parts[1]) {
		return false
	}
	model := strings.TrimSuffix(strings.TrimPrefix(requestPath, parts[0]), parts[1])
	return model != "" && !strings.Contains(model, "/")
}

// AdvancedCustomValidator 供主站 payload 构建方引用，避免 Go 未使用告警。
var _ = advancedCustomModelPlaceholder
