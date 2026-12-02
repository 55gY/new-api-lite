package oairesponses

import (
	"encoding/json" // 仅作 json.RawMessage 类型引用，编解码走 common
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResponsesResponseToClaudeBasic(t *testing.T) {
	resp := &dto.OpenAIResponsesResponse{
		ID:    "resp_1",
		Model: "claude-sonnet-4-5",
		Output: []dto.ResponsesOutput{
			responsesMessageOutput("hello"),
		},
		Usage: &dto.Usage{
			InputTokens:  10,
			OutputTokens: 5,
			TotalTokens:  15,
		},
	}
	got, usage, err := ResponsesResponseToClaudeMessagesResponse(resp)
	require.NoError(t, err)
	assert.Equal(t, "resp_1", got.Id)
	assert.Equal(t, "message", got.Type)
	assert.Equal(t, "assistant", got.Role)
	assert.Equal(t, "claude-sonnet-4-5", got.Model)
	assert.Equal(t, "end_turn", got.StopReason)
	require.Len(t, got.Content, 1)
	assert.Equal(t, "text", got.Content[0].Type)
	require.NotNil(t, got.Content[0].Text)
	assert.Equal(t, "hello", *got.Content[0].Text)
	require.NotNil(t, got.Usage)
	assert.Equal(t, 10, got.Usage.InputTokens)
	assert.Equal(t, 5, got.Usage.OutputTokens)
	assert.Equal(t, 10, usage.PromptTokens)
	assert.Equal(t, 5, usage.CompletionTokens)
}

func TestResponsesResponseToClaudeReasoning(t *testing.T) {
	// reasoning content 优先；无 content 文本时读 summary。
	resp := &dto.OpenAIResponsesResponse{
		Model: "claude-sonnet-4-5",
		Output: []dto.ResponsesOutput{
			{
				Type: "reasoning",
				Content: []dto.ResponsesOutputContent{
					{Type: "reasoning_text", Text: "thinking hard"},
				},
			},
			{
				Type: "reasoning",
				Summary: []dto.ResponsesReasoningSummaryPart{
					{Type: "summary_text", Text: "summary only"},
				},
			},
			responsesMessageOutput("done"),
		},
	}
	got, _, err := ResponsesResponseToClaudeMessagesResponse(resp)
	require.NoError(t, err)
	require.Len(t, got.Content, 3)
	assert.Equal(t, "thinking", got.Content[0].Type)
	require.NotNil(t, got.Content[0].Thinking)
	assert.Equal(t, "thinking hard", *got.Content[0].Thinking)
	assert.Equal(t, "thinking", got.Content[1].Type)
	require.NotNil(t, got.Content[1].Thinking)
	assert.Equal(t, "summary only", *got.Content[1].Thinking)
	assert.Equal(t, "text", got.Content[2].Type)
}

func TestResponsesResponseToClaudeToolCalls(t *testing.T) {
	resp := &dto.OpenAIResponsesResponse{
		Model: "claude-sonnet-4-5",
		Output: []dto.ResponsesOutput{
			{
				Type:      "function_call",
				CallId:    "call_1",
				Name:      "get_weather",
				Arguments: json.RawMessage(`{"city":"Paris"}`),
			},
			{
				Type:      "custom_tool_call",
				ID:        "item_2",
				Name:      "search",
				Arguments: json.RawMessage(`not-json`),
			},
		},
	}
	got, _, err := ResponsesResponseToClaudeMessagesResponse(resp)
	require.NoError(t, err)
	assert.Equal(t, "tool_use", got.StopReason)
	require.Len(t, got.Content, 2)
	assert.Equal(t, "tool_use", got.Content[0].Type)
	assert.Equal(t, "call_1", got.Content[0].Id)
	assert.Equal(t, "get_weather", got.Content[0].Name)
	assert.Equal(t, map[string]any{"city": "Paris"}, got.Content[0].Input)
	assert.Equal(t, "tool_use", got.Content[1].Type)
	// call_id 缺失时回退到 item ID；非 JSON 参数包成 {"input": raw}。
	assert.Equal(t, "item_2", got.Content[1].Id)
	assert.Equal(t, "search", got.Content[1].Name)
	assert.Equal(t, map[string]any{"input": "not-json"}, got.Content[1].Input)
}

func TestResponsesResponseToClaudeCitations(t *testing.T) {
	// url_citation 注释转 web_search_result_location；cited_text 从
	// start/end index 截取正文；title/encrypted_index 透传。
	resp := &dto.OpenAIResponsesResponse{
		Model: "claude-sonnet-4-5",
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
								"type":            "url_citation",
								"url":             "https://example.com/paris",
								"title":           "Paris",
								"start_index":     float64(0),
								"end_index":       float64(5),
								"encrypted_index": "enc-1",
							},
							map[string]any{
								"type":    "file_citation",
								"file_id": "file-1",
							},
						},
					},
				},
			},
		},
	}
	got, _, err := ResponsesResponseToClaudeMessagesResponse(resp)
	require.NoError(t, err)
	require.Len(t, got.Content, 1)
	require.NotEmpty(t, got.Content[0].Citations)
	var citations []map[string]any
	require.NoError(t, common.Unmarshal(got.Content[0].Citations, &citations))
	// 只有 url_citation 转过来，file_citation 跳过。
	require.Len(t, citations, 1)
	assert.Equal(t, "web_search_result_location", citations[0]["type"])
	assert.Equal(t, "https://example.com/paris", citations[0]["url"])
	assert.Equal(t, "Paris", citations[0]["title"])
	assert.Equal(t, "Paris", citations[0]["cited_text"])
	assert.Equal(t, "enc-1", citations[0]["encrypted_index"])
}

func TestResponsesResponseToClaudeEmptyAndNonAssistant(t *testing.T) {
	// 空内容时补一个空 text 块；非 assistant 的 message 输出跳过。
	resp := &dto.OpenAIResponsesResponse{
		Model: "claude-sonnet-4-5",
		Output: []dto.ResponsesOutput{
			{
				Type: "message",
				Role: "user",
				Content: []dto.ResponsesOutputContent{
					{Type: "output_text", Text: "ignored"},
				},
			},
		},
	}
	got, _, err := ResponsesResponseToClaudeMessagesResponse(resp)
	require.NoError(t, err)
	require.Len(t, got.Content, 1)
	assert.Equal(t, "text", got.Content[0].Type)
	require.NotNil(t, got.Content[0].Text)
	assert.Equal(t, "", *got.Content[0].Text)
	assert.Equal(t, "end_turn", got.StopReason)
}

func TestResponsesResponseToClaudeStopReason(t *testing.T) {
	// incomplete content_filter → refusal；max_output_tokens → max_tokens。
	for _, tc := range []struct {
		reason string
		want   string
	}{
		{"content_filter", "refusal"},
		{"max_output_tokens", "max_tokens"},
	} {
		resp := &dto.OpenAIResponsesResponse{
			Model:  "claude-sonnet-4-5",
			Status: json.RawMessage(`"incomplete"`),
			IncompleteDetails: &dto.IncompleteDetails{
				Reason: tc.reason,
			},
			Output: []dto.ResponsesOutput{responsesMessageOutput("partial")},
		}
		got, _, err := ResponsesResponseToClaudeMessagesResponse(resp)
		require.NoError(t, err, "reason %s", tc.reason)
		assert.Equal(t, tc.want, got.StopReason, "reason %s", tc.reason)
	}
}

func TestResponsesResponseToClaudeUsage(t *testing.T) {
	// cache 拆分：5m/1h 经 NormalizeCacheCreationSplit；input_tokens
	// 在有 cache-write 时排除缓存读/写。
	resp := &dto.OpenAIResponsesResponse{
		Model: "claude-sonnet-4-5",
		Output: []dto.ResponsesOutput{
			responsesMessageOutput("hi"),
		},
		Usage: &dto.Usage{
			InputTokens:  100,
			OutputTokens: 20,
			InputTokensDetails: &dto.InputTokenDetails{
				CachedTokens:         20,
				CacheWriteTokens:     30,
				CachedCreationTokens: 10,
			},
			ClaudeCacheCreation5mTokens: 6,
			ClaudeCacheCreation1hTokens: 4,
		},
	}
	got, _, err := ResponsesResponseToClaudeMessagesResponse(resp)
	require.NoError(t, err)
	require.NotNil(t, got.Usage)
	// input = 100 - 20 - max(10, 30) = 50；cache creation 总量 30；
	// 5m/1h：总量 10 拆 6/4（余数 0）。
	assert.Equal(t, 50, got.Usage.InputTokens)
	assert.Equal(t, 20, got.Usage.OutputTokens)
	assert.Equal(t, 30, got.Usage.CacheCreationInputTokens)
	assert.Equal(t, 20, got.Usage.CacheReadInputTokens)
	require.NotNil(t, got.Usage.CacheCreation)
	assert.Equal(t, 6, got.Usage.CacheCreation.Ephemeral5mInputTokens)
	assert.Equal(t, 4, got.Usage.CacheCreation.Ephemeral1hInputTokens)
}

func TestResponsesResponseToClaudeNil(t *testing.T) {
	_, _, err := ResponsesResponseToClaudeMessagesResponse(nil)
	require.Error(t, err)
}
