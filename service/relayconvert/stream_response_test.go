package relayconvert

import (
	"errors"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 修前对照：ConvertStreamResponseByID 在实现前不存在，本文件编译失败
// 即为 FAIL；实现后全部通过。

func streamResponseEventTypes(events []ChatToResponsesStreamEvent) []string {
	types := make([]string, 0, len(events))
	for _, event := range events {
		types = append(types, event.Type)
	}
	return types
}

func collectStreamEvents(t *testing.T, converter StreamResponseConverter, lines ...string) []ChatToResponsesStreamEvent {
	t.Helper()
	all := make([]ChatToResponsesStreamEvent, 0)
	for _, line := range lines {
		events, err := converter.ConvertChunk(line)
		require.NoError(t, err, "line %s", line)
		all = append(all, events...)
	}
	return all
}

func TestConvertStreamResponseByIDStreamDirections(t *testing.T) {
	// 流式响应方向 3/3：responses 源头的三个方向都应建出转换器。
	for _, converter := range []string{
		ConverterOpenAIResponsesToOpenAIChat,
		ConverterOpenAIResponsesToClaudeMessages,
		ConverterOpenAIResponsesToGemini,
	} {
		got, err := ConvertStreamResponseByID(converter, "resp_1", "gpt-4o")
		require.NoError(t, err, "converter %s", converter)
		require.NotNil(t, got, "converter %s", converter)
	}

	// 非 Responses 源头与未知转换器不在流式响应分发内。
	for _, converter := range []string{
		ConverterOpenAIChatToClaudeMessages,
		ConverterClaudeMessagesToOpenAIChat,
		ConverterNone,
		"unknown_converter",
	} {
		got, err := ConvertStreamResponseByID(converter, "resp_1", "gpt-4o")
		assert.Nil(t, got, "converter %s", converter)
		require.Error(t, err, "converter %s", converter)
		assert.True(t, errors.Is(err, ErrConverterNotImplemented), "converter %s err=%v", converter, err)
	}
}

func TestChatStreamConverterNormalChunksAndUsage(t *testing.T) {
	converter, err := ConvertStreamResponseByID(ConverterOpenAIResponsesToOpenAIChat, "resp_1", "gpt-4o")
	require.NoError(t, err)

	events := collectStreamEvents(t, converter,
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{"role":"assistant","content":"Hello "}}]}`,
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{"content":"world"}}]}`,
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`,
	)
	types := streamResponseEventTypes(events)
	assert.Contains(t, types, "response.created")
	assert.Equal(t, 2, countStreamEventType(types, "response.output_text.delta"))

	final := converter.Finalize()
	require.NotEmpty(t, final)
	assert.Equal(t, "response.completed", final[len(final)-1].Type)
	completed := final[len(final)-1].Payload.Response
	require.NotNil(t, completed)
	require.Len(t, completed.Output, 1)
	assert.Equal(t, "Hello world", completed.Output[0].Content[0].Text)
	require.NotNil(t, completed.Usage)
	assert.Equal(t, 3, completed.Usage.PromptTokens)
	assert.Equal(t, 2, completed.Usage.CompletionTokens)
	assert.Equal(t, 5, completed.Usage.TotalTokens)
	assert.Equal(t, "Hello world", converter.UsageText())

	// 已终结：再次 Finalize 不再发事件。
	assert.Empty(t, converter.Finalize())
}

func TestChatStreamConverterToolCallAggregation(t *testing.T) {
	converter, err := ConvertStreamResponseByID(ConverterOpenAIResponsesToOpenAIChat, "resp_1", "gpt-4o")
	require.NoError(t, err)

	events := collectStreamEvents(t, converter,
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"get_weather","arguments":""}}]}}]}`,
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"city\":"}}]}}]}`,
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"Paris\"}"}}]}}]}`,
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
	)
	types := streamResponseEventTypes(events)
	assert.Contains(t, types, "response.output_item.added")
	assert.Equal(t, 2, countStreamEventType(types, "response.function_call_arguments.delta"))
	assert.Contains(t, types, "response.function_call_arguments.done")

	final := converter.Finalize()
	require.NotEmpty(t, final)
	completed := final[len(final)-1].Payload.Response
	require.NotNil(t, completed)
	require.Len(t, completed.Output, 1)
	item := completed.Output[0]
	assert.Equal(t, "function_call", item.Type)
	assert.Equal(t, "get_weather", item.Name)
	assert.Equal(t, "call_1", item.CallId)
	assert.JSONEq(t, `{"city":"Paris"}`, item.ArgumentsString())
}

func TestChatStreamConverterAbnormalInterruption(t *testing.T) {
	converter, err := ConvertStreamResponseByID(ConverterOpenAIResponsesToOpenAIChat, "resp_1", "gpt-4o")
	require.NoError(t, err)

	collectStreamEvents(t, converter,
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{"content":"Hello "}}]}`,
	)
	events, err := converter.ConvertChunk(`{invalid json`)
	require.Error(t, err)
	require.NotEmpty(t, events)
	types := streamResponseEventTypes(events)
	assert.Contains(t, types, "response.failed")
	assert.Contains(t, types, "response.error")
	assert.Empty(t, converter.Finalize())
}

func TestChatStreamConverterUpstreamErrorEnvelope(t *testing.T) {
	converter, err := ConvertStreamResponseByID(ConverterOpenAIResponsesToOpenAIChat, "resp_1", "gpt-4o")
	require.NoError(t, err)

	events, err := converter.ConvertChunk(`{"error":{"message":"bad model","type":"invalid_request_error","code":"model_not_found"}}`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bad model")
	require.NotEmpty(t, events)
	assert.Contains(t, streamResponseEventTypes(events), "response.failed")
}

func TestClaudeStreamConverterNormalChunksAndUsage(t *testing.T) {
	converter, err := ConvertStreamResponseByID(ConverterOpenAIResponsesToClaudeMessages, "resp_1", "claude-sonnet-4-5")
	require.NoError(t, err)

	events := collectStreamEvents(t, converter,
		`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-4-5","usage":{"input_tokens":10,"output_tokens":0}}}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"Hello "}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"world"}}`,
		`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"input_tokens":10,"output_tokens":5}}`,
		`{"type":"message_stop"}`,
	)
	types := streamResponseEventTypes(events)
	assert.Contains(t, types, "response.created")
	assert.Equal(t, 2, countStreamEventType(types, "response.output_text.delta"))

	usage := converter.Usage()
	require.NotNil(t, usage)
	assert.Equal(t, 10, usage.PromptTokens)
	assert.Equal(t, 5, usage.CompletionTokens)
	assert.Equal(t, 15, usage.TotalTokens)

	final := converter.Finalize()
	require.NotEmpty(t, final)
	assert.Equal(t, "response.completed", final[len(final)-1].Type)
	completed := final[len(final)-1].Payload.Response
	require.NotNil(t, completed)
	require.Len(t, completed.Output, 1)
	assert.Equal(t, "Hello world", completed.Output[0].Content[0].Text)
	require.NotNil(t, completed.Usage)
	assert.Equal(t, 15, completed.Usage.TotalTokens)
}

func TestClaudeStreamConverterToolCallAggregation(t *testing.T) {
	converter, err := ConvertStreamResponseByID(ConverterOpenAIResponsesToClaudeMessages, "resp_1", "claude-sonnet-4-5")
	require.NoError(t, err)

	events := collectStreamEvents(t, converter,
		`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-4-5","usage":{"input_tokens":1,"output_tokens":0}}}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"get_weather"}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"city\":"}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"\"Paris\"}"}}`,
		`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"input_tokens":1,"output_tokens":5}}`,
	)
	types := streamResponseEventTypes(events)
	assert.Contains(t, types, "response.output_item.added")
	assert.Equal(t, 2, countStreamEventType(types, "response.function_call_arguments.delta"))

	final := converter.Finalize()
	completed := final[len(final)-1].Payload.Response
	require.NotNil(t, completed)
	require.Len(t, completed.Output, 1)
	item := completed.Output[0]
	assert.Equal(t, "function_call", item.Type)
	assert.Equal(t, "get_weather", item.Name)
	assert.Equal(t, "toolu_1", item.CallId)
	assert.JSONEq(t, `{"city":"Paris"}`, item.ArgumentsString())
}

func TestClaudeStreamConverterHostedToolEvents(t *testing.T) {
	converter, err := ConvertStreamResponseByID(ConverterOpenAIResponsesToClaudeMessages, "resp_1", "claude-sonnet-4-5")
	require.NoError(t, err)

	events := collectStreamEvents(t, converter,
		`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-4-5","usage":{"input_tokens":1,"output_tokens":0}}}`,
		`{"type":"content_block_start","index":1,"content_block":{"type":"server_tool_use","id":"srvtoolu_1","name":"web_search"}}`,
		`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"query\":\"Paris\"}"}}`,
		`{"type":"content_block_stop","index":1}`,
		`{"type":"content_block_start","index":2,"content_block":{"type":"web_search_tool_result","tool_use_id":"srvtoolu_1","content":[]}}`,
		`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"input_tokens":1,"output_tokens":5}}`,
	)
	types := streamResponseEventTypes(events)
	assert.Contains(t, types, "response.web_search_call.in_progress")
	assert.Contains(t, types, "response.web_search_call.searching")
	assert.Contains(t, types, "response.web_search_call.completed")

	final := converter.Finalize()
	completed := final[len(final)-1].Payload.Response
	require.NotNil(t, completed)
	require.Len(t, completed.Output, 1)
	assert.Equal(t, "web_search_call", completed.Output[0].Type)
	assert.Equal(t, "completed", completed.Output[0].Status)
}

func TestClaudeStreamConverterAbnormalInterruption(t *testing.T) {
	converter, err := ConvertStreamResponseByID(ConverterOpenAIResponsesToClaudeMessages, "resp_1", "claude-sonnet-4-5")
	require.NoError(t, err)

	collectStreamEvents(t, converter,
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"Hello "}}`,
	)
	events, err := converter.ConvertChunk(`{invalid json`)
	require.Error(t, err)
	require.NotEmpty(t, events)
	assert.Contains(t, streamResponseEventTypes(events), "response.failed")
}

func TestGeminiStreamConverterNormalChunksAndUsage(t *testing.T) {
	converter, err := ConvertStreamResponseByID(ConverterOpenAIResponsesToGemini, "resp_1", "gemini-2.5-flash")
	require.NoError(t, err)

	chunk1, err := common.Marshal(dto.GeminiChatResponse{
		Candidates: []dto.GeminiChatCandidate{{
			Content: dto.GeminiChatContent{
				Role:  "model",
				Parts: []dto.GeminiPart{{Text: "Hello "}},
			},
		}},
	})
	require.NoError(t, err)
	chunk2, err := common.Marshal(dto.GeminiChatResponse{
		Candidates: []dto.GeminiChatCandidate{{
			Content: dto.GeminiChatContent{
				Role:  "model",
				Parts: []dto.GeminiPart{{Text: "world"}},
			},
			FinishReason: common.GetPointer("STOP"),
		}},
		UsageMetadata: dto.GeminiUsageMetadata{
			PromptTokenCount:     10,
			CandidatesTokenCount: 5,
			TotalTokenCount:      15,
		},
	})
	require.NoError(t, err)

	events := collectStreamEvents(t, converter, string(chunk1), string(chunk2))
	types := streamResponseEventTypes(events)
	assert.Contains(t, types, "response.created")
	assert.Equal(t, 2, countStreamEventType(types, "response.output_text.delta"))

	usage := converter.Usage()
	require.NotNil(t, usage)
	assert.Equal(t, 15, usage.TotalTokens)

	final := converter.Finalize()
	require.NotEmpty(t, final)
	assert.Equal(t, "response.completed", final[len(final)-1].Type)
	completed := final[len(final)-1].Payload.Response
	require.NotNil(t, completed)
	require.Len(t, completed.Output, 1)
	assert.Equal(t, "Hello world", completed.Output[0].Content[0].Text)
}

func TestGeminiStreamConverterAbnormalInterruption(t *testing.T) {
	converter, err := ConvertStreamResponseByID(ConverterOpenAIResponsesToGemini, "resp_1", "gemini-2.5-flash")
	require.NoError(t, err)

	events, err := converter.ConvertChunk(`{invalid json`)
	require.Error(t, err)
	require.NotEmpty(t, events)
	assert.Contains(t, streamResponseEventTypes(events), "response.failed")
}

func countStreamEventType(types []string, want string) int {
	count := 0
	for _, eventType := range types {
		if eventType == want {
			count++
		}
	}
	return count
}
