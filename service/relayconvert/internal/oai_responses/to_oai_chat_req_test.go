package oairesponses

import (
	"encoding/json" // 仅作 json.RawMessage 类型引用，编解码走 common
	"testing"

	"github.com/55gY/new-api-lite/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func responsesRequest(model string, input json.RawMessage) *dto.OpenAIResponsesRequest {
	return &dto.OpenAIResponsesRequest{Model: model, Input: input}
}

func TestResponsesRequestToChatInstructionsAndScalarInput(t *testing.T) {
	temperature := 0.7
	topP := 0.9
	maxOutputTokens := uint(100)
	req := &dto.OpenAIResponsesRequest{
		Model:           "gpt-4o",
		Instructions:    json.RawMessage(`"Be helpful"`),
		Input:           json.RawMessage(`"hello"`),
		Temperature:     &temperature,
		TopP:            &topP,
		MaxOutputTokens: &maxOutputTokens,
		Reasoning:       &dto.Reasoning{Effort: "high"},
		EnableThinking:  json.RawMessage(`true`),
		ServiceTier:     "flex",
	}
	got, err := ResponsesRequestToChatCompletionsRequest(nil, req)
	require.NoError(t, err)
	assert.Equal(t, "gpt-4o", got.Model)
	require.Len(t, got.Messages, 2)
	assert.Equal(t, "system", got.Messages[0].Role)
	assert.Equal(t, "Be helpful", got.Messages[0].Content)
	assert.Equal(t, "user", got.Messages[1].Role)
	assert.Equal(t, "hello", got.Messages[1].Content)
	require.NotNil(t, got.Temperature)
	assert.Equal(t, 0.7, *got.Temperature)
	require.NotNil(t, got.TopP)
	assert.Equal(t, 0.9, *got.TopP)
	require.NotNil(t, got.MaxCompletionTokens)
	assert.Equal(t, uint(100), *got.MaxCompletionTokens)
	assert.Equal(t, "high", got.ReasoningEffort)
	assert.Equal(t, json.RawMessage(`true`), got.EnableThinking)
	assert.Equal(t, json.RawMessage(`"flex"`), got.ServiceTier)
}

func TestResponsesRequestToChatMessageArrayWithToolCalls(t *testing.T) {
	req := responsesRequest("gpt-4o", json.RawMessage(`[
		{"role":"user","content":"weather in Paris?"},
		{"role":"assistant","content":[{"type":"output_text","text":"checking"}]},
		{"type":"function_call","call_id":"call_1","name":"get_weather","arguments":"{\"city\":\"Paris\"}"},
		{"type":"function_call_output","call_id":"call_1","output":"sunny, 21C"},
		{"role":"user","content":"thanks"}
	]`))
	got, err := ResponsesRequestToChatCompletionsRequest(nil, req)
	require.NoError(t, err)
	require.Len(t, got.Messages, 4)
	assert.Equal(t, "user", got.Messages[0].Role)
	assert.Equal(t, "weather in Paris?", got.Messages[0].Content)
	assert.Equal(t, "assistant", got.Messages[1].Role)
	assert.Equal(t, "checking", got.Messages[1].Content)
	toolCalls := got.Messages[1].ParseToolCalls()
	require.Len(t, toolCalls, 1)
	assert.Equal(t, "call_1", toolCalls[0].ID)
	assert.Equal(t, "get_weather", toolCalls[0].Function.Name)
	assert.Equal(t, `{"city":"Paris"}`, toolCalls[0].Function.Arguments)
	assert.Equal(t, "tool", got.Messages[2].Role)
	assert.Equal(t, "call_1", got.Messages[2].ToolCallId)
	assert.Equal(t, "sunny, 21C", got.Messages[2].Content)
	assert.Equal(t, "user", got.Messages[3].Role)
	assert.Equal(t, "thanks", got.Messages[3].Content)
}

func TestResponsesRequestToChatOnlyFunctionCallCreatesAssistant(t *testing.T) {
	req := responsesRequest("gpt-4o", json.RawMessage(`[
		{"type":"function_call","call_id":"call_1","name":"get_weather","arguments":"{}"}
	]`))
	got, err := ResponsesRequestToChatCompletionsRequest(nil, req)
	require.NoError(t, err)
	require.Len(t, got.Messages, 1)
	assert.Equal(t, "assistant", got.Messages[0].Role)
	require.Len(t, got.Messages[0].ParseToolCalls(), 1)
}

func TestResponsesRequestToChatToolsToolChoiceAndTextFormat(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model:      "gpt-4o",
		Input:      json.RawMessage(`"hi"`),
		Tools:      json.RawMessage(`[{"type":"function","name":"get_weather","description":"weather","parameters":{"type":"object","properties":{"city":{"type":"string"}}}}]`),
		ToolChoice: json.RawMessage(`{"type":"function","name":"get_weather"}`),
		Text:       json.RawMessage(`{"format":{"type":"json_schema","name":"answer","schema":{"type":"object"}}}`),
	}
	got, err := ResponsesRequestToChatCompletionsRequest(nil, req)
	require.NoError(t, err)
	require.Len(t, got.Tools, 1)
	assert.Equal(t, "function", got.Tools[0].Type)
	assert.Equal(t, "get_weather", got.Tools[0].Function.Name)
	assert.Equal(t, "weather", got.Tools[0].Function.Description)
	assert.Contains(t, string(got.Tools[0].Function.Parameters.(json.RawMessage)), `"city"`)
	choice, ok := got.ToolChoice.(map[string]any)
	require.True(t, ok, "got %T", got.ToolChoice)
	assert.Equal(t, "function", choice["type"])
	require.NotNil(t, got.ResponseFormat)
	assert.Equal(t, "json_schema", got.ResponseFormat.Type)
	assert.Contains(t, string(got.ResponseFormat.JsonSchema), `"answer"`)
}

func TestResponsesRequestToChatCustomToolCall(t *testing.T) {
	req := responsesRequest("gpt-4o", json.RawMessage(`[
		{"type":"custom_tool_call","call_id":"call_9","name":"search","input":"{\"q\":\"x\"}"},
		{"type":"custom_tool_call_output","call_id":"call_9","output":"found"}
	]`))
	got, err := ResponsesRequestToChatCompletionsRequest(nil, req)
	require.NoError(t, err)
	require.Len(t, got.Messages, 2)
	toolCalls := got.Messages[0].ParseToolCalls()
	require.Len(t, toolCalls, 1)
	assert.Equal(t, "search", toolCalls[0].Function.Name)
	assert.JSONEq(t, `{"input":"{\"q\":\"x\"}"}`, toolCalls[0].Function.Arguments)
	assert.Equal(t, "tool", got.Messages[1].Role)
	assert.Equal(t, "found", got.Messages[1].Content)
}

func TestResponsesRequestToChatRejectsNamelessCustomToolCall(t *testing.T) {
	req := responsesRequest("gpt-4o", json.RawMessage(`[
		{"type":"custom_tool_call","call_id":"call_9","input":"{}"}
	]`))
	_, err := ResponsesRequestToChatCompletionsRequest(nil, req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing name")
}

func TestResponsesRequestToChatRejectsStatefulFields(t *testing.T) {
	for name, mutate := range map[string]func(*dto.OpenAIResponsesRequest){
		"previous_response_id": func(r *dto.OpenAIResponsesRequest) { r.PreviousResponseID = "resp_1" },
		"conversation":         func(r *dto.OpenAIResponsesRequest) { r.Conversation = json.RawMessage(`"conv_1"`) },
		"prompt":               func(r *dto.OpenAIResponsesRequest) { r.Prompt = json.RawMessage(`{"id":"pmpt_1"}`) },
		"context_management":   func(r *dto.OpenAIResponsesRequest) { r.ContextManagement = json.RawMessage(`{}`) },
	} {
		req := responsesRequest("gpt-4o", json.RawMessage(`"hi"`))
		mutate(req)
		_, err := ResponsesRequestToChatCompletionsRequest(nil, req)
		require.Error(t, err, name)
		assert.Contains(t, err.Error(), name)
	}
}

func TestResponsesRequestToChatRejectsMissingModelAndNil(t *testing.T) {
	_, err := ResponsesRequestToChatCompletionsRequest(nil, responsesRequest("", json.RawMessage(`"hi"`)))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "model is required")

	_, err = ResponsesRequestToChatCompletionsRequest(nil, nil)
	require.Error(t, err)
}

func TestResponsesRequestToChatPenalties(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model:             "gpt-4o",
		Input:             json.RawMessage(`"hi"`),
		FrequencyPenalty:  json.RawMessage(`0.5`),
		PresencePenalty:   json.RawMessage(`-0.2`),
		ParallelToolCalls: json.RawMessage(`false`),
		PromptCacheKey:    json.RawMessage(`"key-1"`),
	}
	got, err := ResponsesRequestToChatCompletionsRequest(nil, req)
	require.NoError(t, err)
	require.NotNil(t, got.FrequencyPenalty)
	assert.Equal(t, 0.5, *got.FrequencyPenalty)
	require.NotNil(t, got.PresencePenalty)
	assert.Equal(t, -0.2, *got.PresencePenalty)
	require.NotNil(t, got.ParallelTooCalls)
	assert.False(t, *got.ParallelTooCalls)
	assert.Equal(t, "key-1", got.PromptCacheKey)
}

func TestResponsesRequestToChatRejectsMalformedPenalty(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model:            "gpt-4o",
		Input:            json.RawMessage(`"hi"`),
		FrequencyPenalty: json.RawMessage(`"high"`),
	}
	_, err := ResponsesRequestToChatCompletionsRequest(nil, req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "frequency_penalty")
}

func TestResponsesRequestToChatMultimodalInput(t *testing.T) {
	req := responsesRequest("gpt-4o", json.RawMessage(`[
		{"role":"user","content":[
			{"type":"input_text","text":"what is this?"},
			{"type":"input_image","image_url":"https://example.com/cat.png"}
		]}
	]`))
	got, err := ResponsesRequestToChatCompletionsRequest(nil, req)
	require.NoError(t, err)
	require.Len(t, got.Messages, 1)
	parts, ok := got.Messages[0].Content.([]any)
	require.True(t, ok, "got %T", got.Messages[0].Content)
	require.Len(t, parts, 2)
	assert.Equal(t, "text", parts[0].(map[string]any)["type"])
	assert.Equal(t, "image_url", parts[1].(map[string]any)["type"])
	imageURL, ok := parts[1].(map[string]any)["image_url"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "https://example.com/cat.png", imageURL["url"])
}

func TestResponsesRequestToChatToolOutputContentParts(t *testing.T) {
	req := responsesRequest("gpt-4o", json.RawMessage(`[
		{"type":"function_call","call_id":"call_1","name":"describe","arguments":"{}"},
		{"type":"function_call_output","call_id":"call_1","output":[
			{"type":"input_text","text":"a cat"},
			{"type":"input_image","image_url":"https://example.com/cat.png"}
		]},
		{"role":"user","content":"done"}
	]`))
	got, err := ResponsesRequestToChatCompletionsRequest(nil, req)
	require.NoError(t, err)
	// assistant(tool_calls) + tool(文本) + user(提出的图片) + user(done)
	require.Len(t, got.Messages, 4)
	assert.Equal(t, "tool", got.Messages[1].Role)
	assert.Equal(t, "a cat", got.Messages[1].Content)
	assert.Equal(t, "user", got.Messages[2].Role)
	parts, ok := got.Messages[2].Content.([]any)
	require.True(t, ok, "got %T", got.Messages[2].Content)
	require.Len(t, parts, 1)
	assert.Equal(t, "image_url", parts[0].(map[string]any)["type"])
	assert.Equal(t, "user", got.Messages[3].Role)
}

func TestResponsesRequestToChatInputFileWithoutSourceErrors(t *testing.T) {
	// lite 无转换诊断通道：无 file_data/file_url/file_id 的 input_file
	// 直接报错，不静默丢弃。
	req := responsesRequest("gpt-4o", json.RawMessage(`[
		{"role":"user","content":[{"type":"input_file","filename":"a.txt"}]}
	]`))
	_, err := ResponsesRequestToChatCompletionsRequest(nil, req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "input_file")
}

func TestResponsesRequestToChatInputFileByIDPassesThrough(t *testing.T) {
	req := responsesRequest("gpt-4o", json.RawMessage(`[
		{"role":"user","content":[{"type":"input_file","file_id":"file_1","filename":"a.pdf"}]}
	]`))
	got, err := ResponsesRequestToChatCompletionsRequest(nil, req)
	require.NoError(t, err)
	require.Len(t, got.Messages, 1)
	parts, ok := got.Messages[0].Content.([]any)
	require.True(t, ok, "got %T", got.Messages[0].Content)
	require.Len(t, parts, 1)
	assert.Equal(t, "file", parts[0].(map[string]any)["type"])
	file, ok := parts[0].(map[string]any)["file"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "file_1", file["file_id"])
}
