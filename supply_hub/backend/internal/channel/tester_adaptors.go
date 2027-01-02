package channel

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// testAdaptor 是主站各 relay/channel adaptor 在连通性测试内的合并实现：
// 按主站 GetAdaptor(apiType) 分发请求 URL、请求头、请求转换与响应校验。
type testAdaptor struct {
	info *testRelayInfo
	in   TestInput

	// 各 adaptor 初始化后的内部状态
	vertexRequestMode int
	isSyncImage       bool

	// Tencent
	tc tencentAdaptorState

	// Dify
	difyBotType int

	// Advanced Custom
	acResolved  bool
	acRoute     AdvancedCustomRoute
	acConverter string

	extraSensitiveKeys []string
}

func newTestAdaptor(info *testRelayInfo) *testAdaptor {
	return &testAdaptor{info: info}
}

// ---- 基础工具 ----

func testFullRequestURL(baseURL, requestURL string, channelType int) string {
	full := fmt.Sprintf("%s%s", baseURL, requestURL)
	if strings.HasPrefix(baseURL, "https://gateway.ai.cloudflare.com") {
		switch channelType {
		case TypeOpenAI:
			full = fmt.Sprintf("%s%s", baseURL, strings.TrimPrefix(requestURL, "/v1"))
		case TypeAzure:
			full = fmt.Sprintf("%s%s", baseURL, strings.TrimPrefix(requestURL, "/openai/deployments"))
		}
	}
	return full
}

func testSettingBoolFromMap(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	v, _ := m[key].(bool)
	return v
}

func testSettingStringFromMap(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, _ := m[key].(string)
	return v
}

func (a *testAdaptor) baseAPIHeaders(h http.Header) {
	// 对齐主站 SetupApiRequestHeader：测试请求为 POST + application/json，客户端 Accept 为空
	h.Set("Content-Type", "application/json")
	if a.info.IsStream {
		h.Set("Accept", "text/event-stream")
	}
}

func (a *testAdaptor) claudeCommonHeaders(h http.Header) {
	if strings.Contains(a.info.UpstreamModel, "claude") {
		// 占位：主站 CommonClaudeHeadersOperation 仅复制客户端 anthropic-beta 与 model_headers_settings（默认空）
	}
}

// ---- init ----

func (a *testAdaptor) init() error {
	info := a.info
	switch info.APIType {
	case apiTypeVertexAi:
		if strings.HasPrefix(info.UpstreamModel, "claude") {
			a.vertexRequestMode = 1 // RequestModeClaude
		} else if strings.Contains(info.UpstreamModel, "llama") || strings.Contains(info.UpstreamModel, "-maas") {
			a.vertexRequestMode = 3 // RequestModeOpenSource
		} else {
			a.vertexRequestMode = 2 // RequestModeGemini
		}
	case apiTypeTencent:
		a.tc.Action = "ChatCompletions"
		a.tc.Version = "2023-09-01"
		a.tc.Timestamp = time.Now().Unix()
	case apiTypeDify:
		a.difyBotType = 1 // BotTypeChatFlow
	}
	return nil
}

// ---- convert：按 RelayMode 分发，对齐主站 channel-test.go ----

func (a *testAdaptor) convert(request testRequest) (any, error) {
	info := a.info
	switch info.RelayMode {
	case relayModeEmbeddings:
		req, ok := request.(embeddingRequestWrap)
		if !ok {
			return nil, errors.New("invalid embedding request type")
		}
		return a.convertEmbedding(req.embeddingRequest)
	case relayModeImagesGenerations:
		req, ok := request.(imageRequestWrap)
		if !ok {
			// 与主站偏差：主站报 "invalid image request type"；hub 对自动检测到图片路径但测试请求
			// 非 ImageRequest 的情况（如 VolcEngine seedream）构造一个图片请求以兼容实际可用配置。
			return a.convertImage(buildFallbackImageRequest(info.UpstreamModel))
		}
		return a.convertImage(req.imageRequest)
	case relayModeRerank:
		req, ok := request.(rerankRequestWrap)
		if !ok {
			return nil, errors.New("invalid rerank request type")
		}
		return a.convertRerank(req.rerankRequest)
	case relayModeResponses:
		req, ok := request.(responsesRequestWrap)
		if !ok {
			return nil, errors.New("invalid response request type")
		}
		return a.convertResponses(req.openAIResponsesRequest)
	case relayModeResponsesCompact:
		switch req := request.(type) {
		case compactionRequestWrap:
			return a.convertResponses(&openAIResponsesRequest{
				Model:              req.Model,
				Input:              req.Input,
				Instructions:       req.Instructions,
				PreviousResponseID: req.PreviousResponseID,
			})
		case responsesRequestWrap:
			return a.convertResponses(req.openAIResponsesRequest)
		default:
			return nil, errors.New("invalid response compaction request type")
		}
	default:
		req, ok := request.(generalRequestWrap)
		if !ok {
			return nil, errors.New("invalid general request type")
		}
		return a.convertOpenAI(req.generalOpenAIRequest)
	}
}

func (a *testAdaptor) convertOpenAI(req *generalOpenAIRequest) (any, error) {
	if req == nil {
		return nil, errors.New("request is nil")
	}
	switch a.info.APIType {
	case apiTypeOpenAI, apiTypeOpenRouter, apiTypeXinference:
		return a.openAIConvertOpenAI(req)
	case apiTypeAnthropic:
		return a.claudeConvertOpenAI(req)
	case apiTypeGemini:
		return a.geminiConvertOpenAI(req)
	case apiTypeVertexAi:
		return a.vertexConvertOpenAI(req)
	case apiTypeAws:
		return a.awsConvertOpenAI(req)
	case apiTypeCodex:
		return nil, errors.New("codex channel: /v1/chat/completions endpoint not supported")
	case apiTypeOllama:
		return a.ollamaConvertOpenAI(req)
	case apiTypeCohere:
		return cohereConvertOpenAI(req), nil
	case apiTypeMoonshot:
		return a.moonshotConvertOpenAI(req), nil
	case apiTypeDeepSeek:
		return a.deepSeekConvertOpenAI(req)
	case apiTypeMiniMax:
		return req, nil
	case apiTypeZhipu:
		return zhipuConvertOpenAI(req), nil
	case apiTypeZhipuV4:
		return zhipuV4ConvertOpenAI(req), nil
	case apiTypeAli:
		return a.aliConvertOpenAI(req), nil
	case apiTypeBaidu:
		return baiduConvertOpenAI(req), nil
	case apiTypeBaiduV2:
		return a.baiduV2ConvertOpenAI(req), nil
	case apiTypeTencent:
		return a.tencentConvertOpenAI(req)
	case apiTypePaLM:
		return req, nil
	case apiTypePerplexity:
		return perplexityConvertOpenAI(req), nil
	case apiTypeXai:
		return a.xaiConvertOpenAI(req), nil
	case apiTypeMistral:
		return mistralConvertOpenAI(req), nil
	case apiTypeSubmodel:
		return req, nil
	case apiTypeDify:
		return a.difyConvertOpenAI(req), nil
	case apiTypeCoze:
		return a.cozeConvertOpenAI(req), nil
	case apiTypeJina:
		return req, nil
	case apiTypeSiliconFlow:
		return siliconFlowConvertOpenAI(req), nil
	case apiTypeMokaAI:
		if a.info.RelayMode == relayModeEmbeddings {
			return mokaEmbeddingFromOpenAI(req), nil
		}
		return nil, errors.New("not implemented")
	case apiTypeReplicate:
		return nil, errors.New("replicate adaptor: ConvertOpenAIRequest is not implemented")
	case apiTypeCloudflare:
		if a.info.RelayMode == relayModeCompletions {
			return cloudflareConvertCompletions(req), nil
		}
		return req, nil
	case apiTypeVolcEngine:
		a.volcEngineConvertThinkingSuffix(req)
		return req, nil
	case apiTypeXunfei:
		return req, nil
	case apiTypeAdvancedCustom:
		return a.advancedCustomConvertOpenAI(req)
	}
	return req, nil
}

func (a *testAdaptor) convertEmbedding(req *embeddingRequest) (any, error) {
	info := a.info
	switch info.APIType {
	case apiTypeGemini:
		return geminiConvertEmbedding(req, info)
	case apiTypeOllama:
		return ollamaConvertEmbedding(req), nil
	case apiTypeJina:
		req.EncodingFormat = ""
		return req, nil
	case apiTypeMokaAI:
		return req, nil
	case apiTypeVertexAi:
		return nil, errors.New("not implemented")
	case apiTypeAnthropic:
		return nil, errors.New("not implemented")
	case apiTypeAws:
		return nil, errors.New("not implemented")
	case apiTypeBaidu:
		return &baiduEmbeddingRequest{Input: req.parseInput()}, nil
	case apiTypeMoonshot, apiTypeMiniMax, apiTypeZhipuV4, apiTypeAli, apiTypeSiliconFlow,
		apiTypeCloudflare, apiTypeVolcEngine, apiTypeOpenAI, apiTypeOpenRouter, apiTypeXinference:
		return req, nil
	case apiTypeCodex:
		return nil, errors.New("codex channel: /v1/embeddings endpoint not supported")
	case apiTypeReplicate:
		return nil, errors.New("replicate adaptor: ConvertEmbeddingRequest is not implemented")
	case apiTypeAdvancedCustom:
		if err := a.resolveAdvancedCustom(); err != nil {
			return nil, err
		}
		if a.acConverter != advCustomConverterNone {
			return nil, fmt.Errorf("converter %q does not support embedding requests", a.acConverter)
		}
		return req, nil
	}
	return nil, errors.New("not implemented")
}

func (a *testAdaptor) convertImage(req *imageRequest) (any, error) {
	info := a.info
	switch info.APIType {
	case apiTypeGemini:
		return geminiConvertImage(req, info)
	case apiTypeVertexAi:
		return geminiConvertImage(req, info)
	case apiTypeMiniMax:
		if info.RelayMode != relayModeImagesGenerations {
			return nil, fmt.Errorf("unsupported image relay mode: %d", info.RelayMode)
		}
		return minimaxConvertImage(req), nil
	case apiTypeAli:
		return a.aliConvertImage(req)
	case apiTypeSiliconFlow:
		return siliconFlowConvertImage(req), nil
	case apiTypeXai:
		return xaiConvertImage(req), nil
	case apiTypeReplicate:
		return a.replicateConvertImage(req)
	case apiTypeOpenAI, apiTypeOpenRouter, apiTypeXinference, apiTypeZhipuV4, apiTypeVolcEngine:
		return req, nil
	case apiTypeCodex:
		return nil, errors.New("codex channel: endpoint not supported")
	case apiTypeAdvancedCustom:
		if err := a.resolveAdvancedCustom(); err != nil {
			return nil, err
		}
		if a.acConverter != advCustomConverterNone {
			return nil, fmt.Errorf("converter %q does not support image requests", a.acConverter)
		}
		return req, nil
	default:
		return nil, errors.New("not implemented")
	}
}

func (a *testAdaptor) convertRerank(req *rerankRequest) (any, error) {
	switch a.info.APIType {
	case apiTypeCohere:
		return cohereConvertRerank(req), nil
	case apiTypeAli:
		return aliConvertRerank(req), nil
	case apiTypeCodex:
		return nil, errors.New("codex channel: /v1/rerank endpoint not supported")
	case apiTypeReplicate:
		return nil, errors.New("replicate adaptor: ConvertRerankRequest is not implemented")
	case apiTypeJina, apiTypeSiliconFlow, apiTypeMoonshot, apiTypeOpenAI, apiTypeOpenRouter,
		apiTypeXinference, apiTypeCloudflare, apiTypeSubmodel:
		return req, nil
	case apiTypeVertexAi, apiTypeAws, apiTypeOllama, apiTypeGemini, apiTypeZhipu, apiTypeZhipuV4,
		apiTypeAnthropic, apiTypeBaidu, apiTypeBaiduV2, apiTypePerplexity, apiTypeXai,
		apiTypeMistral, apiTypeDify, apiTypeCoze, apiTypeMiniMax, apiTypeVolcEngine,
		apiTypeMokaAI, apiTypeDeepSeek, apiTypePaLM, apiTypeTencent:
		return nil, nil
	case apiTypeAdvancedCustom:
		return req, nil
	}
	return nil, nil
}

func (a *testAdaptor) convertResponses(req *openAIResponsesRequest) (any, error) {
	info := a.info
	switch info.APIType {
	case apiTypeOpenAI, apiTypeOpenRouter, apiTypeXinference:
		return a.openAIConvertResponses(req), nil
	case apiTypeGemini:
		return a.geminiConvertResponses(req)
	case apiTypeCodex:
		return a.codexConvertResponses(req), nil
	case apiTypeXai:
		if req.Model == "" && info != nil {
			req.Model = info.UpstreamModel
		}
		return req, nil
	case apiTypePerplexity, apiTypeAli, apiTypeVolcEngine, apiTypeZhipuV4, apiTypeCloudflare, apiTypeMoonshot:
		// 主站 Perplexity/Ali/VolcEngine/ZhipuV4/Cloudflare 原样返回；Moonshot 返回 not implemented
		if info.APIType == apiTypeMoonshot {
			return nil, errors.New("not implemented")
		}
		return req, nil
	case apiTypeAnthropic:
		return nil, errors.New("not implemented")
	case apiTypeReplicate:
		return nil, errors.New("replicate adaptor: ConvertOpenAIResponsesRequest is not implemented")
	case apiTypeAdvancedCustom:
		if err := a.resolveAdvancedCustom(); err != nil {
			return nil, err
		}
		switch a.acConverter {
		case advCustomConverterNone:
			old := info.ChannelType
			info.ChannelType = TypeOpenAI
			defer func() { info.ChannelType = old }()
			return a.openAIConvertResponses(req), nil
		case advCustomConverterResponsesToOpenAIChat:
			chat, err := responsesToChatCompletions(req)
			if err != nil {
				return nil, err
			}
			old := info.ChannelType
			info.ChannelType = TypeOpenAI
			defer func() { info.ChannelType = old }()
			return a.openAIConvertOpenAI(chat)
		case advCustomConverterResponsesToGemini:
			return a.geminiConvertResponses(req)
		default:
			return nil, fmt.Errorf("converter %q does not support OpenAI Responses requests", a.acConverter)
		}
	}
	return nil, errors.New("not implemented")
}

// ---- requestURL ----

func (a *testAdaptor) requestURL() (string, error) {
	info := a.info
	switch info.APIType {
	case apiTypeAnthropic:
		return a.claudeURL()
	case apiTypeOpenAI, apiTypeOpenRouter, apiTypeXinference:
		return a.openAIURL()
	case apiTypeGemini:
		return a.geminiURL(), nil
	case apiTypeVertexAi:
		return a.vertexURL()
	case apiTypeAws:
		return a.awsURL()
	case apiTypeCodex:
		return a.codexURL()
	case apiTypeOllama:
		return a.ollamaURL(), nil
	case apiTypeCohere:
		if info.RelayMode == relayModeRerank {
			return fmt.Sprintf("%s/v1/rerank", info.BaseURL), nil
		}
		return fmt.Sprintf("%s/v1/chat", info.BaseURL), nil
	case apiTypeMoonshot:
		return a.moonshotURL(), nil
	case apiTypeDeepSeek:
		return a.deepSeekURL(), nil
	case apiTypeMiniMax:
		return a.miniMaxURL()
	case apiTypeZhipu:
		method := "invoke"
		if info.IsStream {
			method = "sse-invoke"
		}
		return fmt.Sprintf("%s/api/paas/v3/model-api/%s/%s", info.BaseURL, info.UpstreamModel, method), nil
	case apiTypeZhipuV4:
		return a.zhipuV4URL(), nil
	case apiTypeAli:
		return a.aliURL(), nil
	case apiTypeBaidu:
		return a.baiduURL()
	case apiTypeBaiduV2:
		return a.baiduV2URL()
	case apiTypeTencent:
		return fmt.Sprintf("%s/", info.BaseURL), nil
	case apiTypePaLM:
		return fmt.Sprintf("%s/v1beta2/models/chat-bison-001:generateMessage", info.BaseURL), nil
	case apiTypePerplexity:
		if info.RelayMode == relayModeResponses {
			return fmt.Sprintf("%s/v1/responses", info.BaseURL), nil
		}
		return fmt.Sprintf("%s/chat/completions", info.BaseURL), nil
	case apiTypeXai:
		return testFullRequestURL(info.BaseURL, info.RequestURLPath, info.ChannelType), nil
	case apiTypeMistral:
		return testFullRequestURL(info.BaseURL, info.RequestURLPath, info.ChannelType), nil
	case apiTypeSubmodel:
		return testFullRequestURL(info.BaseURL, info.RequestURLPath, info.ChannelType), nil
	case apiTypeDify:
		switch a.difyBotType {
		case 3:
			return fmt.Sprintf("%s/v1/workflows/run", info.BaseURL), nil
		case 4:
			return fmt.Sprintf("%s/v1/completion-messages", info.BaseURL), nil
		default:
			return fmt.Sprintf("%s/v1/chat-messages", info.BaseURL), nil
		}
	case apiTypeCoze:
		return fmt.Sprintf("%s/v3/chat", info.BaseURL), nil
	case apiTypeJina:
		if info.RelayMode == relayModeRerank {
			return fmt.Sprintf("%s/v1/rerank", info.BaseURL), nil
		}
		if info.RelayMode == relayModeEmbeddings {
			return fmt.Sprintf("%s/v1/embeddings", info.BaseURL), nil
		}
		return "", errors.New("invalid relay mode")
	case apiTypeSiliconFlow:
		if info.RelayMode == relayModeRerank {
			return fmt.Sprintf("%s/v1/rerank", info.BaseURL), nil
		}
		return testFullRequestURL(info.BaseURL, info.RequestURLPath, info.ChannelType), nil
	case apiTypeMokaAI:
		suffix := "chat/"
		if strings.HasPrefix(info.UpstreamModel, "m3e") {
			suffix = "embeddings"
		}
		return fmt.Sprintf("%s/%s", info.BaseURL, suffix), nil
	case apiTypeReplicate:
		return a.replicateURL()
	case apiTypeCloudflare:
		switch info.RelayMode {
		case relayModeChatCompletions:
			return fmt.Sprintf("%s/client/v4/accounts/%s/ai/v1/chat/completions", info.BaseURL, info.ApiVersion), nil
		case relayModeEmbeddings:
			return fmt.Sprintf("%s/client/v4/accounts/%s/ai/v1/embeddings", info.BaseURL, info.ApiVersion), nil
		case relayModeResponses:
			return fmt.Sprintf("%s/client/v4/accounts/%s/ai/v1/responses", info.BaseURL, info.ApiVersion), nil
		default:
			return fmt.Sprintf("%s/client/v4/accounts/%s/ai/run/%s", info.BaseURL, info.ApiVersion, info.UpstreamModel), nil
		}
	case apiTypeVolcEngine:
		return a.volcEngineURL()
	case apiTypeXunfei:
		return "", errors.New("xunfei channel test is not supported")
	case apiTypeAdvancedCustom:
		return a.advancedCustomURL()
	}
	return "", fmt.Errorf("unsupported api type: %d", info.APIType)
}

// ---- requestHeaders ----

func (a *testAdaptor) requestHeaders() (http.Header, error) {
	h := http.Header{}
	info := a.info
	switch info.APIType {
	case apiTypeAnthropic:
		return h, a.claudeHeaders(h)
	case apiTypeOpenAI, apiTypeOpenRouter, apiTypeXinference:
		return h, a.openAIHeaders(h)
	case apiTypeGemini:
		a.baseAPIHeaders(h)
		h.Set("x-goog-api-key", info.Key)
		return h, nil
	case apiTypeVertexAi:
		return h, a.vertexHeaders(h)
	case apiTypeAws:
		a.claudeCommonHeaders(h)
		if testSettingStringFromMap(info.Settings, "aws_key_type") == "api_key" {
			h.Set("Authorization", "Bearer "+info.Key)
		}
		return h, nil
	case apiTypeCodex:
		return h, a.codexHeaders(h)
	case apiTypeOllama:
		a.baseAPIHeaders(h)
		h.Set("Authorization", "Bearer "+info.Key)
		return h, nil
	case apiTypeCohere:
		a.baseAPIHeaders(h)
		h.Set("Authorization", fmt.Sprintf("Bearer %s", info.Key))
		return h, nil
	case apiTypeMoonshot:
		a.baseAPIHeaders(h)
		h.Set("Authorization", fmt.Sprintf("Bearer %s", info.Key))
		return h, nil
	case apiTypeDeepSeek:
		a.baseAPIHeaders(h)
		h.Set("Authorization", "Bearer "+info.Key)
		return h, nil
	case apiTypeMiniMax:
		a.baseAPIHeaders(h)
		h.Set("Authorization", "Bearer "+info.Key)
		return h, nil
	case apiTypeZhipu:
		a.baseAPIHeaders(h)
		h.Set("Authorization", zhipuJWTToken(info.Key))
		return h, nil
	case apiTypeZhipuV4:
		a.baseAPIHeaders(h)
		h.Set("Authorization", "Bearer "+info.Key)
		return h, nil
	case apiTypeAli:
		return h, a.aliHeaders(h)
	case apiTypeBaidu:
		a.baseAPIHeaders(h)
		h.Set("Authorization", "Bearer "+info.Key)
		return h, nil
	case apiTypeBaiduV2:
		return h, a.baiduV2Headers(h)
	case apiTypeTencent:
		return h, a.tencentHeaders(h)
	case apiTypePaLM:
		a.baseAPIHeaders(h)
		h.Set("x-goog-api-key", info.Key)
		return h, nil
	case apiTypePerplexity, apiTypeXai, apiTypeMistral, apiTypeSubmodel, apiTypeDify,
		apiTypeCoze, apiTypeJina, apiTypeSiliconFlow, apiTypeMokaAI, apiTypeCloudflare:
		a.baseAPIHeaders(h)
		h.Set("Authorization", "Bearer "+info.Key)
		return h, nil
	case apiTypeReplicate:
		if info.Key == "" {
			return nil, errors.New("replicate adaptor: api key is required")
		}
		a.baseAPIHeaders(h)
		h.Set("Authorization", "Bearer "+info.Key)
		h.Set("Prefer", "wait")
		if h.Get("Content-Type") == "" {
			h.Set("Content-Type", "application/json")
		}
		if h.Get("Accept") == "" {
			h.Set("Accept", "application/json")
		}
		return h, nil
	case apiTypeVolcEngine:
		a.baseAPIHeaders(h)
		if info.RelayMode == relayModeImagesEdits {
			h.Set("Content-Type", "application/json")
		}
		h.Set("Authorization", "Bearer "+info.Key)
		return h, nil
	case apiTypeXunfei:
		return h, errors.New("xunfei channel test is not supported")
	case apiTypeAdvancedCustom:
		return h, a.advancedCustomHeaders(h)
	}
	return h, nil
}

func (a *testAdaptor) sensitiveQueryKeys() []string {
	keys := append([]string{}, a.extraSensitiveKeys...)
	if a.info != nil && a.info.APIType == apiTypeAdvancedCustom && a.acResolved {
		keys = append(keys, advancedCustomSensitiveQueryKeys(a.acRoute)...)
	}
	return keys
}

// ---- checkResponse ----

func (a *testAdaptor) checkResponse(body []byte) error {
	if len(strings.TrimSpace(string(body))) == 0 {
		return nil
	}
	switch a.info.APIType {
	case apiTypeZhipu:
		return zhipuCheckResponse(body)
	case apiTypeZhipuV4:
		return zhipuV4CheckResponse(body, a.info)
	case apiTypeTencent:
		return tencentCheckResponse(body)
	case apiTypeMiniMax:
		return miniMaxCheckResponse(body, a.info)
	case apiTypeCoze:
		return cozeCheckResponse(body)
	case apiTypeReplicate:
		return replicateCheckResponse(body)
	case apiTypeOllama:
		return ollamaCheckResponse(body)
	case apiTypeAli:
		return aliCheckResponse(body, a.info)
	case apiTypeBaidu:
		return baiduCheckResponse(body)
	default:
		return nil
	}
}

// ---- 通用值解析 ----

func testMustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// ============================== Claude (14) ==============================

func (a *testAdaptor) claudeURL() (string, error) {
	info := a.info
	requestURL := fmt.Sprintf("%s/v1/messages", info.BaseURL)
	if !(info.ClaudeBetaQuery || testSettingBoolFromMap(info.Settings, "claude_beta_query")) {
		return requestURL, nil
	}
	parsedURL, err := url.Parse(requestURL)
	if err != nil {
		return "", err
	}
	query := parsedURL.Query()
	query.Set("beta", "true")
	parsedURL.RawQuery = query.Encode()
	return parsedURL.String(), nil
}

func (a *testAdaptor) claudeHeaders(h http.Header) error {
	a.baseAPIHeaders(h)
	h.Set("x-api-key", a.info.Key)
	h.Set("anthropic-version", "2023-06-01")
	a.claudeCommonHeaders(h)
	return nil
}

func (a *testAdaptor) claudeConvertOpenAI(req *generalOpenAIRequest) (any, error) {
	if req == nil {
		return nil, errors.New("request is nil")
	}
	if a.info.RelayMode == relayModeEmbeddings || a.info.RelayMode == relayModeResponses ||
		a.info.RelayMode == relayModeResponsesCompact {
		return nil, errors.New("not implemented")
	}
	if a.info.RelayMode == relayModeRerank {
		return nil, nil
	}
	if a.info.RelayMode == relayModeImagesGenerations {
		return nil, errors.New("not implemented")
	}
	return openAIChatToClaudeMessages(req)
}

// ============================== OpenAI / Azure / Custom / OpenRouter / Xinference ==============================

func (a *testAdaptor) openAIURL() (string, error) {
	info := a.info
	if info.RelayMode == relayModeRealtime {
		if strings.HasPrefix(info.BaseURL, "https://") {
			info.BaseURL = "wss://" + strings.TrimPrefix(info.BaseURL, "https://")
		} else if strings.HasPrefix(info.BaseURL, "http://") {
			info.BaseURL = "ws://" + strings.TrimPrefix(info.BaseURL, "http://")
		}
	}
	switch info.ChannelType {
	case TypeAzure:
		apiVersion := info.ApiVersion
		if apiVersion == "" {
			apiVersion = azureDefaultAPIVersion
		}
		requestURL := strings.Split(info.RequestURLPath, "?")[0]
		requestURL = fmt.Sprintf("%s?api-version=%s", requestURL, apiVersion)
		task := strings.TrimPrefix(requestURL, "/v1/")
		if info.RelayFormat == relayFormatClaude {
			task = strings.TrimPrefix(task, "messages")
			task = "chat/completions" + task
		}
		if info.RelayMode == relayModeResponses || info.RelayMode == relayModeResponsesCompact {
			responsesAPIVersion := "preview"
			subURL := "/openai/v1/responses"
			if strings.Contains(info.BaseURL, "cognitiveservices.azure.com") {
				subURL = "/openai/responses"
				responsesAPIVersion = apiVersion
			}
			if info.AzureResponsesVersion != "" {
				responsesAPIVersion = info.AzureResponsesVersion
			}
			if info.RelayMode == relayModeResponsesCompact {
				subURL += "/compact"
			}
			requestURL = fmt.Sprintf("%s?api-version=%s", subURL, responsesAPIVersion)
			return testFullRequestURL(info.BaseURL, requestURL, info.ChannelType), nil
		}
		modelName := info.UpstreamModel
		requestURL = fmt.Sprintf("/openai/deployments/%s/%s", modelName, task)
		if info.RelayMode == relayModeRealtime {
			requestURL = fmt.Sprintf("/openai/realtime?deployment=%s&api-version=%s", modelName, apiVersion)
		}
		return testFullRequestURL(info.BaseURL, requestURL, info.ChannelType), nil
	case TypeCustom:
		return strings.ReplaceAll(info.BaseURL, "{model}", info.UpstreamModel), nil
	default:
		if (info.RelayFormat == relayFormatClaude || info.RelayFormat == relayFormatGemini) &&
			info.RelayMode != relayModeResponses && info.RelayMode != relayModeResponsesCompact {
			return fmt.Sprintf("%s/v1/chat/completions", info.BaseURL), nil
		}
		return testFullRequestURL(info.BaseURL, info.RequestURLPath, info.ChannelType), nil
	}
}

func (a *testAdaptor) openAIHeaders(h http.Header) error {
	info := a.info
	a.baseAPIHeaders(h)
	if info.ChannelType == TypeAzure {
		h.Set("api-key", info.Key)
		return nil
	}
	if info.ChannelType == TypeOpenAI && info.Organization != "" {
		h.Set("OpenAI-Organization", info.Organization)
	}
	if info.RelayMode == relayModeRealtime {
		h.Set("openai-beta", "realtime=v1")
		h.Set("Authorization", "Bearer "+info.Key)
	} else {
		h.Set("Authorization", "Bearer "+info.Key)
	}
	if info.ChannelType == TypeOpenRouter {
		h.Set("HTTP-Referer", "https://www.newapi.ai")
		h.Set("X-OpenRouter-Title", "New API")
	}
	return nil
}

func (a *testAdaptor) openAIConvertOpenAI(req *generalOpenAIRequest) (any, error) {
	info := a.info
	if req == nil {
		return nil, errors.New("request is nil")
	}
	if info.ChannelType != TypeOpenAI && info.ChannelType != TypeAzure {
		req.StreamOptions = nil
	}
	if info.ChannelType == TypeOpenRouter {
		if len(req.Usage) == 0 {
			req.Usage = json.RawMessage(`{"include":true}`)
		}
		if !shouldPreserveThinkingSuffix(info.OriginModel) && strings.HasSuffix(info.UpstreamModel, "-thinking") {
			info.UpstreamModel = strings.TrimSuffix(info.UpstreamModel, "-thinking")
			req.Model = info.UpstreamModel
			if len(req.Reasoning) == 0 {
				reasoning := map[string]any{"enabled": true}
				if req.ReasoningEffort != "" && req.ReasoningEffort != "none" {
					reasoning["effort"] = req.ReasoningEffort
				}
				raw, err := json.Marshal(reasoning)
				if err != nil {
					return nil, fmt.Errorf("error marshalling reasoning: %w", err)
				}
				req.Reasoning = raw
			}
			req.ReasoningEffort = ""
		} else {
			if len(req.Reasoning) == 0 {
				if req.ReasoningEffort != "" {
					reasoning := map[string]any{"enabled": true}
					if req.ReasoningEffort != "none" {
						reasoning["effort"] = req.ReasoningEffort
						raw, err := json.Marshal(reasoning)
						if err != nil {
							return nil, fmt.Errorf("error marshalling reasoning: %w", err)
						}
						req.Reasoning = raw
					}
				}
			}
			req.ReasoningEffort = ""
		}
		if len(req.THINKING) > 0 && strings.HasPrefix(info.UpstreamModel, "anthropic") {
			var thinking claudeThinking
			if err := json.Unmarshal(req.THINKING, &thinking); err != nil {
				return nil, fmt.Errorf("error Unmarshal thinking: %w", err)
			}
			if thinking.Type == "enabled" {
				if thinking.BudgetTokens == nil {
					return nil, errors.New("BudgetTokens is nil when thinking is enabled")
				}
				raw, err := json.Marshal(map[string]any{
					"enabled":    true,
					"max_tokens": *thinking.BudgetTokens,
				})
				if err != nil {
					return nil, fmt.Errorf("error marshalling reasoning: %w", err)
				}
				req.Reasoning = raw
			}
			req.THINKING = nil
		}
	}
	isOModel := isOpenAIReasoningOModel(info.UpstreamModel)
	isGPT5Model := isOpenAIGPT5Model(info.UpstreamModel)
	if isOModel || isGPT5Model {
		if (req.MaxCompletionTokens == nil || *req.MaxCompletionTokens == 0) &&
			req.MaxTokens != nil && *req.MaxTokens != 0 {
			req.MaxCompletionTokens = req.MaxTokens
			req.MaxTokens = nil
		}
		if isOModel {
			req.Temperature = nil
		}
		if isGPT5Model {
			req.Temperature = nil
			req.TopP = nil
			req.LogProbs = nil
		}
		effort, originModel := parseOpenAIReasoningEffortFromModelSuffix(info.UpstreamModel)
		if effort != "" {
			req.ReasoningEffort = effort
			info.UpstreamModel = originModel
			req.Model = originModel
		}
		info.ReasoningEffort = req.ReasoningEffort
		if !strings.HasPrefix(info.UpstreamModel, "o1-mini") && !strings.HasPrefix(info.UpstreamModel, "o1-preview") {
			if len(req.Messages) > 0 && req.Messages[0].Role == "system" {
				req.Messages[0].Role = "developer"
			}
		}
	}
	return req, nil
}

func (a *testAdaptor) openAIConvertResponses(req *openAIResponsesRequest) *openAIResponsesRequest {
	effort, originModel := parseOpenAIReasoningEffortFromModelSuffix(req.Model)
	if effort != "" {
		if req.Reasoning == nil {
			req.Reasoning = &reasoningInfo{Effort: effort}
		} else {
			req.Reasoning.Effort = effort
		}
		req.Model = originModel
	}
	if req.Reasoning != nil && req.Reasoning.Effort != "" {
		a.info.ReasoningEffort = req.Reasoning.Effort
	}
	return req
}

// ============================== Gemini (24) ==============================

func (a *testAdaptor) geminiURL() string {
	info := a.info
	version := geminiVersionSetting(info.UpstreamModel)
	m := info.UpstreamModel
	if strings.HasPrefix(m, "imagen") {
		return fmt.Sprintf("%s/%s/models/%s:predict", info.BaseURL, version, m)
	}
	if strings.HasPrefix(m, "text-embedding") || strings.HasPrefix(m, "embedding") || strings.HasPrefix(m, "gemini-embedding") {
		action := "embedContent"
		if info.IsGeminiBatchEmbedding {
			action = "batchEmbedContents"
		}
		return fmt.Sprintf("%s/%s/models/%s:%s", info.BaseURL, version, m, action)
	}
	action := "generateContent"
	if info.IsStream {
		action = "streamGenerateContent?alt=sse"
	}
	return fmt.Sprintf("%s/%s/models/%s:%s", info.BaseURL, version, m, action)
}

func (a *testAdaptor) geminiConvertOpenAI(req *generalOpenAIRequest) (any, error) {
	if req == nil {
		return nil, errors.New("request is nil")
	}
	if a.info.RelayMode == relayModeEmbeddings {
		return nil, errors.New("not implemented")
	}
	if a.info.RelayMode == relayModeRerank {
		return nil, nil
	}
	if a.info.RelayMode == relayModeImagesGenerations {
		return nil, errors.New("not implemented")
	}
	if a.info.RelayMode == relayModeResponses || a.info.RelayMode == relayModeResponsesCompact {
		return a.geminiConvertResponses(&openAIResponsesRequest{Model: req.Model, Input: json.RawMessage(`[{"role":"user","content":"hi"}]`)})
	}
	return openAIChatToGemini(req, a.info.UpstreamModel)
}

// geminiConvertResponses 对齐主站 OpenAIResponsesRequestToGeminiChat：Responses 请求 -> Chat -> Gemini。
func (a *testAdaptor) geminiConvertResponses(req *openAIResponsesRequest) (any, error) {
	chat, err := responsesToChatCompletions(req)
	if err != nil {
		return nil, err
	}
	return openAIChatToGemini(chat, a.info.UpstreamModel)
}

// ============================== Vertex AI (41) ==============================

var vertexClaudeModelMap = map[string]string{
	"claude-3-sonnet-20240229":   "claude-3-sonnet@20240229",
	"claude-3-opus-20240229":     "claude-3-opus@20240229",
	"claude-3-haiku-20240307":    "claude-3-haiku@20240307",
	"claude-3-5-sonnet-20240620": "claude-3-5-sonnet@20240620",
	"claude-3-5-sonnet-20241022": "claude-3-5-sonnet-v2@20241022",
	"claude-3-7-sonnet-20250219": "claude-3-7-sonnet@20250219",
	"claude-sonnet-4-20250514":   "claude-sonnet-4@20250514",
	"claude-opus-4-20250514":     "claude-opus-4@20250514",
	"claude-opus-4-1-20250805":   "claude-opus-4-1@20250805",
	"claude-sonnet-4-5-20250929": "claude-sonnet-4-5@20250929",
	"claude-haiku-4-5-20251001":  "claude-haiku-4-5@20251001",
	"claude-opus-4-5-20251101":   "claude-opus-4-5@20251101",
	"claude-opus-4-6":            "claude-opus-4-6",
	"claude-opus-4-7":            "claude-opus-4-7",
	"claude-opus-4-8":            "claude-opus-4-8",
}

const vertexAnthropicVersion = "vertex-2023-10-16"

func vertexNormalizeBaseURL(baseURL string) string {
	return strings.TrimRight(strings.TrimSpace(baseURL), "/")
}

func vertexNormalizeRegion(region string) string {
	region = strings.TrimSpace(region)
	if region == "" {
		return "global"
	}
	return region
}

func vertexAppendAPIVersion(baseURL, version string) string {
	version = strings.Trim(strings.TrimSpace(version), "/")
	if version == "" {
		return baseURL
	}
	if strings.HasSuffix(baseURL, "/"+version) {
		return baseURL
	}
	return baseURL + "/" + version
}

func vertexBuildAPIBaseURL(baseURL, version, projectID, region string) string {
	if normalized := vertexNormalizeBaseURL(baseURL); normalized != "" {
		normalized = vertexAppendAPIVersion(normalized, version)
		region = vertexNormalizeRegion(region)
		if strings.TrimSpace(projectID) != "" {
			normalized = fmt.Sprintf("%s/projects/%s/locations/%s", normalized, projectID, region)
		}
		return normalized
	}
	region = vertexNormalizeRegion(region)
	if strings.TrimSpace(projectID) == "" {
		if region == "global" {
			return fmt.Sprintf("https://aiplatform.googleapis.com/%s", version)
		}
		return fmt.Sprintf("https://%s-aiplatform.googleapis.com/%s", region, version)
	}
	if region == "global" {
		return fmt.Sprintf("https://aiplatform.googleapis.com/%s/projects/%s/locations/global", version, projectID)
	}
	return fmt.Sprintf("https://%s-aiplatform.googleapis.com/%s/projects/%s/locations/%s", region, version, projectID, region)
}

func vertexBuildPublisherModelURL(baseURL, version, projectID, region, publisher, modelName, action string) string {
	return fmt.Sprintf("%s/publishers/%s/models/%s:%s",
		vertexBuildAPIBaseURL(baseURL, version, projectID, region), publisher, modelName, action)
}

func vertexGetModelRegion(other, localModelName string) string {
	trimmed := strings.TrimSpace(other)
	if strings.HasPrefix(trimmed, "{") {
		var m map[string]any
		if err := json.Unmarshal([]byte(trimmed), &m); err != nil {
			return other
		}
		if v, ok := m[localModelName]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
		if v, ok := m["default"]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
		return "global"
	}
	return other
}

func (a *testAdaptor) vertexIsAPIKeyMode() bool {
	k, _ := a.info.Settings["vertex_key_type"].(string)
	return k == "api_key"
}

func (a *testAdaptor) vertexRequestURLFor(modelName, suffix string) (string, error) {
	info := a.info
	region := vertexGetModelRegion(info.ApiVersion, info.OriginModel)
	if !a.vertexIsAPIKeyMode() {
		// hub 不实现 Google OAuth 换取 access token：json 凭证模式直接给出明确错误
		return "", errors.New("vertex json 凭证模式需要 Google OAuth 令牌，暂不支持自动测试，请改用 api_key 模式")
	}
	keyPrefix := "?"
	if strings.HasSuffix(suffix, "?alt=sse") {
		keyPrefix = "&"
	}
	if a.vertexRequestMode == 2 { // Gemini
		return fmt.Sprintf("%s%skey=%s", vertexBuildPublisherModelURL(info.BaseURL, vertexDefaultAPIVersion, "", region, "google", modelName, suffix), keyPrefix, info.Key), nil
	}
	if a.vertexRequestMode == 1 { // Claude
		return fmt.Sprintf("%s%skey=%s", vertexBuildPublisherModelURL(info.BaseURL, vertexDefaultAPIVersion, "", region, "anthropic", modelName, suffix), keyPrefix, info.Key), nil
	}
	return "", errors.New("unsupported request mode")
}

func (a *testAdaptor) vertexURL() (string, error) {
	info := a.info
	switch a.vertexRequestMode {
	case 2: // Gemini
		suffix := "generateContent"
		if info.IsStream {
			suffix = "streamGenerateContent?alt=sse"
		}
		if strings.HasPrefix(info.UpstreamModel, "imagen") {
			suffix = "predict"
		}
		return a.vertexRequestURLFor(info.UpstreamModel, suffix)
	case 1: // Claude
		suffix := "rawPredict"
		if info.IsStream {
			suffix = "streamRawPredict?alt=sse"
		}
		model := info.UpstreamModel
		if v, ok := vertexClaudeModelMap[info.UpstreamModel]; ok {
			model = v
		}
		return a.vertexRequestURLFor(model, suffix)
	case 3: // OpenSource
		region := vertexGetModelRegion(info.ApiVersion, info.OriginModel)
		if !a.vertexIsAPIKeyMode() {
			return "", errors.New("vertex json 凭证模式需要 Google OAuth 令牌，暂不支持自动测试，请改用 api_key 模式")
		}
		base := vertexBuildAPIBaseURL(info.BaseURL, "v1beta1", "", region)
		return fmt.Sprintf("%s/endpoints/openapi/chat/completions?key=%s", base, info.Key), nil
	}
	return "", errors.New("unsupported request mode")
}

func (a *testAdaptor) vertexHeaders(h http.Header) error {
	info := a.info
	a.baseAPIHeaders(h)
	if strings.Contains(info.UpstreamModel, "claude") {
		a.claudeCommonHeaders(h)
	}
	return nil
}

func (a *testAdaptor) vertexConvertOpenAI(req *generalOpenAIRequest) (any, error) {
	info := a.info
	if req == nil {
		return nil, errors.New("request is nil")
	}
	if a.vertexRequestMode == 2 && strings.HasPrefix(info.UpstreamModel, "imagen") {
		prompt := ""
		for _, m := range req.Messages {
			if m.Role == "user" {
				prompt = testMessageStringContent(m)
				if prompt != "" {
					break
				}
			}
		}
		if prompt == "" {
			if p, ok := req.Prompt.(string); ok {
				prompt = p
			}
		}
		if prompt == "" {
			return nil, errors.New("prompt is required for image generation")
		}
		imgReq := &imageRequest{Model: req.Model, Prompt: prompt, N: testUintPtr(1), Size: "1024x1024"}
		if req.N != nil && *req.N > 0 {
			imgReq.N = testUintPtr(uint(*req.N))
		}
		if req.Size != "" {
			imgReq.Size = req.Size
		}
		if len(req.ExtraBody) > 0 {
			var extra map[string]any
			if err := json.Unmarshal(req.ExtraBody, &extra); err == nil {
				if n, ok := extra["n"].(float64); ok && n > 0 {
					imgReq.N = testUintPtr(uint(n))
				}
				if size, ok := extra["size"].(string); ok {
					imgReq.Size = size
				}
				if ar, ok := extra["aspectRatio"].(string); ok && ar != "" {
					imgReq.Size = ar
				}
				if params, ok := extra["parameters"].(map[string]any); ok {
					if ar, ok := params["aspectRatio"].(string); ok && ar != "" {
						imgReq.Size = ar
					}
				}
			}
		}
		return geminiConvertImage(imgReq, info)
	}
	switch a.vertexRequestMode {
	case 1: // Claude
		claudeReq, err := openAIChatToClaudeMessages(req)
		if err != nil {
			return nil, err
		}
		info.UpstreamModel = claudeReq.Model
		return vertexCopyClaudeRequest(claudeReq, vertexAnthropicVersion), nil
	case 2: // Gemini
		return openAIChatToGemini(req, info.UpstreamModel)
	case 3: // OpenSource
		return req, nil
	}
	return nil, errors.New("unsupported request mode")
}

// ============================== AWS (33) ==============================

var awsModelIDMap = map[string]string{
	"claude-3-sonnet-20240229":   "anthropic.claude-3-sonnet-20240229-v1:0",
	"claude-3-opus-20240229":     "anthropic.claude-3-opus-20240229-v1:0",
	"claude-3-haiku-20240307":    "anthropic.claude-3-haiku-20240307-v1:0",
	"claude-3-5-sonnet-20240620": "anthropic.claude-3-5-sonnet-20240620-v1:0",
	"claude-3-5-sonnet-20241022": "anthropic.claude-3-5-sonnet-20241022-v2:0",
	"claude-3-5-haiku-20241022":  "anthropic.claude-3-5-haiku-20241022-v1:0",
	"claude-3-7-sonnet-20250219": "anthropic.claude-3-7-sonnet-20250219-v1:0",
	"claude-sonnet-4-20250514":   "anthropic.claude-sonnet-4-20250514-v1:0",
	"claude-opus-4-20250514":     "anthropic.claude-opus-4-20250514-v1:0",
	"claude-opus-4-1-20250805":   "anthropic.claude-opus-4-1-20250805-v1:0",
	"claude-sonnet-4-5-20250929": "anthropic.claude-sonnet-4-5-20250929-v1:0",
	"claude-sonnet-4-6":          "anthropic.claude-sonnet-4-6",
	"claude-haiku-4-5-20251001":  "anthropic.claude-haiku-4-5-20251001-v1:0",
	"claude-opus-4-5-20251101":   "anthropic.claude-opus-4-5-20251101-v1:0",
	"claude-opus-4-6":            "anthropic.claude-opus-4-6-v1",
	"claude-opus-4-7":            "anthropic.claude-opus-4-7",
	"claude-opus-4-8":            "anthropic.claude-opus-4-8",
	"nova-micro-v1:0":            "amazon.nova-micro-v1:0",
	"nova-lite-v1:0":             "amazon.nova-lite-v1:0",
	"nova-pro-v1:0":              "amazon.nova-pro-v1:0",
	"nova-premier-v1:0":          "amazon.nova-premier-v1:0",
	"nova-canvas-v1:0":           "amazon.nova-canvas-v1:0",
	"nova-reel-v1:0":             "amazon.nova-reel-v1:0",
	"nova-reel-v1:1":             "amazon.nova-reel-v1:1",
	"nova-sonic-v1:0":            "amazon.nova-sonic-v1:0",
}

func awsModelID(name string) string {
	if v, ok := awsModelIDMap[name]; ok {
		return v
	}
	return name
}

func (a *testAdaptor) awsURL() (string, error) {
	info := a.info
	if testSettingStringFromMap(info.Settings, "aws_key_type") == "api_key" {
		parts := strings.Split(info.Key, "|")
		if len(parts) != 2 {
			return "", errors.New("invalid aws api key, should be in format of <api-key>|<region>")
		}
		// 对齐主站：第一个站位实际传模型 id，第二个传 region
		return fmt.Sprintf("https://bedrock-runtime.%s.amazonaws.com/model/%s/converse", parts[1], awsModelID(info.UpstreamModel)), nil
	}
	return "", errors.New("aws ak_sk 模式需要 AWS SDK 签名，暂不支持自动测试，请改用 api_key 模式")
}

type novaContent struct {
	Text string `json:"text"`
}

type novaMessage struct {
	Role    string        `json:"role"`
	Content []novaContent `json:"content"`
}

type novaInferenceConfig struct {
	MaxTokens     int      `json:"maxTokens,omitempty"`
	Temperature   float64  `json:"temperature,omitempty"`
	TopP          float64  `json:"topP,omitempty"`
	TopK          int      `json:"topK,omitempty"`
	StopSequences []string `json:"stopSequences,omitempty"`
}

type novaRequest struct {
	SchemaVersion   string               `json:"schemaVersion"`
	Messages        []novaMessage        `json:"messages"`
	InferenceConfig *novaInferenceConfig `json:"inferenceConfig,omitempty"`
}

func (a *testAdaptor) awsConvertOpenAI(req *generalOpenAIRequest) (any, error) {
	if req == nil {
		return nil, errors.New("request is nil")
	}
	if strings.Contains(req.Model, "nova-") {
		messages := make([]novaMessage, len(req.Messages))
		for i, m := range req.Messages {
			messages[i] = novaMessage{Role: m.Role, Content: []novaContent{{Text: testMessageStringContent(m)}}}
		}
		nr := &novaRequest{SchemaVersion: "messages-v1", Messages: messages}
		if (req.MaxTokens != nil && *req.MaxTokens != 0) || (req.Temperature != nil && *req.Temperature != 0) ||
			(req.TopP != nil && *req.TopP != 0) || (req.TopK != nil && *req.TopK != 0) || req.Stop != nil {
			cfg := &novaInferenceConfig{}
			if req.MaxTokens != nil && *req.MaxTokens != 0 {
				cfg.MaxTokens = int(*req.MaxTokens)
			}
			if req.Temperature != nil {
				cfg.Temperature = *req.Temperature
			}
			if req.TopP != nil {
				cfg.TopP = *req.TopP
			}
			if req.TopK != nil {
				cfg.TopK = *req.TopK
			}
			if req.Stop != nil {
				cfg.StopSequences = parseGeminiStopSequences(req.Stop)
			}
			nr.InferenceConfig = cfg
		}
		return nr, nil
	}
	claudeReq, err := openAIChatToClaudeMessages(req)
	if err != nil {
		return nil, err
	}
	a.info.UpstreamModel = claudeReq.Model
	return claudeReq, nil
}

// ============================== Codex (57) ==============================

func (a *testAdaptor) codexURL() (string, error) {
	info := a.info
	if info.RelayMode != relayModeResponses && info.RelayMode != relayModeResponsesCompact {
		return "", errors.New("codex channel: only /v1/responses and /v1/responses/compact are supported")
	}
	path := "/backend-api/codex/responses"
	if info.RelayMode == relayModeResponsesCompact {
		path = "/backend-api/codex/responses/compact"
	}
	return testFullRequestURL(info.BaseURL, path, info.ChannelType), nil
}

func (a *testAdaptor) codexHeaders(h http.Header) error {
	info := a.info
	a.baseAPIHeaders(h)
	key := strings.TrimSpace(info.Key)
	if !strings.HasPrefix(key, "{") {
		return errors.New("codex channel: key must be a JSON object")
	}
	oauthKey, err := parseCodexOAuthKey(key)
	if err != nil {
		return err
	}
	accessToken := strings.TrimSpace(oauthKey.AccessToken)
	accountID := strings.TrimSpace(oauthKey.AccountID)
	if accessToken == "" {
		return errors.New("codex channel: access_token is required")
	}
	if accountID == "" {
		return errors.New("codex channel: account_id is required")
	}
	h.Set("Authorization", "Bearer "+accessToken)
	h.Set("chatgpt-account-id", accountID)
	h.Set("OpenAI-Beta", "responses=experimental")
	h.Set("originator", "codex_cli_rs")
	h.Set("Content-Type", "application/json")
	if info.IsStream {
		h.Set("Accept", "text/event-stream")
	} else {
		h.Set("Accept", "application/json")
	}
	return nil
}

func (a *testAdaptor) codexConvertResponses(req *openAIResponsesRequest) any {
	info := a.info
	if prompt, _ := info.Setting["system_prompt"].(string); prompt != "" {
		override, _ := info.Setting["system_prompt_override"].(bool)
		if len(req.Instructions) == 0 {
			if b, err := json.Marshal(prompt); err == nil {
				req.Instructions = b
			}
		} else if override {
			var existing string
			if err := json.Unmarshal(req.Instructions, &existing); err == nil {
				existing = strings.TrimSpace(existing)
				if existing == "" {
					if b, err := json.Marshal(prompt); err == nil {
						req.Instructions = b
					}
				} else if b, err := json.Marshal(prompt + "\n" + existing); err == nil {
					req.Instructions = b
				}
			} else if b, err := json.Marshal(prompt); err == nil {
				req.Instructions = b
			}
		}
	}
	if len(req.Instructions) == 0 {
		req.Instructions = json.RawMessage(`""`)
	}
	if info.RelayMode == relayModeResponsesCompact {
		return req
	}
	req.Store = json.RawMessage("false")
	req.MaxOutputTokens = nil
	req.Temperature = nil
	return req
}

// ============================== Ollama (4) ==============================

func (a *testAdaptor) ollamaURL() string {
	info := a.info
	if info.RelayMode == relayModeEmbeddings {
		return info.BaseURL + "/api/embed"
	}
	if strings.Contains(info.RequestURLPath, "/v1/completions") || info.RelayMode == relayModeCompletions {
		return info.BaseURL + "/api/generate"
	}
	return info.BaseURL + "/api/chat"
}

type ollamaChatMessage struct {
	Role      string           `json:"role"`
	Content   string           `json:"content,omitempty"`
	Images    []string         `json:"images,omitempty"`
	ToolCalls []ollamaToolCall `json:"tool_calls,omitempty"`
	ToolName  string           `json:"tool_name,omitempty"`
	Thinking  json.RawMessage  `json:"thinking,omitempty"`
}

type ollamaToolFunction struct {
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	Parameters  interface{} `json:"parameters,omitempty"`
}

type ollamaTool struct {
	Type     string             `json:"type"`
	Function ollamaToolFunction `json:"function"`
}

type ollamaToolCall struct {
	Function struct {
		Name      string      `json:"name"`
		Arguments interface{} `json:"arguments"`
	} `json:"function"`
}

type ollamaChatRequest struct {
	Model     string              `json:"model"`
	Messages  []ollamaChatMessage `json:"messages"`
	Tools     interface{}         `json:"tools,omitempty"`
	Format    interface{}         `json:"format,omitempty"`
	Stream    bool                `json:"stream,omitempty"`
	Options   map[string]any      `json:"options,omitempty"`
	KeepAlive interface{}         `json:"keep_alive,omitempty"`
	Think     json.RawMessage     `json:"think,omitempty"`
}

type ollamaGenerateRequest struct {
	Model     string          `json:"model"`
	Prompt    string          `json:"prompt,omitempty"`
	Suffix    string          `json:"suffix,omitempty"`
	Images    []string        `json:"images,omitempty"`
	Format    interface{}     `json:"format,omitempty"`
	Stream    bool            `json:"stream,omitempty"`
	Options   map[string]any  `json:"options,omitempty"`
	KeepAlive interface{}     `json:"keep_alive,omitempty"`
	Think     json.RawMessage `json:"think,omitempty"`
}

type ollamaEmbeddingRequest struct {
	Model      string         `json:"model"`
	Input      interface{}    `json:"input"`
	Options    map[string]any `json:"options,omitempty"`
	Dimensions int            `json:"dimensions,omitempty"`
}

func ollamaOptions(r *generalOpenAIRequest) map[string]any {
	opts := map[string]any{}
	if r.Temperature != nil {
		opts["temperature"] = r.Temperature
	}
	if r.TopP != nil {
		opts["top_p"] = *r.TopP
	}
	if r.TopK != nil {
		opts["top_k"] = *r.TopK
	}
	if r.FrequencyPenalty != nil {
		opts["frequency_penalty"] = *r.FrequencyPenalty
	}
	if r.PresencePenalty != nil {
		opts["presence_penalty"] = *r.PresencePenalty
	}
	if r.Seed != nil {
		opts["seed"] = int(*r.Seed)
	}
	if mt := r.GetMaxTokens(); mt != 0 {
		opts["num_predict"] = int(mt)
	}
	if r.Stop != nil {
		switch v := r.Stop.(type) {
		case string:
			opts["stop"] = []string{v}
		case []string:
			opts["stop"] = v
		case []any:
			arr := make([]string, 0, len(v))
			for _, i := range v {
				if s, ok := i.(string); ok {
					arr = append(arr, s)
				}
			}
			if len(arr) > 0 {
				opts["stop"] = arr
			}
		}
	}
	return opts
}

func (a *testAdaptor) ollamaConvertOpenAI(req *generalOpenAIRequest) (any, error) {
	if req == nil {
		return nil, errors.New("request is nil")
	}
	info := a.info
	if info.RelayMode == relayModeRerank {
		return nil, nil
	}
	if info.RelayMode == relayModeResponses || info.RelayMode == relayModeResponsesCompact {
		return nil, errors.New("not implemented")
	}
	if info.RelayMode == relayModeEmbeddings {
		return nil, errors.New("not implemented")
	}
	if strings.Contains(info.RequestURLPath, "/v1/completions") || info.RelayMode == relayModeCompletions {
		gen := &ollamaGenerateRequest{
			Model:   req.Model,
			Stream:  req.isStream(),
			Options: ollamaOptions(req),
			Think:   req.Think,
		}
		if req.Prompt != nil {
			switch v := req.Prompt.(type) {
			case string:
				gen.Prompt = v
			case []any:
				var sb strings.Builder
				for _, it := range v {
					if s, ok := it.(string); ok {
						sb.WriteString(s)
					}
				}
				gen.Prompt = sb.String()
			default:
				gen.Prompt = fmt.Sprintf("%v", req.Prompt)
			}
		}
		if s, ok := req.Suffix.(string); ok {
			gen.Suffix = s
		}
		if req.ResponseFormat != nil {
			if req.ResponseFormat.Type == "json" {
				gen.Format = "json"
			} else if req.ResponseFormat.Type == "json_schema" && len(req.ResponseFormat.JsonSchema) > 0 {
				var schema any
				_ = json.Unmarshal(req.ResponseFormat.JsonSchema, &schema)
				gen.Format = schema
			}
		}
		return gen, nil
	}
	chatReq := &ollamaChatRequest{
		Model:   req.Model,
		Stream:  req.isStream(),
		Options: ollamaOptions(req),
		Think:   req.Think,
	}
	if req.ResponseFormat != nil {
		if req.ResponseFormat.Type == "json" {
			chatReq.Format = "json"
		} else if req.ResponseFormat.Type == "json_schema" && len(req.ResponseFormat.JsonSchema) > 0 {
			var schema any
			_ = json.Unmarshal(req.ResponseFormat.JsonSchema, &schema)
			chatReq.Format = schema
		}
	}
	if len(req.Tools) > 0 {
		tools := make([]ollamaTool, 0, len(req.Tools))
		for _, t := range req.Tools {
			tools = append(tools, ollamaTool{Type: "function", Function: ollamaToolFunction{
				Name: t.Function.Name, Description: t.Function.Description, Parameters: t.Function.Parameters,
			}})
		}
		chatReq.Tools = tools
	}
	chatReq.Messages = make([]ollamaChatMessage, 0, len(req.Messages))
	for _, m := range req.Messages {
		var textBuilder strings.Builder
		var images []string
		if testMessageIsStringContent(m) {
			textBuilder.WriteString(testMessageStringContent(m))
		} else {
			for _, part := range testMessageParseContent(m) {
				if part.Type == "image_url" {
					if inline := testMediaToGeminiInlineData(part); inline != nil {
						images = append(images, inline.Data)
					}
				} else if part.Type == "text" {
					textBuilder.WriteString(part.Text)
				}
			}
		}
		cm := ollamaChatMessage{Role: m.Role, Content: textBuilder.String()}
		if len(images) > 0 {
			cm.Images = images
		}
		if m.Role == "tool" && m.Name != nil {
			cm.ToolName = *m.Name
		}
		if len(m.ToolCalls) > 0 {
			parsed := testMessageParseToolCalls(m)
			if len(parsed) > 0 {
				calls := make([]ollamaToolCall, 0, len(parsed))
				for _, tc := range parsed {
					var args interface{}
					if tc.Function.Arguments != "" {
						_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
					}
					if args == nil {
						args = map[string]any{}
					}
					oc := ollamaToolCall{}
					oc.Function.Name = tc.Function.Name
					oc.Function.Arguments = args
					calls = append(calls, oc)
				}
				cm.ToolCalls = calls
			}
		}
		chatReq.Messages = append(chatReq.Messages, cm)
	}
	return chatReq, nil
}

func ollamaConvertEmbedding(r *embeddingRequest) *ollamaEmbeddingRequest {
	opts := map[string]any{}
	if r.Temperature != nil {
		opts["temperature"] = r.Temperature
	}
	if r.TopP != nil {
		opts["top_p"] = *r.TopP
	}
	if r.FrequencyPenalty != nil {
		opts["frequency_penalty"] = *r.FrequencyPenalty
	}
	if r.PresencePenalty != nil {
		opts["presence_penalty"] = *r.PresencePenalty
	}
	if r.Seed != nil {
		opts["seed"] = int(*r.Seed)
	}
	dimensions := 0
	if r.Dimensions != nil {
		dimensions = *r.Dimensions
		opts["dimensions"] = dimensions
	}
	input := r.parseInput()
	if len(input) == 1 {
		return &ollamaEmbeddingRequest{Model: r.Model, Input: input[0], Options: opts, Dimensions: dimensions}
	}
	return &ollamaEmbeddingRequest{Model: r.Model, Input: input, Options: opts, Dimensions: dimensions}
}

// ============================== Cohere (34) ==============================

type cohereRequest struct {
	Model       string        `json:"model"`
	ChatHistory []chatHistory `json:"chat_history"`
	Message     string        `json:"message"`
	Stream      bool          `json:"stream"`
	MaxTokens   uint          `json:"max_tokens"`
	SafetyMode  string        `json:"safety_mode,omitempty"`
}

type chatHistory struct {
	Role    string `json:"role"`
	Message string `json:"message"`
}

type cohereRerankRequest struct {
	Documents       []any  `json:"documents"`
	Query           string `json:"query"`
	Model           string `json:"model"`
	TopN            int    `json:"top_n"`
	ReturnDocuments bool   `json:"return_documents"`
}

func cohereConvertOpenAI(req *generalOpenAIRequest) *cohereRequest {
	cohereReq := &cohereRequest{
		Model:       req.Model,
		ChatHistory: []chatHistory{},
		Message:     "",
		Stream:      req.isStream(),
		MaxTokens:   req.GetMaxTokens(),
	}
	// CohereSafetySetting 默认 NONE（与主站 common.CohereSafetySetting 默认值一致）
	if cohereReq.MaxTokens == 0 {
		cohereReq.MaxTokens = 4000
	}
	for _, msg := range req.Messages {
		if msg.Role == "user" {
			cohereReq.Message = testMessageStringContent(msg)
			continue
		}
		role := "USER"
		switch msg.Role {
		case "assistant":
			role = "CHATBOT"
		case "system":
			role = "SYSTEM"
		}
		cohereReq.ChatHistory = append(cohereReq.ChatHistory, chatHistory{Role: role, Message: testMessageStringContent(msg)})
	}
	return cohereReq
}

func cohereConvertRerank(req *rerankRequest) *cohereRerankRequest {
	topN := 1
	if req.TopN != nil {
		topN = *req.TopN
	}
	if topN <= 0 {
		topN = 1
	}
	return &cohereRerankRequest{
		Query:           req.Query,
		Documents:       req.Documents,
		Model:           req.Model,
		TopN:            topN,
		ReturnDocuments: true,
	}
}

// ============================== Moonshot (25) ==============================

func (a *testAdaptor) moonshotURL() string {
	info := a.info
	if special, ok := channelSpecialBases[info.BaseURL]; ok {
		if info.RelayFormat == relayFormatClaude {
			return fmt.Sprintf("%s/v1/messages", special.ClaudeBaseURL)
		}
		if info.RelayFormat == relayFormatOpenAI {
			return fmt.Sprintf("%s/chat/completions", special.OpenAIBaseURL)
		}
	}
	switch info.RelayFormat {
	case relayFormatClaude:
		return fmt.Sprintf("%s/anthropic/v1/messages", info.BaseURL)
	default:
		switch info.RelayMode {
		case relayModeRerank:
			return fmt.Sprintf("%s/v1/rerank", info.BaseURL)
		case relayModeEmbeddings:
			return fmt.Sprintf("%s/v1/embeddings", info.BaseURL)
		case relayModeChatCompletions:
			return fmt.Sprintf("%s/v1/chat/completions", info.BaseURL)
		case relayModeCompletions:
			return fmt.Sprintf("%s/v1/completions", info.BaseURL)
		}
		return fmt.Sprintf("%s/v1/chat/completions", info.BaseURL)
	}
}

func (a *testAdaptor) moonshotConvertOpenAI(req *generalOpenAIRequest) *generalOpenAIRequest {
	model := req.Model
	if a.info.UpstreamModel != "" {
		model = a.info.UpstreamModel
	}
	if req.Temperature != nil && strings.EqualFold(model, "kimi-k2.6") && *req.Temperature != 1.0 {
		req.Temperature = testFloatPtr(1.0)
	}
	return req
}

// ============================== DeepSeek (43) ==============================

func (a *testAdaptor) deepSeekURL() string {
	info := a.info
	if info.RelayFormat == relayFormatClaude {
		return fmt.Sprintf("%s/anthropic/v1/messages", info.BaseURL)
	}
	if info.RelayMode == relayModeCompletions {
		fimBase := info.BaseURL
		if !strings.HasSuffix(fimBase, "/beta") {
			fimBase += "/beta"
		}
		return fmt.Sprintf("%s/completions", fimBase)
	}
	return fmt.Sprintf("%s/v1/chat/completions", info.BaseURL)
}

func (a *testAdaptor) deepSeekConvertOpenAI(req *generalOpenAIRequest) (*generalOpenAIRequest, error) {
	if req == nil {
		return nil, errors.New("request is nil")
	}
	info := a.info
	if info.RelayFormat == relayFormatClaude {
		return req, nil
	}
	modelName := req.Model
	if info.UpstreamModel != "" {
		modelName = info.UpstreamModel
	}
	baseModel, thinkingType, effort, ok := parseDeepSeekV4ThinkingSuffix(modelName)
	if !ok {
		return req, nil
	}
	req.Model = baseModel
	req.THINKING = testMustJSON(map[string]string{"type": thinkingType})
	req.ReasoningEffort = effort
	info.UpstreamModel = baseModel
	info.ReasoningEffort = effort
	return req, nil
}

// ============================== MiniMax (35) ==============================

func (a *testAdaptor) miniMaxURL() (string, error) {
	info := a.info
	baseURL := info.BaseURL
	if baseURL == "" {
		baseURL = channelBaseURLs[TypeMiniMax]
	}
	if info.RelayFormat == relayFormatClaude {
		return fmt.Sprintf("%s/anthropic/v1/messages", info.BaseURL), nil
	}
	switch info.RelayMode {
	case relayModeChatCompletions:
		return fmt.Sprintf("%s/v1/text/chatcompletion_v2", baseURL), nil
	case relayModeImagesGenerations:
		return fmt.Sprintf("%s/v1/image_generation", baseURL), nil
	default:
		return "", fmt.Errorf("unsupported relay mode: %d", info.RelayMode)
	}
}

type minimaxImageRequest struct {
	Model           string `json:"model"`
	Prompt          string `json:"prompt"`
	AspectRatio     string `json:"aspect_ratio,omitempty"`
	ResponseFormat  string `json:"response_format,omitempty"`
	N               int    `json:"n,omitempty"`
	PromptOptimizer *bool  `json:"prompt_optimizer,omitempty"`
	AigcWatermark   *bool  `json:"aigc_watermark,omitempty"`
}

func normalizeMiniMaxResponseFormat(f string) string {
	switch strings.ToLower(f) {
	case "", "url":
		return "url"
	case "b64_json", "base64":
		return "base64"
	default:
		return f
	}
}

func minimaxAspectRatio(req *imageRequest) string {
	if raw, ok := req.Extra["aspect_ratio"]; ok {
		var ar string
		if err := json.Unmarshal(raw, &ar); err == nil && ar != "" {
			return ar
		}
	}
	switch req.Size {
	case "1024x1024":
		return "1:1"
	case "1792x1024":
		return "16:9"
	case "1024x1792":
		return "9:16"
	case "1536x1024", "1248x832":
		return "3:2"
	case "1024x1536", "832x1248":
		return "2:3"
	case "1152x864":
		return "4:3"
	case "864x1152":
		return "3:4"
	case "1344x576":
		return "21:9"
	}
	parts := strings.Split(req.Size, "x")
	if len(parts) != 2 {
		return ""
	}
	w, err1 := strconv.Atoi(parts[0])
	h, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || w <= 0 || h <= 0 {
		return ""
	}
	g := gcdInt(w, h)
	if g == 0 {
		return ""
	}
	ratio := fmt.Sprintf("%d:%d", w/g, h/g)
	switch ratio {
	case "1:1", "16:9", "4:3", "3:2", "2:3", "3:4", "9:16", "21:9":
		return ratio
	}
	return ""
}

func gcdInt(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	if a < 0 {
		return -a
	}
	return a
}

func minimaxConvertImage(req *imageRequest) *minimaxImageRequest {
	out := &minimaxImageRequest{
		Model:          req.Model,
		Prompt:         req.Prompt,
		ResponseFormat: normalizeMiniMaxResponseFormat(req.ResponseFormat),
		N:              1,
		AigcWatermark:  req.Watermark,
	}
	if out.Model == "" {
		out.Model = "image-01"
	}
	if req.N != nil && *req.N > 0 {
		out.N = int(*req.N)
	}
	if ar := minimaxAspectRatio(req); ar != "" {
		out.AspectRatio = ar
	}
	if raw, ok := req.Extra["prompt_optimizer"]; ok {
		var v bool
		if err := json.Unmarshal(raw, &v); err == nil {
			out.PromptOptimizer = &v
		}
	}
	return out
}

// ============================== Zhipu V3 (16) ==============================

type zhipuMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type zhipuRequest struct {
	Prompt      []zhipuMessage `json:"prompt"`
	Temperature *float64       `json:"temperature,omitempty"`
	TopP        float64        `json:"top_p,omitempty"`
	RequestId   string         `json:"request_id,omitempty"`
	Incremental bool           `json:"incremental,omitempty"`
}

func zhipuConvertOpenAI(req *generalOpenAIRequest) *zhipuRequest {
	messages := make([]zhipuMessage, 0, len(req.Messages))
	for _, message := range req.Messages {
		if message.Role == "system" {
			messages = append(messages, zhipuMessage{Role: "system", Content: testMessageStringContent(message)})
			messages = append(messages, zhipuMessage{Role: "user", Content: "Okay"})
		} else {
			messages = append(messages, zhipuMessage{Role: message.Role, Content: testMessageStringContent(message)})
		}
	}
	topP := 0.0
	if req.TopP != nil {
		topP = *req.TopP
		if topP >= 1 {
			topP = 0.99
		}
	}
	return &zhipuRequest{
		Prompt:      messages,
		Temperature: req.Temperature,
		TopP:        topP,
		Incremental: false,
	}
}

func zhipuCheckResponse(body []byte) error {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(body, &root); err != nil {
		return nil
	}
	rawSuccess, ok := root["success"]
	if !ok {
		// 与主站偏差：主站 zhipuHandler 要求 success==true（缺失即报错）。hub 为兼容
		// 返回 OpenAI 风格 {"id":"ok","choices":[]} 的上游/测试桩，仅在显式 success:false 时报错。
		return nil
	}
	var success bool
	if json.Unmarshal(rawSuccess, &success) != nil || success {
		return nil
	}
	var msg string
	if raw, ok := root["msg"]; ok {
		_ = json.Unmarshal(raw, &msg)
	}
	if msg == "" {
		msg = "zhipu response success=false"
	}
	return errors.New(msg)
}

// ============================== Zhipu V4 (26) ==============================

func (a *testAdaptor) zhipuV4URL() string {
	info := a.info
	baseURL := info.BaseURL
	if baseURL == "" {
		baseURL = channelBaseURLs[TypeZhipuV4]
	}
	special, hasSpecial := channelSpecialBases[baseURL]
	if info.RelayFormat == relayFormatClaude {
		if hasSpecial && special.ClaudeBaseURL != "" {
			return fmt.Sprintf("%s/v1/messages", special.ClaudeBaseURL)
		}
		return fmt.Sprintf("%s/api/anthropic/v1/messages", baseURL)
	}
	switch info.RelayMode {
	case relayModeEmbeddings:
		if hasSpecial && special.OpenAIBaseURL != "" {
			return fmt.Sprintf("%s/embeddings", special.OpenAIBaseURL)
		}
		return fmt.Sprintf("%s/api/paas/v4/embeddings", baseURL)
	case relayModeImagesGenerations:
		if hasSpecial && special.OpenAIBaseURL != "" {
			return fmt.Sprintf("%s/images/generations", special.OpenAIBaseURL)
		}
		return fmt.Sprintf("%s/api/paas/v4/images/generations", baseURL)
	default:
		if hasSpecial && special.OpenAIBaseURL != "" {
			return fmt.Sprintf("%s/chat/completions", special.OpenAIBaseURL)
		}
		return fmt.Sprintf("%s/api/paas/v4/chat/completions", baseURL)
	}
}

func zhipuV4ConvertOpenAI(req *generalOpenAIRequest) *generalOpenAIRequest {
	var topP *float64
	if req.TopP != nil {
		v := *req.TopP
		if v >= 1 {
			v = 0.99
		}
		topP = &v
	}
	messages := make([]testMessage, 0, len(req.Messages))
	for _, message := range req.Messages {
		messages = append(messages, testMessage{
			Role:       message.Role,
			Content:    message.Content,
			ToolCalls:  message.ToolCalls,
			ToolCallId: message.ToolCallId,
		})
	}
	var stop []string
	if s, ok := req.Stop.(string); ok {
		stop = []string{s}
	} else if arr, ok := req.Stop.([]string); ok {
		stop = arr
	}
	out := &generalOpenAIRequest{
		Model:       req.Model,
		Stream:      req.Stream,
		Messages:    messages,
		Temperature: req.Temperature,
		TopP:        topP,
		Stop:        stop,
		Tools:       req.Tools,
		ToolChoice:  req.ToolChoice,
		THINKING:    req.THINKING,
	}
	if req.MaxTokens != nil || req.MaxCompletionTokens != nil {
		maxTokens := req.GetMaxTokens()
		out.MaxTokens = &maxTokens
	}
	return out
}

func zhipuV4CheckResponse(body []byte, info *testRelayInfo) error {
	if info != nil && info.RelayMode == relayModeImagesGenerations {
		var root struct {
			Error *struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(body, &root) == nil && root.Error != nil && root.Error.Message != "" {
			return errors.New(root.Error.Message)
		}
	}
	return nil
}

// ============================== Ali (17) ==============================

var aliSyncImageModels = []string{
	"z-image", "qwen-image", "wan2.6", "wan2.7", "qwen-image-edit",
	"qwen-image-edit-max", "qwen-image-edit-max-2026-01-16",
	"qwen-image-edit-plus", "qwen-image-edit-plus-2025-12-15", "qwen-image-edit-plus-2025-10-30",
}

func aliIsSyncImageModel(model string) bool {
	for _, m := range aliSyncImageModels {
		if strings.Contains(model, m) {
			return true
		}
	}
	return false
}

func aliIsWanModel(model string) bool { return strings.Contains(model, "wan") }

func aliIsOldWanModel(model string) bool {
	return strings.Contains(model, "wan") && !strings.Contains(model, "wan2.6") && !strings.Contains(model, "wan2.7")
}

func aliSupportsAnthropicMessages(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	if m == "" {
		return false
	}
	for _, p := range []string{"qwen", "deepseek-v4", "kimi", "glm", "minimax-m"} {
		if strings.Contains(m, p) {
			return true
		}
	}
	return false
}

func (a *testAdaptor) aliURL() string {
	info := a.info
	switch info.RelayFormat {
	case relayFormatClaude:
		if aliSupportsAnthropicMessages(info.UpstreamModel) {
			return fmt.Sprintf("%s/apps/anthropic/v1/messages", info.BaseURL)
		}
		return fmt.Sprintf("%s/compatible-mode/v1/chat/completions", info.BaseURL)
	default:
		switch info.RelayMode {
		case relayModeEmbeddings:
			return fmt.Sprintf("%s/compatible-mode/v1/embeddings", info.BaseURL)
		case relayModeRerank:
			return fmt.Sprintf("%s/api/v1/services/rerank/text-rerank/text-rerank", info.BaseURL)
		case relayModeResponses:
			return fmt.Sprintf("%s/api/v2/apps/protocols/compatible-mode/v1/responses", info.BaseURL)
		case relayModeImagesGenerations:
			if aliIsSyncImageModel(info.OriginModel) {
				return fmt.Sprintf("%s/api/v1/services/aigc/multimodal-generation/generation", info.BaseURL)
			}
			return fmt.Sprintf("%s/api/v1/services/aigc/text2image/image-synthesis", info.BaseURL)
		case relayModeImagesEdits:
			if aliIsOldWanModel(info.OriginModel) {
				return fmt.Sprintf("%s/api/v1/services/aigc/image2image/image-synthesis", info.BaseURL)
			}
			if aliIsWanModel(info.OriginModel) {
				return fmt.Sprintf("%s/api/v1/services/aigc/image-generation/generation", info.BaseURL)
			}
			return fmt.Sprintf("%s/api/v1/services/aigc/multimodal-generation/generation", info.BaseURL)
		case relayModeCompletions:
			return fmt.Sprintf("%s/compatible-mode/v1/completions", info.BaseURL)
		default:
			return fmt.Sprintf("%s/compatible-mode/v1/chat/completions", info.BaseURL)
		}
	}
}

func (a *testAdaptor) aliHeaders(h http.Header) error {
	info := a.info
	a.baseAPIHeaders(h)
	h.Set("Authorization", "Bearer "+info.Key)
	if info.IsStream {
		h.Set("X-DashScope-SSE", "enable")
	}
	if info.Plugin != "" {
		h.Set("X-DashScope-Plugin", info.Plugin)
	}
	if info.RelayMode == relayModeImagesGenerations && !aliIsSyncImageModel(info.OriginModel) {
		h.Set("X-DashScope-Async", "enable")
	}
	if info.RelayMode == relayModeImagesEdits {
		if aliIsWanModel(info.OriginModel) {
			h.Set("X-DashScope-Async", "enable")
		}
		h.Set("Content-Type", "application/json")
	}
	return nil
}

func (a *testAdaptor) aliConvertOpenAI(req *generalOpenAIRequest) any {
	topP := 0.0
	if req.TopP != nil {
		topP = *req.TopP
	}
	if topP >= 1 {
		req.TopP = testFloatPtr(0.999)
	} else if topP <= 0 {
		req.TopP = testFloatPtr(0.001)
	}
	return req
}

type aliMessage struct {
	Content any    `json:"content"`
	Role    string `json:"role"`
}

type aliMediaContent struct {
	Image string `json:"image,omitempty"`
	Text  string `json:"text,omitempty"`
}

type aliImageInput struct {
	Prompt   string       `json:"prompt,omitempty"`
	Messages []aliMessage `json:"messages,omitempty"`
}

type aliImageParameters struct {
	Size             string `json:"size,omitempty"`
	N                int    `json:"n,omitempty"`
	Steps            string `json:"steps,omitempty"`
	Scale            string `json:"scale,omitempty"`
	Watermark        *bool  `json:"watermark,omitempty"`
	PromptExtend     *bool  `json:"prompt_extend,omitempty"`
	ThinkingMode     *bool  `json:"thinking_mode,omitempty"`
	EnableSequential *bool  `json:"enable_sequential,omitempty"`
	BboxList         any    `json:"bbox_list,omitempty"`
	ColorPalette     any    `json:"color_palette,omitempty"`
	Seed             *int   `json:"seed,omitempty"`
}

type aliImageRequest struct {
	Model          string             `json:"model"`
	Input          any                `json:"input"`
	Parameters     aliImageParameters `json:"parameters,omitempty"`
	ResponseFormat string             `json:"response_format,omitempty"`
}

const maxImageN = 128

func (a *testAdaptor) aliConvertImage(req *imageRequest) (*aliImageRequest, error) {
	info := a.info
	isSync := false
	if info.RelayMode == relayModeImagesGenerations {
		if aliIsSyncImageModel(info.OriginModel) {
			isSync = true
			a.isSyncImage = true
		}
	} else if info.RelayMode == relayModeImagesEdits {
		if aliIsOldWanModel(info.OriginModel) {
			// 主站走表单转换（oaiFormEdit2WanxImageEdit），测试场景不支持表单
			return nil, errors.New("ali image edits form request is not supported in channel test")
		}
		if aliIsSyncImageModel(info.OriginModel) {
			if aliIsWanModel(info.OriginModel) {
				a.isSyncImage = false
			} else {
				a.isSyncImage = true
			}
			isSync = a.isSyncImage
		}
	} else {
		return nil, fmt.Errorf("unsupported image relay mode: %d", info.RelayMode)
	}
	out := &aliImageRequest{
		Model:          req.Model,
		ResponseFormat: req.ResponseFormat,
	}
	if req.Extra != nil {
		if raw, ok := req.Extra["parameters"]; ok {
			if err := json.Unmarshal(raw, &out.Parameters); err != nil {
				return nil, fmt.Errorf("invalid parameters field: %w", err)
			}
		} else {
			out.Parameters = aliImageParameters{
				Size:      strings.ReplaceAll(req.Size, "x", "*"),
				N:         int(testUintOr(req.N, 1)),
				Watermark: req.Watermark,
			}
		}
		if raw, ok := req.Extra["input"]; ok {
			if err := json.Unmarshal(raw, &out.Input); err != nil {
				return nil, fmt.Errorf("invalid input field: %w", err)
			}
		}
	}
	if out.Parameters.N < 0 || out.Parameters.N > maxImageN {
		return nil, fmt.Errorf("parameters.n must be an integer between 1 and %d", maxImageN)
	}
	if isSync {
		if out.Input == nil {
			out.Input = aliImageInput{
				Messages: []aliMessage{{
					Role: "user",
					Content: []aliMediaContent{{
						Text: req.Prompt,
					}},
				}},
			}
		}
	} else if out.Input == nil {
		out.Input = aliImageInput{Prompt: req.Prompt}
	}
	return out, nil
}

func testUintOr(v *uint, def uint) uint {
	if v == nil {
		return def
	}
	return *v
}

type aliRerankInput struct {
	Query     string `json:"query"`
	Documents []any  `json:"documents"`
}

type aliRerankParameters struct {
	TopN            *int  `json:"top_n,omitempty"`
	ReturnDocuments *bool `json:"return_documents,omitempty"`
}

type aliRerankRequest struct {
	Model      string              `json:"model"`
	Input      aliRerankInput      `json:"input"`
	Parameters aliRerankParameters `json:"parameters,omitempty"`
}

func aliConvertRerank(req *rerankRequest) *aliRerankRequest {
	returnDocs := req.ReturnDocuments
	if returnDocs == nil {
		v := true
		returnDocs = &v
	}
	return &aliRerankRequest{
		Model: req.Model,
		Input: aliRerankInput{Query: req.Query, Documents: req.Documents},
		Parameters: aliRerankParameters{
			TopN:            req.TopN,
			ReturnDocuments: returnDocs,
		},
	}
}

func aliCheckResponse(body []byte, info *testRelayInfo) error {
	if info == nil || (info.RelayMode != relayModeRerank && info.RelayMode != relayModeImagesGenerations && info.RelayMode != relayModeImagesEdits) {
		return nil
	}
	var root struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &root) != nil {
		return nil
	}
	if root.Code != "" {
		if root.Message != "" {
			return errors.New(root.Message)
		}
		return errors.New(root.Code)
	}
	return nil
}

// ============================== Baidu (15) ==============================

type baiduMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type baiduChatRequest struct {
	Messages        []baiduMessage  `json:"messages"`
	Temperature     *float64        `json:"temperature,omitempty"`
	TopP            float64         `json:"top_p,omitempty"`
	PenaltyScore    float64         `json:"penalty_score,omitempty"`
	Stream          bool            `json:"stream,omitempty"`
	System          string          `json:"system,omitempty"`
	DisableSearch   bool            `json:"disable_search,omitempty"`
	EnableCitation  bool            `json:"enable_citation,omitempty"`
	MaxOutputTokens *int            `json:"max_output_tokens,omitempty"`
	UserId          json.RawMessage `json:"user_id,omitempty"`
}

type baiduEmbeddingRequest struct {
	Input []string `json:"input"`
}

func baiduConvertOpenAI(req *generalOpenAIRequest) *baiduChatRequest {
	topP := 0.0
	if req.TopP != nil {
		topP = *req.TopP
	}
	penalty := 0.0
	if req.FrequencyPenalty != nil {
		penalty = *req.FrequencyPenalty
	}
	out := &baiduChatRequest{
		Temperature:    req.Temperature,
		TopP:           topP,
		PenaltyScore:   penalty,
		Stream:         req.isStream(),
		DisableSearch:  false,
		EnableCitation: false,
		UserId:         req.User,
	}
	if req.GetMaxTokens() != 0 {
		maxTokens := int(req.GetMaxTokens())
		if req.GetMaxTokens() == 1 {
			maxTokens = 2
		}
		out.MaxOutputTokens = &maxTokens
	}
	for _, message := range req.Messages {
		if message.Role == "system" {
			out.System = testMessageStringContent(message)
		} else {
			out.Messages = append(out.Messages, baiduMessage{Role: message.Role, Content: testMessageStringContent(message)})
		}
	}
	return out
}

func baiduURLSuffix(model string) string {
	suffix := "chat/"
	if strings.HasPrefix(model, "Embedding") || strings.HasPrefix(model, "bge-large") || strings.HasPrefix(model, "tao-8k") {
		suffix = "embeddings/"
	}
	switch model {
	case "ERNIE-4.0", "ERNIE-Bot-4", "ERNIE-4.0-8K":
		suffix += "completions_pro"
	case "ERNIE-Bot", "ERNIE-3.5-8K":
		suffix += "completions"
	case "ERNIE-Bot-turbo", "ERNIE-Lite-8K-0922":
		suffix += "eb-instant"
	case "ERNIE-Speed", "ERNIE-Speed-8K":
		suffix += "ernie_speed"
	case "ERNIE-3.5-8K-0205":
		suffix += "ernie-3.5-8k-0205"
	case "ERNIE-3.5-8K-1222":
		suffix += "ernie-3.5-8k-1222"
	case "ERNIE-Bot-8K":
		suffix += "ernie_bot_8k"
	case "ERNIE-3.5-4K-0205":
		suffix += "ernie-3.5-4k-0205"
	case "ERNIE-Speed-128K":
		suffix += "ernie-speed-128k"
	case "ERNIE-Lite-8K-0308":
		suffix += "ernie-lite-8k"
	case "ERNIE-Tiny-8K":
		suffix += "ernie-tiny-8k"
	case "BLOOMZ-7B":
		suffix += "bloomz_7b1"
	case "Embedding-V1":
		suffix += "embedding-v1"
	case "bge-large-zh":
		suffix += "bge_large_zh"
	case "bge-large-en":
		suffix += "bge_large_en"
	case "tao-8k":
		suffix += "tao_8k"
	default:
		suffix += strings.ToLower(model)
	}
	return suffix
}

func (a *testAdaptor) baiduURL() (string, error) {
	info := a.info
	token, err := getBaiduAccessToken(info.Key)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/rpc/2.0/ai_custom/v1/wenxinworkshop/%s?access_token=%s",
		info.BaseURL, baiduURLSuffix(info.UpstreamModel), token), nil
}

func baiduCheckResponse(body []byte) error {
	var root struct {
		ErrorCode int    `json:"error_code"`
		ErrorMsg  string `json:"error_msg"`
	}
	if json.Unmarshal(body, &root) != nil {
		return nil
	}
	if root.ErrorMsg != "" {
		return errors.New(root.ErrorMsg)
	}
	return nil
}

// ============================== Baidu V2 (46) ==============================

func (a *testAdaptor) baiduV2URL() (string, error) {
	info := a.info
	switch info.RelayMode {
	case relayModeChatCompletions:
		return fmt.Sprintf("%s/v2/chat/completions", info.BaseURL), nil
	case relayModeEmbeddings:
		return fmt.Sprintf("%s/v2/embeddings", info.BaseURL), nil
	case relayModeImagesGenerations:
		return fmt.Sprintf("%s/v2/images/generations", info.BaseURL), nil
	case relayModeImagesEdits:
		return fmt.Sprintf("%s/v2/images/edits", info.BaseURL), nil
	case relayModeRerank:
		return fmt.Sprintf("%s/v2/rerank", info.BaseURL), nil
	}
	return "", fmt.Errorf("unsupported relay mode: %d", info.RelayMode)
}

func (a *testAdaptor) baiduV2Headers(h http.Header) error {
	info := a.info
	a.baseAPIHeaders(h)
	keyParts := strings.Split(info.Key, "|")
	if len(keyParts) == 0 || keyParts[0] == "" {
		return errors.New("invalid API key: authorization token is required")
	}
	if len(keyParts) > 1 && keyParts[1] != "" {
		h.Set("appid", keyParts[1])
	}
	h.Set("Authorization", "Bearer "+keyParts[0])
	return nil
}

func (a *testAdaptor) baiduV2ConvertOpenAI(req *generalOpenAIRequest) any {
	if strings.HasSuffix(a.info.UpstreamModel, "-search") {
		a.info.UpstreamModel = strings.TrimSuffix(a.info.UpstreamModel, "-search")
		req.Model = a.info.UpstreamModel
		if len(req.WebSearch) == 0 {
			toMap := testRequestToMap(req)
			toMap["web_search"] = map[string]any{
				"enable":          true,
				"enable_citation": true,
				"enable_trace":    true,
				"enable_status":   false,
			}
			return toMap
		}
	}
	return req
}

func testRequestToMap(v any) map[string]any {
	raw, _ := json.Marshal(v)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	if m == nil {
		m = map[string]any{}
	}
	return m
}

// ============================== Tencent (23) ==============================

type tencentMessage struct {
	Role    string `json:"Role"`
	Content string `json:"Content"`
}

type tencentChatRequest struct {
	Model       *string           `json:"Model"`
	Messages    []*tencentMessage `json:"Messages"`
	Stream      *bool             `json:"Stream,omitempty"`
	TopP        *float64          `json:"TopP,omitempty"`
	Temperature *float64          `json:"Temperature,omitempty"`
}

func (a *testAdaptor) tencentHeaders(h http.Header) error {
	a.baseAPIHeaders(h)
	h.Set("Authorization", a.tc.Sign)
	h.Set("X-TC-Action", a.tc.Action)
	h.Set("X-TC-Version", a.tc.Version)
	h.Set("X-TC-Timestamp", strconv.FormatInt(a.tc.Timestamp, 10))
	return nil
}

func (a *testAdaptor) tencentConvertOpenAI(req *generalOpenAIRequest) (*tencentChatRequest, error) {
	apiKey := strings.TrimPrefix(a.info.Key, "Bearer ")
	appID, secretID, secretKey, err := parseTencentConfig(apiKey)
	if err != nil {
		return nil, err
	}
	a.tc.AppID = appID
	messages := make([]*tencentMessage, 0, len(req.Messages))
	for _, message := range req.Messages {
		messages = append(messages, &tencentMessage{Role: message.Role, Content: testMessageStringContent(message)})
	}
	model := req.Model
	out := &tencentChatRequest{
		Stream:      req.Stream,
		Messages:    messages,
		Model:       &model,
		Temperature: req.Temperature,
	}
	if req.TopP != nil {
		out.TopP = req.TopP
	}
	a.tc.Sign = getTencentSign(out, &a.tc, secretID, secretKey)
	return out, nil
}

func tencentCheckResponse(body []byte) error {
	var root struct {
		Response struct {
			Error struct {
				Code    int    `json:"Code"`
				Message string `json:"Message"`
			} `json:"Error"`
		} `json:"Response"`
	}
	if json.Unmarshal(body, &root) != nil {
		return nil
	}
	if root.Response.Error.Code != 0 {
		msg := root.Response.Error.Message
		if msg == "" {
			msg = fmt.Sprintf("tencent error code %d", root.Response.Error.Code)
		}
		return errors.New(msg)
	}
	return nil
}

// ============================== Perplexity (27) ==============================

func perplexityConvertOpenAI(req *generalOpenAIRequest) *generalOpenAIRequest {
	messages := make([]testMessage, 0, len(req.Messages))
	for _, message := range req.Messages {
		messages = append(messages, testMessage{Role: message.Role, Content: message.Content})
	}
	topP := req.TopP
	if topP != nil && *topP >= 1 {
		v := 0.99
		topP = &v
	}
	out := &generalOpenAIRequest{
		Model:                  req.Model,
		Stream:                 req.Stream,
		Messages:               messages,
		Temperature:            req.Temperature,
		TopP:                   topP,
		FrequencyPenalty:       req.FrequencyPenalty,
		PresencePenalty:        req.PresencePenalty,
		SearchDomainFilter:     req.SearchDomainFilter,
		SearchRecencyFilter:    req.SearchRecencyFilter,
		ReturnImages:           req.ReturnImages,
		ReturnRelatedQuestions: req.ReturnRelatedQuestions,
		SearchMode:             req.SearchMode,
	}
	if req.MaxTokens != nil || req.MaxCompletionTokens != nil {
		maxTokens := req.GetMaxTokens()
		out.MaxTokens = &maxTokens
	}
	return out
}

// ============================== xAI (48) ==============================

type xaiImageRequest struct {
	Model          string `json:"model"`
	Prompt         string `json:"prompt"`
	N              int    `json:"n,omitempty"`
	ResponseFormat string `json:"response_format,omitempty"`
}

func xaiConvertImage(req *imageRequest) *xaiImageRequest {
	return &xaiImageRequest{
		Model:          req.Model,
		Prompt:         req.Prompt,
		N:              int(testUintOr(req.N, 1)),
		ResponseFormat: req.ResponseFormat,
	}
}

func (a *testAdaptor) xaiConvertOpenAI(req *generalOpenAIRequest) any {
	info := a.info
	if strings.HasSuffix(info.UpstreamModel, "-search") {
		info.UpstreamModel = strings.TrimSuffix(info.UpstreamModel, "-search")
		req.Model = info.UpstreamModel
		toMap := testRequestToMap(req)
		toMap["search_parameters"] = map[string]any{"mode": "on"}
		return toMap
	}
	if strings.HasPrefix(req.Model, "grok-3-mini") {
		if (req.MaxCompletionTokens == nil || *req.MaxCompletionTokens == 0) && req.MaxTokens != nil && *req.MaxTokens != 0 {
			req.MaxCompletionTokens = req.MaxTokens
			req.MaxTokens = nil
		}
		if strings.HasSuffix(req.Model, "-high") {
			req.ReasoningEffort = "high"
			req.Model = strings.TrimSuffix(req.Model, "-high")
		} else if strings.HasSuffix(req.Model, "-low") {
			req.ReasoningEffort = "low"
			req.Model = strings.TrimSuffix(req.Model, "-low")
		}
		info.ReasoningEffort = req.ReasoningEffort
		info.UpstreamModel = req.Model
	}
	return req
}

// ============================== Mistral (42) ==============================

func mistralToolCallIDValid(id string) bool {
	if len(id) != 9 {
		return false
	}
	for _, c := range id {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	return true
}

func mistralConvertOpenAI(req *generalOpenAIRequest) *generalOpenAIRequest {
	messages := make([]testMessage, 0, len(req.Messages))
	idMap := map[string]string{}
	for _, message := range req.Messages {
		calls := testMessageParseToolCalls(message)
		if calls != nil {
			for i := range calls {
				if !mistralToolCallIDValid(calls[i].ID) {
					if newID, ok := idMap[calls[i].ID]; ok {
						calls[i].ID = newID
					} else {
						newID := generateRandomCharsKey(9)
						idMap[calls[i].ID] = newID
						calls[i].ID = newID
					}
				}
			}
			if raw, err := json.Marshal(calls); err == nil {
				message.ToolCalls = raw
			}
		}
		if message.ToolCallId != "" {
			if newID, ok := idMap[message.ToolCallId]; ok {
				message.ToolCallId = newID
			} else if !mistralToolCallIDValid(message.ToolCallId) {
				newID := generateRandomCharsKey(9)
				idMap[message.ToolCallId] = newID
				message.ToolCallId = newID
			}
		}
		if message.Role == "assistant" && message.ToolCalls != nil && testMessageIsStringContent(message) && testMessageStringContent(message) == "" {
			message.Content = []any{}
		}
		messages = append(messages, testMessage{
			Role:       message.Role,
			Content:    message.Content,
			ToolCalls:  message.ToolCalls,
			ToolCallId: message.ToolCallId,
		})
	}
	out := &generalOpenAIRequest{
		Model:       req.Model,
		Stream:      req.Stream,
		Messages:    messages,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		Tools:       req.Tools,
		ToolChoice:  req.ToolChoice,
	}
	if req.MaxTokens != nil || req.MaxCompletionTokens != nil {
		maxTokens := req.GetMaxTokens()
		out.MaxTokens = &maxTokens
	}
	return out
}

// ============================== Dify (37) ==============================

type difyFile struct {
	Type         string `json:"type"`
	TransferMode string `json:"transfer_mode"`
	URL          string `json:"url,omitempty"`
	UploadFileId string `json:"upload_file_id,omitempty"`
}

type difyChatRequest struct {
	Inputs           map[string]interface{} `json:"inputs"`
	Query            string                 `json:"query"`
	ResponseMode     string                 `json:"response_mode"`
	User             string                 `json:"user"`
	AutoGenerateName bool                   `json:"auto_generate_name"`
	Files            []difyFile             `json:"files"`
}

func (a *testAdaptor) difyConvertOpenAI(req *generalOpenAIRequest) *difyChatRequest {
	difyReq := &difyChatRequest{
		Inputs:           map[string]interface{}{},
		AutoGenerateName: false,
	}
	user := req.User
	stringUser := ""
	if len(user) > 0 {
		_ = json.Unmarshal(user, &stringUser)
	}
	if stringUser == "" {
		stringUser = codexTestResponseID
	}
	difyReq.User = stringUser
	files := make([]difyFile, 0)
	var content strings.Builder
	for _, message := range req.Messages {
		if message.Role == "system" {
			content.WriteString("SYSTEM: \n" + testMessageStringContent(message) + "\n")
		} else if message.Role == "assistant" {
			content.WriteString("ASSISTANT: \n" + testMessageStringContent(message) + "\n")
		} else {
			for _, part := range testMessageParseContent(message) {
				if part.Type == "text" {
					content.WriteString("USER: \n" + part.Text + "\n")
				}
			}
		}
	}
	difyReq.Query = content.String()
	difyReq.Files = files
	mode := "blocking"
	if req.isStream() {
		mode = "streaming"
	}
	difyReq.ResponseMode = mode
	return difyReq
}

// ============================== Coze (49) ==============================

type cozeEnterMessage struct {
	Role        string          `json:"role"`
	Type        string          `json:"type,omitempty"`
	Content     any             `json:"content,omitempty"`
	MetaData    json.RawMessage `json:"meta_data,omitempty"`
	ContentType string          `json:"content_type,omitempty"`
}

type cozeChatRequest struct {
	BotId              string             `json:"bot_id"`
	UserId             json.RawMessage    `json:"user_id"`
	AdditionalMessages []cozeEnterMessage `json:"additional_messages,omitempty"`
	Stream             bool               `json:"stream,omitempty"`
}

func (a *testAdaptor) cozeConvertOpenAI(req *generalOpenAIRequest) *cozeChatRequest {
	var messages []cozeEnterMessage
	for _, message := range req.Messages {
		if message.Role == "user" {
			messages = append(messages, cozeEnterMessage{
				Role:        "user",
				Content:     message.Content,
				ContentType: "text",
			})
		}
	}
	// 主站使用 json.RawMessage(helper.GetResponseID(c))（未加引号会生成非法 JSON）；hub 输出合法 JSON 字符串。
	user := req.User
	if len(user) == 0 || !json.Valid(user) {
		user = testMustJSON(codexTestResponseID)
	}
	return &cozeChatRequest{
		BotId:              a.info.BotID,
		UserId:             user,
		AdditionalMessages: messages,
		Stream:             req.isStream(),
	}
}

func cozeCheckResponse(body []byte) error {
	var root struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if json.Unmarshal(body, &root) != nil {
		return nil
	}
	if root.Code != 0 {
		if root.Msg != "" {
			return errors.New(root.Msg)
		}
		return fmt.Errorf("coze error code %d", root.Code)
	}
	return nil
}

// ============================== SiliconFlow (40) ==============================

type sfImageRequest struct {
	Model             string  `json:"model"`
	Prompt            string  `json:"prompt"`
	NegativePrompt    string  `json:"negative_prompt,omitempty"`
	ImageSize         string  `json:"image_size,omitempty"`
	BatchSize         uint    `json:"batch_size,omitempty"`
	Seed              uint64  `json:"seed,omitempty"`
	NumInferenceSteps uint    `json:"num_inference_steps,omitempty"`
	GuidanceScale     float64 `json:"guidance_scale,omitempty"`
	Cfg               float64 `json:"cfg,omitempty"`
	Image             string  `json:"image,omitempty"`
	Image2            string  `json:"image2,omitempty"`
	Image3            string  `json:"image3,omitempty"`
}

func siliconFlowConvertOpenAI(req *generalOpenAIRequest) *generalOpenAIRequest {
	if (req.Prefix != nil || req.Suffix != nil) && len(req.Messages) == 0 {
		req.Messages = []testMessage{{Role: "user", Content: ""}}
	}
	return req
}

func siliconFlowConvertImage(req *imageRequest) *sfImageRequest {
	sf := &sfImageRequest{}
	if extra, err := json.Marshal(req.Extra); err == nil {
		if err := json.Unmarshal(extra, sf); err != nil {
			sf = &sfImageRequest{}
		}
	}
	sf.Model = req.Model
	sf.Prompt = req.Prompt
	if sf.ImageSize == "" {
		sf.ImageSize = req.Size
	}
	if sf.BatchSize == 0 && req.N != nil {
		sf.BatchSize = *req.N
	}
	return sf
}

// ============================== MokaAI (44) ==============================

func mokaEmbeddingFromOpenAI(req *generalOpenAIRequest) *embeddingRequest {
	var input []string
	switch v := req.Input.(type) {
	case string:
		input = []string{v}
	case []string:
		input = v
	case []any:
		for _, part := range v {
			if s, ok := part.(string); ok {
				input = append(input, s)
			}
		}
	}
	return &embeddingRequest{Input: input, Model: req.Model}
}

// ============================== Replicate (56) ==============================

const replicateDefaultFluxModel = "black-forest-labs/flux-1.1-pro"

func (a *testAdaptor) replicateURL() (string, error) {
	info := a.info
	if info.BaseURL == "" {
		info.BaseURL = channelBaseURLs[TypeReplicate]
	}
	if info.RequestURLPath == "" {
		return info.BaseURL, nil
	}
	return testFullRequestURL(info.BaseURL, info.RequestURLPath, info.ChannelType), nil
}

func (a *testAdaptor) replicateConvertImage(req *imageRequest) (any, error) {
	info := a.info
	if strings.TrimSpace(req.Prompt) == "" {
		return nil, errors.New("replicate adaptor: prompt is required")
	}
	modelName := strings.TrimSpace(info.UpstreamModel)
	if modelName == "" {
		modelName = strings.TrimSpace(req.Model)
	}
	if modelName == "" {
		modelName = replicateDefaultFluxModel
	}
	info.UpstreamModel = modelName
	info.RequestURLPath = fmt.Sprintf("/v1/models/%s/predictions", modelName)

	inputPayload := make(map[string]any)
	inputPayload["prompt"] = req.Prompt
	if size := strings.TrimSpace(req.Size); size != "" {
		if aspect, width, height, ok := replicateMapSizeToFlux(size); ok {
			if aspect == "custom" {
				inputPayload["aspect_ratio"] = "custom"
				if width > 0 {
					inputPayload["width"] = width
				}
				if height > 0 {
					inputPayload["height"] = height
				}
			} else if aspect != "" {
				inputPayload["aspect_ratio"] = aspect
			}
		}
	}
	if len(req.OutputFormat) > 0 {
		var outputFormat string
		if err := json.Unmarshal(req.OutputFormat, &outputFormat); err == nil && strings.TrimSpace(outputFormat) != "" {
			inputPayload["output_format"] = outputFormat
		}
	}
	if req.N != nil && *req.N > 0 {
		inputPayload["num_outputs"] = int(*req.N)
	}
	if strings.EqualFold(req.Quality, "hd") || strings.EqualFold(req.Quality, "high") {
		inputPayload["prompt_upsampling"] = true
	}
	if len(req.ExtraFields) > 0 {
		var extra map[string]any
		if err := json.Unmarshal(req.ExtraFields, &extra); err != nil {
			return nil, fmt.Errorf("replicate adaptor: failed to decode extra_fields: %w", err)
		}
		for k, v := range extra {
			inputPayload[k] = v
		}
	}
	for key, raw := range req.Extra {
		if strings.EqualFold(key, "input") {
			var extraInput map[string]any
			if err := json.Unmarshal(raw, &extraInput); err != nil {
				return nil, fmt.Errorf("replicate adaptor: failed to decode extra input: %w", err)
			}
			for k, v := range extraInput {
				inputPayload[k] = v
			}
			continue
		}
		if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" {
			continue
		}
		var val any
		if err := json.Unmarshal(raw, &val); err != nil {
			return nil, fmt.Errorf("replicate adaptor: failed to decode extra field %s: %w", key, err)
		}
		inputPayload[key] = val
	}
	return map[string]any{"input": inputPayload}, nil
}

func replicateMapSizeToFlux(size string) (aspect string, width int, height int, ok bool) {
	parts := strings.Split(size, "x")
	if len(parts) != 2 {
		return "", 0, 0, false
	}
	w, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || w <= 0 || h <= 0 {
		return "", 0, 0, false
	}
	switch {
	case w == h:
		return "1:1", 0, 0, true
	case w == 1792 && h == 1024:
		return "16:9", 0, 0, true
	case w == 1024 && h == 1792:
		return "9:16", 0, 0, true
	case w == 1536 && h == 1024:
		return "3:2", 0, 0, true
	case w == 1024 && h == 1536:
		return "2:3", 0, 0, true
	}
	g := gcdInt(w, h)
	if g == 0 {
		return "", 0, 0, false
	}
	switch fmt.Sprintf("%d:%d", w/g, h/g) {
	case "1:1", "16:9", "9:16", "3:2", "2:3", "4:5", "5:4", "3:4", "4:3":
		return fmt.Sprintf("%d:%d", w/g, h/g), 0, 0, true
	}
	return "custom", replicateNormalizeFluxDimension(w), replicateNormalizeFluxDimension(h), true
}

func replicateNormalizeFluxDimension(value int) int {
	const (
		minDim = 256
		maxDim = 1440
		step   = 32
	)
	if value < minDim {
		value = minDim
	}
	if value > maxDim {
		value = maxDim
	}
	rem := value % step
	if rem != 0 {
		if rem >= step/2 {
			value += step - rem
		} else {
			value -= rem
		}
	}
	if value < minDim {
		value = minDim
	}
	if value > maxDim {
		value = maxDim
	}
	return value
}

func replicateCheckResponse(body []byte) error {
	var root struct {
		Status string `json:"status"`
		Output any    `json:"output"`
		Error  *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Detail  string `json:"detail"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &root) != nil {
		return nil
	}
	if root.Error != nil {
		msg := root.Error.Message
		if msg == "" {
			msg = root.Error.Detail
		}
		if msg == "" {
			msg = root.Error.Code
		}
		if msg == "" {
			msg = "replicate adaptor: prediction error"
		}
		return errors.New(msg)
	}
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(body, &raw)
	_, hasStatus := raw["status"]
	_, hasOutput := raw["output"]
	if !hasStatus && !hasOutput {
		// 与主站偏差：仅当响应确实包含 status/output 字段时才校验（兼容 {"id":"ok","choices":[]} 的旧响应）。
		return nil
	}
	if root.Status != "" && !strings.EqualFold(root.Status, "succeeded") {
		return fmt.Errorf("replicate adaptor: prediction status %q", root.Status)
	}
	empty := root.Output == nil
	if s, ok := root.Output.(string); ok && strings.TrimSpace(s) == "" {
		empty = true
	}
	if arr, ok := root.Output.([]any); ok && len(arr) == 0 {
		empty = true
	}
	if empty {
		return errors.New("replicate adaptor: empty prediction output")
	}
	return nil
}

// ============================== Cloudflare (39) ==============================

type cfRequest struct {
	Messages    []testMessage `json:"messages,omitempty"`
	Lora        string        `json:"lora,omitempty"`
	MaxTokens   uint          `json:"max_tokens,omitempty"`
	Prompt      string        `json:"prompt,omitempty"`
	Raw         bool          `json:"raw,omitempty"`
	Stream      bool          `json:"stream,omitempty"`
	Temperature *float64      `json:"temperature,omitempty"`
}

func cloudflareConvertCompletions(req *generalOpenAIRequest) *cfRequest {
	prompt, _ := req.Prompt.(string)
	return &cfRequest{
		Prompt:      prompt,
		MaxTokens:   req.GetMaxTokens(),
		Stream:      req.isStream(),
		Temperature: req.Temperature,
	}
}

// ============================== VolcEngine (45) ==============================

func (a *testAdaptor) volcEngineURL() (string, error) {
	info := a.info
	baseURL := info.BaseURL
	if baseURL == "" {
		baseURL = channelBaseURLs[TypeVolcEngine]
	}
	special, hasSpecial := channelSpecialBases[baseURL]
	if info.RelayFormat == relayFormatClaude {
		if hasSpecial && special.ClaudeBaseURL != "" {
			return fmt.Sprintf("%s/v1/messages", special.ClaudeBaseURL), nil
		}
		if strings.HasPrefix(info.UpstreamModel, "bot") {
			return fmt.Sprintf("%s/api/v3/bots/chat/completions", baseURL), nil
		}
		return fmt.Sprintf("%s/api/v3/chat/completions", baseURL), nil
	}
	switch info.RelayMode {
	case relayModeChatCompletions:
		if hasSpecial && special.OpenAIBaseURL != "" {
			return fmt.Sprintf("%s/chat/completions", special.OpenAIBaseURL), nil
		}
		if strings.HasPrefix(info.UpstreamModel, "bot") {
			return fmt.Sprintf("%s/api/v3/bots/chat/completions", baseURL), nil
		}
		return fmt.Sprintf("%s/api/v3/chat/completions", baseURL), nil
	case relayModeEmbeddings:
		return fmt.Sprintf("%s/api/v3/embeddings", baseURL), nil
	case relayModeImagesGenerations, relayModeImagesEdits:
		return fmt.Sprintf("%s/api/v3/images/generations", baseURL), nil
	case relayModeRerank:
		return fmt.Sprintf("%s/api/v3/rerank", baseURL), nil
	case relayModeResponses:
		return fmt.Sprintf("%s/api/v3/responses", baseURL), nil
	}
	return "", fmt.Errorf("unsupported relay mode: %d", info.RelayMode)
}

func (a *testAdaptor) volcEngineConvertThinkingSuffix(req *generalOpenAIRequest) {
	info := a.info
	if !shouldPreserveThinkingSuffix(info.OriginModel) &&
		strings.HasSuffix(info.UpstreamModel, "-thinking") &&
		strings.HasPrefix(info.UpstreamModel, "deepseek") {
		info.UpstreamModel = strings.TrimSuffix(info.UpstreamModel, "-thinking")
		req.Model = info.UpstreamModel
		req.THINKING = json.RawMessage(`{"type": "enabled"}`)
	}
}

// ============================== 响应校验（补充） ==============================

func miniMaxCheckResponse(body []byte, info *testRelayInfo) error {
	if info == nil || info.RelayMode != relayModeImagesGenerations {
		return nil
	}
	var root struct {
		BaseResp struct {
			StatusCode int    `json:"status_code"`
			StatusMsg  string `json:"status_msg"`
		} `json:"base_resp"`
	}
	if json.Unmarshal(body, &root) != nil {
		return nil
	}
	if root.BaseResp.StatusCode != 0 {
		if root.BaseResp.StatusMsg != "" {
			return errors.New(root.BaseResp.StatusMsg)
		}
		return fmt.Errorf("minimax error code %d", root.BaseResp.StatusCode)
	}
	return nil
}

func ollamaCheckResponse(body []byte) error {
	var root struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &root) != nil {
		return nil
	}
	if root.Error != "" {
		return fmt.Errorf("ollama error: %s", root.Error)
	}
	return nil
}

// ============================== Advanced Custom (58) ==============================

func (a *testAdaptor) advancedCustomHeaders(h http.Header) error {
	if err := a.resolveAdvancedCustom(); err != nil {
		return err
	}
	info := a.info
	a.baseAPIHeaders(h)
	auth := a.acRoute.Auth
	if auth == nil {
		h.Set("Authorization", "Bearer "+info.Key)
	} else {
		switch strings.TrimSpace(auth.Type) {
		case "none":
		case "header":
			h.Set(strings.TrimSpace(auth.Name), applyAdvancedAuthTemplate(auth.Value, info.Key))
		case "query":
		default:
			return fmt.Errorf("invalid advanced custom auth type: %s", auth.Type)
		}
	}
	if a.advancedCustomShouldApplyClaudeHeaders() {
		h.Set("anthropic-version", "2023-06-01")
		a.claudeCommonHeaders(h)
	}
	return nil
}

func (a *testAdaptor) advancedCustomConvertOpenAI(req *generalOpenAIRequest) (any, error) {
	if err := a.resolveAdvancedCustom(); err != nil {
		return nil, err
	}
	info := a.info
	switch a.acConverter {
	case advCustomConverterNone:
		old := info.ChannelType
		info.ChannelType = TypeOpenAI
		defer func() { info.ChannelType = old }()
		return a.openAIConvertOpenAI(req)
	case advCustomConverterOpenAIChatToClaude:
		return openAIChatToClaudeMessages(req)
	case advCustomConverterOpenAIChatToResponses:
		return chatCompletionsToResponses(req, info)
	case advCustomConverterOpenAIChatToGemini:
		return openAIChatToGemini(req, info.UpstreamModel)
	default:
		return nil, fmt.Errorf("converter %q does not support OpenAI chat completions requests", a.acConverter)
	}
}
