package advancedcustom

import (
	"encoding/json" // 仅作 json.RawMessage 类型引用，编解码走 common
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/55gY/new-api-lite/constant"
	"github.com/55gY/new-api-lite/dto"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	relayconstant "github.com/55gY/new-api-lite/relay/constant"
	"github.com/55gY/new-api-lite/service/relayconvert"
	"github.com/55gY/new-api-lite/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 修前对照：adaptor 本体在实现前不存在，本文件编译失败即为 FAIL；
// 实现后全部通过。测试只覆盖 chat/responses/embeddings 与 rerank
// 直通范围，不含 audio/realtime/task（规则 8）。

func testContext(t *testing.T, method, target string) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, target, nil)
	return c
}

func testInfo(cfg *dto.AdvancedCustomConfig, originModel, upstreamModel, requestURLPath string) *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:    constant.ChannelTypeAdvancedCustom,
			ChannelBaseUrl: "https://example.com",
			ApiKey:         "test-key",
			ChannelOtherSettings: dto.ChannelOtherSettings{
				AdvancedCustom: cfg,
			},
			UpstreamModelName: upstreamModel,
		},
		OriginModelName: originModel,
		RequestURLPath:  requestURLPath,
		RelayFormat:     types.RelayFormatOpenAI,
	}
}

func chatRouteConfig() *dto.AdvancedCustomConfig {
	return &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/chat/completions",
				UpstreamPath: "https://example.com/v1/messages",
				Converter:    relayconvert.ConverterOpenAIChatToClaudeMessages,
			},
		},
	}
}

func TestAdaptorChatToClaude(t *testing.T) {
	a := &Adaptor{}
	info := testInfo(chatRouteConfig(), "gpt-4o", "gpt-4o", "/v1/chat/completions")
	c := testContext(t, http.MethodPost, "/v1/chat/completions")
	req := &dto.GeneralOpenAIRequest{
		Model:    "gpt-4o",
		Messages: []dto.Message{{Role: "user", Content: "hello"}},
	}
	got, err := a.ConvertOpenAIRequest(c, info, req)
	require.NoError(t, err)
	claudeReq, ok := got.(*dto.ClaudeRequest)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, "gpt-4o", claudeReq.Model)

	url, err := a.GetRequestURL(info)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/v1/messages", url)
}

func TestAdaptorChatToGemini(t *testing.T) {
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/chat/completions",
				UpstreamPath: "https://example.com/v1beta/models/{model}:generateContent",
				Converter:    relayconvert.ConverterOpenAIChatToGeminiContent,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "gemini-2.5-flash", "gemini-2.5-flash", "/v1/chat/completions")
	c := testContext(t, http.MethodPost, "/v1/chat/completions")
	req := &dto.GeneralOpenAIRequest{
		Model:    "gemini-2.5-flash",
		Messages: []dto.Message{{Role: "user", Content: "hello"}},
	}
	got, err := a.ConvertOpenAIRequest(c, info, req)
	require.NoError(t, err)
	geminiReq, ok := got.(*dto.GeminiChatRequest)
	require.True(t, ok, "got %T", got)
	require.Len(t, geminiReq.Contents, 1)
	assert.Equal(t, "hello", geminiReq.Contents[0].Parts[0].Text)

	url, err := a.GetRequestURL(info)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/v1beta/models/gemini-2.5-flash:generateContent", url)
}

func TestAdaptorChatToResponses(t *testing.T) {
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/chat/completions",
				UpstreamPath: "https://example.com/v1/responses",
				Converter:    relayconvert.ConverterOpenAIChatToOpenAIResponses,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "gpt-4o", "gpt-4o", "/v1/chat/completions")
	c := testContext(t, http.MethodPost, "/v1/chat/completions")
	req := &dto.GeneralOpenAIRequest{
		Model:    "gpt-4o",
		Messages: []dto.Message{{Role: "user", Content: "hello"}},
	}
	got, err := a.ConvertOpenAIRequest(c, info, req)
	require.NoError(t, err)
	respReq, ok := got.(*dto.OpenAIResponsesRequest)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, "gpt-4o", respReq.Model)
}

func TestAdaptorClaudeToChat(t *testing.T) {
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/messages",
				UpstreamPath: "https://example.com/v1/chat/completions",
				Converter:    relayconvert.ConverterClaudeMessagesToOpenAIChat,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "claude-sonnet-4", "claude-sonnet-4", "/v1/messages")
	c := testContext(t, http.MethodPost, "/v1/messages")
	req := &dto.ClaudeRequest{
		Model:    "claude-sonnet-4",
		Messages: []dto.ClaudeMessage{{Role: "user", Content: "hi"}},
	}
	got, err := a.ConvertClaudeRequest(c, info, req)
	require.NoError(t, err)
	chatReq, ok := got.(*dto.GeneralOpenAIRequest)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, "claude-sonnet-4", chatReq.Model)

	url, err := a.GetRequestURL(info)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/v1/chat/completions", url)
}

func TestAdaptorGeminiToChat(t *testing.T) {
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1beta/models/{model}:generateContent",
				UpstreamPath: "https://example.com/v1/chat/completions",
				Converter:    relayconvert.ConverterGeminiContentToOpenAIChat,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "gemini-2.5-flash", "gemini-2.5-flash", "/v1beta/models/gemini-2.5-flash:generateContent")
	c := testContext(t, http.MethodPost, "/v1beta/models/gemini-2.5-flash:generateContent")
	req := &dto.GeminiChatRequest{
		Contents: []dto.GeminiChatContent{{Role: "user", Parts: []dto.GeminiPart{{Text: "hi"}}}},
	}
	got, err := a.ConvertGeminiRequest(c, info, req)
	require.NoError(t, err)
	chatReq, ok := got.(*dto.GeneralOpenAIRequest)
	require.True(t, ok, "got %T", got)
	require.NotEmpty(t, chatReq.Messages)
	assert.Equal(t, "gemini-2.5-flash", chatReq.Model)
}

func TestAdaptorResponsesToChat(t *testing.T) {
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/responses",
				UpstreamPath: "https://example.com/v1/chat/completions",
				Converter:    relayconvert.ConverterOpenAIResponsesToOpenAIChat,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "gpt-4o", "gpt-4o", "/v1/responses")
	c := testContext(t, http.MethodPost, "/v1/responses")
	got, err := a.ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{
		Model: "gpt-4o",
		Input: json.RawMessage(`"hello"`),
	})
	require.NoError(t, err)
	chatReq, ok := got.(*dto.GeneralOpenAIRequest)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, "gpt-4o", chatReq.Model)
	require.Len(t, chatReq.Messages, 1)
	assert.Equal(t, "user", chatReq.Messages[0].Role)
	assert.Equal(t, "hello", chatReq.Messages[0].Content)

	url, err := a.GetRequestURL(info)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/v1/chat/completions", url)
}

func TestAdaptorResponsesNonePassthrough(t *testing.T) {
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/responses",
				UpstreamPath: "/v1/responses",
				Converter:    relayconvert.ConverterNone,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "gpt-4o", "gpt-4o", "/v1/responses")
	c := testContext(t, http.MethodPost, "/v1/responses")
	got, err := a.ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: "gpt-4o"})
	require.NoError(t, err)
	respReq, ok := got.(dto.OpenAIResponsesRequest)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, "gpt-4o", respReq.Model)

	url, err := a.GetRequestURL(info)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/v1/responses", url)
}

func TestAdaptorChatNonePassthrough(t *testing.T) {
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/chat/completions",
				UpstreamPath: "/v1/chat/completions",
				Converter:    relayconvert.ConverterNone,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "gpt-4o", "gpt-4o", "/v1/chat/completions")
	c := testContext(t, http.MethodPost, "/v1/chat/completions")
	req := &dto.GeneralOpenAIRequest{
		Model:    "gpt-4o",
		Messages: []dto.Message{{Role: "user", Content: "hello"}},
	}
	got, err := a.ConvertOpenAIRequest(c, info, req)
	require.NoError(t, err)
	chatReq, ok := got.(*dto.GeneralOpenAIRequest)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, "gpt-4o", chatReq.Model)

	url, err := a.GetRequestURL(info)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/v1/chat/completions", url)
}

func TestAdaptorEmbeddingNone(t *testing.T) {
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/embeddings",
				UpstreamPath: "/v1/embeddings",
				Converter:    relayconvert.ConverterNone,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "text-embedding-3-small", "text-embedding-3-small", "/v1/embeddings")
	c := testContext(t, http.MethodPost, "/v1/embeddings")
	req := dto.EmbeddingRequest{Model: "text-embedding-3-small", Input: "hello"}
	got, err := a.ConvertEmbeddingRequest(c, info, req)
	require.NoError(t, err)
	embReq, ok := got.(dto.EmbeddingRequest)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, "text-embedding-3-small", embReq.Model)
}

func TestAdaptorEmbeddingWithConverterRejected(t *testing.T) {
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/embeddings",
				UpstreamPath: "/v1/embeddings",
				Converter:    relayconvert.ConverterOpenAIChatToClaudeMessages,
			},
		},
	}
	// embeddings 路由配 chat 转换器本身就不合法：Validate 先拦下，
	// 报错应明确是转换器与 incoming_path 不匹配。
	a := &Adaptor{}
	info := testInfo(cfg, "text-embedding-3-small", "text-embedding-3-small", "/v1/embeddings")
	c := testContext(t, http.MethodPost, "/v1/embeddings")
	_, err := a.ConvertEmbeddingRequest(c, info, dto.EmbeddingRequest{Model: "text-embedding-3-small", Input: "hello"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "converter does not match incoming_path")
}

func TestAdaptorInvalidConfig(t *testing.T) {
	c := testContext(t, http.MethodPost, "/v1/chat/completions")
	req := &dto.GeneralOpenAIRequest{Model: "gpt-4o"}

	// 未配 advanced_custom。
	a := &Adaptor{}
	info := testInfo(nil, "gpt-4o", "gpt-4o", "/v1/chat/completions")
	_, err := a.ConvertOpenAIRequest(c, info, req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "advanced_custom is required")

	// 空路由表。
	a = &Adaptor{}
	info = testInfo(&dto.AdvancedCustomConfig{}, "gpt-4o", "gpt-4o", "/v1/chat/completions")
	_, err = a.ConvertOpenAIRequest(c, info, req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "at least one route")

	// 无路由匹配 incoming path（context URL 与 RequestURLPath 一致指向
	// /v1/embeddings，resolve 优先用 context 的 URL）。
	a = &Adaptor{}
	c = testContext(t, http.MethodPost, "/v1/embeddings")
	info = testInfo(chatRouteConfig(), "gpt-4o", "gpt-4o", "/v1/embeddings")
	_, err = a.ConvertOpenAIRequest(c, info, req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not support request path /v1/embeddings")
	c = testContext(t, http.MethodPost, "/v1/chat/completions")

	// 未注册的转换器。
	a = &Adaptor{}
	badCfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{IncomingPath: "/v1/chat/completions", UpstreamPath: "/v1/chat/completions", Converter: "bogus_converter"},
		},
	}
	info = testInfo(badCfg, "gpt-4o", "gpt-4o", "/v1/chat/completions")
	_, err = a.ConvertOpenAIRequest(c, info, req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "is not registered")
}

func TestAdaptorConverterDoesNotSupportDirection(t *testing.T) {
	// chat->gemini 的路由上收到 Claude 请求：方向不匹配应明确报错，
	// 而不是静默按别的协议发出去。
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/chat/completions",
				UpstreamPath: "https://example.com/v1beta/models/{model}:generateContent",
				Converter:    relayconvert.ConverterOpenAIChatToGeminiContent,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "gpt-4o", "gpt-4o", "/v1/chat/completions")
	c := testContext(t, http.MethodPost, "/v1/chat/completions")
	_, err := a.ConvertClaudeRequest(c, info, &dto.ClaudeRequest{Model: "claude-sonnet-4"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not support Anthropic Messages requests")
}

func TestAdaptorModelListAndBalanceRoutes(t *testing.T) {
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/chat/completions",
				UpstreamPath: "/v1/chat/completions",
				Converter:    relayconvert.ConverterNone,
			},
			{
				IncomingPath: "/v1/models",
				UpstreamPath: "/v1/models",
				Converter:    relayconvert.ConverterNone,
			},
			{
				IncomingPath: "/v1/dashboard/billing/credit_grants",
				UpstreamPath: "https://billing.example.com/v1/dashboard/billing/credit_grants",
				Converter:    relayconvert.ConverterNone,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "", "", "")

	url, header, err := a.BuildModelListRequest(info)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/v1/models", url)
	assert.Equal(t, "Bearer test-key", header.Get("Authorization"))

	url, header, err = a.BuildBalanceRequest(info)
	require.NoError(t, err)
	assert.Equal(t, "https://billing.example.com/v1/dashboard/billing/credit_grants", url)
	assert.Equal(t, "Bearer test-key", header.Get("Authorization"))

	// 未配管理路由时报错明确。
	noMgmt := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{IncomingPath: "/v1/chat/completions", UpstreamPath: "/v1/chat/completions", Converter: relayconvert.ConverterNone},
		},
	}
	info = testInfo(noMgmt, "", "", "")
	_, _, err = a.BuildModelListRequest(info)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "/v1/models")
	_, _, err = a.BuildBalanceRequest(info)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "/v1/dashboard/billing/credit_grants")
}

func TestAdaptorSetupRequestHeader(t *testing.T) {
	// 默认：Bearer。
	a := &Adaptor{}
	info := testInfo(chatRouteConfig(), "gpt-4o", "gpt-4o", "/v1/chat/completions")
	c := testContext(t, http.MethodPost, "/v1/chat/completions")
	header := http.Header{}
	require.NoError(t, a.SetupRequestHeader(c, &header, info))
	assert.Equal(t, "Bearer test-key", header.Get("Authorization"))

	// Header 认证：按路由配置写自定义头，不写默认 Bearer。
	headerCfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/chat/completions",
				UpstreamPath: "/v1/chat/completions",
				Converter:    relayconvert.ConverterNone,
				Auth:         &dto.AdvancedCustomRouteAuth{Type: dto.AdvancedCustomAuthTypeHeader, Name: "X-Custom-Key", Value: "key-{api_key}"},
			},
		},
	}
	a = &Adaptor{}
	info = testInfo(headerCfg, "gpt-4o", "gpt-4o", "/v1/chat/completions")
	header = http.Header{}
	require.NoError(t, a.SetupRequestHeader(c, &header, info))
	assert.Equal(t, "key-test-key", header.Get("X-Custom-Key"))
	assert.Empty(t, header.Get("Authorization"))

	// Query 认证：不写头，密钥进 URL。
	queryCfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/chat/completions",
				UpstreamPath: "/v1/chat/completions",
				Converter:    relayconvert.ConverterNone,
				Auth:         &dto.AdvancedCustomRouteAuth{Type: dto.AdvancedCustomAuthTypeQuery, Name: "api_key", Value: "{api_key}"},
			},
		},
	}
	a2 := &Adaptor{}
	info = testInfo(queryCfg, "gpt-4o", "gpt-4o", "/v1/chat/completions")
	header = http.Header{}
	require.NoError(t, a2.SetupRequestHeader(c, &header, info))
	assert.Empty(t, header.Get("Authorization"))
	url, err := a2.GetRequestURL(info)
	require.NoError(t, err)
	assert.Contains(t, url, "api_key=test-key")

	// 转到 Claude 的路由补 anthropic-version。
	claudeCfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/chat/completions",
				UpstreamPath: "https://example.com/v1/messages",
				Converter:    relayconvert.ConverterOpenAIChatToClaudeMessages,
			},
		},
	}
	a3 := &Adaptor{}
	info = testInfo(claudeCfg, "gpt-4o", "gpt-4o", "/v1/chat/completions")
	header = http.Header{}
	require.NoError(t, a3.SetupRequestHeader(c, &header, info))
	assert.Equal(t, "2023-06-01", header.Get("anthropic-version"))
}

func TestAdaptorDoRequestNone(t *testing.T) {
	var gotMethod, gotPath, gotAuth, gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/chat/completions",
				UpstreamPath: "/v1/chat/completions",
				Converter:    relayconvert.ConverterNone,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "gpt-4o", "gpt-4o", "/v1/chat/completions")
	info.ChannelBaseUrl = server.URL
	c := testContext(t, http.MethodPost, "/v1/chat/completions")
	req := &dto.GeneralOpenAIRequest{
		Model:    "gpt-4o",
		Messages: []dto.Message{{Role: "user", Content: "hello"}},
	}
	_, err := a.ConvertOpenAIRequest(c, info, req)
	require.NoError(t, err)
	resp, err := a.DoRequest(c, info, strings.NewReader(`{"model":"gpt-4o"}`))
	require.NoError(t, err)
	httpResp, ok := resp.(*http.Response)
	require.True(t, ok, "got %T", resp)
	defer httpResp.Body.Close()
	assert.Equal(t, http.StatusOK, httpResp.StatusCode)
	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/v1/chat/completions", gotPath)
	assert.Equal(t, "Bearer test-key", gotAuth)
	assert.Contains(t, gotBody, `"gpt-4o"`)
}

func TestAdaptorDoResponseNoneChat(t *testing.T) {
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/chat/completions",
				UpstreamPath: "/v1/chat/completions",
				Converter:    relayconvert.ConverterNone,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "gpt-4o", "gpt-4o", "/v1/chat/completions")
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	body := `{"id":"chatcmpl-1","object":"chat.completion","created":1,"model":"gpt-4o","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}
	usage, err := a.DoResponse(c, resp, info)
	require.Nil(t, err)
	require.NotNil(t, usage)
	u, ok := usage.(*dto.Usage)
	require.True(t, ok, "got %T", usage)
	assert.Equal(t, 2, u.TotalTokens)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "hi")
}

func TestAdaptorDoResponseChatToResponses(t *testing.T) {
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/chat/completions",
				UpstreamPath: "https://example.com/v1/responses",
				Converter:    relayconvert.ConverterOpenAIChatToOpenAIResponses,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "gpt-4o", "gpt-4o", "/v1/chat/completions")
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	body := `{"id":"resp_1","object":"response","created_at":1,"status":"completed","model":"gpt-4o","output":[{"type":"message","id":"msg_1","role":"assistant","content":[{"type":"output_text","text":"hi"}]}],"usage":{"input_tokens":3,"output_tokens":2,"total_tokens":5}}`
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}
	usage, err := a.DoResponse(c, resp, info)
	require.Nil(t, err)
	require.NotNil(t, usage)
	u, ok := usage.(*dto.Usage)
	require.True(t, ok, "got %T", usage)
	assert.Equal(t, 5, u.TotalTokens)
	assert.Contains(t, w.Body.String(), "hi")
}

func TestAdaptorDoResponseResponsesToChat(t *testing.T) {
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/responses",
				UpstreamPath: "https://example.com/v1/chat/completions",
				Converter:    relayconvert.ConverterOpenAIResponsesToOpenAIChat,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "gpt-4o", "gpt-4o", "/v1/responses")
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	body := `{"id":"chatcmpl-1","object":"chat.completion","created":1,"model":"gpt-4o","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}
	usage, err := a.DoResponse(c, resp, info)
	require.Nil(t, err)
	require.NotNil(t, usage)
	u, ok := usage.(*dto.Usage)
	require.True(t, ok, "got %T", usage)
	assert.Equal(t, 2, u.TotalTokens)
	assert.Contains(t, w.Body.String(), `"object":"response"`)
	assert.Contains(t, w.Body.String(), "hi")
}

func TestAdaptorDoResponseResponsesToChatStream(t *testing.T) {
	// 修前对照：流式接通前本分支返回 converter not implemented 错误，
	// 本测试失败；OaiChatToResponsesStreamHandler 接通后通过。
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/responses",
				UpstreamPath: "https://example.com/v1/chat/completions",
				Converter:    relayconvert.ConverterOpenAIResponsesToOpenAIChat,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "gpt-4o", "gpt-4o", "/v1/responses")
	info.IsStream = true

	oldStreamingTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 300
	t.Cleanup(func() { constant.StreamingTimeout = oldStreamingTimeout })

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	body := "data: " + `{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{"content":"hi"}}]}` + "\n" +
		"data: " + `{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}` + "\n" +
		"data: [DONE]\n"
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
	}
	usage, err := a.DoResponse(c, resp, info)
	require.Nil(t, err)
	require.NotNil(t, usage)
	u, ok := usage.(*dto.Usage)
	require.True(t, ok, "got %T", usage)
	assert.Equal(t, 2, u.TotalTokens)
	out := w.Body.String()
	assert.Contains(t, out, "response.created")
	assert.Contains(t, out, "response.output_text.delta")
	assert.Contains(t, out, "hi")
	assert.Contains(t, out, "response.completed")
}

func TestAdaptorDoResponseResponsesToClaude(t *testing.T) {
	// 修前对照：responses→claude 非流式此前走 claudeAdaptor.DoResponse，
	// RelayFormatOpenAIResponses 下写空 body，本测试断言 body 为空即 FAIL；
	// OaiClaudeToResponsesHandler 接通后通过。
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/responses",
				UpstreamPath: "https://example.com/v1/messages",
				Converter:    relayconvert.ConverterOpenAIResponsesToClaudeMessages,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "claude-sonnet-4-5", "claude-sonnet-4-5", "/v1/responses")
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	body := `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-4-5","content":[{"type":"text","text":"hi"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}
	usage, err := a.DoResponse(c, resp, info)
	require.Nil(t, err)
	require.NotNil(t, usage)
	u, ok := usage.(*dto.Usage)
	require.True(t, ok, "got %T", usage)
	assert.Equal(t, 2, u.TotalTokens)
	assert.Contains(t, w.Body.String(), `"object":"response"`)
	assert.Contains(t, w.Body.String(), "hi")
}

func TestAdaptorDoResponseResponsesToClaudeStream(t *testing.T) {
	// 修前对照：流式接通前本分支返回 converter not implemented 错误，
	// 本测试失败；OaiClaudeToResponsesStreamHandler 接通后通过。
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/responses",
				UpstreamPath: "https://example.com/v1/messages",
				Converter:    relayconvert.ConverterOpenAIResponsesToClaudeMessages,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "claude-sonnet-4-5", "claude-sonnet-4-5", "/v1/responses")
	info.IsStream = true

	oldStreamingTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 300
	t.Cleanup(func() { constant.StreamingTimeout = oldStreamingTimeout })

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	body := "data: " + `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-4-5","usage":{"input_tokens":1,"output_tokens":0}}}` + "\n" +
		"data: " + `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"hi"}}` + "\n" +
		"data: " + `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"input_tokens":1,"output_tokens":1}}` + "\n" +
		"data: " + `{"type":"message_stop"}` + "\n" +
		"data: [DONE]\n"
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
	}
	usage, err := a.DoResponse(c, resp, info)
	require.Nil(t, err)
	require.NotNil(t, usage)
	u, ok := usage.(*dto.Usage)
	require.True(t, ok, "got %T", usage)
	assert.Equal(t, 2, u.TotalTokens)
	out := w.Body.String()
	assert.Contains(t, out, "response.created")
	assert.Contains(t, out, "response.output_text.delta")
	assert.Contains(t, out, "hi")
	assert.Contains(t, out, "response.completed")
}

func TestAdaptorRerankSGLang(t *testing.T) {
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/rerank",
				UpstreamPath: "https://example.com/rerank",
				Converter:    dto.AdvancedCustomConverterSGLangRerank,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "reranker", "reranker", "/v1/rerank")
	info.RelayMode = 0
	info.RerankerInfo = &relaycommon.RerankerInfo{
		Documents:       []any{"doc0", "doc1"},
		ReturnDocuments: true,
	}
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/rerank", nil)

	// ConvertRerankRequest 直通请求本身。
	req := dto.RerankRequest{Model: "reranker", Query: "q", Documents: []any{"doc0", "doc1"}}
	got, err := a.ConvertRerankRequest(c, info.RelayMode, req)
	require.NoError(t, err)
	assert.Equal(t, req, got)

	// DoResponse 把 SGLang 数组包成 Jina 式 results 信封。
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(`[{"index":1,"score":0.9},{"index":0,"score":0.5}]`)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}
	usage, apiErr := a.DoResponse(c, resp, info)
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"index":1`)
	assert.Contains(t, w.Body.String(), `"relevance_score":0.9`)
	assert.Contains(t, w.Body.String(), "doc1")
}

func TestAdaptorGetModelListAndChannelName(t *testing.T) {
	a := &Adaptor{}
	assert.Equal(t, "advanced_custom", a.GetChannelName())
	models := a.GetModelList()
	require.NotEmpty(t, models)
	// 三子 adaptor 模型表的并集去重。
	assert.Contains(t, models, "gpt-4o")
	seen := make(map[string]struct{}, len(models))
	for _, m := range models {
		_, dup := seen[m]
		assert.False(t, dup, "duplicate model %s", m)
		seen[m] = struct{}{}
	}
}

func TestAdaptorImageNotSupported(t *testing.T) {
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/chat/completions",
				UpstreamPath: "/v1/chat/completions",
				Converter:    relayconvert.ConverterNone,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "gpt-4o", "gpt-4o", "/v1/chat/completions")
	c := testContext(t, http.MethodPost, "/v1/chat/completions")
	_, err := a.ConvertImageRequest(c, info, dto.ImageRequest{Model: "dall-e-3"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not support image requests")
}

func TestAdaptorDoResponseResponsesToGeminiStream(t *testing.T) {
	// 现成链路验证（Phase 3 先验证再决定）：responses→gemini 流式不经过
	// relayconvert 流式分发，直接走 geminiAdaptor.DoResponse →
	// GeminiResponsesStreamHandler；本测试断言该链路已通，不重写。
	cfg := &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{
			{
				IncomingPath: "/v1/responses",
				UpstreamPath: "https://example.com/v1/models/gemini-2.5-flash:generateContent",
				Converter:    relayconvert.ConverterOpenAIResponsesToGemini,
			},
		},
	}
	a := &Adaptor{}
	info := testInfo(cfg, "gemini-2.5-flash", "gemini-2.5-flash", "/v1/responses")
	info.IsStream = true
	info.RelayMode = relayconstant.RelayModeResponses

	oldStreamingTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 300
	t.Cleanup(func() { constant.StreamingTimeout = oldStreamingTimeout })

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	body := "data: " + `{"candidates":[{"content":{"role":"model","parts":[{"text":"Hello "}]}}]}` + "\n" +
		"data: " + `{"candidates":[{"content":{"role":"model","parts":[{"text":"world"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":5,"totalTokenCount":15}}` + "\n" +
		"data: [DONE]\n"
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
	}
	usage, err := a.DoResponse(c, resp, info)
	require.Nil(t, err)
	require.NotNil(t, usage)
	u, ok := usage.(*dto.Usage)
	require.True(t, ok, "got %T", usage)
	assert.Equal(t, 10, u.PromptTokens)
	assert.Equal(t, 5, u.CompletionTokens)
	assert.Equal(t, 15, u.TotalTokens)
	out := w.Body.String()
	assert.Contains(t, out, "response.created")
	assert.Contains(t, out, "response.output_text.delta")
	assert.Contains(t, out, "Hello ")
	assert.Contains(t, out, "world")
	assert.Contains(t, out, "response.completed")
}
