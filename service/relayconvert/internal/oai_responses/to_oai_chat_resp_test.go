package oairesponses

import (
	"encoding/json" // 仅作 json.RawMessage 类型引用，编解码走 common
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func responsesMessageOutput(text string) dto.ResponsesOutput {
	return dto.ResponsesOutput{
		Type: "message",
		Role: "assistant",
		Content: []dto.ResponsesOutputContent{
			{Type: "output_text", Text: text},
		},
	}
}

func TestResponsesResponseToChatBasic(t *testing.T) {
	resp := &dto.OpenAIResponsesResponse{
		ID:        "resp_1",
		Model:     "gpt-4o",
		CreatedAt: 1700000000,
		Output:    []dto.ResponsesOutput{responsesMessageOutput("hello")},
		Usage: &dto.Usage{
			InputTokens:  10,
			OutputTokens: 5,
			TotalTokens:  15,
			InputTokensDetails: &dto.InputTokenDetails{
				CachedTokens: 3,
				TextTokens:   7,
				ImageTokens:  2,
			},
			CompletionTokenDetails: dto.OutputTokenDetails{ReasoningTokens: 1, TextTokens: 4},
		},
	}
	got, usage, err := ResponsesResponseToChatCompletionsResponse(resp, "chatcmpl-1")
	require.NoError(t, err)
	assert.Equal(t, "chatcmpl-1", got.Id)
	assert.Equal(t, "chat.completion", got.Object)
	assert.Equal(t, "gpt-4o", got.Model)
	require.Len(t, got.Choices, 1)
	assert.Equal(t, "hello", got.Choices[0].Message.Content)
	assert.Equal(t, "stop", got.Choices[0].FinishReason)
	assert.Nil(t, got.Choices[0].Message.ReasoningContent)
	assert.Equal(t, 10, usage.PromptTokens)
	assert.Equal(t, 5, usage.CompletionTokens)
	assert.Equal(t, 15, usage.TotalTokens)
	assert.Equal(t, 3, usage.PromptTokensDetails.CachedTokens)
	assert.Equal(t, 7, usage.PromptTokensDetails.TextTokens)
	assert.Equal(t, 2, usage.PromptTokensDetails.ImageTokens)
	assert.Equal(t, 1, usage.CompletionTokenDetails.ReasoningTokens)
	assert.Equal(t, 4, usage.CompletionTokenDetails.TextTokens)
}

func TestResponsesResponseToChatSeparatedText(t *testing.T) {
	// 多个 message 输出之间以双换行分隔（上游 appendSeparatedText；
	// 旧实现直接拼接）。
	resp := &dto.OpenAIResponsesResponse{
		Model: "gpt-4o",
		Output: []dto.ResponsesOutput{
			responsesMessageOutput("first"),
			responsesMessageOutput("second"),
		},
	}
	got, _, err := ResponsesResponseToChatCompletionsResponse(resp, "id")
	require.NoError(t, err)
	assert.Equal(t, "first\n\nsecond", got.Choices[0].Message.Content)
	assert.Equal(t, "first\n\nsecond", ExtractOutputTextFromResponses(resp))
}

func TestResponsesResponseToChatReasoning(t *testing.T) {
	// reasoning content 优先。
	resp := &dto.OpenAIResponsesResponse{
		Model: "gpt-4o",
		Output: []dto.ResponsesOutput{
			{
				Type: "reasoning",
				Content: []dto.ResponsesOutputContent{
					{Type: "reasoning_text", Text: "thinking hard"},
				},
			},
			responsesMessageOutput("done"),
		},
	}
	got, _, err := ResponsesResponseToChatCompletionsResponse(resp, "id")
	require.NoError(t, err)
	require.NotNil(t, got.Choices[0].Message.ReasoningContent)
	assert.Equal(t, "thinking hard", *got.Choices[0].Message.ReasoningContent)
	assert.Equal(t, "thinking hard", ExtractReasoningTextFromResponses(resp))

	// content 无文本时读 summary（Phase 1 补的字段）。
	resp = &dto.OpenAIResponsesResponse{
		Model: "gpt-4o",
		Output: []dto.ResponsesOutput{
			{
				Type: "reasoning",
				Summary: []dto.ResponsesReasoningSummaryPart{
					{Type: "summary_text", Text: "summary only"},
				},
			},
			responsesMessageOutput("done"),
		},
	}
	got, _, err = ResponsesResponseToChatCompletionsResponse(resp, "id")
	require.NoError(t, err)
	require.NotNil(t, got.Choices[0].Message.ReasoningContent)
	assert.Equal(t, "summary only", *got.Choices[0].Message.ReasoningContent)
}

func TestResponsesResponseToChatToolCalls(t *testing.T) {
	// function_call 与 custom_tool_call 都转 tool_calls；文本保留
	//（上游行为；旧实现在有工具调用时清空 Content）。
	resp := &dto.OpenAIResponsesResponse{
		Model: "gpt-4o",
		Output: []dto.ResponsesOutput{
			responsesMessageOutput("checking"),
			{
				Type:      "function_call",
				CallId:    "call_1",
				Name:      "get_weather",
				Arguments: json.RawMessage(`{"city":"Paris"}`),
			},
			{
				Type:      "custom_tool_call",
				CallId:    "call_2",
				Name:      "search",
				Arguments: json.RawMessage(`{"q":"x"}`),
			},
		},
	}
	got, _, err := ResponsesResponseToChatCompletionsResponse(resp, "id")
	require.NoError(t, err)
	assert.Equal(t, "tool_calls", got.Choices[0].FinishReason)
	assert.Equal(t, "checking", got.Choices[0].Message.Content)
	toolCalls := got.Choices[0].Message.ParseToolCalls()
	require.Len(t, toolCalls, 2)
	assert.Equal(t, "call_1", toolCalls[0].ID)
	assert.Equal(t, "get_weather", toolCalls[0].Function.Name)
	assert.Equal(t, `{"city":"Paris"}`, toolCalls[0].Function.Arguments)
	assert.Equal(t, "call_2", toolCalls[1].ID)
	assert.Equal(t, "search", toolCalls[1].Function.Name)
}

func TestResponsesResponseToChatIncomplete(t *testing.T) {
	cases := []struct {
		reason string
		want   string
	}{
		{"content_filter", "content_filter"},
		{"max_output_tokens", "length"},
		{"other_reason", "length"},
	}
	for _, tc := range cases {
		resp := &dto.OpenAIResponsesResponse{
			Model:  "gpt-4o",
			Status: json.RawMessage(`"incomplete"`),
			IncompleteDetails: &dto.IncompleteDetails{
				Reason: tc.reason,
			},
			Output: []dto.ResponsesOutput{responsesMessageOutput("partial")},
		}
		got, _, err := ResponsesResponseToChatCompletionsResponse(resp, "id")
		require.NoError(t, err, "reason %s", tc.reason)
		assert.Equal(t, tc.want, got.Choices[0].FinishReason, "reason %s", tc.reason)
	}

	// 非 incomplete 状态不映射。
	resp := &dto.OpenAIResponsesResponse{
		Model:  "gpt-4o",
		Status: json.RawMessage(`"completed"`),
		Output: []dto.ResponsesOutput{responsesMessageOutput("ok")},
	}
	got, _, err := ResponsesResponseToChatCompletionsResponse(resp, "id")
	require.NoError(t, err)
	assert.Equal(t, "stop", got.Choices[0].FinishReason)
}

func TestResponsesResponseToChatAnnotationsAndUsage(t *testing.T) {
	resp := &dto.OpenAIResponsesResponse{
		Model: "gpt-4o",
		Output: []dto.ResponsesOutput{
			{
				Type: "message",
				Role: "assistant",
				Content: []dto.ResponsesOutputContent{
					{
						Type: "output_text",
						Text: "Paris is nice",
						Annotations: []any{
							map[string]any{
								"type":        "url_citation",
								"url":         "https://example.com/paris",
								"title":       "Paris",
								"start_index": float64(0),
								"end_index":   float64(5),
							},
						},
					},
				},
			},
		},
		Usage: &dto.Usage{
			InputTokens:  100,
			OutputTokens: 20,
			// TotalTokens 缺失时由 prompt+completion 推导。
			InputTokensDetails: &dto.InputTokenDetails{
				CachedTokens:         10,
				CachedCreationTokens: 5,
			},
			CompletionTokenDetails: dto.OutputTokenDetails{
				ReasoningTokens: 2,
				TextTokens:      10,
				AudioTokens:     3,
				ImageTokens:     5,
			},
			ClaudeCacheCreation5mTokens: 4,
			ClaudeCacheCreation1hTokens: 1,
			UsageSemantic:               "openai",
			UsageSource:                 "responses",
		},
	}
	got, usage, err := ResponsesResponseToChatCompletionsResponse(resp, "id")
	require.NoError(t, err)
	// url_citation 注释重组为 {type, url_citation:{...}} 形态。
	require.NotEmpty(t, got.Choices[0].Message.Annotations)
	var annotations []map[string]any
	require.NoError(t, common.Unmarshal(got.Choices[0].Message.Annotations, &annotations))
	require.Len(t, annotations, 1)
	assert.Equal(t, "url_citation", annotations[0]["type"])
	nested, ok := annotations[0]["url_citation"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "https://example.com/paris", nested["url"])

	assert.Equal(t, 120, usage.TotalTokens)
	assert.Equal(t, 10, usage.PromptTokensDetails.CachedTokens)
	assert.Equal(t, 5, usage.PromptTokensDetails.CachedCreationTokens)
	assert.Equal(t, 2, usage.CompletionTokenDetails.ReasoningTokens)
	assert.Equal(t, 10, usage.CompletionTokenDetails.TextTokens)
	assert.Equal(t, 3, usage.CompletionTokenDetails.AudioTokens)
	assert.Equal(t, 5, usage.CompletionTokenDetails.ImageTokens)
	assert.Equal(t, 4, usage.ClaudeCacheCreation5mTokens)
	assert.Equal(t, 1, usage.ClaudeCacheCreation1hTokens)
	assert.Equal(t, "openai", usage.UsageSemantic)
	assert.Equal(t, "responses", usage.UsageSource)
}

func TestResponsesResponseToChatNil(t *testing.T) {
	_, _, err := ResponsesResponseToChatCompletionsResponse(nil, "id")
	require.Error(t, err)
	assert.Equal(t, "", ExtractOutputTextFromResponses(nil))
	assert.Equal(t, "", ExtractReasoningTextFromResponses(nil))
}
