package openai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/55gY/new-api-lite/constant"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 修前对照：OaiChatToResponsesHandler 在实现前不存在，本文件编译失败即为
// FAIL；实现后全部通过。

func testResponsesViaChatContext(t *testing.T) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	return c, w
}

func testResponsesViaChatInfo() *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "gpt-4o",
		},
	}
}

func testResponsesViaChatResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}
}

func TestOaiChatToResponsesHandlerConvertsTextAndUsage(t *testing.T) {
	c, w := testResponsesViaChatContext(t)
	body := `{"id":"chatcmpl-1","object":"chat.completion","created":1,"model":"gpt-4o","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`
	usage, err := OaiChatToResponsesHandler(c, testResponsesViaChatInfo(), testResponsesViaChatResponse(body))
	require.Nil(t, err)
	require.NotNil(t, usage)
	assert.Equal(t, 5, usage.TotalTokens)
	assert.Equal(t, 3, usage.PromptTokens)
	assert.Equal(t, 2, usage.CompletionTokens)

	out := w.Body.String()
	assert.Contains(t, out, `"object":"response"`)
	assert.Contains(t, out, `"status":"completed"`)
	assert.Contains(t, out, "hi")
	assert.Contains(t, out, `"total_tokens":5`)
}

func TestOaiChatToResponsesHandlerConvertsToolCalls(t *testing.T) {
	c, w := testResponsesViaChatContext(t)
	body := `{"id":"chatcmpl-1","object":"chat.completion","created":1,"model":"gpt-4o","choices":[{"index":0,"message":{"role":"assistant","content":"","tool_calls":[{"id":"call_1","type":"function","function":{"name":"get_weather","arguments":"{\"city\":\"Paris\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`
	usage, err := OaiChatToResponsesHandler(c, testResponsesViaChatInfo(), testResponsesViaChatResponse(body))
	require.Nil(t, err)
	require.NotNil(t, usage)
	assert.Equal(t, 15, usage.TotalTokens)
	out := w.Body.String()
	assert.Contains(t, out, `"type":"function_call"`)
	assert.Contains(t, out, "get_weather")
}

func TestOaiChatToResponsesHandlerEstimatesUsageWhenMissing(t *testing.T) {
	c, w := testResponsesViaChatContext(t)
	body := `{"id":"chatcmpl-1","object":"chat.completion","created":1,"model":"gpt-4o","choices":[{"index":0,"message":{"role":"assistant","content":"hello world"},"finish_reason":"stop"}]}`
	usage, err := OaiChatToResponsesHandler(c, testResponsesViaChatInfo(), testResponsesViaChatResponse(body))
	require.Nil(t, err)
	require.NotNil(t, usage)
	assert.Greater(t, usage.TotalTokens, 0)
	assert.Greater(t, usage.CompletionTokens, 0)
	assert.Contains(t, w.Body.String(), "hello world")
	assert.Contains(t, w.Body.String(), `"usage"`)
}

func TestOaiChatToResponsesHandlerPassesUpstreamError(t *testing.T) {
	c, _ := testResponsesViaChatContext(t)
	body := `{"error":{"message":"bad model","type":"invalid_request_error","code":"model_not_found"}}`
	resp := testResponsesViaChatResponse(body)
	resp.StatusCode = http.StatusNotFound
	usage, err := OaiChatToResponsesHandler(c, testResponsesViaChatInfo(), resp)
	require.Nil(t, usage)
	require.NotNil(t, err)
	assert.Contains(t, err.Error(), "bad model")
}

func TestOaiChatToResponsesHandlerRejectsInvalidBody(t *testing.T) {
	c, _ := testResponsesViaChatContext(t)
	_, err := OaiChatToResponsesHandler(c, testResponsesViaChatInfo(), testResponsesViaChatResponse(`{invalid`))
	require.NotNil(t, err)

	_, err = OaiChatToResponsesHandler(c, testResponsesViaChatInfo(), nil)
	require.NotNil(t, err)
}

// 修前对照：OaiChatToResponsesStreamHandler 在实现前不存在，流式测试编译
// 失败即为 FAIL；实现后全部通过。

func testResponsesViaChatStreamTimeout(t *testing.T) {
	t.Helper()
	oldStreamingTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 300
	t.Cleanup(func() { constant.StreamingTimeout = oldStreamingTimeout })
}

func testResponsesViaChatStreamResponse(lines ...string) *http.Response {
	body := ""
	for _, line := range lines {
		body += "data: " + line + "\n"
	}
	body += "data: [DONE]\n"
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
	}
}

func TestOaiChatToResponsesStreamHandlerConvertsTextAndUsage(t *testing.T) {
	testResponsesViaChatStreamTimeout(t)
	c, w := testResponsesViaChatContext(t)
	resp := testResponsesViaChatStreamResponse(
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{"role":"assistant","content":"Hello "}}]}`,
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{"content":"world"}}]}`,
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`,
	)
	usage, err := OaiChatToResponsesStreamHandler(c, testResponsesViaChatInfo(), resp)
	require.Nil(t, err)
	require.NotNil(t, usage)
	assert.Equal(t, 5, usage.TotalTokens)
	assert.Equal(t, 3, usage.PromptTokens)
	assert.Equal(t, 2, usage.CompletionTokens)

	out := w.Body.String()
	assert.Contains(t, out, "response.created")
	assert.Contains(t, out, "response.output_text.delta")
	assert.Contains(t, out, "Hello ")
	assert.Contains(t, out, "world")
	assert.Contains(t, out, "response.completed")
	assert.Contains(t, out, `"total_tokens":5`)
}

func TestOaiChatToResponsesStreamHandlerConvertsToolCalls(t *testing.T) {
	testResponsesViaChatStreamTimeout(t)
	c, w := testResponsesViaChatContext(t)
	resp := testResponsesViaChatStreamResponse(
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"get_weather","arguments":""}}]}}]}`,
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"city\":"}}]}}]}`,
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"Paris\"}"}}]}}]}`,
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
	)
	usage, err := OaiChatToResponsesStreamHandler(c, testResponsesViaChatInfo(), resp)
	require.Nil(t, err)
	require.NotNil(t, usage)
	out := w.Body.String()
	assert.Contains(t, out, "response.function_call_arguments.delta")
	assert.Contains(t, out, "response.function_call_arguments.done")
	assert.Contains(t, out, "get_weather")
	assert.Contains(t, out, "Paris")
	assert.Contains(t, out, "response.completed")
}

func TestOaiChatToResponsesStreamHandlerEstimatesUsageWhenMissing(t *testing.T) {
	testResponsesViaChatStreamTimeout(t)
	c, w := testResponsesViaChatContext(t)
	resp := testResponsesViaChatStreamResponse(
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{"content":"hello world"}}]}`,
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
	)
	usage, err := OaiChatToResponsesStreamHandler(c, testResponsesViaChatInfo(), resp)
	require.Nil(t, err)
	require.NotNil(t, usage)
	assert.Greater(t, usage.TotalTokens, 0)
	assert.Greater(t, usage.CompletionTokens, 0)
	assert.Contains(t, w.Body.String(), "hello world")
	assert.Contains(t, w.Body.String(), "response.completed")
}

func TestOaiChatToResponsesStreamHandlerAbnormalInterruption(t *testing.T) {
	testResponsesViaChatStreamTimeout(t)
	c, w := testResponsesViaChatContext(t)
	resp := testResponsesViaChatStreamResponse(
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{"content":"Hello "}}]}`,
		`{invalid json`,
	)
	usage, err := OaiChatToResponsesStreamHandler(c, testResponsesViaChatInfo(), resp)
	require.Nil(t, usage)
	require.NotNil(t, err)
	out := w.Body.String()
	assert.Contains(t, out, "response.output_text.delta")
	assert.Contains(t, out, "response.failed")
	assert.Contains(t, out, "response.error")
}

func TestOaiChatToResponsesStreamHandlerUpstreamErrorEnvelope(t *testing.T) {
	testResponsesViaChatStreamTimeout(t)
	c, w := testResponsesViaChatContext(t)
	resp := testResponsesViaChatStreamResponse(
		`{"error":{"message":"bad model","type":"invalid_request_error","code":"model_not_found"}}`,
	)
	usage, err := OaiChatToResponsesStreamHandler(c, testResponsesViaChatInfo(), resp)
	require.Nil(t, usage)
	require.NotNil(t, err)
	assert.Contains(t, err.Error(), "bad model")
	assert.Contains(t, w.Body.String(), "response.failed")
}
