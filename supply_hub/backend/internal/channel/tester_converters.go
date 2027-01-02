package channel

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// 本文件对齐主站 service/relayconvert 的请求转换器（仅测试路径涉及的部分）：
//   - OpenAI Chat Completions -> Claude Messages
//   - OpenAI Chat Completions -> Gemini generateContent
//   - OpenAI Chat Completions -> OpenAI Responses
//   - OpenAI Responses -> OpenAI Chat Completions
//   - OpenAI Responses -> Gemini generateContent

// ---- 指针帮助函数 ----

func testBoolPtr(v bool) *bool        { return &v }
func testUintPtr(v uint) *uint        { return &v }
func testIntPtr(v int) *int           { return &v }
func testFloatPtr(v float64) *float64 { return &v }

// ---- Claude DTO（对齐主站 dto/claude.go 的字段与顺序）----

type claudeRequest struct {
	Model             string          `json:"model"`
	Prompt            string          `json:"prompt,omitempty"`
	System            any             `json:"system,omitempty"`
	Messages          []claudeMessage `json:"messages,omitempty"`
	CacheControl      json.RawMessage `json:"cache_control,omitempty"`
	InferenceGeo      string          `json:"inference_geo,omitempty"`
	MaxTokens         *uint           `json:"max_tokens,omitempty"`
	MaxTokensToSample *uint           `json:"max_tokens_to_sample,omitempty"`
	StopSequences     []string        `json:"stop_sequences,omitempty"`
	Temperature       *float64        `json:"temperature,omitempty"`
	TopP              *float64        `json:"top_p,omitempty"`
	TopK              *int            `json:"top_k,omitempty"`
	Stream            *bool           `json:"stream,omitempty"`
	Tools             any             `json:"tools,omitempty"`
	ContextManagement json.RawMessage `json:"context_management,omitempty"`
	OutputConfig      json.RawMessage `json:"output_config,omitempty"`
	OutputFormat      json.RawMessage `json:"output_format,omitempty"`
	Container         json.RawMessage `json:"container,omitempty"`
	ToolChoice        any             `json:"tool_choice,omitempty"`
	Thinking          *claudeThinking `json:"thinking,omitempty"`
	McpServers        json.RawMessage `json:"mcp_servers,omitempty"`
	Metadata          json.RawMessage `json:"metadata,omitempty"`
	Speed             json.RawMessage `json:"speed,omitempty"`
	ServiceTier       string          `json:"service_tier,omitempty"`
}

type claudeThinking struct {
	Type         string `json:"type,omitempty"`
	BudgetTokens *int   `json:"budget_tokens,omitempty"`
	Display      string `json:"display,omitempty"`
}

type claudeMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type claudeMessageSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type,omitempty"`
	Data      any    `json:"data,omitempty"`
	Url       string `json:"url,omitempty"`
}

type claudeMediaMessage struct {
	Type         string               `json:"type,omitempty"`
	Text         *string              `json:"text,omitempty"`
	Model        string               `json:"model,omitempty"`
	Source       *claudeMessageSource `json:"source,omitempty"`
	Role         string               `json:"role,omitempty"`
	CacheControl json.RawMessage      `json:"cache_control,omitempty"`
	Id           string               `json:"id,omitempty"`
	Name         string               `json:"name,omitempty"`
	Input        any                  `json:"input,omitempty"`
	Content      any                  `json:"content,omitempty"`
	ToolUseId    string               `json:"tool_use_id,omitempty"`
}

type claudeTool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	InputSchema map[string]interface{} `json:"input_schema"`
}

type claudeToolChoice struct {
	Type                   string `json:"type"`
	Name                   string `json:"name,omitempty"`
	DisableParallelToolUse bool   `json:"disable_parallel_tool_use,omitempty"`
}

type claudeWebSearchUserLocation struct {
	Type     string `json:"type"`
	Timezone string `json:"timezone,omitempty"`
	Country  string `json:"country,omitempty"`
	Region   string `json:"region,omitempty"`
	City     string `json:"city,omitempty"`
}

type claudeWebSearchTool struct {
	Type         string                       `json:"type"`
	Name         string                       `json:"name"`
	MaxUses      int                          `json:"max_uses,omitempty"`
	UserLocation *claudeWebSearchUserLocation `json:"user_location,omitempty"`
}

// vertexClaudeRequest 对齐主站 relay/channel/vertex/dto.go。
type vertexClaudeRequest struct {
	AnthropicVersion string          `json:"anthropic_version"`
	Messages         []claudeMessage `json:"messages"`
	System           any             `json:"system,omitempty"`
	MaxTokens        *uint           `json:"max_tokens,omitempty"`
	StopSequences    []string        `json:"stop_sequences,omitempty"`
	Stream           *bool           `json:"stream,omitempty"`
	Temperature      *float64        `json:"temperature,omitempty"`
	TopP             *float64        `json:"top_p,omitempty"`
	TopK             *int            `json:"top_k,omitempty"`
	Tools            any             `json:"tools,omitempty"`
	ToolChoice       any             `json:"tool_choice,omitempty"`
	Thinking         *claudeThinking `json:"thinking,omitempty"`
	OutputConfig     json.RawMessage `json:"output_config,omitempty"`
}

func vertexCopyClaudeRequest(req *claudeRequest, version string) *vertexClaudeRequest {
	if req == nil {
		return nil
	}
	return &vertexClaudeRequest{
		AnthropicVersion: version,
		System:           req.System,
		Messages:         req.Messages,
		MaxTokens:        req.MaxTokens,
		Stream:           req.Stream,
		Temperature:      req.Temperature,
		TopP:             req.TopP,
		TopK:             req.TopK,
		StopSequences:    req.StopSequences,
		Tools:            req.Tools,
		ToolChoice:       req.ToolChoice,
		Thinking:         req.Thinking,
		OutputConfig:     req.OutputConfig,
	}
}

// ---- OpenAI Chat Completions -> Claude Messages ----

const (
	testWebSearchMaxUsesLow    = 1
	testWebSearchMaxUsesMedium = 5
	testWebSearchMaxUsesHigh   = 10
)

// 测试期“Claude 设置”默认值（对齐主站 setting/model_setting/claude.go 默认配置）。
const (
	testClaudeThinkingAdapterEnabled      = true
	testClaudeThinkingBudgetTokensPercent = 0.8
	testClaudeDefaultMaxTokens            = 8192
)

var testThinkingPreserveSuffixes = []string{
	"moonshotai/kimi-k2-thinking",
	"kimi-k2-thinking",
}

func shouldPreserveThinkingSuffix(modelName string) bool {
	target := strings.TrimSpace(modelName)
	if target == "" {
		return false
	}
	for _, entry := range testThinkingPreserveSuffixes {
		if strings.TrimSpace(entry) == target {
			return true
		}
	}
	return false
}

var testEffortSuffixes = []string{"-max", "-xhigh", "-high", "-medium", "-low", "-minimal"}
var testOpenAIEffortSuffixes = []string{"-high", "-minimal", "-low", "-medium", "-none", "-xhigh"}
var testDeepSeekV4EffortSuffixes = []string{"-none", "-max"}

func trimEffortSuffixWith(modelName string, suffixes []string) (string, string, bool) {
	for _, suffix := range suffixes {
		if strings.HasSuffix(modelName, suffix) {
			return strings.TrimSuffix(modelName, suffix), strings.TrimPrefix(suffix, "-"), true
		}
	}
	return modelName, "", false
}

func trimEffortSuffix(modelName string) (string, string, bool) {
	return trimEffortSuffixWith(modelName, testEffortSuffixes)
}

func parseOpenAIReasoningEffortFromModelSuffix(modelName string) (string, string) {
	baseModel, effort, ok := trimEffortSuffixWith(modelName, testOpenAIEffortSuffixes)
	if !ok {
		return "", modelName
	}
	return effort, baseModel
}

func parseDeepSeekV4ThinkingSuffix(modelName string) (baseModel string, thinkingType string, effort string, ok bool) {
	baseModel, suffix, ok := trimEffortSuffixWith(modelName, testDeepSeekV4EffortSuffixes)
	if !ok || !strings.HasPrefix(baseModel, "deepseek-v4-") {
		return modelName, "", "", false
	}
	switch suffix {
	case "none":
		return baseModel, "disabled", "", true
	case "max":
		return baseModel, "enabled", "max", true
	default:
		return modelName, "", "", false
	}
}

func mapOpenAIToolChoice(toolChoice any, parallelToolCalls *bool) *claudeToolChoice {
	var choice *claudeToolChoice
	if toolChoiceStr, ok := toolChoice.(string); ok {
		switch toolChoiceStr {
		case "auto":
			choice = &claudeToolChoice{Type: "auto"}
		case "required":
			choice = &claudeToolChoice{Type: "any"}
		case "none":
			choice = &claudeToolChoice{Type: "none"}
		}
	} else if toolChoiceMap, ok := toolChoice.(map[string]interface{}); ok {
		if function, ok := toolChoiceMap["function"].(map[string]interface{}); ok {
			if toolName, ok := function["name"].(string); ok {
				choice = &claudeToolChoice{Type: "tool", Name: toolName}
			}
		}
	}
	if parallelToolCalls != nil {
		if choice == nil {
			choice = &claudeToolChoice{Type: "auto"}
		}
		if choice.Type != "none" {
			choice.DisableParallelToolUse = !*parallelToolCalls
		}
	}
	return choice
}

func openAIChatToClaudeMessages(textRequest *generalOpenAIRequest) (*claudeRequest, error) {
	if textRequest == nil {
		return nil, errors.New("request is nil")
	}
	claudeTools := make([]any, 0, len(textRequest.Tools))
	for _, tool := range textRequest.Tools {
		if params, ok := tool.Function.Parameters.(map[string]any); ok {
			claudeTool := &claudeTool{
				Name:        tool.Function.Name,
				Description: tool.Function.Description,
				InputSchema: make(map[string]interface{}),
			}
			if t, ok := params["type"].(string); ok {
				claudeTool.InputSchema["type"] = t
			}
			claudeTool.InputSchema["properties"] = params["properties"]
			claudeTool.InputSchema["required"] = params["required"]
			for key, value := range params {
				if key == "type" || key == "properties" || key == "required" {
					continue
				}
				claudeTool.InputSchema[key] = value
			}
			claudeTools = append(claudeTools, claudeTool)
		}
	}

	if textRequest.WebSearchOptions != nil {
		webSearchTool := claudeWebSearchTool{
			Type: "web_search_20250305",
			Name: "web_search",
		}
		var userLocationMap map[string]interface{}
		if json.Unmarshal(textRequest.WebSearchOptions.UserLocation, &userLocationMap) == nil {
			if approximate, ok := userLocationMap["approximate"].(map[string]interface{}); ok {
				loc := &claudeWebSearchUserLocation{Type: "approximate"}
				if s, ok := approximate["timezone"].(string); ok && s != "" {
					loc.Timezone = s
				}
				if s, ok := approximate["country"].(string); ok && s != "" {
					loc.Country = s
				}
				if s, ok := approximate["region"].(string); ok && s != "" {
					loc.Region = s
				}
				if s, ok := approximate["city"].(string); ok && s != "" {
					loc.City = s
				}
				webSearchTool.UserLocation = loc
			}
		}
		switch textRequest.WebSearchOptions.SearchContextSize {
		case "low":
			webSearchTool.MaxUses = testWebSearchMaxUsesLow
		case "medium":
			webSearchTool.MaxUses = testWebSearchMaxUsesMedium
		case "high":
			webSearchTool.MaxUses = testWebSearchMaxUsesHigh
		}
		claudeTools = append(claudeTools, &webSearchTool)
	}

	claudeReq := &claudeRequest{
		Model:         textRequest.Model,
		StopSequences: nil,
		Temperature:   textRequest.Temperature,
		Tools:         claudeTools,
	}
	if maxTokens := textRequest.GetMaxTokens(); maxTokens > 0 {
		claudeReq.MaxTokens = testUintPtr(maxTokens)
	}
	if textRequest.TopP != nil {
		claudeReq.TopP = testFloatPtr(*textRequest.TopP)
	}
	if textRequest.TopK != nil {
		claudeReq.TopK = textRequest.TopK
	}
	if textRequest.isStream() {
		claudeReq.Stream = testBoolPtr(true)
	}
	if textRequest.ToolChoice != nil || textRequest.ParallelTooCalls != nil {
		if choice := mapOpenAIToolChoice(textRequest.ToolChoice, textRequest.ParallelTooCalls); choice != nil {
			claudeReq.ToolChoice = choice
		}
	}
	if claudeReq.MaxTokens == nil || *claudeReq.MaxTokens == 0 {
		claudeReq.MaxTokens = testUintPtr(testClaudeDefaultMaxTokens)
	}

	if baseModel, effortLevel, ok := trimEffortSuffix(textRequest.Model); ok && effortLevel != "" &&
		(strings.HasPrefix(textRequest.Model, "claude-opus-4-6") ||
			strings.HasPrefix(textRequest.Model, "claude-opus-4-7") ||
			strings.HasPrefix(textRequest.Model, "claude-opus-4-8")) {
		claudeReq.Model = baseModel
		claudeReq.Thinking = &claudeThinking{Type: "adaptive"}
		claudeReq.OutputConfig = json.RawMessage(fmt.Sprintf(`{"effort":"%s"}`, effortLevel))
		if strings.HasPrefix(baseModel, "claude-opus-4-7") || strings.HasPrefix(baseModel, "claude-opus-4-8") {
			claudeReq.Thinking.Display = "summarized"
			claudeReq.Temperature = nil
			claudeReq.TopP = nil
			claudeReq.TopK = nil
		} else {
			claudeReq.TopP = nil
			claudeReq.Temperature = testFloatPtr(1.0)
		}
	} else if testClaudeThinkingAdapterEnabled && strings.HasSuffix(textRequest.Model, "-thinking") {
		trimmedModel := strings.TrimSuffix(textRequest.Model, "-thinking")
		if strings.HasPrefix(trimmedModel, "claude-opus-4-7") || strings.HasPrefix(trimmedModel, "claude-opus-4-8") {
			claudeReq.Thinking = &claudeThinking{Type: "adaptive", Display: "summarized"}
			claudeReq.OutputConfig = json.RawMessage(`{"effort":"high"}`)
			claudeReq.Temperature = nil
			claudeReq.TopP = nil
			claudeReq.TopK = nil
		} else {
			if claudeReq.MaxTokens == nil || *claudeReq.MaxTokens < 1280 {
				claudeReq.MaxTokens = testUintPtr(1280)
			}
			budget := int(float64(*claudeReq.MaxTokens) * testClaudeThinkingBudgetTokensPercent)
			claudeReq.Thinking = &claudeThinking{Type: "enabled", BudgetTokens: testIntPtr(budget)}
			claudeReq.TopP = nil
			claudeReq.Temperature = testFloatPtr(1.0)
		}
		if !shouldPreserveThinkingSuffix(textRequest.Model) {
			claudeReq.Model = trimmedModel
		}
	}

	if textRequest.ReasoningEffort != "" {
		switch textRequest.ReasoningEffort {
		case "low":
			claudeReq.Thinking = &claudeThinking{Type: "enabled", BudgetTokens: testIntPtr(1280)}
		case "medium":
			claudeReq.Thinking = &claudeThinking{Type: "enabled", BudgetTokens: testIntPtr(2048)}
		case "high":
			claudeReq.Thinking = &claudeThinking{Type: "enabled", BudgetTokens: testIntPtr(4096)}
		}
	}

	if len(textRequest.Reasoning) > 0 {
		var reasoningConfig struct {
			MaxTokens int `json:"max_tokens"`
		}
		if err := json.Unmarshal(textRequest.Reasoning, &reasoningConfig); err != nil {
			return nil, err
		}
		if reasoningConfig.MaxTokens > 0 {
			budget := reasoningConfig.MaxTokens
			claudeReq.Thinking = &claudeThinking{Type: "enabled", BudgetTokens: &budget}
		}
	}

	if textRequest.Stop != nil {
		switch stop := textRequest.Stop.(type) {
		case string:
			claudeReq.StopSequences = []string{stop}
		case []any:
			stopSequences := make([]string, 0, len(stop))
			for _, item := range stop {
				if s, ok := item.(string); ok {
					stopSequences = append(stopSequences, s)
				}
			}
			claudeReq.StopSequences = stopSequences
		case []string:
			claudeReq.StopSequences = stop
		}
	}

	formatMessages := make([]testMessage, 0, len(textRequest.Messages))
	lastMessage := testMessage{Role: "tool"}
	for i := range textRequest.Messages {
		message := textRequest.Messages[i]
		if message.Role == "" {
			textRequest.Messages[i].Role = "user"
			message.Role = "user"
		}
		fmtMessage := testMessage{Role: message.Role, Content: message.Content}
		if message.Role == "tool" {
			fmtMessage.ToolCallId = message.ToolCallId
		}
		if message.Role == "assistant" && message.ToolCalls != nil {
			fmtMessage.ToolCalls = message.ToolCalls
		}
		if lastMessage.Role == message.Role && lastMessage.Role != "tool" {
			if testMessageIsStringContent(lastMessage) && testMessageIsStringContent(message) {
				fmtMessage.Content = strings.Trim(fmt.Sprintf("%s %s", testMessageStringContent(lastMessage), testMessageStringContent(message)), "\"")
				formatMessages = formatMessages[:len(formatMessages)-1]
			}
		}
		if fmtMessage.Content == nil || (testMessageIsStringContent(fmtMessage) && testMessageStringContent(fmtMessage) == "") {
			fmtMessage.Content = "..."
		}
		formatMessages = append(formatMessages, fmtMessage)
		lastMessage = fmtMessage
	}

	claudeMessages := make([]claudeMessage, 0, len(formatMessages))
	isFirstMessage := true
	var systemMessages []claudeMediaMessage
	for _, message := range formatMessages {
		if message.Role == "system" {
			if testMessageIsStringContent(message) {
				if text := testMessageStringContent(message); text != "" {
					systemMessages = append(systemMessages, claudeMediaMessage{Type: "text", Text: stringPtr(text)})
				}
			} else {
				for _, part := range testMessageParseContent(message) {
					if part.Type == "text" && part.Text != "" {
						systemMessages = append(systemMessages, claudeMediaMessage{Type: "text", Text: stringPtr(part.Text)})
					}
				}
			}
			continue
		}
		if isFirstMessage {
			isFirstMessage = false
			if message.Role != "user" {
				claudeMessages = append(claudeMessages, claudeMessage{
					Role: "user",
					Content: []claudeMediaMessage{
						{Type: "text", Text: stringPtr("...")},
					},
				})
			}
		}

		claudeMsg := claudeMessage{Role: message.Role}
		if message.Role == "tool" {
			toolResult := claudeMediaMessage{Type: "tool_result", ToolUseId: message.ToolCallId, Content: message.Content}
			if len(claudeMessages) > 0 && claudeMessages[len(claudeMessages)-1].Role == "user" {
				last := claudeMessages[len(claudeMessages)-1]
				if content, ok := last.Content.(string); ok {
					last.Content = []claudeMediaMessage{{Type: "text", Text: stringPtr(content)}}
				}
				contentSlice, _ := last.Content.([]claudeMediaMessage)
				last.Content = append(contentSlice, toolResult)
				claudeMessages[len(claudeMessages)-1] = last
				continue
			}
			claudeMsg.Role = "user"
			claudeMsg.Content = []claudeMediaMessage{toolResult}
		} else if testMessageIsStringContent(message) && message.ToolCalls == nil {
			text := testMessageStringContent(message)
			if text == "" {
				text = "..."
			}
			claudeMsg.Content = text
		} else {
			claudeMediaMessages := make([]claudeMediaMessage, 0)
			for _, mediaMessage := range testMessageParseContent(message) {
				if mediaMessage.Type == "text" {
					if mediaMessage.Text != "" {
						claudeMediaMessages = append(claudeMediaMessages, claudeMediaMessage{Type: "text", Text: stringPtr(mediaMessage.Text)})
					}
					continue
				}
				source := testMediaToClaudeSource(mediaMessage)
				if source == nil {
					continue
				}
				msgType := "image"
				if strings.HasPrefix(source.MediaType, "application/pdf") {
					msgType = "document"
				}
				claudeMediaMessages = append(claudeMediaMessages, claudeMediaMessage{Type: msgType, Source: source})
			}
			for _, toolCall := range testMessageParseToolCalls(message) {
				inputObj := make(map[string]any)
				if toolCall.Function.Arguments != "" {
					_ = json.Unmarshal([]byte(toolCall.Function.Arguments), &inputObj)
				}
				claudeMediaMessages = append(claudeMediaMessages, claudeMediaMessage{
					Type:  "tool_use",
					Id:    toolCall.ID,
					Name:  toolCall.Function.Name,
					Input: inputObj,
				})
			}
			claudeMsg.Content = claudeMediaMessages
		}
		claudeMessages = append(claudeMessages, claudeMsg)
	}

	if len(systemMessages) > 0 {
		claudeReq.System = systemMessages
	}
	claudeReq.Prompt = ""
	claudeReq.Messages = claudeMessages
	return claudeReq, nil
}

func stringPtr(s string) *string { return &s }

// testMediaToClaudeSource 处理内联 base64 图片；测试请求不包含远程图片，无法获取时返回 nil。
func testMediaToClaudeSource(media testMediaContent) *claudeMessageSource {
	if media.Type != "image_url" {
		return nil
	}
	var urlStr string
	switch v := media.ImageUrl.(type) {
	case string:
		urlStr = v
	case map[string]any:
		urlStr, _ = v["url"].(string)
	}
	if strings.HasPrefix(urlStr, "data:") {
		idx := strings.Index(urlStr, ",")
		if idx < 0 {
			return nil
		}
		meta := strings.TrimPrefix(urlStr[:idx], "data:")
		mimeType := strings.TrimSuffix(meta, ";base64")
		data := urlStr[idx+1:]
		if _, err := base64.StdEncoding.DecodeString(data); err != nil {
			return nil
		}
		return &claudeMessageSource{Type: "base64", MediaType: mimeType, Data: data}
	}
	return nil
}

// ---- testMessage 辅助方法（对齐主站 dto.Message）----

type testMediaContent struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	ImageUrl any    `json:"image_url"`
	Source   *struct {
		Type      string `json:"type"`
		MediaType string `json:"media_type"`
		Data      any    `json:"data"`
		Url       string `json:"url"`
	} `json:"source"`
}

type testToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

func testMessageIsStringContent(m testMessage) bool {
	_, ok := m.Content.(string)
	return ok
}

func testMessageStringContent(m testMessage) string {
	switch v := m.Content.(type) {
	case string:
		return v
	case []any:
		var sb strings.Builder
		for _, item := range v {
			if cm, ok := item.(map[string]any); ok {
				if cm["type"] == "text" {
					if s, ok := cm["text"].(string); ok {
						sb.WriteString(s)
					}
				}
			}
		}
		return sb.String()
	case []testMediaContent:
		var sb strings.Builder
		for _, part := range v {
			if part.Type == "text" {
				sb.WriteString(part.Text)
			}
		}
		return sb.String()
	}
	return ""
}

func testMessageParseContent(m testMessage) []testMediaContent {
	if m.Content == nil {
		return nil
	}
	if s, ok := m.Content.(string); ok {
		return []testMediaContent{{Type: "text", Text: s}}
	}
	switch arr := m.Content.(type) {
	case []testMediaContent:
		return arr
	case []any:
		out := make([]testMediaContent, 0, len(arr))
		for _, item := range arr {
			if cm, ok := item.(map[string]any); ok {
				mc := testMediaContent{Type: fmt.Sprint(cm["type"]), ImageUrl: cm["image_url"]}
				if s, ok := cm["text"].(string); ok {
					mc.Text = s
				}
				out = append(out, mc)
			}
		}
		return out
	}
	return nil
}

func testMessageParseToolCalls(m testMessage) []testToolCall {
	if len(m.ToolCalls) == 0 {
		return nil
	}
	var calls []testToolCall
	if err := json.Unmarshal(m.ToolCalls, &calls); err != nil {
		return nil
	}
	return calls
}

// ---- Gemini DTO（对齐主站 dto/gemini.go 的字段与顺序）----

type geminiChatRequest struct {
	Requests           []geminiChatRequest        `json:"requests,omitempty"`
	Contents           []geminiChatContent        `json:"contents"`
	SafetySettings     []geminiChatSafetySettings `json:"safetySettings,omitempty"`
	GenerationConfig   geminiChatGenerationConfig `json:"generationConfig,omitempty"`
	Tools              json.RawMessage            `json:"tools,omitempty"`
	ToolConfig         *geminiToolConfig          `json:"toolConfig,omitempty"`
	SystemInstructions *geminiChatContent         `json:"systemInstruction,omitempty"`
	CachedContent      string                     `json:"cachedContent,omitempty"`
}

type geminiToolConfig struct {
	FunctionCallingConfig *geminiFunctionCallingConfig `json:"functionCallingConfig,omitempty"`
}

type geminiFunctionCallingConfig struct {
	Mode                 string   `json:"mode,omitempty"`
	AllowedFunctionNames []string `json:"allowedFunctionNames,omitempty"`
}

type geminiChatContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiChatSafetySettings struct {
	Category  string `json:"category"`
	Threshold string `json:"threshold"`
}

type geminiChatGenerationConfig struct {
	Temperature        *float64 `json:"temperature,omitempty"`
	TopP               *float64 `json:"topP,omitempty"`
	TopK               *float64 `json:"topK,omitempty"`
	MaxOutputTokens    *uint    `json:"maxOutputTokens,omitempty"`
	StopSequences      []string `json:"stopSequences,omitempty"`
	ResponseMimeType   string   `json:"responseMimeType,omitempty"`
	ResponseSchema     any      `json:"responseSchema,omitempty"`
	Seed               *int64   `json:"seed,omitempty"`
	ResponseModalities []string `json:"responseModalities,omitempty"`
}

type geminiInlineData struct {
	MimeType string `json:"mimeType"`
	Data     string `json:"data"`
}

type geminiFunctionCall struct {
	FunctionName string `json:"name"`
	Arguments    any    `json:"args"`
}

type geminiFunctionResponse struct {
	Name     string                 `json:"name"`
	Response map[string]interface{} `json:"response"`
}

type geminiPart struct {
	Text             string                  `json:"text,omitempty"`
	Thought          bool                    `json:"thought,omitempty"`
	InlineData       *geminiInlineData       `json:"inlineData,omitempty"`
	FunctionCall     *geminiFunctionCall     `json:"functionCall,omitempty"`
	FunctionResponse *geminiFunctionResponse `json:"functionResponse,omitempty"`
}

type geminiChatTool struct {
	GoogleSearch         any `json:"googleSearch,omitempty"`
	CodeExecution        any `json:"codeExecution,omitempty"`
	FunctionDeclarations any `json:"functionDeclarations,omitempty"`
}

type geminiImageRequest struct {
	Instances  []geminiImageInstance `json:"instances"`
	Parameters geminiImageParameters `json:"parameters"`
}

type geminiImageInstance struct {
	Prompt string `json:"prompt"`
}

type geminiImageParameters struct {
	SampleCount      int    `json:"sampleCount,omitempty"`
	AspectRatio      string `json:"aspectRatio,omitempty"`
	PersonGeneration string `json:"personGeneration,omitempty"`
	ImageSize        string `json:"imageSize,omitempty"`
}

type geminiEmbeddingRequest struct {
	Model                string            `json:"model,omitempty"`
	Content              geminiChatContent `json:"content"`
	TaskType             string            `json:"taskType,omitempty"`
	Title                string            `json:"title,omitempty"`
	OutputDimensionality int               `json:"outputDimensionality,omitempty"`
}

var testGeminiSafetyCategories = []string{
	"HARM_CATEGORY_HARASSMENT",
	"HARM_CATEGORY_HATE_SPEECH",
	"HARM_CATEGORY_SEXUALLY_EXPLICIT",
	"HARM_CATEGORY_DANGEROUS_CONTENT",
}

var testGeminiImagineModels = []string{
	"gemini-2.0-flash-exp-image-generation",
	"gemini-2.0-flash-exp",
	"gemini-3-pro-image-preview",
	"gemini-2.5-flash-image",
	"gemini-3.1-flash-image-preview",
}

func isGeminiModelSupportImagine(model string) bool {
	for _, m := range testGeminiImagineModels {
		if m == model {
			return true
		}
	}
	return false
}

func geminiVersionSetting(model string) string {
	if model == "gemini-1.0-pro" {
		return "v1"
	}
	return "v1beta"
}

func getGeminiSafetySetting(category string) string {
	_ = category
	return "OFF"
}

// openAIChatToGemini 对齐主站 OpenAIChatRequestToGeminiGenerateContent（文本/多模态主要路径；思考适配默认关闭）。
func openAIChatToGemini(textRequest *generalOpenAIRequest, upstreamModel string) (*geminiChatRequest, error) {
	if textRequest == nil {
		return nil, errors.New("request is nil")
	}
	geminiReq := geminiChatRequest{
		Contents: make([]geminiChatContent, 0, len(textRequest.Messages)),
		GenerationConfig: geminiChatGenerationConfig{
			Temperature: textRequest.Temperature,
		},
	}
	if textRequest.TopP != nil && *textRequest.TopP > 0 {
		geminiReq.GenerationConfig.TopP = testFloatPtr(*textRequest.TopP)
	}
	if maxTokens := textRequest.GetMaxTokens(); maxTokens > 0 {
		geminiReq.GenerationConfig.MaxOutputTokens = testUintPtr(maxTokens)
	}
	if textRequest.Seed != nil && *textRequest.Seed != 0 {
		seed := int64(*textRequest.Seed)
		geminiReq.GenerationConfig.Seed = &seed
	}
	if upstreamModel == "" {
		upstreamModel = textRequest.Model
	}
	if isGeminiModelSupportImagine(upstreamModel) {
		geminiReq.GenerationConfig.ResponseModalities = []string{"TEXT", "IMAGE"}
	}
	if stopSequences := parseGeminiStopSequences(textRequest.Stop); len(stopSequences) > 0 {
		if len(stopSequences) > 5 {
			stopSequences = stopSequences[:5]
		}
		geminiReq.GenerationConfig.StopSequences = stopSequences
	}

	safety := make([]geminiChatSafetySettings, 0, len(testGeminiSafetyCategories))
	for _, category := range testGeminiSafetyCategories {
		safety = append(safety, geminiChatSafetySettings{Category: category, Threshold: getGeminiSafetySetting(category)})
	}
	geminiReq.SafetySettings = safety

	if textRequest.Tools != nil {
		functions := make([]any, 0, len(textRequest.Tools))
		googleSearch := false
		codeExecution := false
		for _, tool := range textRequest.Tools {
			switch tool.Function.Name {
			case "googleSearch":
				googleSearch = true
				continue
			case "codeExecution":
				codeExecution = true
				continue
			}
			params := tool.Function.Parameters
			if p, ok := params.(map[string]any); ok {
				if props, hasProps := p["properties"].(map[string]any); hasProps && len(props) == 0 {
					params = nil
				}
			}
			functions = append(functions, map[string]any{
				"name":        tool.Function.Name,
				"description": tool.Function.Description,
				"parameters":  params,
			})
		}
		geminiTools := make([]geminiChatTool, 0, 3)
		if codeExecution {
			geminiTools = append(geminiTools, geminiChatTool{CodeExecution: map[string]string{}})
		}
		if googleSearch {
			geminiTools = append(geminiTools, geminiChatTool{GoogleSearch: map[string]string{}})
		}
		if len(functions) > 0 {
			geminiTools = append(geminiTools, geminiChatTool{FunctionDeclarations: functions})
		}
		if raw, err := json.Marshal(geminiTools); err == nil {
			geminiReq.Tools = raw
		}
		if textRequest.ToolChoice != nil {
			geminiReq.ToolConfig = openAIToolChoiceToGeminiConfig(textRequest.ToolChoice)
		}
	}

	if textRequest.ResponseFormat != nil && (textRequest.ResponseFormat.Type == "json_schema" || textRequest.ResponseFormat.Type == "json_object") {
		geminiReq.GenerationConfig.ResponseMimeType = "application/json"
		if len(textRequest.ResponseFormat.JsonSchema) > 0 {
			var jsonSchema struct {
				Schema any `json:"schema"`
			}
			if json.Unmarshal(textRequest.ResponseFormat.JsonSchema, &jsonSchema) == nil {
				geminiReq.GenerationConfig.ResponseSchema = jsonSchema.Schema
			}
		}
	}

	toolCallIDs := make(map[string]string)
	var systemContent []string
	for _, message := range textRequest.Messages {
		if message.Role == "system" || message.Role == "developer" {
			systemContent = append(systemContent, testMessageStringContent(message))
			continue
		}
		if message.Role == "tool" || message.Role == "function" {
			if len(geminiReq.Contents) == 0 || geminiReq.Contents[len(geminiReq.Contents)-1].Role == "model" {
				geminiReq.Contents = append(geminiReq.Contents, geminiChatContent{Role: "user"})
			}
			parts := &geminiReq.Contents[len(geminiReq.Contents)-1].Parts
			name := ""
			if message.Name != nil {
				name = *message.Name
			} else if val, ok := toolCallIDs[message.ToolCallId]; ok {
				name = val
			}
			contentStr := testMessageStringContent(message)
			var contentMap map[string]interface{}
			if err := json.Unmarshal([]byte(contentStr), &contentMap); err != nil {
				var contentSlice []interface{}
				if err := json.Unmarshal([]byte(contentStr), &contentSlice); err == nil {
					contentMap = map[string]interface{}{"result": contentSlice}
				} else {
					contentMap = map[string]interface{}{"content": contentStr}
				}
			}
			*parts = append(*parts, geminiPart{FunctionResponse: &geminiFunctionResponse{Name: name, Response: contentMap}})
			continue
		}

		content := geminiChatContent{Role: message.Role}
		var parts []geminiPart
		for _, toolCall := range testMessageParseToolCalls(message) {
			args := map[string]interface{}{}
			if toolCall.Function.Arguments != "" {
				if err := json.Unmarshal([]byte(toolCall.Function.Arguments), &args); err != nil {
					return nil, fmt.Errorf("invalid arguments for function %s, args: %s", toolCall.Function.Name, toolCall.Function.Arguments)
				}
			}
			parts = append(parts, geminiPart{FunctionCall: &geminiFunctionCall{FunctionName: toolCall.Function.Name, Arguments: args}})
			toolCallIDs[toolCall.ID] = toolCall.Function.Name
		}
		for _, part := range testMessageParseContent(message) {
			if part.Type == "text" {
				if part.Text == "" {
					continue
				}
				parts = append(parts, geminiPart{Text: part.Text})
				continue
			}
			if inline := testMediaToGeminiInlineData(part); inline != nil {
				parts = append(parts, geminiPart{InlineData: inline})
			}
		}
		content.Parts = parts
		if content.Role == "assistant" {
			content.Role = "model"
		}
		if len(content.Parts) > 0 {
			geminiReq.Contents = append(geminiReq.Contents, content)
		}
	}

	if len(systemContent) > 0 {
		geminiReq.SystemInstructions = &geminiChatContent{
			Parts: []geminiPart{{Text: strings.Join(systemContent, "\n")}},
		}
	}
	return &geminiReq, nil
}

func testMediaToGeminiInlineData(media testMediaContent) *geminiInlineData {
	if media.Type != "image_url" {
		return nil
	}
	var urlStr string
	switch v := media.ImageUrl.(type) {
	case string:
		urlStr = v
	case map[string]any:
		urlStr, _ = v["url"].(string)
	}
	if !strings.HasPrefix(urlStr, "data:") {
		return nil
	}
	idx := strings.Index(urlStr, ",")
	if idx < 0 {
		return nil
	}
	mimeType := strings.TrimSuffix(strings.TrimPrefix(urlStr[:idx], "data:"), ";base64")
	data := urlStr[idx+1:]
	if _, err := base64.StdEncoding.DecodeString(data); err != nil {
		return nil
	}
	return &geminiInlineData{MimeType: mimeType, Data: data}
}

func parseGeminiStopSequences(stop any) []string {
	switch v := stop.(type) {
	case string:
		if v != "" {
			return []string{v}
		}
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func openAIToolChoiceToGeminiConfig(toolChoice any) *geminiToolConfig {
	if toolChoice == nil {
		return nil
	}
	if s, ok := toolChoice.(string); ok {
		cfg := &geminiToolConfig{FunctionCallingConfig: &geminiFunctionCallingConfig{}}
		switch s {
		case "auto":
			cfg.FunctionCallingConfig.Mode = "AUTO"
		case "none":
			cfg.FunctionCallingConfig.Mode = "NONE"
		case "required":
			cfg.FunctionCallingConfig.Mode = "ANY"
		default:
			cfg.FunctionCallingConfig.Mode = "AUTO"
		}
		return cfg
	}
	if m, ok := toolChoice.(map[string]any); ok {
		if m["type"] == "function" {
			fnac := &geminiFunctionCallingConfig{Mode: "ANY"}
			if fn, ok := m["function"].(map[string]any); ok {
				if name, ok := fn["name"].(string); ok && name != "" {
					fnac.AllowedFunctionNames = []string{name}
				}
			}
			return &geminiToolConfig{FunctionCallingConfig: fnac}
		}
	}
	return nil
}

// geminiConvertEmbedding 对齐主站 gemini.Adaptor.ConvertEmbeddingRequest。
func geminiConvertEmbedding(req *embeddingRequest, info *testRelayInfo) (map[string]interface{}, error) {
	if req.Input == nil {
		return nil, errors.New("input is required")
	}
	inputs := req.parseInput()
	if len(inputs) == 0 {
		return nil, errors.New("input is empty")
	}
	info.IsGeminiBatchEmbedding = true
	geminiRequests := make([]map[string]interface{}, 0, len(inputs))
	for _, input := range inputs {
		item := map[string]interface{}{
			"model": fmt.Sprintf("models/%s", info.UpstreamModel),
			"content": geminiChatContent{
				Parts: []geminiPart{{Text: input}},
			},
		}
		switch info.UpstreamModel {
		case "text-embedding-004", "gemini-embedding-exp-03-07", "gemini-embedding-001":
			if req.Dimensions != nil && *req.Dimensions > 0 {
				item["outputDimensionality"] = *req.Dimensions
			}
		}
		geminiRequests = append(geminiRequests, item)
	}
	return map[string]interface{}{"requests": geminiRequests}, nil
}

// geminiConvertImage 对齐主站 gemini.Adaptor.ConvertImageRequest。
func geminiConvertImage(req *imageRequest, info *testRelayInfo) (*geminiImageRequest, error) {
	if !strings.HasPrefix(info.UpstreamModel, "imagen") {
		return nil, errors.New("not supported model for image generation, only imagen models are supported")
	}
	aspectRatio := "1:1"
	switch strings.TrimSpace(req.Size) {
	case "":
	case "256x256", "512x512", "1024x1024":
		aspectRatio = "1:1"
	case "1536x1024":
		aspectRatio = "3:2"
	case "1024x1536":
		aspectRatio = "2:3"
	case "1024x1792":
		aspectRatio = "9:16"
	case "1792x1024":
		aspectRatio = "16:9"
	default:
		if strings.Contains(req.Size, ":") {
			aspectRatio = strings.TrimSpace(req.Size)
		}
	}
	sampleCount := 1
	if req.N != nil {
		sampleCount = int(*req.N)
	}
	out := &geminiImageRequest{
		Instances: []geminiImageInstance{{Prompt: req.Prompt}},
		Parameters: geminiImageParameters{
			SampleCount:      sampleCount,
			AspectRatio:      aspectRatio,
			PersonGeneration: "allow_adult",
		},
	}
	if req.Quality != "" {
		imageSize := "1K"
		switch req.Quality {
		case "hd", "high", "2K":
			imageSize = "2K"
		}
		out.Parameters.ImageSize = imageSize
	}
	return out, nil
}

// ---- OpenAI Chat Completions -> OpenAI Responses ----

// chatCompletionsToResponses 对齐主站 ChatCompletionsRequestToResponsesRequest。
func chatCompletionsToResponses(req *generalOpenAIRequest, info *testRelayInfo) (*openAIResponsesRequest, error) {
	if req == nil {
		return nil, errors.New("request is nil")
	}
	if req.Model == "" {
		return nil, errors.New("model is required")
	}
	if req.N != nil && *req.N > 1 {
		return nil, errors.New("n>1 is not supported in responses compatibility mode")
	}

	var instructionsParts []string
	inputItems := make([]map[string]any, 0, len(req.Messages))
	for _, msg := range req.Messages {
		role := strings.TrimSpace(msg.Role)
		if role == "" {
			continue
		}
		if role == "tool" || role == "function" {
			callID := strings.TrimSpace(msg.ToolCallId)
			var output any
			if msg.Content == nil {
				output = ""
			} else if testMessageIsStringContent(msg) {
				output = testMessageStringContent(msg)
			} else {
				if b, err := json.Marshal(msg.Content); err == nil {
					output = string(b)
				} else {
					output = fmt.Sprintf("%v", msg.Content)
				}
			}
			if callID == "" {
				inputItems = append(inputItems, map[string]any{
					"role":    "user",
					"content": fmt.Sprintf("[tool_output_missing_call_id] %v", output),
				})
				continue
			}
			inputItems = append(inputItems, map[string]any{
				"type":    "function_call_output",
				"call_id": callID,
				"output":  output,
			})
			continue
		}
		if role == "system" || role == "developer" {
			if msg.Content == nil {
				continue
			}
			if testMessageIsStringContent(msg) {
				if s := strings.TrimSpace(testMessageStringContent(msg)); s != "" {
					instructionsParts = append(instructionsParts, s)
				}
				continue
			}
			var sb strings.Builder
			for _, part := range testMessageParseContent(msg) {
				if part.Type == "text" && strings.TrimSpace(part.Text) != "" {
					if sb.Len() > 0 {
						sb.WriteString("\n")
					}
					sb.WriteString(part.Text)
				}
			}
			if s := strings.TrimSpace(sb.String()); s != "" {
				instructionsParts = append(instructionsParts, s)
			}
			continue
		}
		item := map[string]any{"role": role}
		appendAssistantToolCalls := func() {
			if role != "assistant" {
				return
			}
			for _, tc := range testMessageParseToolCalls(msg) {
				if strings.TrimSpace(tc.ID) == "" {
					continue
				}
				if tc.Type != "" && tc.Type != "function" {
					continue
				}
				name := strings.TrimSpace(tc.Function.Name)
				if name == "" {
					continue
				}
				inputItems = append(inputItems, map[string]any{
					"type":      "function_call",
					"call_id":   tc.ID,
					"name":      name,
					"arguments": tc.Function.Arguments,
				})
			}
		}
		if msg.Content == nil {
			item["content"] = ""
			inputItems = append(inputItems, item)
			appendAssistantToolCalls()
			continue
		}
		if testMessageIsStringContent(msg) {
			item["content"] = testMessageStringContent(msg)
			inputItems = append(inputItems, item)
			appendAssistantToolCalls()
			continue
		}
		parts := testMessageParseContent(msg)
		contentParts := make([]map[string]any, 0, len(parts))
		for _, part := range parts {
			switch part.Type {
			case "text":
				textType := "input_text"
				if role == "assistant" {
					textType = "output_text"
				}
				contentParts = append(contentParts, map[string]any{"type": textType, "text": part.Text})
			case "image_url":
				contentParts = append(contentParts, map[string]any{"type": "input_image", "image_url": part.ImageUrl})
			default:
				contentParts = append(contentParts, map[string]any{"type": part.Type})
			}
		}
		item["content"] = contentParts
		inputItems = append(inputItems, item)
		appendAssistantToolCalls()
	}

	inputRaw, err := json.Marshal(inputItems)
	if err != nil {
		return nil, err
	}
	var instructionsRaw json.RawMessage
	if len(instructionsParts) > 0 {
		b, _ := json.Marshal(strings.Join(instructionsParts, "\n\n"))
		instructionsRaw = b
	}
	var toolsRaw json.RawMessage
	if req.Tools != nil {
		tools := make([]map[string]any, 0, len(req.Tools))
		for _, tool := range req.Tools {
			if tool.Type == "function" || tool.Type == "" {
				tools = append(tools, map[string]any{
					"type":        "function",
					"name":        tool.Function.Name,
					"description": tool.Function.Description,
					"parameters":  tool.Function.Parameters,
				})
				continue
			}
			var m map[string]any
			if b, err := json.Marshal(tool); err == nil {
				_ = json.Unmarshal(b, &m)
			}
			if len(m) == 0 {
				m = map[string]any{"type": tool.Type}
			}
			tools = append(tools, m)
		}
		toolsRaw, _ = json.Marshal(tools)
	}
	var toolChoiceRaw json.RawMessage
	if req.ToolChoice != nil {
		switch v := req.ToolChoice.(type) {
		case string:
			toolChoiceRaw, _ = json.Marshal(v)
		default:
			var m map[string]any
			if b, err := json.Marshal(v); err == nil {
				_ = json.Unmarshal(b, &m)
			}
			if m == nil {
				toolChoiceRaw, _ = json.Marshal(v)
			} else if t, _ := m["type"].(string); t == "function" {
				if name, ok := m["name"].(string); ok && name != "" {
					toolChoiceRaw, _ = json.Marshal(map[string]any{"type": "function", "name": name})
				} else if fn, ok := m["function"].(map[string]any); ok {
					if name, ok := fn["name"].(string); ok && name != "" {
						toolChoiceRaw, _ = json.Marshal(map[string]any{"type": "function", "name": name})
					} else {
						toolChoiceRaw, _ = json.Marshal(v)
					}
				} else {
					toolChoiceRaw, _ = json.Marshal(v)
				}
			} else {
				toolChoiceRaw, _ = json.Marshal(v)
			}
		}
	}
	var parallelToolCallsRaw json.RawMessage
	if req.ParallelTooCalls != nil {
		parallelToolCallsRaw, _ = json.Marshal(*req.ParallelTooCalls)
	}
	textRaw := convertChatResponseFormatToResponsesText(req.ResponseFormat)

	var maxOutputTokens uint
	if req.MaxTokens != nil {
		maxOutputTokens = *req.MaxTokens
	}
	if req.MaxCompletionTokens != nil && *req.MaxCompletionTokens > maxOutputTokens {
		maxOutputTokens = *req.MaxCompletionTokens
	}
	out := &openAIResponsesRequest{
		Model:             req.Model,
		Input:             inputRaw,
		Instructions:      instructionsRaw,
		Stream:            req.Stream,
		Temperature:       req.Temperature,
		Text:              textRaw,
		ToolChoice:        toolChoiceRaw,
		Tools:             toolsRaw,
		TopP:              req.TopP,
		User:              req.User,
		ParallelToolCalls: parallelToolCallsRaw,
		Store:             req.Store,
		Metadata:          req.Metadata,
	}
	if req.MaxTokens != nil || req.MaxCompletionTokens != nil {
		out.MaxOutputTokens = testUintPtr(maxOutputTokens)
	}
	if req.ReasoningEffort != "" {
		out.Reasoning = &reasoningInfo{Effort: req.ReasoningEffort, Summary: "detailed"}
	}
	_ = info
	return out, nil
}

func convertChatResponseFormatToResponsesText(reqFormat *testResponseFmt) json.RawMessage {
	if reqFormat == nil || strings.TrimSpace(reqFormat.Type) == "" {
		return nil
	}
	format := map[string]any{"type": reqFormat.Type}
	if reqFormat.Type == "json_schema" && len(reqFormat.JsonSchema) > 0 {
		var chatSchema map[string]any
		if err := json.Unmarshal(reqFormat.JsonSchema, &chatSchema); err == nil {
			for key, value := range chatSchema {
				if key == "type" {
					continue
				}
				format[key] = value
			}
			if nested, ok := format["json_schema"].(map[string]any); ok {
				for key, value := range nested {
					if _, exists := format[key]; !exists {
						format[key] = value
					}
				}
				delete(format, "json_schema")
			}
		} else {
			format["json_schema"] = reqFormat.JsonSchema
		}
	}
	raw, _ := json.Marshal(map[string]any{"format": format})
	return raw
}

// ---- OpenAI Responses -> OpenAI Chat Completions ----

func responsesJSONPresent(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	return trimmed != "" && trimmed != "null"
}

func responsesJSONType(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return "unknown"
	}
	switch trimmed[0] {
	case '{':
		return "object"
	case '[':
		return "array"
	case '"':
		return "string"
	case 't', 'f':
		return "boolean"
	case 'n':
		return "null"
	}
	return "number"
}

func responsesJSONString(raw json.RawMessage) (string, error) {
	if responsesJSONType(raw) != "string" {
		return string(raw), nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", err
	}
	return value, nil
}

// responsesToChatCompletions 对齐主站 ResponsesRequestToChatCompletionsRequest。
func responsesToChatCompletions(req *openAIResponsesRequest) (*generalOpenAIRequest, error) {
	if req == nil {
		return nil, errors.New("request is nil")
	}
	if req.Model == "" {
		return nil, errors.New("model is required")
	}
	unsupported := make([]string, 0, 4)
	if responsesJSONPresent(req.Conversation) {
		unsupported = append(unsupported, "conversation")
	}
	if strings.TrimSpace(req.PreviousResponseID) != "" {
		unsupported = append(unsupported, "previous_response_id")
	}
	if responsesJSONPresent(req.Prompt) {
		unsupported = append(unsupported, "prompt")
	}
	if responsesJSONPresent(req.ContextManagement) {
		unsupported = append(unsupported, "context_management")
	}
	if len(unsupported) > 0 {
		return nil, fmt.Errorf("responses to chat conversion does not support stateful fields: %s", strings.Join(unsupported, ", "))
	}

	messages := make([]testMessage, 0)
	if responsesJSONPresent(req.Instructions) {
		instructions, err := responsesJSONString(req.Instructions)
		if err != nil {
			return nil, fmt.Errorf("invalid instructions: %w", err)
		}
		if strings.TrimSpace(instructions) != "" {
			messages = append(messages, testMessage{Role: "system", Content: instructions})
		}
	}
	if responsesJSONPresent(req.Input) {
		switch responsesJSONType(req.Input) {
		case "string":
			s, err := responsesJSONString(req.Input)
			if err != nil {
				return nil, fmt.Errorf("invalid input string: %w", err)
			}
			messages = append(messages, testMessage{Role: "user", Content: s})
		case "array":
			var items []map[string]any
			if err := json.Unmarshal(req.Input, &items); err != nil {
				return nil, fmt.Errorf("invalid input array: %w", err)
			}
			for _, item := range items {
				next, err := responsesInputItemToChatMessages(item, messages)
				if err != nil {
					return nil, err
				}
				messages = next
			}
		default:
			return nil, fmt.Errorf("unsupported responses input type %q", responsesJSONType(req.Input))
		}
	}

	var tools []testTool
	if responsesJSONPresent(req.Tools) {
		var rawTools []map[string]any
		if err := json.Unmarshal(req.Tools, &rawTools); err != nil {
			return nil, fmt.Errorf("invalid tools: %w", err)
		}
		for _, tool := range rawTools {
			toolType := strings.TrimSpace(interface2String(tool["type"]))
			if toolType == "function" {
				tools = append(tools, testTool{
					Type: "function",
					Function: testToolFunc{
						Name:        strings.TrimSpace(interface2String(tool["name"])),
						Description: interface2String(tool["description"]),
						Parameters:  tool["parameters"],
					},
				})
			}
		}
	}
	if tools == nil && responsesJSONPresent(req.Tools) {
		tools = []testTool{}
	}
	var toolChoice any
	if responsesJSONPresent(req.ToolChoice) {
		if responsesJSONType(req.ToolChoice) == "string" {
			var choice string
			if err := json.Unmarshal(req.ToolChoice, &choice); err != nil {
				return nil, fmt.Errorf("invalid tool_choice: %w", err)
			}
			toolChoice = choice
		} else {
			var choice map[string]any
			if err := json.Unmarshal(req.ToolChoice, &choice); err != nil {
				return nil, fmt.Errorf("invalid tool_choice: %w", err)
			}
			if interface2String(choice["type"]) == "function" {
				if name := strings.TrimSpace(interface2String(choice["name"])); name != "" {
					toolChoice = map[string]any{"type": "function", "function": map[string]any{"name": name}}
				} else {
					toolChoice = choice
				}
			} else {
				toolChoice = choice
			}
		}
	}
	var responseFormat *testResponseFmt
	if responsesJSONPresent(req.Text) {
		var textConfig map[string]any
		if err := json.Unmarshal(req.Text, &textConfig); err != nil {
			return nil, fmt.Errorf("invalid text config: %w", err)
		}
		if format, ok := textConfig["format"].(map[string]any); ok {
			formatType := strings.TrimSpace(interface2String(format["type"]))
			if formatType != "" {
				responseFormat = &testResponseFmt{Type: formatType}
				if formatType == "json_schema" {
					raw, err := json.Marshal(format)
					if err != nil {
						return nil, err
					}
					responseFormat.JsonSchema = raw
				}
			}
		}
	}

	out := &generalOpenAIRequest{
		Model:                req.Model,
		Messages:             messages,
		Stream:               req.Stream,
		StreamOptions:        req.StreamOptions,
		MaxCompletionTokens:  req.MaxOutputTokens,
		Temperature:          req.Temperature,
		TopP:                 req.TopP,
		TopLogProbs:          req.TopLogProbs,
		ResponseFormat:       responseFormat,
		Tools:                tools,
		ToolChoice:           toolChoice,
		User:                 req.User,
		Store:                req.Store,
		Metadata:             req.Metadata,
		SafetyIdentifier:     req.SafetyIdentifier,
		PromptCacheRetention: req.PromptCacheRetention,
		EnableThinking:       req.EnableThinking,
	}
	if req.Reasoning != nil {
		out.ReasoningEffort = req.Reasoning.Effort
	}
	if req.ServiceTier != "" {
		out.ServiceTier, _ = json.Marshal(req.ServiceTier)
	}
	if len(req.ParallelToolCalls) > 0 && responsesJSONType(req.ParallelToolCalls) == "boolean" {
		var parallel bool
		if json.Unmarshal(req.ParallelToolCalls, &parallel) == nil {
			out.ParallelTooCalls = &parallel
		}
	}
	if len(req.PromptCacheKey) > 0 && responsesJSONType(req.PromptCacheKey) == "string" {
		var cacheKey string
		if json.Unmarshal(req.PromptCacheKey, &cacheKey) == nil {
			out.PromptCacheKey = cacheKey
		}
	}
	return out, nil
}

func responsesInputItemToChatMessages(item map[string]any, messages []testMessage) ([]testMessage, error) {
	itemType := strings.TrimSpace(interface2String(item["type"]))
	switch itemType {
	case "function_call":
		name := strings.TrimSpace(interface2String(item["name"]))
		if name == "" {
			return nil, errors.New("function_call item is missing name")
		}
		callID := strings.TrimSpace(interface2String(item["call_id"]))
		if callID == "" {
			callID = strings.TrimSpace(interface2String(item["id"]))
		}
		call := testToolCall{ID: callID, Type: "function"}
		call.Function.Name = name
		call.Function.Arguments = responsesArgumentsString(item["arguments"])
		return appendToolCallToLastAssistant(messages, call), nil
	case "function_call_output":
		callID := strings.TrimSpace(interface2String(item["call_id"]))
		return append(messages, testMessage{Role: "tool", ToolCallId: callID, Content: responseToolOutputToChatContent(item["output"])}), nil
	}
	role := strings.TrimSpace(interface2String(item["role"]))
	if role == "" {
		role = "user"
	}
	content, err := responsesInputContentToChatContent(item["content"])
	if err != nil {
		return nil, err
	}
	return append(messages, testMessage{Role: role, Content: content}), nil
}

func appendToolCallToLastAssistant(messages []testMessage, toolCall testToolCall) []testMessage {
	if len(messages) == 0 || messages[len(messages)-1].Role != "assistant" {
		messages = append(messages, testMessage{Role: "assistant"})
	}
	idx := len(messages) - 1
	calls := testMessageParseToolCalls(messages[idx])
	calls = append(calls, toolCall)
	raw, _ := json.Marshal(calls)
	messages[idx].ToolCalls = raw
	return messages
}

func responsesInputContentToChatContent(content any) (any, error) {
	if content == nil {
		return "", nil
	}
	switch v := content.(type) {
	case string:
		return v, nil
	case []any:
		return responsesContentPartsToChatContent(v)
	case []map[string]any:
		parts := make([]any, 0, len(v))
		for _, part := range v {
			parts = append(parts, part)
		}
		return responsesContentPartsToChatContent(parts)
	default:
		return content, nil
	}
}

func responsesContentPartsToChatContent(parts []any) (any, error) {
	chatParts := make([]any, 0, len(parts))
	var textOnly strings.Builder
	onlyText := true
	for _, rawPart := range parts {
		part, ok := rawPart.(map[string]any)
		if !ok {
			onlyText = false
			chatParts = append(chatParts, rawPart)
			continue
		}
		switch strings.TrimSpace(interface2String(part["type"])) {
		case "input_text", "output_text", "text":
			textOnly.WriteString(interface2String(part["text"]))
			chatParts = append(chatParts, map[string]any{"type": "text", "text": interface2String(part["text"])})
		case "input_image":
			onlyText = false
			chatParts = append(chatParts, map[string]any{"type": "image_url", "image_url": responsesImagePartToChatImageURL(part)})
		case "input_file":
			onlyText = false
			chatParts = append(chatParts, map[string]any{"type": "file", "file": responsesFilePartToChatFile(part)})
		case "input_audio":
			onlyText = false
			chatParts = append(chatParts, map[string]any{"type": "input_audio", "input_audio": responsesPartPayload(part, "input_audio")})
		case "input_video":
			onlyText = false
			chatParts = append(chatParts, map[string]any{"type": "video_url", "video_url": responsesVideoPartToChatVideoURL(part)})
		default:
			onlyText = false
			chatParts = append(chatParts, part)
		}
	}
	if onlyText {
		return textOnly.String(), nil
	}
	return chatParts, nil
}

func responsesImagePartToChatImageURL(part map[string]any) any {
	if v, ok := part["image_url"]; ok {
		return v
	}
	out := map[string]any{}
	for _, key := range []string{"url", "file_id", "detail"} {
		if v, ok := part[key]; ok {
			out[key] = v
		}
	}
	if len(out) == 0 {
		return part
	}
	return out
}

func responsesFilePartToChatFile(part map[string]any) any {
	if v, ok := part["file"]; ok {
		return v
	}
	out := map[string]any{}
	for _, key := range []string{"file_id", "file_data", "filename", "file_url"} {
		if v, ok := part[key]; ok {
			out[key] = v
		}
	}
	if len(out) == 0 {
		return part
	}
	return out
}

func responsesVideoPartToChatVideoURL(part map[string]any) any {
	if v, ok := part["video_url"]; ok {
		if m, ok := v.(map[string]any); ok {
			if u := interface2String(m["url"]); u != "" {
				return u
			}
		}
		return v
	}
	if u := interface2String(part["url"]); u != "" {
		return u
	}
	return responsesPartPayload(part, "video_url")
}

func responsesPartPayload(part map[string]any, key string) any {
	if v, ok := part[key]; ok {
		return v
	}
	out := make(map[string]any, len(part))
	for k, v := range part {
		if k == "type" {
			continue
		}
		out[k] = v
	}
	return out
}

func responsesArgumentsString(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return val
	default:
		if raw, err := json.Marshal(v); err == nil {
			return string(raw)
		}
		return interface2String(v)
	}
}

func responseToolOutputToChatContent(v any) any {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return val
	default:
		if raw, err := json.Marshal(v); err == nil {
			return string(raw)
		}
		return fmt.Sprintf("%v", v)
	}
}

func interface2String(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return val
	case json.Number:
		return val.String()
	case float64:
		if val == float64(int64(val)) {
			return fmt.Sprintf("%d", int64(val))
		}
		return fmt.Sprintf("%v", val)
	case bool:
		if val {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprintf("%v", val)
	}
}
