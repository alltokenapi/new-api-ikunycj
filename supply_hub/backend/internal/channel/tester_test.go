package channel

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type capturedRequest struct {
	Path   string
	Header http.Header
	Body   []byte
	JSON   map[string]any
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newCaptureServer(t *testing.T, response string, status int) (*httptest.Server, *capturedRequest) {
	t.Helper()
	var mu sync.Mutex
	cap := &capturedRequest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		cap.Path = r.URL.RequestURI()
		cap.Header = r.Header.Clone()
		cap.Body = raw
		cap.JSON = nil
		_ = json.Unmarshal(raw, &cap.JSON)
		mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
		}
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(srv.Close)
	return srv, cap
}

func authFromHeader(h http.Header) string {
	for _, k := range []string{"Authorization", "x-api-key", "x-goog-api-key", "api-key"} {
		if v := h.Get(k); v != "" {
			return v
		}
	}
	return ""
}

func TestTestChannelDispatch(t *testing.T) {
	cases := []struct {
		name     string
		in       TestInput
		resp     string
		wantPath string
		wantAuth string
		wantHdr  map[string]string
		check    func(t *testing.T, body map[string]any)
	}{
		{
			name:     "openai chat default",
			in:       TestInput{ChannelType: TypeOpenAI, BaseURL: "BASE", Key: "sk-1", Models: "gpt-4o-mini,other", OpenAIOrganization: "org-1"},
			wantPath: "/v1/chat/completions", wantAuth: "Bearer sk-1",
			wantHdr: map[string]string{"OpenAI-Organization": "org-1", "Content-Type": "application/json"},
			check: func(t *testing.T, body map[string]any) {
				if body["model"] != "gpt-4o-mini" || body["max_tokens"] != float64(16) {
					t.Fatalf("unexpected chat body: %v", body)
				}
				if body["stream"] != false {
					t.Fatalf("stream should be false: %v", body)
				}
				if body["messages"] == nil {
					t.Fatalf("messages missing: %v", body)
				}
			},
		},
		{
			// 回归：用户渠道 type=14 Anthropic，旧实现发 /v1/chat/completions + x-api-key 被上游 401。
			name:     "anthropic messages endpoint",
			in:       TestInput{ChannelType: TypeAnthropic, BaseURL: "BASE", Key: "sk-ant", Models: "claude-opus-5-5"},
			wantPath: "/v1/messages", wantAuth: "sk-ant",
			wantHdr: map[string]string{"anthropic-version": "2023-06-01", "Content-Type": "application/json"},
			check: func(t *testing.T, body map[string]any) {
				if body["model"] != "claude-opus-5-5" {
					t.Fatalf("model=%v", body["model"])
				}
				if body["max_tokens"] != float64(16) {
					t.Fatalf("max_tokens=%v", body["max_tokens"])
				}
				if _, ok := body["system"]; ok {
					t.Fatalf("system should be omitted: %v", body)
				}
				if _, ok := body["stream"]; ok {
					t.Fatalf("stream should be omitted for non-stream test: %v", body)
				}
				tools, ok := body["tools"].([]any)
				if !ok || len(tools) != 0 {
					t.Fatalf("tools should be empty array: %v", body["tools"])
				}
				msgs, _ := body["messages"].([]any)
				if len(msgs) != 1 {
					t.Fatalf("messages=%v", body["messages"])
				}
				m0, _ := msgs[0].(map[string]any)
				if m0["role"] != "user" || m0["content"] != "hi" {
					t.Fatalf("message=%v", m0)
				}
			},
		},
		{
			name:     "anthropic beta query",
			in:       TestInput{ChannelType: TypeAnthropic, BaseURL: "BASE", Key: "sk-ant", Models: "claude-x", Settings: `{"claude_beta_query":true}`},
			wantPath: "/v1/messages?beta=true", wantAuth: "sk-ant",
			check: func(t *testing.T, body map[string]any) {},
		},
		{
			name:     "gemini generateContent",
			in:       TestInput{ChannelType: TypeGemini, BaseURL: "BASE", Key: "g-key", Models: "gemini-2.0-flash"},
			wantPath: "/v1beta/models/gemini-2.0-flash:generateContent", wantAuth: "g-key",
			check: func(t *testing.T, body map[string]any) {
				contents, _ := body["contents"].([]any)
				if len(contents) != 1 {
					t.Fatalf("contents=%v", body["contents"])
				}
				c0, _ := contents[0].(map[string]any)
				if c0["role"] != "user" {
					t.Fatalf("role=%v", c0["role"])
				}
				parts, _ := c0["parts"].([]any)
				p0, _ := parts[0].(map[string]any)
				if p0["text"] != "hi" {
					t.Fatalf("parts=%v", parts)
				}
				gc, _ := body["generationConfig"].(map[string]any)
				if gc["maxOutputTokens"] != float64(3000) {
					t.Fatalf("generationConfig=%v", gc)
				}
				safety, _ := body["safetySettings"].([]any)
				if len(safety) != 4 {
					t.Fatalf("safetySettings=%v", body["safetySettings"])
				}
				for _, s := range safety {
					sm, _ := s.(map[string]any)
					if sm["threshold"] != "OFF" {
						t.Fatalf("threshold=%v", sm["threshold"])
					}
				}
			},
		},
		{
			name:     "gemini embedding batch",
			in:       TestInput{ChannelType: TypeGemini, BaseURL: "BASE", Key: "g-key", Models: "text-embedding-004", EndpointType: "embeddings"},
			wantPath: "/v1beta/models/text-embedding-004:batchEmbedContents", wantAuth: "g-key",
			check: func(t *testing.T, body map[string]any) {
				reqs, _ := body["requests"].([]any)
				if len(reqs) != 1 {
					t.Fatalf("requests=%v", body["requests"])
				}
				r0, _ := reqs[0].(map[string]any)
				if r0["model"] != "models/text-embedding-004" {
					t.Fatalf("model=%v", r0["model"])
				}
			},
		},
		{
			name:     "gemini imagen image",
			in:       TestInput{ChannelType: TypeGemini, BaseURL: "BASE", Key: "g-key", Models: "imagen-3.0-generate-002", EndpointType: "image-generation"},
			wantPath: "/v1beta/models/imagen-3.0-generate-002:predict", wantAuth: "g-key",
			check: func(t *testing.T, body map[string]any) {
				inst, _ := body["instances"].([]any)
				if len(inst) != 1 {
					t.Fatalf("instances=%v", body["instances"])
				}
				params, _ := body["parameters"].(map[string]any)
				if params["aspectRatio"] != "1:1" || params["sampleCount"] != float64(1) {
					t.Fatalf("parameters=%v", params)
				}
			},
		},
		{
			name:     "gemini imagen rejects non-imagen model",
			in:       TestInput{ChannelType: TypeGemini, BaseURL: "BASE", Key: "g-key", Models: "gemini-2.0-flash", EndpointType: "image-generation"},
			wantPath: "FAIL",
			check: func(t *testing.T, body map[string]any) {
				_ = body
			},
		},
		{
			name:     "embedding by model name",
			in:       TestInput{ChannelType: TypeOpenAI, BaseURL: "BASE", Key: "k", Models: "text-embedding-3-small"},
			wantPath: "/v1/embeddings", wantAuth: "Bearer k",
			check: func(t *testing.T, body map[string]any) {
				if _, ok := body["input"]; !ok {
					t.Fatalf("embedding body missing input: %v", body)
				}
			},
		},
		{
			name:     "rerank by endpoint_type underscores normalized",
			in:       TestInput{ChannelType: TypeOpenAI, BaseURL: "BASE", Key: "k", Models: "bge-reranker", EndpointType: "jina_rerank"},
			wantPath: "/v1/rerank", wantAuth: "Bearer k",
			check: func(t *testing.T, body map[string]any) {
				if _, ok := body["query"]; !ok {
					t.Fatalf("rerank body: %v", body)
				}
				if body["top_n"] != float64(2) {
					t.Fatalf("top_n=%v", body["top_n"])
				}
			},
		},
		{
			name:     "codex model goes responses",
			in:       TestInput{ChannelType: TypeOpenAI, BaseURL: "BASE", Key: "k", Models: "gpt-5-codex"},
			wantPath: "/v1/responses", wantAuth: "Bearer k",
			check: func(t *testing.T, body map[string]any) {
				if body["model"] != "gpt-5-codex" {
					t.Fatalf("model=%v", body["model"])
				}
				if body["stream"] != false {
					t.Fatalf("stream=%v", body["stream"])
				}
				input, _ := body["input"].([]any)
				if len(input) != 1 {
					t.Fatalf("input=%v", body["input"])
				}
			},
		},
		{
			name:     "volcengine seedream image",
			in:       TestInput{ChannelType: TypeVolcEngine, BaseURL: "BASE", Key: "k", Models: "doubao-seedream-3-0"},
			wantPath: "/api/v3/images/generations", wantAuth: "Bearer k",
			check: func(t *testing.T, body map[string]any) {
				if body["model"] != "doubao-seedream-3-0" || body["prompt"] != "a cute cat" {
					t.Fatalf("image body: %v", body)
				}
				if body["size"] != "1024x1024" || body["n"] != float64(1) {
					t.Fatalf("image body: %v", body)
				}
			},
		},
		{
			name:     "azure api-key header",
			in:       TestInput{ChannelType: TypeAzure, BaseURL: "BASE", Key: "az-key", Models: "gpt-4o"},
			wantPath: "/openai/deployments/gpt-4o/chat/completions?api-version=2025-04-01-preview", wantAuth: "az-key",
			check: func(t *testing.T, body map[string]any) {},
		},
		{
			name:     "azure api version from other",
			in:       TestInput{ChannelType: TypeAzure, BaseURL: "BASE", Key: "az-key", Models: "gpt-4o", Other: "2024-06-01"},
			wantPath: "/openai/deployments/gpt-4o/chat/completions?api-version=2024-06-01", wantAuth: "az-key",
			check: func(t *testing.T, body map[string]any) {},
		},
		{
			name:     "azure responses endpoint",
			in:       TestInput{ChannelType: TypeAzure, BaseURL: "BASE", Key: "az-key", Models: "gpt-5-codex", EndpointType: "openai-response"},
			wantPath: "/openai/v1/responses?api-version=preview", wantAuth: "az-key",
			check: func(t *testing.T, body map[string]any) {
				if body["model"] != "gpt-5-codex" {
					t.Fatalf("model=%v", body["model"])
				}
			},
		},
		{
			name:     "openrouter headers",
			in:       TestInput{ChannelType: TypeOpenRouter, BaseURL: "BASE", Key: "or-key", Models: "openai/gpt-4o"},
			wantPath: "/v1/chat/completions", wantAuth: "Bearer or-key",
			wantHdr: map[string]string{"HTTP-Referer": "https://www.newapi.ai", "X-OpenRouter-Title": "New API"},
			check: func(t *testing.T, body map[string]any) {
				usage, _ := body["usage"].(map[string]any)
				if usage["include"] != true {
					t.Fatalf("usage=%v", body["usage"])
				}
			},
		},
		{
			name:     "fallback model gpt-4o-mini",
			in:       TestInput{ChannelType: TypeOpenAI, BaseURL: "BASE", Key: "k"},
			wantPath: "/v1/chat/completions", wantAuth: "Bearer k",
			check: func(t *testing.T, body map[string]any) {
				if body["model"] != "gpt-4o-mini" {
					t.Fatalf("fallback model=%v", body["model"])
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := tc.resp
			if resp == "" {
				resp = `{"id":"ok","choices":[]}`
			}
			srv, cap := newCaptureServer(t, resp, http.StatusOK)
			in := tc.in
			in.BaseURL = srv.URL
			res := TestChannel(context.Background(), in, 3*time.Second)
			if tc.wantPath == "FAIL" {
				if res.Ok {
					t.Fatalf("expected failure, got %+v", res)
				}
				return
			}
			if !res.Ok {
				t.Fatalf("expected ok, got %+v", res)
			}
			if cap.Path != tc.wantPath {
				t.Fatalf("path=%s want %s", cap.Path, tc.wantPath)
			}
			if got := authFromHeader(cap.Header); got != tc.wantAuth {
				t.Fatalf("auth=%q want %q", got, tc.wantAuth)
			}
			for k, v := range tc.wantHdr {
				if cap.Header.Get(k) != v {
					t.Fatalf("header %s=%q want %q", k, cap.Header.Get(k), v)
				}
			}
			if tc.check != nil {
				tc.check(t, cap.JSON)
			}
		})
	}
}

func TestCustomBaseURLAndAdvancedCustom(t *testing.T) {
	srv, cap := newCaptureServer(t, `{"id":"ok","choices":[]}`, http.StatusOK)
	// Custom 类型：base_url 中的 {model} 占位
	res := TestChannel(context.Background(), TestInput{ChannelType: TypeCustom, BaseURL: srv.URL + "/custom/{model}/v1", Key: "k", Models: "my-model"}, 3*time.Second)
	if !res.Ok || cap.Path != "/custom/my-model/v1" {
		t.Fatalf("custom base url: %+v path=%s", res, cap.Path)
	}

	// 相对 upstream_path：与 base 拼接
	in := TestInput{ChannelType: TypeAdvancedCustom, BaseURL: srv.URL, Key: "ac-key", Models: "m1",
		Settings: `{"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"/v1/chat/completions","converter":"none","models":[]}]}}`}
	res = TestChannel(context.Background(), in, 3*time.Second)
	if !res.Ok || cap.Path != "/v1/chat/completions" || cap.Header.Get("Authorization") != "Bearer ac-key" {
		t.Fatalf("ac none: %+v path=%s auth=%q", res, cap.Path, cap.Header.Get("Authorization"))
	}
	for _, sub := range []string{`"model":"m1"`, `"messages":[{"role":"user","content":"hi"}]`, `"stream":false`, `"max_tokens":16`} {
		if !strings.Contains(string(cap.Body), sub) {
			t.Fatalf("ac none body %s missing %q", cap.Body, sub)
		}
	}

	// 完整 URL upstream_path + query 鉴权 → RequestPath 脱敏，不落明文 key
	in = TestInput{ChannelType: TypeAdvancedCustom, BaseURL: "http://unused", Key: "ac-secret-key", Models: "m1",
		Settings: `{"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"` + srv.URL + `/v1/chat/completions","converter":"none","models":[],"auth":{"type":"query","name":"api_key","value":"{api_key}"}}]}}`}
	res = TestChannel(context.Background(), in, 3*time.Second)
	if !res.Ok {
		t.Fatalf("ac query auth: %+v", res)
	}
	if cap.Path != "/v1/chat/completions?api_key=ac-secret-key" {
		t.Fatalf("ac query auth upstream path=%s", cap.Path)
	}
	if strings.Contains(res.RequestPath, "ac-secret-key") || !strings.Contains(res.RequestPath, "api_key=***") {
		t.Fatalf("request path not masked: %s", res.RequestPath)
	}
	if cap.Header.Get("Authorization") != "" {
		t.Fatalf("query auth should not set Authorization: %q", cap.Header.Get("Authorization"))
	}

	// converter: openai_chat_completions_to_anthropic_messages
	in = TestInput{ChannelType: TypeAdvancedCustom, BaseURL: srv.URL, Key: "k", Models: "m1",
		Settings: `{"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"/v1/messages","converter":"openai_chat_completions_to_anthropic_messages","models":[],"auth":{"type":"header","name":"x-api-key","value":"{api_key}"}}]}}`}
	res = TestChannel(context.Background(), in, 3*time.Second)
	if !res.Ok || cap.Path != "/v1/messages" {
		t.Fatalf("ac claude converter: %+v path=%s", res, cap.Path)
	}
	if cap.Header.Get("x-api-key") != "k" || cap.Header.Get("anthropic-version") != "2023-06-01" {
		t.Fatalf("ac claude headers: %v", cap.Header)
	}
	for _, sub := range []string{`"messages":[{"role":"user","content":"hi"}]`, `"tools":[]`} {
		if !strings.Contains(string(cap.Body), sub) {
			t.Fatalf("ac claude body %s missing %q", cap.Body, sub)
		}
	}

	// converter: openai_chat_completions_to_openai_responses
	in = TestInput{ChannelType: TypeAdvancedCustom, BaseURL: srv.URL, Key: "k", Models: "m1",
		Settings: `{"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"/v1/responses","converter":"openai_chat_completions_to_openai_responses","models":[]}]}}`}
	res = TestChannel(context.Background(), in, 3*time.Second)
	if !res.Ok || cap.Path != "/v1/responses" {
		t.Fatalf("ac responses converter: %+v path=%s", res, cap.Path)
	}
	for _, sub := range []string{`"model":"m1"`, `"stream":false`, `"input":[{"content":"hi","role":"user"}]`} {
		if !strings.Contains(string(cap.Body), sub) {
			t.Fatalf("ac responses body %s missing %q", cap.Body, sub)
		}
	}

	// 路由不匹配 → 明确失败
	in = TestInput{ChannelType: TypeAdvancedCustom, BaseURL: srv.URL, Key: "k", Models: "m1",
		Settings: `{"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/responses","upstream_path":"/v1/responses","converter":"none","models":[]}]}}`}
	res = TestChannel(context.Background(), in, 3*time.Second)
	if res.Ok || !strings.Contains(res.Error, "does not support request path") {
		t.Fatalf("expected route mismatch: %+v", res)
	}
}

func TestAdaptorRequests(t *testing.T) {
	cases := []struct {
		name     string
		in       TestInput
		resp     string
		wantPath string
		wantAuth string
		wantHdr  map[string]string
		bodySub  []string
		failSub  string
	}{
		{
			name:     "claude opus 4-6 effort suffix",
			in:       TestInput{ChannelType: TypeAnthropic, BaseURL: "BASE", Key: "k", Models: "claude-opus-4-6-high"},
			wantPath: "/v1/messages",
			wantAuth: "k",
			bodySub:  []string{`"model":"claude-opus-4-6"`, `"thinking":{"type":"adaptive"}`, `"output_config":{"effort":"high"}`, `"temperature":1`},
		},
		{
			name:     "claude thinking suffix",
			in:       TestInput{ChannelType: TypeAnthropic, BaseURL: "BASE", Key: "k", Models: "claude-3-7-sonnet-thinking"},
			wantPath: "/v1/messages",
			wantAuth: "k",
			bodySub:  []string{`"model":"claude-3-7-sonnet"`, `"max_tokens":8192`, `"thinking":{"type":"enabled","budget_tokens":6553}`},
		},
		{
			name:     "vertex claude api_key mode regional",
			in:       TestInput{ChannelType: TypeVertexAi, BaseURL: "BASE", Key: "vk-secret", Models: "claude-sonnet-4-5-20250929", Settings: `{"vertex_key_type":"api_key"}`, Other: "us-east5"},
			wantPath: "/v1/publishers/anthropic/models/claude-sonnet-4-5@20250929:rawPredict?key=vk-secret",
			bodySub:  []string{`"anthropic_version":"vertex-2023-10-16"`, `"messages":[{"role":"user","content":"hi"}]`, `"max_tokens":16`, `"tools":[]`},
		},
		{
			name:     "vertex gemini api_key mode",
			in:       TestInput{ChannelType: TypeVertexAi, BaseURL: "BASE", Key: "vk-secret", Models: "gemini-2.0-flash", Settings: `{"vertex_key_type":"api_key"}`},
			wantPath: "/v1/publishers/google/models/gemini-2.0-flash:generateContent?key=vk-secret",
			bodySub:  []string{`"contents":[{"role":"user","parts":[{"text":"hi"}]}]`},
		},
		{
			name:    "vertex json key unsupported",
			in:      TestInput{ChannelType: TypeVertexAi, BaseURL: "BASE", Key: `{"project_id":"p"}`, Models: "claude-sonnet-4-5-20250929"},
			failSub: "vertex json",
		},
		{
			name:     "codex channel responses flow",
			in:       TestInput{ChannelType: TypeCodex, Key: `{"access_token":"at-1","account_id":"acc-1"}`, Models: "gpt-5.1-codex"},
			wantPath: "/backend-api/codex/responses",
			resp:     "data: {\"type\":\"response.completed\"}\n\n",
			wantAuth: "Bearer at-1",
			wantHdr:  map[string]string{"chatgpt-account-id": "acc-1", "OpenAI-Beta": "responses=experimental", "originator": "codex_cli_rs", "Accept": "text/event-stream"},
			bodySub:  []string{`"instructions":""`, `"store":false`, `"stream":true`},
		},
		{
			name:     "ollama chat",
			in:       TestInput{ChannelType: TypeOllama, BaseURL: "BASE", Key: "k", Models: "llama3"},
			wantPath: "/api/chat",
			wantAuth: "Bearer k",
			bodySub:  []string{`"model":"llama3"`, `"messages":[{"role":"user","content":"hi"}]`, `"options":{"num_predict":16}`},
		},
		{
			name:     "ollama embedding",
			in:       TestInput{ChannelType: TypeOllama, BaseURL: "BASE", Key: "k", Models: "nomic-embed-text", EndpointType: "embeddings"},
			wantPath: "/api/embed",
			wantAuth: "Bearer k",
			bodySub:  []string{`"model":"nomic-embed-text"`, `"input":"hello world"`},
		},
		{
			name:     "cohere chat",
			in:       TestInput{ChannelType: TypeCohere, BaseURL: "BASE", Key: "k", Models: "command-r"},
			wantPath: "/v1/chat",
			wantAuth: "Bearer k",
			bodySub:  []string{`"chat_history":[]`, `"message":"hi"`, `"stream":false`, `"max_tokens":16`},
		},
		{
			name:     "cohere rerank",
			in:       TestInput{ChannelType: TypeCohere, BaseURL: "BASE", Key: "k", Models: "rerank-v3", EndpointType: "jina-rerank"},
			wantPath: "/v1/rerank",
			wantAuth: "Bearer k",
			bodySub:  []string{`"top_n":2`, `"return_documents":true`, `"query":"What is Deep Learning?"`},
		},
		{
			name:     "moonshot claude path",
			in:       TestInput{ChannelType: TypeMoonshot, BaseURL: "BASE", Key: "k", Models: "kimi-k2", EndpointType: "anthropic"},
			wantPath: "/anthropic/v1/messages",
			wantAuth: "Bearer k",
			bodySub:  []string{`"messages":[{"role":"user","content":"hi"}]`, `"max_tokens":16`},
		},
		{
			name:     "deepseek claude path",
			in:       TestInput{ChannelType: TypeDeepSeek, BaseURL: "BASE", Key: "k", Models: "deepseek-chat", EndpointType: "anthropic"},
			wantPath: "/anthropic/v1/messages",
			wantAuth: "Bearer k",
		},
		{
			name:     "deepseek v4 thinking suffix",
			in:       TestInput{ChannelType: TypeDeepSeek, BaseURL: "BASE", Key: "k", Models: "deepseek-v4-chat-max"},
			wantPath: "/v1/chat/completions",
			wantAuth: "Bearer k",
			bodySub:  []string{`"model":"deepseek-v4-chat"`, `"thinking":{"type":"enabled"}`, `"reasoning_effort":"max"`},
		},
		{
			name:     "minimax chat",
			in:       TestInput{ChannelType: TypeMiniMax, BaseURL: "BASE", Key: "k", Models: "abab6.5s-chat"},
			wantPath: "/v1/text/chatcompletion_v2",
			wantAuth: "Bearer k",
		},
		{
			name:     "minimax image",
			in:       TestInput{ChannelType: TypeMiniMax, BaseURL: "BASE", Key: "k", Models: "image-01", EndpointType: "image-generation"},
			wantPath: "/v1/image_generation",
			wantAuth: "Bearer k",
			bodySub:  []string{`"aspect_ratio":"1:1"`, `"response_format":"url"`, `"n":1`, `"prompt":"a cute cat"`},
		},
		{
			name:     "zhipu v3 invoke",
			in:       TestInput{ChannelType: TypeZhipu, BaseURL: "BASE", Key: "id123.secret456", Models: "chatglm_turbo"},
			wantPath: "/api/paas/v3/model-api/chatglm_turbo/invoke",
			bodySub:  []string{`"prompt":[{"role":"user","content":"hi"}]`},
		},
		{
			name:     "zhipu v4 chat",
			in:       TestInput{ChannelType: TypeZhipuV4, BaseURL: "BASE", Key: "k", Models: "glm-4"},
			wantPath: "/api/paas/v4/chat/completions",
			wantAuth: "Bearer k",
			bodySub:  []string{`"model":"glm-4"`, `"stream":false`, `"max_tokens":16`},
		},
		{
			name:     "zhipu v4 claude",
			in:       TestInput{ChannelType: TypeZhipuV4, BaseURL: "BASE", Key: "k", Models: "glm-4", EndpointType: "anthropic"},
			wantPath: "/api/anthropic/v1/messages",
			wantAuth: "Bearer k",
		},
		{
			name:     "ali chat top_p clamp",
			in:       TestInput{ChannelType: TypeAli, BaseURL: "BASE", Key: "k", Models: "qwen-plus"},
			wantPath: "/compatible-mode/v1/chat/completions",
			wantAuth: "Bearer k",
			bodySub:  []string{`"model":"qwen-plus"`, `"top_p":0.001`, `"max_tokens":16`, `"stream":false`},
		},
		{
			name:     "ali claude anthropic-supporting model",
			in:       TestInput{ChannelType: TypeAli, BaseURL: "BASE", Key: "k", Models: "qwen3-max", EndpointType: "anthropic"},
			wantPath: "/apps/anthropic/v1/messages",
			wantAuth: "Bearer k",
		},
		{
			name:     "ali claude non-anthropic model hits compatible-mode",
			in:       TestInput{ChannelType: TypeAli, BaseURL: "BASE", Key: "k", Models: "other-model", EndpointType: "anthropic"},
			wantPath: "/compatible-mode/v1/chat/completions",
			wantAuth: "Bearer k",
		},
		{
			name:     "ali image async",
			in:       TestInput{ChannelType: TypeAli, BaseURL: "BASE", Key: "k", Models: "wanx-v1", EndpointType: "image-generation"},
			wantPath: "/api/v1/services/aigc/text2image/image-synthesis",
			wantAuth: "Bearer k",
			wantHdr:  map[string]string{"X-DashScope-Async": "enable"},
			bodySub:  []string{`"model":"wanx-v1"`, `"input":{"prompt":"a cute cat"}`},
		},
		{
			name:     "ali image sync",
			in:       TestInput{ChannelType: TypeAli, BaseURL: "BASE", Key: "k", Models: "qwen-image", EndpointType: "image-generation"},
			wantPath: "/api/v1/services/aigc/multimodal-generation/generation",
			wantAuth: "Bearer k",
			bodySub:  []string{`"messages":[{"content":[{"text":"a cute cat"}],"role":"user"}]`},
		},
		{
			name:     "ali rerank",
			in:       TestInput{ChannelType: TypeAli, BaseURL: "BASE", Key: "k", Models: "gte-rerank", EndpointType: "jina-rerank"},
			wantPath: "/api/v1/services/rerank/text-rerank/text-rerank",
			wantAuth: "Bearer k",
			bodySub:  []string{`"input":{"query":"What is Deep Learning?"`, `"return_documents":true`},
		},
		{
			name:     "baidu v2 chat",
			in:       TestInput{ChannelType: TypeBaiduV2, BaseURL: "BASE", Key: "tok|app-1", Models: "ernie-4.0-8k"},
			wantPath: "/v2/chat/completions",
			wantAuth: "Bearer tok",
			wantHdr:  map[string]string{"appid": "app-1"},
			bodySub:  []string{`"model":"ernie-4.0-8k"`},
		},
		{
			name:     "baidu v2 search suffix",
			in:       TestInput{ChannelType: TypeBaiduV2, BaseURL: "BASE", Key: "tok", Models: "ernie-4.0-8k-search"},
			wantPath: "/v2/chat/completions",
			wantAuth: "Bearer tok",
			bodySub:  []string{`"model":"ernie-4.0-8k"`, `"web_search":{"enable":true`},
		},
		{
			name:     "tencent hunyuan",
			in:       TestInput{ChannelType: TypeTencent, BaseURL: "BASE", Key: "10001|AKIDxxx|secretkey", Models: "hunyuan-pro"},
			wantPath: "/",
			wantHdr:  map[string]string{"X-TC-Action": "ChatCompletions", "X-TC-Version": "2023-09-01"},
			bodySub:  []string{`"Model":"hunyuan-pro"`, `"Messages":[{"Role":"user","Content":"hi"}]`, `"Stream":false`},
		},
		{
			name:     "palm",
			in:       TestInput{ChannelType: TypePaLM, BaseURL: "BASE", Key: "k", Models: "chat-bison-001"},
			wantPath: "/v1beta2/models/chat-bison-001:generateMessage",
			wantAuth: "k",
		},
		{
			name:     "perplexity chat",
			in:       TestInput{ChannelType: TypePerplexity, BaseURL: "BASE", Key: "k", Models: "sonar"},
			wantPath: "/chat/completions",
			wantAuth: "Bearer k",
			bodySub:  []string{`"model":"sonar"`, `"max_tokens":16`},
		},
		{
			name:     "xai search suffix",
			in:       TestInput{ChannelType: TypeXai, BaseURL: "BASE", Key: "k", Models: "grok-3-search"},
			wantPath: "/v1/chat/completions",
			wantAuth: "Bearer k",
			bodySub:  []string{`"model":"grok-3"`, `"search_parameters":{"mode":"on"}`},
		},
		{
			name:     "xai image",
			in:       TestInput{ChannelType: TypeXai, BaseURL: "BASE", Key: "k", Models: "grok-2-image", EndpointType: "image-generation"},
			wantPath: "/v1/images/generations",
			wantAuth: "Bearer k",
			bodySub:  []string{`"n":1`, `"prompt":"a cute cat"`},
		},
		{
			name:     "mistral chat",
			in:       TestInput{ChannelType: TypeMistral, BaseURL: "BASE", Key: "k", Models: "mistral-large-latest"},
			wantPath: "/v1/chat/completions",
			wantAuth: "Bearer k",
			bodySub:  []string{`"model":"mistral-large-latest"`, `"max_tokens":16`, `"stream":false`},
		},
		{
			name:     "submodel chat",
			in:       TestInput{ChannelType: TypeSubmodel, BaseURL: "BASE", Key: "k", Models: "submodel-model"},
			wantPath: "/v1/chat/completions",
			wantAuth: "Bearer k",
		},
		{
			name:     "dify chatflow",
			in:       TestInput{ChannelType: TypeDify, BaseURL: "BASE", Key: "k", Models: "dify-bot"},
			wantPath: "/v1/chat-messages",
			wantAuth: "Bearer k",
			bodySub:  []string{`"inputs":{}`, `"query":"USER: \nhi\n"`, `"response_mode":"blocking"`, `"user":"chatcmpl-supply-hub-test"`, `"files":[]`},
		},
		{
			name:     "coze chat",
			in:       TestInput{ChannelType: TypeCoze, BaseURL: "BASE", Key: "k", Models: "coze-bot", Other: "bot-123"},
			wantPath: "/v3/chat",
			wantAuth: "Bearer k",
			bodySub:  []string{`"bot_id":"bot-123"`, `"user_id":"chatcmpl-supply-hub-test"`, `"additional_messages":[{"role":"user","content":"hi","content_type":"text"}]`},
		},
		{
			name:     "jina rerank",
			in:       TestInput{ChannelType: TypeJina, BaseURL: "BASE", Key: "k", Models: "jina-reranker-v2", EndpointType: "jina-rerank"},
			wantPath: "/v1/rerank",
			wantAuth: "Bearer k",
		},
		{
			name:     "siliconflow image",
			in:       TestInput{ChannelType: TypeSiliconFlow, BaseURL: "BASE", Key: "k", Models: "Kwai-Kolors", EndpointType: "image-generation"},
			wantPath: "/v1/images/generations",
			wantAuth: "Bearer k",
			bodySub:  []string{`"model":"Kwai-Kolors"`, `"prompt":"a cute cat"`, `"image_size":"1024x1024"`, `"batch_size":1`},
		},
		{
			name:     "mokaai embedding",
			in:       TestInput{ChannelType: TypeMokaAI, BaseURL: "BASE", Key: "k", Models: "m3e-base"},
			wantPath: "/embeddings",
			wantAuth: "Bearer k",
			bodySub:  []string{`"model":"m3e-base"`, `"input":["hello world"]`},
		},
		{
			name:     "replicate image",
			in:       TestInput{ChannelType: TypeReplicate, BaseURL: "BASE", Key: "r8-key", Models: "black-forest-labs/flux-1.1-pro", EndpointType: "image-generation"},
			wantPath: "/v1/models/black-forest-labs/flux-1.1-pro/predictions",
			wantAuth: "Bearer r8-key",
			wantHdr:  map[string]string{"Prefer": "wait"},
			resp:     `{"status":"succeeded","output":"https://example.com/out.png"}`,
			bodySub:  []string{`"input":{"aspect_ratio":"1:1","num_outputs":1,"prompt":"a cute cat"}`},
		},
		{
			name:     "cloudflare chat",
			in:       TestInput{ChannelType: TypeCloudflare, BaseURL: "BASE", Key: "cf-key", Models: "@cf/meta/llama-3", Other: "acc-1"},
			wantPath: "/client/v4/accounts/acc-1/ai/v1/chat/completions",
			wantAuth: "Bearer cf-key",
		},
		{
			name:     "volcengine claude uses chat completions",
			in:       TestInput{ChannelType: TypeVolcEngine, BaseURL: "BASE", Key: "k", Models: "deepseek-v3", EndpointType: "anthropic"},
			wantPath: "/api/v3/chat/completions",
			wantAuth: "Bearer k",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.in.ChannelType == TypeAWS || c.in.ChannelType == TypeBaidu {
				t.Skip("covered by dedicated tests")
			}
			resp := c.resp
			if resp == "" {
				resp = `{"id":"ok","choices":[]}`
			}
			if c.in.ChannelType == TypeCodex {
				resp = c.resp
			}
			if c.failSub != "" {
				res := TestChannel(context.Background(), c.in, 2*time.Second)
				if res.Ok {
					t.Fatalf("expected failure, got %+v", res)
				}
				if !strings.Contains(res.Error, c.failSub) {
					t.Fatalf("error %q should contain %q", res.Error, c.failSub)
				}
				return
			}
			srv, cap := newCaptureServer(t, resp, http.StatusOK)
			in := c.in
			in.BaseURL = srv.URL
			res := TestChannel(context.Background(), in, 3*time.Second)
			if !res.Ok {
				t.Fatalf("expected ok, got %+v", res)
			}
			if cap.Path != c.wantPath {
				t.Fatalf("path=%s want %s", cap.Path, c.wantPath)
			}
			if c.wantAuth != "" {
				if got := authFromHeader(cap.Header); got != c.wantAuth {
					t.Fatalf("auth=%q want %q", got, c.wantAuth)
				}
			}
			for k, v := range c.wantHdr {
				if cap.Header.Get(k) != v {
					t.Fatalf("header %s=%q want %q", k, cap.Header.Get(k), v)
				}
			}
			for _, sub := range c.bodySub {
				if !strings.Contains(string(cap.Body), sub) {
					t.Fatalf("body %s missing %q", cap.Body, sub)
				}
			}
		})
	}
}

// 不经过真实 DNS：对写死域名的 adaptor（AWS/Tencent/Baidu/Vertex 等）用自定义 Transport 捕获请求。
func TestHardcodedHostAdaptors(t *testing.T) {
	makeCapture := func(respBody string) (*capturedRequest, http.RoundTripper) {
		cap := &capturedRequest{}
		var mu sync.Mutex
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			raw, _ := io.ReadAll(r.Body)
			mu.Lock()
			cap.Path = r.URL.RequestURI()
			cap.Header = r.Header.Clone()
			cap.Body = raw
			_ = json.Unmarshal(raw, &cap.JSON)
			mu.Unlock()
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(respBody)),
				Header:     http.Header{"Content-Type": []string{"application/json"}},
			}, nil
		})
		return cap, rt
	}

	t.Run("aws api_key mode", func(t *testing.T) {
		capture, rt := makeCapture(`{"output":{"message":{"content":[{"text":"ok"}]}}}`)
		in := TestInput{ChannelType: TypeAWS, Key: "sk-aws|us-east-1", Models: "claude-sonnet-4-5-20250929", Settings: `{"aws_key_type":"api_key"}`}
		res := testChannelWith(context.Background(), in, 2*time.Second, rt, "")
		if !res.Ok {
			t.Fatalf("expected ok, got %+v", res)
		}
		if capture.Path != "/model/anthropic.claude-sonnet-4-5-20250929-v1:0/converse" {
			t.Fatalf("aws path=%s", capture.Path)
		}
		if capture.Header.Get("Authorization") != "Bearer sk-aws|us-east-1" {
			t.Fatalf("aws auth=%q", capture.Header.Get("Authorization"))
		}
		for _, sub := range []string{`"max_tokens":16`, `"messages":[{"role":"user","content":"hi"}]`, `"tools":[]`} {
			if !strings.Contains(string(capture.Body), sub) {
				t.Fatalf("aws body %s missing %q", capture.Body, sub)
			}
		}
	})

	t.Run("aws ak_sk unsupported", func(t *testing.T) {
		in := TestInput{ChannelType: TypeAWS, Key: "ak|sk", Models: "claude-sonnet-4-5-20250929", Settings: `{"aws_key_type":"ak_sk"}`}
		res := TestChannel(context.Background(), in, 2*time.Second)
		if res.Ok || !strings.Contains(res.Error, "ak_sk") {
			t.Fatalf("expected ak_sk failure: %+v", res)
		}
	})

	t.Run("aws nova model", func(t *testing.T) {
		capture, rt := makeCapture(`{"output":{"message":{"content":[{"text":"ok"}]}}}`)
		in := TestInput{ChannelType: TypeAWS, Key: "sk-aws|us-east-1", Models: "nova-pro-v1:0", Settings: `{"aws_key_type":"api_key"}`}
		res := testChannelWith(context.Background(), in, 2*time.Second, rt, "")
		if !res.Ok {
			t.Fatalf("expected ok, got %+v", res)
		}
		if capture.Path != "/model/amazon.nova-pro-v1:0/converse" {
			t.Fatalf("aws nova path=%s", capture.Path)
		}
		body := string(capture.Body)
		for _, sub := range []string{`"schemaVersion":"messages-v1"`, `"content":[{"text":"hi"}]`, `"inferenceConfig":{"maxTokens":16}`} {
			if !strings.Contains(body, sub) {
				t.Fatalf("nova body %s missing %q", body, sub)
			}
		}
	})

	t.Run("baidu oauth and request path masked", func(t *testing.T) {
		oauthHits := 0
		oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			oauthHits++
			if r.URL.Query().Get("client_id") != "AK" || r.URL.Query().Get("client_secret") != "SK" {
				t.Errorf("unexpected oauth query: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"access_token":"tok-123","expires_in":3600}`))
		}))
		defer oauthSrv.Close()
		old := baiduOAuthBaseURL
		baiduOAuthBaseURL = oauthSrv.URL
		defer func() { baiduOAuthBaseURL = old }()

		apiSrv, cap := newCaptureServer(t, `{"id":"ok","result":"hi"}`, http.StatusOK)
		res := TestChannel(context.Background(), TestInput{ChannelType: TypeBaidu, BaseURL: apiSrv.URL, Key: "AK|SK", Models: "ERNIE-Bot-4"}, 3*time.Second)
		if !res.Ok {
			t.Fatalf("baidu test failed: %+v", res)
		}
		if oauthHits != 1 {
			t.Fatalf("oauth hits=%d", oauthHits)
		}
		if cap.Path != "/rpc/2.0/ai_custom/v1/wenxinworkshop/chat/completions_pro?access_token=tok-123" {
			t.Fatalf("baidu path=%s", cap.Path)
		}
		if cap.Header.Get("Authorization") != "Bearer AK|SK" {
			t.Fatalf("baidu auth=%q", cap.Header.Get("Authorization"))
		}
		if strings.Contains(res.RequestPath, "tok-123") || !strings.Contains(res.RequestPath, "access_token=***") {
			t.Fatalf("baidu RequestPath not masked: %s", res.RequestPath)
		}
		for _, sub := range []string{`"messages":[{"role":"user","content":"hi"}]`, `"max_output_tokens":16`} {
			if !strings.Contains(string(cap.Body), sub) {
				t.Fatalf("baidu body %s missing %q", cap.Body, sub)
			}
		}
	})

	t.Run("baidu embed model suffix", func(t *testing.T) {
		oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"access_token":"tok-1"}`))
		}))
		defer oauthSrv.Close()
		old := baiduOAuthBaseURL
		baiduOAuthBaseURL = oauthSrv.URL
		defer func() { baiduOAuthBaseURL = old }()
		apiSrv, cap := newCaptureServer(t, `{"data":[]}`, http.StatusOK)
		res := TestChannel(context.Background(), TestInput{ChannelType: TypeBaidu, BaseURL: apiSrv.URL, Key: "AK|SK", Models: "Embedding-V1"}, 3*time.Second)
		if !res.Ok {
			t.Fatalf("baidu embedding failed: %+v", res)
		}
		if !strings.HasPrefix(cap.Path, "/rpc/2.0/ai_custom/v1/wenxinworkshop/embeddings/embedding-v1?") {
			t.Fatalf("baidu embedding path=%s", cap.Path)
		}
		if !strings.Contains(string(cap.Body), `"input":["hello world"]`) {
			t.Fatalf("baidu embedding body=%s", cap.Body)
		}
	})

	t.Run("baidu oauth error does not leak client_secret", func(t *testing.T) {
		// 未启动服务：OAuth 请求连接失败，错误里不能出现含 client_secret 的 URL
		old := baiduOAuthBaseURL
		baiduOAuthBaseURL = "http://127.0.0.1:1"
		defer func() { baiduOAuthBaseURL = old }()
		res := TestChannel(context.Background(), TestInput{ChannelType: TypeBaidu, BaseURL: "http://127.0.0.1:1", Key: "AK-SECRET|SK-SECRET", Models: "ERNIE-Bot"}, 3*time.Second)
		if res.Ok {
			t.Fatalf("expected oauth failure")
		}
		if strings.Contains(res.Error, "SK-SECRET") || strings.Contains(res.Error, "client_secret") {
			t.Fatalf("error leaked secret: %s", res.Error)
		}
		if strings.Contains(res.RequestPath, "AK-SECRET") || strings.Contains(res.RequestPath, "SK-SECRET") {
			t.Fatalf("request path leaked secret: %s", res.RequestPath)
		}
	})

	t.Run("vertex api_key RequestPath masks key", func(t *testing.T) {
		srv, cap := newCaptureServer(t, `{"id":"ok"}`, http.StatusOK)
		in := TestInput{ChannelType: TypeVertexAi, BaseURL: srv.URL, Key: "vertex-secret-key", Models: "claude-sonnet-4-5-20250929", Settings: `{"vertex_key_type":"api_key"}`}
		res := TestChannel(context.Background(), in, 3*time.Second)
		if !res.Ok {
			t.Fatalf("vertex failed: %+v", res)
		}
		if !strings.Contains(cap.Path, "key=vertex-secret-key") {
			t.Fatalf("vertex upstream should carry key: %s", cap.Path)
		}
		if strings.Contains(res.RequestPath, "vertex-secret-key") || !strings.Contains(res.RequestPath, "key=***") {
			t.Fatalf("vertex RequestPath not masked: %s", res.RequestPath)
		}
	})

	t.Run("tencent sign header", func(t *testing.T) {
		capture, rt := makeCapture(`{"Response":{"Choices":[{"Messages":{"Content":"ok"}}]}}`)
		in := TestInput{ChannelType: TypeTencent, Key: "10001|AKIDxxx|secretkey", Models: "hunyuan-pro"}
		res := testChannelWith(context.Background(), in, 2*time.Second, rt, "")
		if !res.Ok {
			t.Fatalf("tencent failed: %+v", res)
		}
		auth := capture.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "TC3-HMAC-SHA256 Credential=AKIDxxx/") || !strings.Contains(auth, "SignedHeaders=content-type;host;x-tc-action") || !strings.Contains(auth, "Signature=") {
			t.Fatalf("tencent Authorization=%q", auth)
		}
		if strings.Contains(auth, "secretkey") {
			t.Fatalf("tencent Authorization leaked secret key: %q", auth)
		}
	})

	t.Run("zhipu jwt structure", func(t *testing.T) {
		srv, cap := newCaptureServer(t, `{"success":true,"data":{"task_id":"t","choices":[]}}`, http.StatusOK)
		res := TestChannel(context.Background(), TestInput{ChannelType: TypeZhipu, BaseURL: srv.URL, Key: "id123.secret456", Models: "chatglm_turbo"}, 3*time.Second)
		if !res.Ok {
			t.Fatalf("zhipu failed: %+v", res)
		}
		token := cap.Header.Get("Authorization")
		parts := strings.Split(token, ".")
		if len(parts) != 3 {
			t.Fatalf("zhipu jwt parts=%d token=%s", len(parts), token)
		}
		if strings.HasPrefix(token, "Bearer ") {
			t.Fatalf("zhipu should use raw JWT: %s", token)
		}
		rawHeader, err := base64.RawURLEncoding.DecodeString(parts[0])
		if err != nil {
			t.Fatalf("decode header: %v", err)
		}
		var header map[string]any
		_ = json.Unmarshal(rawHeader, &header)
		if header["alg"] != "HS256" || header["sign_type"] != "SIGN" || header["typ"] != "JWT" {
			t.Fatalf("zhipu jwt header=%v", header)
		}
		rawPayload, _ := base64.RawURLEncoding.DecodeString(parts[1])
		var payload map[string]any
		_ = json.Unmarshal(rawPayload, &payload)
		if payload["api_key"] != "id123" {
			t.Fatalf("zhipu jwt payload=%v", payload)
		}
		if _, ok := payload["exp"]; !ok {
			t.Fatalf("zhipu jwt payload missing exp: %v", payload)
		}
		if _, ok := payload["timestamp"]; !ok {
			t.Fatalf("zhipu jwt payload missing timestamp: %v", payload)
		}
	})
}

func TestResponseValidation(t *testing.T) {
	cases := []struct {
		name     string
		in       TestInput
		resp     string
		status   int
		wantFail string
	}{
		{
			name:     "openai error payload",
			in:       TestInput{ChannelType: TypeOpenAI, Key: "k", Models: "gpt-4o"},
			resp:     `{"error":{"message":"model not found","type":"invalid_request_error"}}`,
			status:   200,
			wantFail: "model not found",
		},
		{
			name:     "http 401",
			in:       TestInput{ChannelType: TypeOpenAI, Key: "k", Models: "gpt-4o"},
			resp:     `{"error":{"message":"invalid key"}}`,
			status:   401,
			wantFail: "401",
		},
		{
			name:     "stream line error",
			in:       TestInput{ChannelType: TypeOpenAI, Key: "k", Models: "gpt-4o"},
			resp:     "data: {\"error\":{\"message\":\"quota exceeded\"}}\n",
			status:   200,
			wantFail: "quota exceeded",
		},
		{
			name:     "codex stream empty body",
			in:       TestInput{ChannelType: TypeCodex, Key: `{"access_token":"at","account_id":"acc"}`, Models: "gpt-5-codex"},
			resp:     "",
			status:   200,
			wantFail: "stream response body is empty",
		},
		{
			name:     "codex stream no valid events",
			in:       TestInput{ChannelType: TypeCodex, Key: `{"access_token":"at","account_id":"acc"}`, Models: "gpt-5-codex"},
			resp:     "data: [DONE]\n",
			status:   200,
			wantFail: "does not contain a valid stream event",
		},
		{
			name:     "zhipu success false",
			in:       TestInput{ChannelType: TypeZhipu, Key: "id.secret", Models: "chatglm_turbo"},
			resp:     `{"success":false,"code":1001,"msg":"invalid token"}`,
			status:   200,
			wantFail: "invalid token",
		},
		{
			name:     "replicate failed status",
			in:       TestInput{ChannelType: TypeReplicate, Key: "k", Models: "black-forest-labs/flux-1.1-pro", EndpointType: "image-generation"},
			resp:     `{"status":"failed","error":{"message":"nsfw"}}`,
			status:   200,
			wantFail: "nsfw",
		},
		{
			name:     "replicate non-succeeded status",
			in:       TestInput{ChannelType: TypeReplicate, Key: "k", Models: "black-forest-labs/flux-1.1-pro", EndpointType: "image-generation"},
			resp:     `{"status":"processing","output":null}`,
			status:   200,
			wantFail: "prediction status",
		},
		{
			name:     "replicate empty output",
			in:       TestInput{ChannelType: TypeReplicate, Key: "k", Models: "black-forest-labs/flux-1.1-pro", EndpointType: "image-generation"},
			resp:     `{"status":"succeeded","output":[]}`,
			status:   200,
			wantFail: "empty prediction output",
		},
		{
			name:     "coze non-zero code",
			in:       TestInput{ChannelType: TypeCoze, Key: "k", Models: "bot", Other: "bot-1"},
			resp:     `{"code":4010,"msg":"bot not published"}`,
			status:   200,
			wantFail: "bot not published",
		},
		{
			name:     "minimax image base_resp",
			in:       TestInput{ChannelType: TypeMiniMax, Key: "k", Models: "image-01", EndpointType: "image-generation"},
			resp:     `{"base_resp":{"status_code":1002,"status_msg":"rate limit"}}`,
			status:   200,
			wantFail: "rate limit",
		},
		{
			name:     "tencent error code",
			in:       TestInput{ChannelType: TypeTencent, Key: "10001|AKID|SK", Models: "hunyuan-pro"},
			resp:     `{"Response":{"Error":{"Code":4000,"Message":"auth failure"}}}`,
			status:   200,
			wantFail: "auth failure",
		},
		{
			name:     "ali rerank code",
			in:       TestInput{ChannelType: TypeAli, Key: "k", Models: "gte-rerank", EndpointType: "jina-rerank"},
			resp:     `{"code":"InvalidParameter","message":"bad docs"}`,
			status:   200,
			wantFail: "bad docs",
		},
		{
			name: "baidu error_msg",
			in:   TestInput{ChannelType: TypeBaidu, BaseURL: "http://127.0.0.1:1", Key: "AK|SK", Models: "ERNIE-Bot"},
			resp: `{"error_msg":"invalid access token"}`, status: 200, wantFail: "invalid access token",
		},
		{
			name:     "ollama error field",
			in:       TestInput{ChannelType: TypeOllama, Key: "k", Models: "llama3"},
			resp:     `{"error":"model not found"}`,
			status:   200,
			wantFail: "ollama error: model not found",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var res *TestResult
			if c.in.ChannelType == TypeTencent {
				_, rt := func() (*capturedRequest, http.RoundTripper) {
					return nil, roundTripFunc(func(r *http.Request) (*http.Response, error) {
						return &http.Response{StatusCode: c.status, Body: io.NopCloser(strings.NewReader(c.resp)), Header: http.Header{}}, nil
					})
				}()
				res = testChannelWith(context.Background(), c.in, 2*time.Second, rt, "")
			} else {
				if c.in.ChannelType == TypeBaidu {
					oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						_, _ = w.Write([]byte(`{"access_token":"tok-123"}`))
					}))
					defer oauthSrv.Close()
					old := baiduOAuthBaseURL
					baiduOAuthBaseURL = oauthSrv.URL
					defer func() { baiduOAuthBaseURL = old }()
				}
				srv, _ := newCaptureServer(t, c.resp, c.status)
				in := c.in
				in.BaseURL = srv.URL
				res = TestChannel(context.Background(), in, 3*time.Second)
			}
			if res.Ok {
				t.Fatalf("expected failure, got %+v", res)
			}
			if !strings.Contains(res.Error, c.wantFail) {
				t.Fatalf("error %q should contain %q", res.Error, c.wantFail)
			}
		})
	}
}

func TestModelMappingAndEndpoints(t *testing.T) {
	// model_mapping：主模型映射到上游模型，请求体与目标路径（Custom 占位）均应使用映射后的模型
	srv, cap := newCaptureServer(t, `{"id":"ok","choices":[]}`, http.StatusOK)
	in := TestInput{ChannelType: TypeCustom, BaseURL: srv.URL + "/{model}/v1", Key: "k", Models: "alias", ModelMapping: `{"alias":"real-model"}`}
	res := TestChannel(context.Background(), in, 3*time.Second)
	if !res.Ok {
		t.Fatalf("model mapping failed: %+v", res)
	}
	if res.Model != "alias" {
		t.Fatalf("result model should be origin model: %s", res.Model)
	}
	if cap.Path != "/real-model/v1" {
		t.Fatalf("mapped path=%s", cap.Path)
	}
	if cap.JSON["model"] != "real-model" {
		t.Fatalf("mapped body model=%v", cap.JSON["model"])
	}

	// 链式映射 + 循环检测
	in = TestInput{ChannelType: TypeOpenAI, BaseURL: srv.URL, Key: "k", Models: "a", ModelMapping: `{"a":"b","b":"c"}`}
	res = TestChannel(context.Background(), in, 3*time.Second)
	if !res.Ok || cap.JSON["model"] != "c" {
		t.Fatalf("chained mapping failed: %+v body=%v", res, cap.JSON["model"])
	}
	in.ModelMapping = `{"a":"b","b":"a"}`
	res = TestChannel(context.Background(), in, 3*time.Second)
	if res.Ok || !strings.Contains(res.Error, "cycle") {
		t.Fatalf("cycle should fail: %+v", res)
	}

	// responses compact 端点：模型追加 compact 后缀，路径 /v1/responses/compact
	in = TestInput{ChannelType: TypeOpenAI, BaseURL: srv.URL, Key: "k", Models: "gpt-5", EndpointType: "openai-response-compact"}
	res = TestChannel(context.Background(), in, 3*time.Second)
	if !res.Ok || cap.Path != "/v1/responses/compact" {
		t.Fatalf("compact failed: %+v path=%s", res, cap.Path)
	}
	if res.Model != "gpt-5-openai-compact" {
		t.Fatalf("compact model=%s", res.Model)
	}

	// endpoint_type=gemini 显式端点：路径 /v1beta/models/{model}:generateContent
	in = TestInput{ChannelType: TypeGemini, BaseURL: srv.URL, Key: "k", Models: "gemini-2.0-flash", EndpointType: "gemini"}
	res = TestChannel(context.Background(), in, 3*time.Second)
	if !res.Ok || cap.Path != "/v1beta/models/gemini-2.0-flash:generateContent" {
		t.Fatalf("gemini endpoint failed: %+v path=%s", res, cap.Path)
	}

	// 渠道 base_url 为空时使用默认地址（此处仅校验必填校验逻辑：Vertex/AWS/AdvancedCustom 允许空）
	if res := TestChannel(context.Background(), TestInput{ChannelType: TypeOpenAI, Key: "k"}, 200*time.Millisecond); res.Ok {
		// 默认地址 api.openai.com 不可达；若环境可联网也可能失败于 401——都不应为 Ok
		t.Fatalf("unexpected ok for default base url")
	}
}

func TestUnsupportedAndConfigErrors(t *testing.T) {
	if TestSupported(TypeMidjourney) || TestSupported(TypeMidjourneyPlus) || TestSupported(TypeSunoAPI) ||
		TestSupported(TypeKling) || TestSupported(TypeJimeng) || TestSupported(TypeDoubaoVideo) || TestSupported(TypeVidu) {
		t.Fatalf("unsupported test types wrong")
	}
	if !TestSupported(TypeOpenAI) || !TestSupported(TypeAnthropic) || !TestSupported(TypeGemini) || !TestSupported(TypeAdvancedCustom) {
		t.Fatalf("supported test types wrong")
	}

	// Codex key 非法
	res := TestChannel(context.Background(), TestInput{ChannelType: TypeCodex, BaseURL: "http://127.0.0.1:1", Key: `{"access_token":"at"}`, Models: "gpt-5-codex"}, 2*time.Second)
	if res.Ok || !strings.Contains(res.Error, "account_id") {
		t.Fatalf("codex missing account_id: %+v", res)
	}
	res = TestChannel(context.Background(), TestInput{ChannelType: TypeCodex, BaseURL: "http://127.0.0.1:1", Key: "not-json", Models: "gpt-5-codex"}, 2*time.Second)
	if res.Ok || !strings.Contains(res.Error, "JSON object") {
		t.Fatalf("codex non-json key: %+v", res)
	}

	// Xunfei 不支持自动测试
	res = TestChannel(context.Background(), TestInput{ChannelType: TypeXunfei, BaseURL: "http://127.0.0.1:1", Key: "k", Models: "m"}, 2*time.Second)
	if res.Ok || !strings.Contains(res.Error, "xunfei") {
		t.Fatalf("xunfei should fail: %+v", res)
	}

	// Codex 类型使用 chat endpoint → 明确报错
	res = TestChannel(context.Background(), TestInput{ChannelType: TypeCodex, BaseURL: "http://127.0.0.1:1", Key: `{"access_token":"at","account_id":"acc"}`, Models: "gpt-4o", EndpointType: "openai"}, 2*time.Second)
	if res.Ok || !strings.Contains(res.Error, "not supported") {
		t.Fatalf("codex chat endpoint should fail: %+v", res)
	}

	// 传输错误（连接被拒绝）不应带出 key（URL 不包含 key 时也不应崩溃）
	res = TestChannel(context.Background(), TestInput{ChannelType: TypeAnthropic, BaseURL: "http://127.0.0.1:1", Key: "sk-ant-secret", Models: "claude-x"}, 2*time.Second)
	if res.Ok || strings.Contains(res.Error, "sk-ant-secret") {
		t.Fatalf("transport error leaked key: %+v", res)
	}
	if !strings.HasPrefix(res.RequestPath, "/v1/messages") {
		t.Fatalf("failed attempt should still record request path: %s", res.RequestPath)
	}

	// RequestPath 长度限制（<=128 字节）
	long := strings.Repeat("a", 200)
	res = TestChannel(context.Background(), TestInput{ChannelType: TypeOpenAI, BaseURL: "http://127.0.0.1:1/" + long, Key: "k", Models: "gpt-4o"}, 200*time.Millisecond)
	if len(res.RequestPath) > maxRequestPathBytes {
		t.Fatalf("request path too long: %d", len(res.RequestPath))
	}
}
