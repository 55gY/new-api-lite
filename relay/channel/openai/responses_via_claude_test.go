package openai

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 修前对照：OaiClaudeToResponsesHandler 在实现前不存在，本文件编译失败即为
// FAIL；实现后全部通过。adaptor 探针：responses→claude 非流式此前走
// claudeAdaptor.DoResponse，RelayFormatOpenAIResponses 下写空 body。

func TestOaiClaudeToResponsesHandlerConvertsTextAndUsage(t *testing.T) {
	c, w := testResponsesViaChatContext(t)
	body := `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-4-5","content":[{"type":"text","text":"hi"}],"stop_reason":"end_turn","usage":{"input_tokens":3,"output_tokens":2}}`
	usage, err := OaiClaudeToResponsesHandler(c, testResponsesViaChatInfo(), testResponsesViaChatResponse(body))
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

func TestOaiClaudeToResponsesHandlerConvertsToolCalls(t *testing.T) {
	c, w := testResponsesViaChatContext(t)
	body := `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-4-5","content":[{"type":"tool_use","id":"call_1","name":"get_weather","input":{"city":"Paris"}}],"stop_reason":"tool_use","usage":{"input_tokens":10,"output_tokens":5}}`
	usage, err := OaiClaudeToResponsesHandler(c, testResponsesViaChatInfo(), testResponsesViaChatResponse(body))
	require.Nil(t, err)
	require.NotNil(t, usage)
	assert.Equal(t, 15, usage.TotalTokens)
	out := w.Body.String()
	assert.Contains(t, out, `"type":"function_call"`)
	assert.Contains(t, out, "get_weather")
}

func TestOaiClaudeToResponsesHandlerEstimatesUsageWhenMissing(t *testing.T) {
	c, w := testResponsesViaChatContext(t)
	body := `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-4-5","content":[{"type":"text","text":"hello world"}],"stop_reason":"end_turn"}`
	usage, err := OaiClaudeToResponsesHandler(c, testResponsesViaChatInfo(), testResponsesViaChatResponse(body))
	require.Nil(t, err)
	require.NotNil(t, usage)
	assert.Greater(t, usage.TotalTokens, 0)
	assert.Greater(t, usage.CompletionTokens, 0)
	assert.Contains(t, w.Body.String(), "hello world")
	assert.Contains(t, w.Body.String(), `"usage"`)
}

func TestOaiClaudeToResponsesHandlerPassesUpstreamError(t *testing.T) {
	c, _ := testResponsesViaChatContext(t)
	body := `{"type":"error","error":{"type":"invalid_request_error","message":"bad model"}}`
	resp := testResponsesViaChatResponse(body)
	resp.StatusCode = http.StatusNotFound
	usage, err := OaiClaudeToResponsesHandler(c, testResponsesViaChatInfo(), resp)
	require.Nil(t, usage)
	require.NotNil(t, err)
	assert.Contains(t, err.Error(), "bad model")
}

func TestOaiClaudeToResponsesHandlerRejectsInvalidBody(t *testing.T) {
	c, _ := testResponsesViaChatContext(t)
	_, err := OaiClaudeToResponsesHandler(c, testResponsesViaChatInfo(), testResponsesViaChatResponse(`{invalid`))
	require.NotNil(t, err)

	_, err = OaiClaudeToResponsesHandler(c, testResponsesViaChatInfo(), nil)
	require.NotNil(t, err)
}

// 修前对照：OaiClaudeToResponsesStreamHandler 在实现前不存在，流式测试
// 编译失败即为 FAIL；实现后全部通过。

func TestOaiClaudeToResponsesStreamHandlerConvertsTextAndUsage(t *testing.T) {
	testResponsesViaChatStreamTimeout(t)
	c, w := testResponsesViaChatContext(t)
	resp := testResponsesViaChatStreamResponse(
		`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-4-5","usage":{"input_tokens":10,"output_tokens":0}}}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"Hello "}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"world"}}`,
		`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"input_tokens":10,"output_tokens":5}}`,
		`{"type":"message_stop"}`,
	)
	usage, err := OaiClaudeToResponsesStreamHandler(c, testResponsesViaChatInfo(), resp)
	require.Nil(t, err)
	require.NotNil(t, usage)
	assert.Equal(t, 15, usage.TotalTokens)
	assert.Equal(t, 10, usage.PromptTokens)
	assert.Equal(t, 5, usage.CompletionTokens)

	out := w.Body.String()
	assert.Contains(t, out, "response.created")
	assert.Contains(t, out, "response.output_text.delta")
	assert.Contains(t, out, "Hello ")
	assert.Contains(t, out, "world")
	assert.Contains(t, out, "response.completed")
	assert.Contains(t, out, `"total_tokens":15`)
}

func TestOaiClaudeToResponsesStreamHandlerConvertsToolCalls(t *testing.T) {
	testResponsesViaChatStreamTimeout(t)
	c, w := testResponsesViaChatContext(t)
	resp := testResponsesViaChatStreamResponse(
		`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-4-5","usage":{"input_tokens":1,"output_tokens":0}}}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"get_weather"}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"city\":"}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"\"Paris\"}"}}`,
		`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"input_tokens":1,"output_tokens":5}}`,
	)
	usage, err := OaiClaudeToResponsesStreamHandler(c, testResponsesViaChatInfo(), resp)
	require.Nil(t, err)
	require.NotNil(t, usage)
	out := w.Body.String()
	assert.Contains(t, out, "response.function_call_arguments.delta")
	assert.Contains(t, out, "response.function_call_arguments.done")
	assert.Contains(t, out, "get_weather")
	assert.Contains(t, out, "Paris")
	assert.Contains(t, out, "response.completed")
}

func TestOaiClaudeToResponsesStreamHandlerHostedToolEvents(t *testing.T) {
	testResponsesViaChatStreamTimeout(t)
	c, w := testResponsesViaChatContext(t)
	resp := testResponsesViaChatStreamResponse(
		`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-4-5","usage":{"input_tokens":1,"output_tokens":0}}}`,
		`{"type":"content_block_start","index":1,"content_block":{"type":"server_tool_use","id":"srvtoolu_1","name":"web_search"}}`,
		`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"query\":\"Paris\"}"}}`,
		`{"type":"content_block_stop","index":1}`,
		`{"type":"content_block_start","index":2,"content_block":{"type":"web_search_tool_result","tool_use_id":"srvtoolu_1","content":[]}}`,
		`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"input_tokens":1,"output_tokens":5}}`,
	)
	usage, err := OaiClaudeToResponsesStreamHandler(c, testResponsesViaChatInfo(), resp)
	require.Nil(t, err)
	require.NotNil(t, usage)
	out := w.Body.String()
	assert.Contains(t, out, "response.web_search_call.in_progress")
	assert.Contains(t, out, "response.web_search_call.searching")
	assert.Contains(t, out, "response.web_search_call.completed")
	assert.Contains(t, out, `"type":"web_search_call"`)
	assert.Contains(t, out, "response.completed")
}

func TestOaiClaudeToResponsesStreamHandlerEstimatesUsageWhenMissing(t *testing.T) {
	testResponsesViaChatStreamTimeout(t)
	c, w := testResponsesViaChatContext(t)
	resp := testResponsesViaChatStreamResponse(
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"hello world"}}`,
		`{"type":"message_delta","delta":{"stop_reason":"end_turn"}}`,
	)
	usage, err := OaiClaudeToResponsesStreamHandler(c, testResponsesViaChatInfo(), resp)
	require.Nil(t, err)
	require.NotNil(t, usage)
	assert.Greater(t, usage.TotalTokens, 0)
	assert.Greater(t, usage.CompletionTokens, 0)
	assert.Contains(t, w.Body.String(), "hello world")
	assert.Contains(t, w.Body.String(), "response.completed")
}

func TestOaiClaudeToResponsesStreamHandlerAbnormalInterruption(t *testing.T) {
	testResponsesViaChatStreamTimeout(t)
	c, w := testResponsesViaChatContext(t)
	resp := testResponsesViaChatStreamResponse(
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"Hello "}}`,
		`{invalid json`,
	)
	usage, err := OaiClaudeToResponsesStreamHandler(c, testResponsesViaChatInfo(), resp)
	require.Nil(t, usage)
	require.NotNil(t, err)
	out := w.Body.String()
	assert.Contains(t, out, "response.output_text.delta")
	assert.Contains(t, out, "response.failed")
	assert.Contains(t, out, "response.error")
}
