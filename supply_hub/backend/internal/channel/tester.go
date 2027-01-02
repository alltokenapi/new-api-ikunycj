package channel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// 渠道类型常量（与 new-api constant/channel.go 对齐）。
// 注意：validate.go 中已定义 TypeCustom=8, TypeXunfei=18, TypeOpenRouter=20, TypeAIProxyLibrary=21,
// TypeFastGPT=22, TypeAWS=33, TypeCloudflare=39, TypeVertexAi=41, TypeCodex=57, TypeAdvancedCustom=58。
const (
	TypeOpenAI         = 1
	TypeMidjourney     = 2
	TypeAzure          = 3
	TypeOllama         = 4
	TypeMidjourneyPlus = 5
	TypePaLM           = 11
	TypeAnthropic      = 14
	TypeBaidu          = 15
	TypeZhipu          = 16
	TypeAli            = 17
	Type360            = 19
	TypeTencent        = 23
	TypeGemini         = 24
	TypeMoonshot       = 25
	TypeZhipuV4        = 26
	TypePerplexity     = 27
	TypeLingYiWanWu    = 31
	TypeCohere         = 34
	TypeMiniMax        = 35
	TypeSunoAPI        = 36
	TypeDify           = 37
	TypeJina           = 38
	TypeSiliconFlow    = 40
	TypeMistral        = 42
	TypeDeepSeek       = 43
	TypeMokaAI         = 44
	TypeVolcEngine     = 45
	TypeBaiduV2        = 46
	TypeXai            = 48
	TypeCoze           = 49
	TypeKling          = 50
	TypeJimeng         = 51
	TypeVidu           = 52
	TypeSubmodel       = 53
	TypeDoubaoVideo    = 54
	TypeOpenAI55       = 55
	TypeReplicate      = 56
)

// channelBaseURLs 与 new-api constant/channel.go ChannelBaseURLs 对齐（类型未填 base_url 时使用）。
var channelBaseURLs = map[int]string{
	1:  "https://api.openai.com",
	2:  "https://oa.api2d.net",
	4:  "http://localhost:11434",
	5:  "https://api.openai-sb.com",
	6:  "https://api.openaimax.com",
	7:  "https://api.ohmygpt.com",
	9:  "https://api.caipacity.com",
	10: "https://api.aiproxy.io",
	12: "https://api.api2gpt.com",
	13: "https://api.aigc2d.com",
	14: "https://api.anthropic.com",
	15: "https://aip.baidubce.com",
	16: "https://open.bigmodel.cn",
	17: "https://dashscope.aliyuncs.com",
	19: "https://api.360.cn",
	20: "https://openrouter.ai/api",
	21: "https://api.aiproxy.io",
	22: "https://fastgpt.run/api/openapi",
	23: "https://hunyuan.tencentcloudapi.com",
	24: "https://generativelanguage.googleapis.com",
	25: "https://api.moonshot.cn",
	26: "https://open.bigmodel.cn",
	27: "https://api.perplexity.ai",
	31: "https://api.lingyiwanwu.com",
	34: "https://api.cohere.ai",
	35: "https://api.minimax.chat",
	37: "https://api.dify.ai",
	38: "https://api.jina.ai",
	39: "https://api.cloudflare.com",
	40: "https://api.siliconflow.cn",
	42: "https://api.mistral.ai",
	43: "https://api.deepseek.com",
	44: "https://api.moka.ai",
	45: "https://ark.cn-beijing.volces.com",
	46: "https://qianfan.baidubce.com",
	48: "https://api.x.ai",
	49: "https://api.coze.cn",
	50: "https://api.klingai.com",
	51: "https://visual.volcengineapi.com",
	52: "https://api.vidu.cn",
	53: "https://llm.submodel.ai",
	54: "https://ark.cn-beijing.volces.com",
	55: "https://api.openai.com",
	56: "https://api.replicate.com",
	57: "https://chatgpt.com",
}

// specialChannelBase 对应主站 ChannelSpecialBases（套餐型 base_url 的特殊端点）。
type specialChannelBase struct {
	ClaudeBaseURL string
	OpenAIBaseURL string
}

var channelSpecialBases = map[string]specialChannelBase{
	"glm-coding-plan": {
		ClaudeBaseURL: "https://open.bigmodel.cn/api/anthropic",
		OpenAIBaseURL: "https://open.bigmodel.cn/api/coding/paas/v4",
	},
	"glm-coding-plan-international": {
		ClaudeBaseURL: "https://api.z.ai/api/anthropic",
		OpenAIBaseURL: "https://api.z.ai/api/coding/paas/v4",
	},
	"kimi-coding-plan": {
		ClaudeBaseURL: "https://api.kimi.com/coding",
		OpenAIBaseURL: "https://api.kimi.com/coding/v1",
	},
	"doubao-coding-plan": {
		ClaudeBaseURL: "https://ark.cn-beijing.volces.com/api/coding",
		OpenAIBaseURL: "https://ark.cn-beijing.volces.com/api/coding/v3",
	},
}

// DefaultBaseURLFor 返回内置默认 Base URL（参照 new-api ChannelBaseURLs / 前端 CHANNEL_TYPE_CONFIGS）。
func DefaultBaseURLFor(channelType int) string { return channelBaseURLs[channelType] }

// unsupportedTestTypes 与主站 channel-test.go 一致：这些类型不支持自动测试。
var unsupportedTestTypes = map[int]bool{
	TypeMidjourney: true, TypeMidjourneyPlus: true, TypeSunoAPI: true,
	TypeKling: true, TypeJimeng: true, TypeDoubaoVideo: true, TypeVidu: true,
}

func TestSupported(channelType int) bool { return !unsupportedTestTypes[channelType] }

// TestInput 连通性测试输入（来自渠道配置）。
type TestInput struct {
	ChannelType        int
	BaseURL            string
	Key                string
	OpenAIOrganization string
	Models             string
	TestModel          string
	EndpointType       string
	Other              string
	Settings           string
	Setting            string
	ModelMapping       string
}

// TestResult 连通性测试结果。
type TestResult struct {
	Ok             bool
	Model          string
	RequestPath    string
	HttpStatus     int
	ResponseTimeMs int
	Error          string
}

// ---- Relay 常量（对应主站 constant/api_type.go + relay/constant/relay_mode.go） ----

const (
	apiTypeOpenAI = iota
	apiTypeAnthropic
	apiTypeBaidu
	apiTypePaLM
	apiTypeZhipu
	apiTypeAli
	apiTypeXunfei
	apiTypeAIProxyLibrary
	apiTypeTencent
	apiTypeGemini
	apiTypeZhipuV4
	apiTypeOllama
	apiTypePerplexity
	apiTypeAws
	apiTypeCohere
	apiTypeDify
	apiTypeJina
	apiTypeCloudflare
	apiTypeSiliconFlow
	apiTypeVertexAi
	apiTypeMistral
	apiTypeDeepSeek
	apiTypeMokaAI
	apiTypeVolcEngine
	apiTypeBaiduV2
	apiTypeOpenRouter
	apiTypeXinference
	apiTypeXai
	apiTypeCoze
	apiTypeJimeng
	apiTypeMoonshot
	apiTypeSubmodel
	apiTypeMiniMax
	apiTypeReplicate
	apiTypeCodex
	apiTypeAdvancedCustom
)

// channelType2APIType 对齐主站 common.ChannelType2APIType。
func channelType2APIType(channelType int) (int, bool) {
	switch channelType {
	case TypeOpenAI:
		return apiTypeOpenAI, true
	case TypeAnthropic:
		return apiTypeAnthropic, true
	case TypeBaidu:
		return apiTypeBaidu, true
	case TypePaLM:
		return apiTypePaLM, true
	case TypeZhipu:
		return apiTypeZhipu, true
	case TypeAli:
		return apiTypeAli, true
	case TypeXunfei:
		return apiTypeXunfei, true
	case TypeAIProxyLibrary:
		return apiTypeAIProxyLibrary, true
	case TypeTencent:
		return apiTypeTencent, true
	case TypeGemini:
		return apiTypeGemini, true
	case TypeZhipuV4:
		return apiTypeZhipuV4, true
	case TypeOllama:
		return apiTypeOllama, true
	case TypePerplexity:
		return apiTypePerplexity, true
	case TypeAWS:
		return apiTypeAws, true
	case TypeCohere:
		return apiTypeCohere, true
	case TypeDify:
		return apiTypeDify, true
	case TypeJina:
		return apiTypeJina, true
	case TypeCloudflare:
		return apiTypeCloudflare, true
	case TypeSiliconFlow:
		return apiTypeSiliconFlow, true
	case TypeVertexAi:
		return apiTypeVertexAi, true
	case TypeMistral:
		return apiTypeMistral, true
	case TypeDeepSeek:
		return apiTypeDeepSeek, true
	case TypeMokaAI:
		return apiTypeMokaAI, true
	case TypeVolcEngine:
		return apiTypeVolcEngine, true
	case TypeBaiduV2:
		return apiTypeBaiduV2, true
	case TypeOpenRouter:
		return apiTypeOpenRouter, true
	case 28: // Xinference
		return apiTypeXinference, true
	case TypeXai:
		return apiTypeXai, true
	case TypeCoze:
		return apiTypeCoze, true
	case TypeJimeng:
		return apiTypeJimeng, true
	case TypeMoonshot:
		return apiTypeMoonshot, true
	case TypeSubmodel:
		return apiTypeSubmodel, true
	case TypeMiniMax:
		return apiTypeMiniMax, true
	case TypeReplicate:
		return apiTypeReplicate, true
	case TypeCodex:
		return apiTypeCodex, true
	case TypeAdvancedCustom:
		return apiTypeAdvancedCustom, true
	}
	return apiTypeOpenAI, false
}

// RelayMode 常量（对齐主站 relay/constant/relay_mode.go 的 iota 顺序）。
const (
	relayModeUnknown = iota
	relayModeChatCompletions
	relayModeCompletions
	relayModeEmbeddings
	relayModeModerations
	relayModeImagesGenerations
	relayModeImagesEdits
	relayModeEdits
	_
	_
	_
	_
	_
	_
	_
	_
	_
	_
	_
	_
	_
	_
	_
	_
	_
	_
	_
	_
	_
	_
	_
	_
	relayModeRerank
	relayModeResponses
	relayModeRealtime
	relayModeGemini
	relayModeResponsesCompact
)

// path2RelayMode 对齐主站 relay/constant.Path2RelayMode。
func path2RelayMode(path string) int {
	switch {
	case strings.HasPrefix(path, "/v1/chat/completions") || strings.HasPrefix(path, "/pg/chat/completions"):
		return relayModeChatCompletions
	case strings.HasPrefix(path, "/v1/completions"):
		return relayModeCompletions
	case strings.HasPrefix(path, "/v1/embeddings"):
		return relayModeEmbeddings
	case strings.HasSuffix(path, "embeddings"):
		return relayModeEmbeddings
	case strings.HasPrefix(path, "/v1/moderations"):
		return relayModeModerations
	case strings.HasPrefix(path, "/v1/images/generations"):
		return relayModeImagesGenerations
	case strings.HasPrefix(path, "/v1/images/edits"):
		return relayModeImagesEdits
	case strings.HasPrefix(path, "/v1/edits"):
		return relayModeEdits
	case strings.HasPrefix(path, "/v1/responses/compact"):
		return relayModeResponsesCompact
	case strings.HasPrefix(path, "/v1/responses"):
		return relayModeResponses
	case strings.HasPrefix(path, "/v1/audio/speech"):
		return 27
	case strings.HasPrefix(path, "/v1/audio/transcriptions"):
		return 28
	case strings.HasPrefix(path, "/v1/audio/translations"):
		return 29
	case strings.HasPrefix(path, "/v1/rerank"):
		return relayModeRerank
	case strings.HasPrefix(path, "/v1/realtime"):
		return relayModeRealtime
	case strings.HasPrefix(path, "/v1beta/models") || strings.HasPrefix(path, "/v1/models"):
		return relayModeGemini
	}
	return relayModeUnknown
}

// RelayFormat 常量（内部字符串枚举）。
const (
	relayFormatOpenAI                    = "openai"
	relayFormatOpenAIResponses           = "openai_responses"
	relayFormatOpenAIResponsesCompaction = "openai_responses_compaction"
	relayFormatClaude                    = "claude"
	relayFormatGemini                    = "gemini"
	relayFormatRerank                    = "rerank"
	relayFormatOpenAIImage               = "openai_image"
	relayFormatEmbedding                 = "embedding"
)

const (
	compactModelSuffix        = "-openai-compact"
	azureDefaultAPIVersion    = "2025-04-01-preview"
	vertexDefaultAPIVersion   = "v1"
	codexTestResponseID       = "chatcmpl-supply-hub-test"
	testModelDefault          = "gpt-4o-mini"
	testChatPrompt            = "hi"
	testImagePrompt           = "a cute cat"
	testEmbeddingInput        = "hello world"
	maxRequestPathBytes       = 128
	azureNoRemoveDotTime      = int64(1746835200) // 2025-05-10 00:00:00 UTC
	claudeDefaultMaxTokens    = 8192
	claudeThinkingBudgetRatio = 0.8
)

// testRelayInfo 测试期间相当于主站的 relaycommon.RelayInfo 子集。
type testRelayInfo struct {
	ChannelType    int
	APIType        int
	BaseURL        string
	Key            string
	Organization   string
	ApiVersion     string
	Other          string
	Settings       map[string]any
	Setting        map[string]any
	RelayFormat    string
	RelayMode      int
	IsStream       bool
	RequestURLPath string
	OriginModel    string
	UpstreamModel  string
	IsModelMapped  bool
	// 各类型初始化后写入
	IsGeminiBatchEmbedding bool
	IsSyncImageModel       bool
	ClaudeBetaQuery        bool
	// 其它上下文字段（对应主站 SetupContextForSelectedChannel 的 c.Set）
	Plugin                string
	BotID                 string
	AzureResponsesVersion string
	ReasoningEffort       string
}

func (i *testRelayInfo) settingBool(key string) bool {
	if i.Settings == nil {
		return false
	}
	v, _ := i.Settings[key].(bool)
	return v
}

func (i *testRelayInfo) settingString(key, def string) string {
	if i.Settings != nil {
		if v, ok := i.Settings[key].(string); ok && v != "" {
			return v
		}
	}
	return def
}

// 失败类型
type testFail struct {
	err error
}

func (f *testFail) Error() string { return f.err.Error() }

func failf(format string, args ...any) error { return &testFail{err: fmt.Errorf(format, args...)} }

// TestChannel 参照 new-api 主站 controller/channel-test.go 的逻辑做连通性测试。
func TestChannel(ctx context.Context, in TestInput, timeout time.Duration) *TestResult {
	return testChannelWith(ctx, in, timeout, nil, "")
}

// testChannelWith 仅供测试注入 Transport 或重写 host（AWS/Tencent 等写死域名的 adaptor）。
func testChannelWith(ctx context.Context, in TestInput, timeout time.Duration, rt http.RoundTripper, baseOverride string) *TestResult {
	res := &TestResult{}
	if !TestSupported(in.ChannelType) {
		res.Error = "该渠道类型不支持自动测试"
		return res
	}
	base := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	settings := parseTestSettings(in.Settings)
	if baseOverride != "" {
		base = strings.TrimRight(baseOverride, "/")
	}
	if base == "" {
		base = DefaultBaseURLFor(in.ChannelType)
	}
	if base == "" && in.ChannelType != TypeAdvancedCustom && in.ChannelType != TypeVertexAi && in.ChannelType != TypeAWS {
		res.Error = "渠道 base_url 为空"
		return res
	}

	model := pickTestModel(in)
	res.Model = model

	// ---- 请求路径与端点判定 ----
	endpoint := normalizeTestEndpoint(in, model)
	requestPath := resolveTestRequestPath(in, model, endpoint)

	// 与主站一致：若路径为 /v1/responses/compact*，模型追加 compact 后缀
	if strings.HasPrefix(requestPath, "/v1/responses/compact") {
		model = withCompactModelSuffix(model)
	}
	relayFormat := resolveRelayFormat(endpoint, requestPath)
	relayMode := path2RelayMode(requestPath)
	if relayFormat == relayFormatRerank {
		relayMode = relayModeRerank
	}
	if relayFormat == relayFormatOpenAIResponses {
		relayMode = relayModeResponses
	}
	if relayFormat == relayFormatOpenAIResponsesCompaction && relayMode == relayModeUnknown {
		relayMode = relayModeResponsesCompact
	}
	isStream := in.ChannelType == TypeCodex

	info := &testRelayInfo{
		ChannelType:           in.ChannelType,
		BaseURL:               base,
		Key:                   in.Key,
		Organization:          strings.TrimSpace(in.OpenAIOrganization),
		Other:                 in.Other,
		Settings:              settings,
		Setting:               parseTestSettings(in.Setting),
		RelayFormat:           relayFormat,
		RelayMode:             relayMode,
		IsStream:              isStream,
		RequestURLPath:        requestPath,
		OriginModel:           model,
		UpstreamModel:         model,
		AzureResponsesVersion: strings.TrimSpace(settingStringFromMap(settings, "azure_responses_version")),
	}
	apiType, _ := channelType2APIType(in.ChannelType)
	info.APIType = apiType
	// SetupContextForSelectedChannel：按类型设置 api_version / region / plugin / bot_id
	applyTestChannelContext(info, in.Other)

	request := buildTestRequest(model, endpoint, in, isStream)

	// ---- ModelMappedHelper ----
	if err := modelMappedHelper(in.ModelMapping, info, request); err != nil {
		res.Error = err.Error()
		return res
	}

	if relayMode == relayModeResponsesCompact && apiType != apiTypeOpenAI && apiType != apiTypeCodex {
		res.Error = fmt.Sprintf("responses compaction test only supports openai/codex channels, got api type %d", apiType)
		return res
	}
	if apiType == apiTypeAIProxyLibrary {
		res.Error = fmt.Sprintf("invalid api type: %d, adaptor is nil", apiType)
		return res
	}

	// ---- 适配器：转换 -> URL -> Header ----
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	adaptor := newTestAdaptor(info)
	if err := adaptor.init(); err != nil {
		res.Error = truncateStr(sanitizeErr(err), 512)
		return res
	}
	converted, err := adaptor.convert(request)
	if err != nil {
		res.Error = truncateStr(sanitizeErr(err), 512)
		return res
	}
	fullURL, err := adaptor.requestURL()
	if err != nil {
		res.Error = truncateStr(sanitizeErr(err), 512)
		return res
	}
	res.Model = info.OriginModel
	res.RequestPath = sanitizeRequestPath(fullURL, adaptor.sensitiveQueryKeys())
	headers, err := adaptor.requestHeaders()
	if err != nil {
		res.Error = truncateStr(sanitizeErr(err), 512)
		return res
	}
	raw, err := marshalTestRequest(converted)
	if err != nil {
		res.Error = truncateStr("序列化请求失败: "+err.Error(), 512)
		return res
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fullURL, strings.NewReader(string(raw)))
	if err != nil {
		res.Error = "构造请求失败: " + sanitizeErr(err)
		return res
	}
	for k, vals := range headers {
		req.Header[k] = vals
	}
	client := &http.Client{Timeout: timeout}
	if rt != nil {
		client.Transport = rt
	}
	start := time.Now()
	resp, err := client.Do(req)
	res.ResponseTimeMs = int(time.Since(start).Milliseconds())
	if err != nil {
		res.Error = truncateStr("请求失败: "+sanitizeErr(err), 512)
		return res
	}
	defer resp.Body.Close()
	var body []byte
	if isStream {
		body, _ = io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	} else {
		body, _ = io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	}
	res.HttpStatus = resp.StatusCode
	if resp.StatusCode != http.StatusOK {
		res.Error = truncateStr(fmt.Sprintf("HTTP %d: %s", resp.StatusCode, summarizeBody(body)), 512)
		return res
	}
	if apErr := adaptor.checkResponse(body); apErr != nil {
		res.Error = truncateStr(sanitizeErr(apErr), 512)
		return res
	}
	if msg := detectErrorFromTestResponseBody(body); msg != "" {
		res.Error = truncateStr(msg, 512)
		return res
	}
	if isStream {
		if err := validateStreamTestResponseBody(body); err != nil {
			res.Error = truncateStr(err.Error(), 512)
			return res
		}
	}
	res.Ok = true
	return res
}

// applyTestChannelContext 对齐主站 SetupContextForSelectedChannel 的类型分支。
func applyTestChannelContext(info *testRelayInfo, other string) {
	switch info.ChannelType {
	case TypeAzure, TypeXunfei, TypeGemini, TypeCloudflare, TypeMokaAI:
		info.ApiVersion = strings.TrimSpace(other)
	case TypeVertexAi:
		info.ApiVersion = strings.TrimSpace(other)
	case TypeAli:
		info.Plugin = other
	case TypeCoze:
		info.BotID = other
	default:
		info.ApiVersion = ""
	}
}

func settingStringFromMap(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, _ := m[key].(string)
	return v
}

func marshalTestRequest(converted any) ([]byte, error) {
	return json.Marshal(converted)
}

func parseTestSettings(raw string) map[string]any {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil
	}
	return m
}

func pickTestModel(in TestInput) string {
	if m := strings.TrimSpace(in.TestModel); m != "" {
		return m
	}
	for _, m := range strings.Split(in.Models, ",") {
		if m = strings.TrimSpace(m); m != "" {
			return m
		}
	}
	return testModelDefault
}

// normalizeTestEndpoint 对齐主站 normalizeChannelTestEndpoint，并把前端下划线值归一化为连字符值。
func normalizeTestEndpoint(in TestInput, model string) string {
	ep := strings.TrimSpace(in.EndpointType)
	if ep != "" {
		ep = strings.ReplaceAll(ep, "_", "-")
		if ep == "rerank" {
			ep = "jina-rerank"
		}
		return ep
	}
	if strings.HasSuffix(model, compactModelSuffix) {
		return "openai-response-compact"
	}
	if in.ChannelType == TypeCodex {
		return "openai-response"
	}
	return ""
}

func resolveTestRequestPath(in TestInput, model, endpoint string) string {
	path := "/v1/chat/completions"
	if endpoint != "" {
		switch endpoint {
		case "openai":
			path = "/v1/chat/completions"
		case "openai-response":
			path = "/v1/responses"
		case "openai-response-compact":
			path = "/v1/responses/compact"
		case "anthropic":
			path = "/v1/messages"
		case "gemini":
			path = "/v1beta/models/{model}:generateContent"
		case "jina-rerank":
			path = "/v1/rerank"
		case "image-generation":
			path = "/v1/images/generations"
		case "embeddings":
			path = "/v1/embeddings"
		}
		return path
	}
	lm := strings.ToLower(model)
	if strings.Contains(lm, "rerank") {
		path = "/v1/rerank"
	}
	if strings.Contains(lm, "embedding") || strings.HasPrefix(model, "m3e") || strings.Contains(model, "bge-") || strings.Contains(lm, "embed") || in.ChannelType == TypeMokaAI {
		path = "/v1/embeddings"
	}
	if in.ChannelType == TypeVolcEngine && strings.Contains(model, "seedream") {
		path = "/v1/images/generations"
	}
	if strings.Contains(lm, "codex") {
		path = "/v1/responses"
	}
	if strings.HasSuffix(model, compactModelSuffix) {
		path = "/v1/responses/compact"
	}
	return path
}

func resolveRelayFormat(endpoint, path string) string {
	if endpoint != "" {
		switch endpoint {
		case "openai":
			return relayFormatOpenAI
		case "openai-response":
			return relayFormatOpenAIResponses
		case "openai-response-compact":
			return relayFormatOpenAIResponsesCompaction
		case "anthropic":
			return relayFormatClaude
		case "gemini":
			return relayFormatGemini
		case "jina-rerank":
			return relayFormatRerank
		case "image-generation":
			return relayFormatOpenAIImage
		case "embeddings":
			return relayFormatEmbedding
		}
		return relayFormatOpenAI
	}
	format := relayFormatOpenAI
	p := strings.Split(path, "?")[0]
	switch {
	case p == "/v1/embeddings":
		format = relayFormatEmbedding
	case p == "/v1/images/generations":
		format = relayFormatOpenAIImage
	case p == "/v1/messages":
		format = relayFormatClaude
	case strings.Contains(p, "/v1beta/models"):
		format = relayFormatGemini
	case p == "/v1/rerank" || p == "/rerank":
		format = relayFormatRerank
	case p == "/v1/responses":
		format = relayFormatOpenAIResponses
	case strings.HasPrefix(p, "/v1/responses/compact"):
		format = relayFormatOpenAIResponsesCompaction
	}
	return format
}

func withCompactModelSuffix(model string) string {
	if strings.HasSuffix(model, compactModelSuffix) {
		return model
	}
	return model + compactModelSuffix
}

func trimCompactModelSuffix(model string) string {
	return strings.TrimSuffix(model, compactModelSuffix)
}

// ---- 测试请求 DTO ----

type testChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// generalOpenAIRequest 覆盖主站 dto.GeneralOpenAIRequest 中测试会用到的字段，保持字段顺序一致。
type generalOpenAIRequest struct {
	Model                  string            `json:"model,omitempty"`
	Messages               []testMessage     `json:"messages,omitempty"`
	Prompt                 any               `json:"prompt,omitempty"`
	Prefix                 any               `json:"prefix,omitempty"`
	Suffix                 any               `json:"suffix,omitempty"`
	Stream                 *bool             `json:"stream,omitempty"`
	StreamOptions          *streamOptions    `json:"stream_options,omitempty"`
	MaxTokens              *uint             `json:"max_tokens,omitempty"`
	MaxCompletionTokens    *uint             `json:"max_completion_tokens,omitempty"`
	ReasoningEffort        string            `json:"reasoning_effort,omitempty"`
	Verbosity              json.RawMessage   `json:"verbosity,omitempty"`
	Temperature            *float64          `json:"temperature,omitempty"`
	TopP                   *float64          `json:"top_p,omitempty"`
	TopK                   *int              `json:"top_k,omitempty"`
	Stop                   any               `json:"stop,omitempty"`
	N                      *int              `json:"n,omitempty"`
	Input                  any               `json:"input,omitempty"`
	Instruction            string            `json:"instruction,omitempty"`
	Size                   string            `json:"size,omitempty"`
	Functions              json.RawMessage   `json:"functions,omitempty"`
	FrequencyPenalty       *float64          `json:"frequency_penalty,omitempty"`
	PresencePenalty        *float64          `json:"presence_penalty,omitempty"`
	ResponseFormat         *testResponseFmt  `json:"response_format,omitempty"`
	EncodingFormat         json.RawMessage   `json:"encoding_format,omitempty"`
	Seed                   *float64          `json:"seed,omitempty"`
	ParallelTooCalls       *bool             `json:"parallel_tool_calls,omitempty"`
	Tools                  []testTool        `json:"tools,omitempty"`
	ToolChoice             any               `json:"tool_choice,omitempty"`
	FunctionCall           json.RawMessage   `json:"function_call,omitempty"`
	User                   json.RawMessage   `json:"user,omitempty"`
	ServiceTier            json.RawMessage   `json:"service_tier,omitempty"`
	LogProbs               *bool             `json:"logprobs,omitempty"`
	TopLogProbs            *int              `json:"top_logprobs,omitempty"`
	Dimensions             *int              `json:"dimensions,omitempty"`
	Modalities             json.RawMessage   `json:"modalities,omitempty"`
	Audio                  json.RawMessage   `json:"audio,omitempty"`
	SafetyIdentifier       json.RawMessage   `json:"safety_identifier,omitempty"`
	Store                  json.RawMessage   `json:"store,omitempty"`
	PromptCacheKey         string            `json:"prompt_cache_key,omitempty"`
	PromptCacheRetention   json.RawMessage   `json:"prompt_cache_retention,omitempty"`
	LogitBias              json.RawMessage   `json:"logit_bias,omitempty"`
	Metadata               json.RawMessage   `json:"metadata,omitempty"`
	Prediction             json.RawMessage   `json:"prediction,omitempty"`
	ExtraBody              json.RawMessage   `json:"extra_body,omitempty"`
	SearchParameters       json.RawMessage   `json:"search_parameters,omitempty"`
	WebSearchOptions       *webSearchOptions `json:"web_search_options,omitempty"`
	Usage                  json.RawMessage   `json:"usage,omitempty"`
	Reasoning              json.RawMessage   `json:"reasoning,omitempty"`
	VlHighResolutionImages json.RawMessage   `json:"vl_high_resolution_images,omitempty"`
	EnableThinking         json.RawMessage   `json:"enable_thinking,omitempty"`
	ChatTemplateKwargs     json.RawMessage   `json:"chat_template_kwargs,omitempty"`
	EnableSearch           json.RawMessage   `json:"enable_search,omitempty"`
	Think                  json.RawMessage   `json:"think,omitempty"`
	WebSearch              json.RawMessage   `json:"web_search,omitempty"`
	THINKING               json.RawMessage   `json:"thinking,omitempty"`
	SearchDomainFilter     json.RawMessage   `json:"search_domain_filter,omitempty"`
	SearchRecencyFilter    json.RawMessage   `json:"search_recency_filter,omitempty"`
	ReturnImages           *bool             `json:"return_images,omitempty"`
	ReturnRelatedQuestions *bool             `json:"return_related_questions,omitempty"`
	SearchMode             json.RawMessage   `json:"search_mode,omitempty"`
	ReasoningSplit         json.RawMessage   `json:"reasoning_split,omitempty"`
}

type streamOptions struct {
	IncludeUsage       bool `json:"include_usage,omitempty"`
	IncludeObfuscation bool `json:"include_obfuscation,omitempty"`
}

type webSearchOptions struct {
	SearchContextSize string          `json:"search_context_size,omitempty"`
	UserLocation      json.RawMessage `json:"user_location,omitempty"`
}

type testResponseFmt struct {
	Type       string          `json:"type,omitempty"`
	JsonSchema json.RawMessage `json:"json_schema,omitempty"`
}

type testTool struct {
	Type     string       `json:"type,omitempty"`
	Function testToolFunc `json:"function"`
}

type testToolFunc struct {
	Description string `json:"description,omitempty"`
	Name        string `json:"name"`
	Parameters  any    `json:"parameters,omitempty"`
}

type testMessage struct {
	Role             string          `json:"role"`
	Content          any             `json:"content"`
	Name             *string         `json:"name,omitempty"`
	Prefix           *bool           `json:"prefix,omitempty"`
	ReasoningContent *string         `json:"reasoning_content,omitempty"`
	Reasoning        *string         `json:"reasoning,omitempty"`
	ToolCalls        json.RawMessage `json:"tool_calls,omitempty"`
	ToolCallId       string          `json:"tool_call_id,omitempty"`
}

func (r *generalOpenAIRequest) GetMaxTokens() uint {
	if r.MaxCompletionTokens != nil && *r.MaxCompletionTokens != 0 {
		return *r.MaxCompletionTokens
	}
	if r.MaxTokens != nil {
		return *r.MaxTokens
	}
	return 0
}

func (r *generalOpenAIRequest) isStream() bool { return r.Stream != nil && *r.Stream }

func (r *generalOpenAIRequest) setModel(m string) {
	if m != "" {
		r.Model = m
	}
}

type embeddingRequest struct {
	Model            string   `json:"model"`
	Input            any      `json:"input"`
	EncodingFormat   string   `json:"encoding_format,omitempty"`
	Dimensions       *int     `json:"dimensions,omitempty"`
	User             string   `json:"user,omitempty"`
	Seed             *float64 `json:"seed,omitempty"`
	Temperature      *float64 `json:"temperature,omitempty"`
	TopP             *float64 `json:"top_p,omitempty"`
	FrequencyPenalty *float64 `json:"frequency_penalty,omitempty"`
	PresencePenalty  *float64 `json:"presence_penalty,omitempty"`
}

func (r *embeddingRequest) setModel(m string) {}
func (r *embeddingRequest) isStream() bool    { return false }

// parseInput 对齐主站 EmbeddingRequest.ParseInput。
func (r *embeddingRequest) parseInput() []string {
	var inputs []string
	switch v := r.Input.(type) {
	case string:
		if v != "" {
			inputs = append(inputs, v)
		}
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				inputs = append(inputs, s)
			}
		}
	case []string:
		for _, s := range v {
			if s != "" {
				inputs = append(inputs, s)
			}
		}
	}
	return inputs
}

type rerankRequest struct {
	Documents       []any  `json:"documents"`
	Query           string `json:"query"`
	Model           string `json:"model"`
	TopN            *int   `json:"top_n,omitempty"`
	ReturnDocuments *bool  `json:"return_documents,omitempty"`
	MaxChunkPerDoc  *int   `json:"max_chunk_per_doc,omitempty"`
	OverLapTokens   *int   `json:"overlap_tokens,omitempty"`
}

func (r *rerankRequest) setModel(m string) { r.Model = m }
func (r *rerankRequest) isStream() bool    { return false }

type imageRequest struct {
	Model             string                     `json:"model"`
	Prompt            string                     `json:"prompt"`
	N                 *uint                      `json:"n,omitempty"`
	Size              string                     `json:"size,omitempty"`
	Quality           string                     `json:"quality,omitempty"`
	ResponseFormat    string                     `json:"response_format,omitempty"`
	Style             json.RawMessage            `json:"style,omitempty"`
	User              json.RawMessage            `json:"user,omitempty"`
	ExtraFields       json.RawMessage            `json:"extra_fields,omitempty"`
	Background        json.RawMessage            `json:"background,omitempty"`
	Moderation        json.RawMessage            `json:"moderation,omitempty"`
	OutputFormat      json.RawMessage            `json:"output_format,omitempty"`
	OutputCompression json.RawMessage            `json:"output_compression,omitempty"`
	PartialImages     json.RawMessage            `json:"partial_images,omitempty"`
	Stream            *bool                      `json:"stream,omitempty"`
	Images            json.RawMessage            `json:"images,omitempty"`
	Mask              json.RawMessage            `json:"mask,omitempty"`
	InputFidelity     json.RawMessage            `json:"input_fidelity,omitempty"`
	Watermark         *bool                      `json:"watermark,omitempty"`
	WatermarkEnabled  *bool                      `json:"watermark_enabled,omitempty"`
	UserId            json.RawMessage            `json:"user_id,omitempty"`
	Image             json.RawMessage            `json:"image,omitempty"`
	Extra             map[string]json.RawMessage `json:"-"`
}

func (r *imageRequest) setModel(m string) { r.Model = m }
func (r *imageRequest) isStream() bool    { return r.Stream != nil && *r.Stream }

type reasoningInfo struct {
	Effort  string          `json:"effort,omitempty"`
	Summary string          `json:"summary,omitempty"`
	Mode    json.RawMessage `json:"mode,omitempty"`
	Context json.RawMessage `json:"context,omitempty"`
}

type openAIResponsesRequest struct {
	Model                string          `json:"model"`
	Input                json.RawMessage `json:"input,omitempty"`
	Include              json.RawMessage `json:"include,omitempty"`
	Conversation         json.RawMessage `json:"conversation,omitempty"`
	ContextManagement    json.RawMessage `json:"context_management,omitempty"`
	Instructions         json.RawMessage `json:"instructions,omitempty"`
	MaxOutputTokens      *uint           `json:"max_output_tokens,omitempty"`
	TopLogProbs          *int            `json:"top_logprobs,omitempty"`
	Metadata             json.RawMessage `json:"metadata,omitempty"`
	Moderation           json.RawMessage `json:"moderation,omitempty"`
	ParallelToolCalls    json.RawMessage `json:"parallel_tool_calls,omitempty"`
	PreviousResponseID   string          `json:"previous_response_id,omitempty"`
	Reasoning            *reasoningInfo  `json:"reasoning,omitempty"`
	ServiceTier          string          `json:"service_tier,omitempty"`
	Store                json.RawMessage `json:"store,omitempty"`
	PromptCacheKey       json.RawMessage `json:"prompt_cache_key,omitempty"`
	PromptCacheOptions   json.RawMessage `json:"prompt_cache_options,omitempty"`
	PromptCacheRetention json.RawMessage `json:"prompt_cache_retention,omitempty"`
	SafetyIdentifier     json.RawMessage `json:"safety_identifier,omitempty"`
	Stream               *bool           `json:"stream,omitempty"`
	StreamOptions        *streamOptions  `json:"stream_options,omitempty"`
	Temperature          *float64        `json:"temperature,omitempty"`
	Text                 json.RawMessage `json:"text,omitempty"`
	ToolChoice           json.RawMessage `json:"tool_choice,omitempty"`
	Tools                json.RawMessage `json:"tools,omitempty"`
	TopP                 *float64        `json:"top_p,omitempty"`
	Truncation           json.RawMessage `json:"truncation,omitempty"`
	User                 json.RawMessage `json:"user,omitempty"`
	MaxToolCalls         *uint           `json:"max_tool_calls,omitempty"`
	Prompt               json.RawMessage `json:"prompt,omitempty"`
	ClientMetadata       json.RawMessage `json:"client_metadata,omitempty"`
	EnableThinking       json.RawMessage `json:"enable_thinking,omitempty"`
	Preset               json.RawMessage `json:"preset,omitempty"`
}

func (r *openAIResponsesRequest) setModel(m string) { r.Model = m }
func (r *openAIResponsesRequest) isStream() bool    { return r.Stream != nil && *r.Stream }

type responsesCompactionRequest struct {
	Model                string          `json:"model"`
	Input                json.RawMessage `json:"input,omitempty"`
	Instructions         json.RawMessage `json:"instructions,omitempty"`
	PreviousResponseID   string          `json:"previous_response_id,omitempty"`
	Tools                json.RawMessage `json:"tools,omitempty"`
	ParallelToolCalls    json.RawMessage `json:"parallel_tool_calls,omitempty"`
	Reasoning            *reasoningInfo  `json:"reasoning,omitempty"`
	ServiceTier          string          `json:"service_tier,omitempty"`
	PromptCacheKey       json.RawMessage `json:"prompt_cache_key,omitempty"`
	PromptCacheOptions   json.RawMessage `json:"prompt_cache_options,omitempty"`
	PromptCacheRetention json.RawMessage `json:"prompt_cache_retention,omitempty"`
	Text                 json.RawMessage `json:"text,omitempty"`
}

func (r *responsesCompactionRequest) setModel(m string) { r.Model = m }
func (r *responsesCompactionRequest) isStream() bool    { return false }

// testRequest 为四类可转换请求的统一接口。
type testRequest interface {
	setModel(m string)
	jsonBody() any
	isStream() bool
}

type generalRequestWrap struct{ *generalOpenAIRequest }

func (w generalRequestWrap) jsonBody() any { return w.generalOpenAIRequest }
func (w generalRequestWrap) isStream() bool {
	return w.Stream != nil && *w.Stream
}

type embeddingRequestWrap struct{ *embeddingRequest }

func (w embeddingRequestWrap) jsonBody() any  { return w.embeddingRequest }
func (w embeddingRequestWrap) isStream() bool { return false }

type rerankRequestWrap struct{ *rerankRequest }

func (w rerankRequestWrap) jsonBody() any  { return w.rerankRequest }
func (w rerankRequestWrap) isStream() bool { return false }

type imageRequestWrap struct{ *imageRequest }

func (w imageRequestWrap) jsonBody() any  { return w.imageRequest }
func (w imageRequestWrap) isStream() bool { return w.Stream != nil && *w.Stream }

type responsesRequestWrap struct{ *openAIResponsesRequest }

func (w responsesRequestWrap) jsonBody() any  { return w.openAIResponsesRequest }
func (w responsesRequestWrap) isStream() bool { return w.Stream != nil && *w.Stream }

type compactionRequestWrap struct{ *responsesCompactionRequest }

func (w compactionRequestWrap) jsonBody() any  { return w.responsesCompactionRequest }
func (w compactionRequestWrap) isStream() bool { return false }

func buildTestRequest(model, endpoint string, in TestInput, isStream bool) testRequest {
	input := json.RawMessage(`[{"role":"user","content":"hi"}]`)
	streamPtr := func() *bool { b := isStream; return &b }
	if endpoint != "" {
		switch endpoint {
		case "embeddings":
			return embeddingRequestWrap{&embeddingRequest{Model: model, Input: []any{testEmbeddingInput}}}
		case "image-generation":
			n := uint(1)
			return imageRequestWrap{&imageRequest{Model: model, Prompt: testImagePrompt, N: &n, Size: "1024x1024"}}
		case "jina-rerank":
			topN := 2
			return rerankRequestWrap{&rerankRequest{
				Model: model, Query: "What is Deep Learning?",
				Documents: []any{"Deep Learning is a subset of machine learning.", "Machine learning is a field of artificial intelligence."},
				TopN:      &topN,
			}}
		case "openai-response":
			return responsesRequestWrap{&openAIResponsesRequest{Model: model, Input: input, Stream: streamPtr()}}
		case "openai-response-compact":
			return compactionRequestWrap{&responsesCompactionRequest{Model: model, Input: input}}
		case "anthropic", "gemini", "openai":
			maxTokens := uint(16)
			if endpoint == "gemini" {
				maxTokens = 3000
			}
			req := &generalOpenAIRequest{
				Model:     model,
				Stream:    streamPtr(),
				Messages:  []testMessage{{Role: "user", Content: testChatPrompt}},
				MaxTokens: &maxTokens,
			}
			if isStream {
				req.StreamOptions = &streamOptions{IncludeUsage: true}
			}
			return generalRequestWrap{req}
		}
	}
	lm := strings.ToLower(model)
	if strings.Contains(lm, "rerank") {
		topN := 2
		return rerankRequestWrap{&rerankRequest{
			Model: model, Query: "What is Deep Learning?",
			Documents: []any{"Deep Learning is a subset of machine learning.", "Machine learning is a field of artificial intelligence."},
			TopN:      &topN,
		}}
	}
	if strings.Contains(lm, "embedding") || strings.HasPrefix(model, "m3e") || strings.Contains(model, "bge-") {
		return embeddingRequestWrap{&embeddingRequest{Model: model, Input: []any{testEmbeddingInput}}}
	}
	if strings.HasSuffix(model, compactModelSuffix) {
		return compactionRequestWrap{&responsesCompactionRequest{Model: model, Input: input}}
	}
	if strings.Contains(lm, "codex") {
		return responsesRequestWrap{&openAIResponsesRequest{Model: model, Input: input, Stream: streamPtr()}}
	}
	req := &generalOpenAIRequest{
		Model:    model,
		Stream:   streamPtr(),
		Messages: []testMessage{{Role: "user", Content: testChatPrompt}},
	}
	if isStream {
		req.StreamOptions = &streamOptions{IncludeUsage: true}
	}
	switch {
	case isOpenAIReasoningOModel(model):
		maxTokens := uint(16)
		req.MaxCompletionTokens = &maxTokens
	case strings.Contains(model, "thinking"):
		if !strings.Contains(model, "claude") {
			maxTokens := uint(50)
			req.MaxTokens = &maxTokens
		}
	case strings.Contains(model, "gemini"):
		maxTokens := uint(3000)
		req.MaxTokens = &maxTokens
	default:
		maxTokens := uint(16)
		req.MaxTokens = &maxTokens
	}
	return generalRequestWrap{req}
}

// buildFallbackImageRequest 用于 VolcEngine seedream 等自动检测到图片路径但测试请求原本不是 ImageRequest 的情况。
// 与主站偏差：主站此时会报 "invalid image request type"，hub 为兼容实际可用配置直接构造图片测试请求。
func buildFallbackImageRequest(model string) *imageRequest {
	n := uint(1)
	return &imageRequest{Model: model, Prompt: testImagePrompt, N: &n, Size: "1024x1024"}
}

func isOpenAIReasoningOModel(model string) bool {
	return strings.HasPrefix(model, "o1") || strings.HasPrefix(model, "o3") || strings.HasPrefix(model, "o4")
}

func isOpenAIGPT5Model(model string) bool {
	return strings.HasPrefix(model, "gpt-5")
}

// ---- ModelMappedHelper ----

func modelMappedHelper(mapping string, info *testRelayInfo, request testRequest) error {
	isResponsesCompact := info.RelayMode == relayModeResponsesCompact
	originModelName := info.OriginModel
	mappingModelName := originModelName
	if isResponsesCompact && strings.HasSuffix(originModelName, compactModelSuffix) {
		mappingModelName = strings.TrimSuffix(originModelName, compactModelSuffix)
	}
	if mapping != "" && mapping != "{}" {
		var modelMap map[string]string
		if err := json.Unmarshal([]byte(mapping), &modelMap); err != nil {
			return errors.New("unmarshal_model_mapping_failed")
		}
		currentModel := mappingModelName
		visited := map[string]bool{currentModel: true}
		done := false
		for !done {
			mapped, exists := modelMap[currentModel]
			if !exists || mapped == "" {
				break
			}
			if visited[mapped] {
				if mapped == currentModel {
					if currentModel == info.OriginModel {
						info.IsModelMapped = false
					} else {
						info.IsModelMapped = true
						info.UpstreamModel = currentModel
					}
					done = true
					break
				}
				return errors.New("model_mapping_contains_cycle")
			}
			visited[mapped] = true
			currentModel = mapped
			info.IsModelMapped = true
		}
		if info.IsModelMapped && !done {
			info.UpstreamModel = currentModel
		}
	}
	if isResponsesCompact {
		final := mappingModelName
		if info.IsModelMapped && info.UpstreamModel != "" {
			final = info.UpstreamModel
		}
		info.UpstreamModel = final
		info.OriginModel = withCompactModelSuffix(final)
	}
	if request != nil {
		request.setModel(info.UpstreamModel)
	}
	return nil
}

// ---- 响应校验（对齐主站 controller/channel-test.go） ----

func summarizeBody(b []byte) string {
	s := strings.TrimSpace(string(b))
	if s == "" {
		return "(空响应)"
	}
	return truncateStr(s, 400)
}

func validateStreamTestResponseBody(respBody []byte) error {
	b := strings.TrimSpace(string(respBody))
	if b == "" {
		return errors.New("stream response body is empty")
	}
	for _, line := range strings.Split(b, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		return nil
	}
	return errors.New("stream response body does not contain a valid stream event")
}

// detectErrorFromTestResponseBody 对齐主站 detectErrorFromTestResponseBody：
// 先整段 JSON 检测，再逐行检测 `data:` 负载。
func detectErrorFromTestResponseBody(respBody []byte) string {
	b := strings.TrimSpace(string(respBody))
	if b == "" {
		return ""
	}
	if message := detectErrorMessageFromJSONBytes([]byte(b)); message != "" {
		return "upstream error: " + message
	}
	for _, line := range strings.Split(b, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		if message := detectErrorMessageFromJSONBytes([]byte(payload)); message != "" {
			return "upstream error: " + message
		}
	}
	return ""
}

func detectErrorMessageFromJSONBytes(jsonBytes []byte) string {
	b := strings.TrimSpace(string(jsonBytes))
	if b == "" || (b[0] != '{' && b[0] != '[') {
		return ""
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal([]byte(b), &root); err != nil {
		return ""
	}
	errRaw, exists := root["error"]
	if !exists {
		return ""
	}
	trimmed := strings.TrimSpace(string(errRaw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	message := ""
	var obj struct {
		Message string `json:"message"`
		Error   struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(errRaw, &obj) == nil {
		message = obj.Message
		if message == "" {
			message = obj.Error.Message
		}
	}
	if message == "" {
		var s string
		if json.Unmarshal(errRaw, &s) == nil {
			message = s
		}
	}
	if message == "" {
		message = trimmed
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return "upstream returned error payload"
	}
	return message
}

// ---- RequestPath 脱敏 ----

var sensitiveQueryKeys = []string{
	"key", "api_key", "apikey", "access_token", "token", "secret", "client_secret",
	"auth", "authorization", "signature", "sig", "password",
}

func maskQueryValues(rawQuery string, extraKeys []string) string {
	if rawQuery == "" {
		return ""
	}
	keys := append([]string{}, sensitiveQueryKeys...)
	keys = append(keys, extraKeys...)
	parts := strings.Split(rawQuery, "&")
	for i, part := range parts {
		eq := strings.Index(part, "=")
		if eq < 0 {
			continue
		}
		k := part[:eq]
		lower := strings.ToLower(k)
		sensitive := false
		for _, sk := range keys {
			if lower == strings.ToLower(sk) {
				sensitive = true
				break
			}
		}
		if !sensitive {
			// 名称里包含 token/secret/key/password 的也脱敏（如 X-Api-Key）
			if strings.Contains(lower, "token") || strings.Contains(lower, "secret") || strings.Contains(lower, "password") || strings.Contains(lower, "apikey") {
				sensitive = true
			}
		}
		if sensitive {
			parts[i] = k + "=***"
		}
	}
	return strings.Join(parts, "&")
}

// sanitizeRequestPath 返回 path+query 的脱敏字符串，并截断到 128 字节以内。
func sanitizeRequestPath(fullURL string, extraQueryKeys []string) string {
	p := fullURL
	if u, err := url.Parse(fullURL); err == nil && u.Host != "" {
		p = u.EscapedPath()
		if p == "" {
			p = "/"
		}
		if u.RawQuery != "" {
			p += "?" + maskQueryValues(u.RawQuery, extraQueryKeys)
		}
	} else {
		qIdx := strings.Index(fullURL, "?")
		if qIdx >= 0 {
			p = fullURL[:qIdx] + "?" + maskQueryValues(fullURL[qIdx+1:], extraQueryKeys)
		}
	}
	p = redactSecretsInText(p)
	return truncateUTF8Bytes(p, maxRequestPathBytes)
}

// redactSecretsInText 将文本中形如 key=xxx / access_token=xxx 的敏感参数值替换为 ***。
func redactSecretsInText(s string) string {
	// 直接复用 maskQueryValues 逻辑处理 query 部分
	if i := strings.Index(s, "?"); i >= 0 {
		return s[:i] + "?" + maskQueryValues(s[i+1:], nil)
	}
	return s
}

func truncateUTF8Bytes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	// 按字节截断，但避免截断在多字节 UTF-8 中间
	cut := max
	for cut > 0 && s[cut]&0xC0 == 0x80 {
		cut--
	}
	return s[:cut]
}

// sanitizeErr 从错误文本中移除可能的密钥信息：*url.Error 只取内部错误；文本中出现的 URL 参数脱敏。
func sanitizeErr(err error) string {
	if err == nil {
		return ""
	}
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		return sanitizeErr(ue.Err)
	}
	msg := err.Error()
	if strings.Contains(msg, "?") {
		// 脱敏查询串中的敏感值
		if i := strings.Index(msg, "?"); i >= 0 {
			rest := msg[i+1:]
			end := len(rest)
			for j, c := range rest {
				if c == ' ' || c == '"' || c == ')' || c == '\n' {
					end = j
					break
				}
			}
			msg = msg[:i+1] + maskQueryValues(rest[:end], nil) + rest[end:]
		}
	}
	return msg
}

// truncateStr 按字节截断（保持与 service.go 的引用兼容）。
func truncateStr(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
