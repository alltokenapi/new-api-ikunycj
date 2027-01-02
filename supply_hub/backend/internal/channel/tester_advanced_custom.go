package channel

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// 本文件对齐主站 relay/channel/advancedcustom/adaptor.go 的测试相关逻辑。

const (
	advCustomConverterNone                  = "none"
	advCustomConverterClaudeToOpenAIChat    = "anthropic_messages_to_openai_chat_completions"
	advCustomConverterOpenAIChatToClaude    = "openai_chat_completions_to_anthropic_messages"
	advCustomConverterOpenAIChatToResponses = "openai_chat_completions_to_openai_responses"
	advCustomConverterResponsesToOpenAIChat = "openai_responses_to_openai_chat_completions"
	advCustomConverterResponsesToGemini     = "openai_responses_to_gemini_generate_content"
	advCustomConverterGeminiToOpenAIChat    = "gemini_generate_content_to_openai_chat_completions"
	advCustomConverterOpenAIChatToGemini    = "openai_chat_completions_to_gemini_generate_content"
)

func (a *testAdaptor) resolveAdvancedCustom() error {
	if a.acResolved {
		return nil
	}
	info := a.info
	if info == nil {
		return errors.New("missing relay info")
	}
	raw, ok := info.Settings["advanced_custom"]
	if !ok || raw == nil {
		return errors.New("advanced_custom is required")
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return errors.New("advanced_custom 必须是 JSON 对象")
	}
	cfg, err := ParseAdvancedCustomConfigJSON(b)
	if err != nil {
		return err
	}
	if err := ValidateAdvancedCustomConfig(cfg); err != nil {
		return err
	}
	incomingPath := strings.Split(info.RequestURLPath, "?")[0]
	route, matched := cfg.MatchPathForModel(incomingPath, info.OriginModel)
	if !matched {
		return fmt.Errorf("advanced custom channel does not support request path %s for model %s", incomingPath, info.OriginModel)
	}
	route.Converter = strings.TrimSpace(route.Converter)
	if route.Converter == "" {
		route.Converter = advCustomConverterNone
	}
	a.acRoute = route
	a.acConverter = route.Converter
	a.acResolved = true
	return nil
}

func (a *testAdaptor) advancedCustomURL() (string, error) {
	if err := a.resolveAdvancedCustom(); err != nil {
		return "", err
	}
	info := a.info
	upstreamPath := strings.TrimSpace(a.acRoute.UpstreamPath)
	upstreamPath = strings.ReplaceAll(upstreamPath, advancedCustomModelPlaceholder(), info.UpstreamModel)
	parsedURL, err := resolveAdvancedUpstreamURL(upstreamPath, info)
	if err != nil {
		return "", err
	}
	if shouldUseGeminiStreamURL(a.acConverter, info) {
		useGeminiStreamGenerateContentURL(parsedURL)
	}
	if info.RelayMode == relayModeRealtime {
		switch parsedURL.Scheme {
		case "https":
			parsedURL.Scheme = "wss"
		case "http":
			parsedURL.Scheme = "ws"
		}
	}
	if a.acRoute.Auth != nil && strings.TrimSpace(a.acRoute.Auth.Type) == "query" {
		query := parsedURL.Query()
		query.Set(strings.TrimSpace(a.acRoute.Auth.Name), applyAdvancedAuthTemplate(a.acRoute.Auth.Value, info.Key))
		parsedURL.RawQuery = query.Encode()
	}
	return parsedURL.String(), nil
}

func resolveAdvancedUpstreamURL(upstreamPath string, info *testRelayInfo) (*url.URL, error) {
	if strings.HasPrefix(upstreamPath, "/") {
		if strings.HasPrefix(upstreamPath, "//") {
			return nil, errors.New("advanced custom upstream path must be a full URL or a path starting with /")
		}
		if info == nil || strings.TrimSpace(info.BaseURL) == "" {
			return nil, errors.New("channel base URL is required when advanced custom upstream path is relative")
		}
		return joinAdvancedBaseURLAndPath(info.BaseURL, upstreamPath)
	}
	parsedURL, err := url.Parse(upstreamPath)
	if err != nil {
		return nil, err
	}
	if parsedURL.Scheme == "" || parsedURL.Host == "" {
		return nil, errors.New("advanced custom upstream path must be a full URL or a path starting with /")
	}
	if !strings.EqualFold(parsedURL.Scheme, "http") && !strings.EqualFold(parsedURL.Scheme, "https") {
		return nil, errors.New("advanced custom upstream path must use http or https")
	}
	return parsedURL, nil
}

func joinAdvancedBaseURLAndPath(baseURL, upstreamPath string) (*url.URL, error) {
	parsedBaseURL, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return nil, err
	}
	if parsedBaseURL.Scheme == "" || parsedBaseURL.Host == "" {
		return nil, errors.New("channel base URL must be a full URL when advanced custom upstream path is relative")
	}
	if !strings.EqualFold(parsedBaseURL.Scheme, "http") && !strings.EqualFold(parsedBaseURL.Scheme, "https") {
		return nil, errors.New("channel base URL must use http or https when advanced custom upstream path is relative")
	}
	parsedPath, err := url.Parse(upstreamPath)
	if err != nil {
		return nil, err
	}
	parsedBaseURL.Path = strings.TrimRight(parsedBaseURL.Path, "/") + "/" + strings.TrimLeft(parsedPath.Path, "/")
	parsedBaseURL.RawPath = ""
	parsedBaseURL.RawQuery = parsedPath.RawQuery
	parsedBaseURL.Fragment = parsedPath.Fragment
	return parsedBaseURL, nil
}

func shouldUseGeminiStreamURL(converter string, info *testRelayInfo) bool {
	return info != nil && info.IsStream &&
		(converter == advCustomConverterOpenAIChatToGemini || converter == advCustomConverterResponsesToGemini)
}

func useGeminiStreamGenerateContentURL(parsedURL *url.URL) {
	if strings.Contains(parsedURL.Path, ":generateContent") {
		parsedURL.Path = strings.Replace(parsedURL.Path, ":generateContent", ":streamGenerateContent", 1)
	}
	if strings.Contains(parsedURL.Path, ":streamGenerateContent") {
		query := parsedURL.Query()
		query.Set("alt", "sse")
		parsedURL.RawQuery = query.Encode()
	}
}

func applyAdvancedAuthTemplate(template, apiKey string) string {
	return strings.ReplaceAll(template, "{api_key}", apiKey)
}

func advancedCustomSensitiveQueryKeys(route AdvancedCustomRoute) []string {
	if route.Auth != nil && strings.TrimSpace(route.Auth.Type) == "query" {
		if name := strings.TrimSpace(route.Auth.Name); name != "" {
			return []string{name}
		}
	}
	return nil
}

func (a *testAdaptor) advancedCustomShouldApplyClaudeHeaders() bool {
	return a.acConverter == advCustomConverterOpenAIChatToClaude ||
		(a.acConverter == advCustomConverterNone && a.info.RelayFormat == relayFormatClaude)
}
