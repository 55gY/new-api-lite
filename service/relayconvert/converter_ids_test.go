package relayconvert

import (
	"encoding/json" // 仅作 json.RawMessage 类型引用，marshal/unmarshal 仍走 common
	"errors"
	"testing"

	"github.com/55gY/new-api-lite/dto"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 修前对照：本文件引用的 Converter* 常量与 ConvertRequestByID 在实现前
// 不存在，go test 编译失败即为 FAIL；实现后全部通过。
// 转换函数本身不使用 gin.Context 与 RelayInfo，测试传 nil。

func TestConverterIDsMatchUpstream(t *testing.T) {
	assert.Equal(t, "none", ConverterNone)
	assert.Equal(t, "anthropic_messages_to_openai_chat_completions", ConverterClaudeMessagesToOpenAIChat)
	assert.Equal(t, "openai_chat_completions_to_anthropic_messages", ConverterOpenAIChatToClaudeMessages)
	assert.Equal(t, "openai_chat_completions_to_openai_responses", ConverterOpenAIChatToOpenAIResponses)
	assert.Equal(t, "openai_responses_to_openai_chat_completions", ConverterOpenAIResponsesToOpenAIChat)
	assert.Equal(t, "openai_responses_to_claude_messages", ConverterOpenAIResponsesToClaudeMessages)
	assert.Equal(t, "openai_responses_to_gemini_generate_content", ConverterOpenAIResponsesToGemini)
	assert.Equal(t, "gemini_generate_content_to_openai_chat_completions", ConverterGeminiContentToOpenAIChat)
	assert.Equal(t, "openai_chat_completions_to_gemini_generate_content", ConverterOpenAIChatToGeminiContent)
	assert.Equal(t, "claude_messages_to_openai_responses", ConverterClaudeMessagesToOpenAIResponses)
	assert.Equal(t, "gemini_generate_content_to_openai_responses", ConverterGeminiContentToOpenAIResponses)
}

func chatRequest() dto.GeneralOpenAIRequest {
	return dto.GeneralOpenAIRequest{
		Model:    "gpt-4o",
		Messages: []dto.Message{{Role: "user", Content: "hello"}},
	}
}

func TestConvertRequestByIDChatDirections(t *testing.T) {
	// chat -> claude
	got, err := ConvertRequestByID(nil, nil, ConverterOpenAIChatToClaudeMessages, chatRequest())
	require.NoError(t, err)
	claudeReq, ok := got.(*dto.ClaudeRequest)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, "gpt-4o", claudeReq.Model)

	// chat -> gemini
	got, err = ConvertRequestByID(nil, nil, ConverterOpenAIChatToGeminiContent, chatRequest())
	require.NoError(t, err)
	geminiReq, ok := got.(*dto.GeminiChatRequest)
	require.True(t, ok, "got %T", got)
	require.Len(t, geminiReq.Contents, 1)
	assert.Equal(t, "hello", geminiReq.Contents[0].Parts[0].Text)

	// chat -> responses
	got, err = ConvertRequestByID(nil, nil, ConverterOpenAIChatToOpenAIResponses, chatRequest())
	require.NoError(t, err)
	respReq, ok := got.(*dto.OpenAIResponsesRequest)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, "gpt-4o", respReq.Model)
}

func TestConvertRequestByIDClaudeAndGeminiDirections(t *testing.T) {
	// claude -> chat
	claudeReq := dto.ClaudeRequest{
		Model:    "claude-sonnet-4",
		Messages: []dto.ClaudeMessage{{Role: "user", Content: "hi"}},
	}
	got, err := ConvertRequestByID(nil, nil, ConverterClaudeMessagesToOpenAIChat, claudeReq)
	require.NoError(t, err)
	chatReq, ok := got.(*dto.GeneralOpenAIRequest)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, "claude-sonnet-4", chatReq.Model)

	// gemini -> chat：Gemini 请求本身不带 model，模型名取自
	// RelayInfo.UpstreamModelName（真实 adaptor 流程里总有值）；
	// info 为 nil 时转出的 chat 请求 Model 为空，这是既有转换器的行为。
	geminiReq := &dto.GeminiChatRequest{
		Contents: []dto.GeminiChatContent{{Role: "user", Parts: []dto.GeminiPart{{Text: "hi"}}}},
	}
	geminiInfo := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-2.5-flash"}}
	got, err = ConvertRequestByID(nil, geminiInfo, ConverterGeminiContentToOpenAIChat, geminiReq)
	require.NoError(t, err)
	chatReq, ok = got.(*dto.GeneralOpenAIRequest)
	require.True(t, ok, "got %T", got)
	require.NotEmpty(t, chatReq.Messages)
	assert.Equal(t, "gemini-2.5-flash", chatReq.Model)

	// claude -> responses（链式：claude -> chat -> responses）
	got, err = ConvertRequestByID(nil, nil, ConverterClaudeMessagesToOpenAIResponses, claudeReq)
	require.NoError(t, err)
	respReq, ok := got.(*dto.OpenAIResponsesRequest)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, "claude-sonnet-4", respReq.Model)

	// gemini -> responses（链式：gemini -> chat -> responses；同样需要
	// 带上游模型名的 info，否则第二步 chat->responses 会报 model is required）
	got, err = ConvertRequestByID(nil, geminiInfo, ConverterGeminiContentToOpenAIResponses, geminiReq)
	require.NoError(t, err)
	respReq, ok = got.(*dto.OpenAIResponsesRequest)
	require.True(t, ok, "got %T", got)
	assert.NotEmpty(t, respReq.Model)
}

func TestConvertRequestByIDResponsesToChat(t *testing.T) {
	// P2-3 修前对照：responses->chat 在实现前返回 ErrConverterNotImplemented，
	// 本测试失败即为 FAIL；实现后通过。
	temperature := 0.7
	req := dto.OpenAIResponsesRequest{
		Model:        "gpt-4o",
		Instructions: json.RawMessage(`"Be helpful"`),
		Input:        json.RawMessage(`"hello"`),
		Temperature:  &temperature,
	}
	got, err := ConvertRequestByID(nil, nil, ConverterOpenAIResponsesToOpenAIChat, req)
	require.NoError(t, err)
	chatReq, ok := got.(*dto.GeneralOpenAIRequest)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, "gpt-4o", chatReq.Model)
	require.Len(t, chatReq.Messages, 2)
	assert.Equal(t, "system", chatReq.Messages[0].Role)
	assert.Equal(t, "Be helpful", chatReq.Messages[0].Content)
	assert.Equal(t, "user", chatReq.Messages[1].Role)
	assert.Equal(t, "hello", chatReq.Messages[1].Content)
	require.NotNil(t, chatReq.Temperature)
	assert.Equal(t, 0.7, *chatReq.Temperature)
}

func TestConvertRequestByIDResponsesToClaude(t *testing.T) {
	// C1 第二轮 Phase 2 Step 2.1 修前对照：responses->claude 在实现前返回
	// ErrConverterNotImplemented，本测试失败即为 FAIL；实现后通过。
	maxOutputTokens := uint(50)
	req := dto.OpenAIResponsesRequest{
		Model:           "claude-sonnet-4-5",
		Instructions:    json.RawMessage(`"Be helpful"`),
		Input:           json.RawMessage(`"hello"`),
		MaxOutputTokens: &maxOutputTokens,
	}
	got, err := ConvertRequestByID(nil, nil, ConverterOpenAIResponsesToClaudeMessages, req)
	require.NoError(t, err)
	claudeReq, ok := got.(*dto.ClaudeRequest)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, "claude-sonnet-4-5", claudeReq.Model)
	require.NotNil(t, claudeReq.MaxTokens)
	assert.Equal(t, uint(50), *claudeReq.MaxTokens)
	require.Len(t, claudeReq.Messages, 1)
	assert.Equal(t, "user", claudeReq.Messages[0].Role)
	system, ok := claudeReq.System.([]dto.ClaudeMediaMessage)
	require.True(t, ok, "system %T", claudeReq.System)
	require.Len(t, system, 1)
	assert.Equal(t, "Be helpful", system[0].GetText())
}

func TestConvertRequestByIDResponsesToGemini(t *testing.T) {
	// C1 第二轮 Phase 2 Step 2.2：responses->gemini 分发接通后通过。
	// info 传真实 upstream 模型名（第一轮教训：Gemini 源头方向须传真实
	// info，否则链式到 responses 时报 model is required）。
	req := dto.OpenAIResponsesRequest{
		Model:     "gemini-2.5-flash",
		Input:     json.RawMessage(`"hello"`),
		Reasoning: &dto.Reasoning{Effort: "low"},
	}
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-2.5-flash"}}
	got, err := ConvertRequestByID(nil, info, ConverterOpenAIResponsesToGemini, req)
	require.NoError(t, err)
	geminiReq, ok := got.(*dto.GeminiChatRequest)
	require.True(t, ok, "got %T", got)
	require.Len(t, geminiReq.Contents, 1)
	assert.Equal(t, "user", geminiReq.Contents[0].Role)
	require.NotNil(t, geminiReq.GenerationConfig.ThinkingConfig)
	require.NotNil(t, geminiReq.GenerationConfig.ThinkingConfig.ThinkingBudget)
	assert.Equal(t, 4915, *geminiReq.GenerationConfig.ThinkingConfig.ThinkingBudget)
}

func TestConvertResponseByIDResponsesToChat(t *testing.T) {
	resp := dto.OpenAIResponsesResponse{
		ID:    "resp_1",
		Model: "gpt-4o",
		Output: []dto.ResponsesOutput{
			{
				Type: "message",
				Role: "assistant",
				Content: []dto.ResponsesOutputContent{
					{Type: "output_text", Text: "hi"},
				},
			},
		},
		Usage: &dto.Usage{InputTokens: 3, OutputTokens: 2, TotalTokens: 5},
	}
	got, usage, err := ConvertResponseByID(nil, ConverterOpenAIResponsesToOpenAIChat, resp, "chatcmpl-1")
	require.NoError(t, err)
	chatResp, ok := got.(*dto.OpenAITextResponse)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, "hi", chatResp.Choices[0].Message.Content)
	assert.Equal(t, "stop", chatResp.Choices[0].FinishReason)
	require.NotNil(t, usage)
	assert.Equal(t, 5, usage.TotalTokens)
}

func TestConvertResponseByIDResponsesToClaude(t *testing.T) {
	resp := dto.OpenAIResponsesResponse{
		ID:    "resp_1",
		Model: "claude-sonnet-4-5",
		Output: []dto.ResponsesOutput{
			{
				Type: "message",
				Role: "assistant",
				Content: []dto.ResponsesOutputContent{
					{Type: "output_text", Text: "hi"},
				},
			},
		},
		Usage: &dto.Usage{InputTokens: 3, OutputTokens: 2, TotalTokens: 5},
	}
	got, usage, err := ConvertResponseByID(nil, ConverterOpenAIResponsesToClaudeMessages, &resp, "")
	require.NoError(t, err)
	claudeResp, ok := got.(*dto.ClaudeResponse)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, "end_turn", claudeResp.StopReason)
	require.Len(t, claudeResp.Content, 1)
	assert.Equal(t, "hi", *claudeResp.Content[0].Text)
	require.NotNil(t, usage)
	assert.Equal(t, 5, usage.TotalTokens)
}

func TestConvertResponseByIDNotImplemented(t *testing.T) {
	resp := dto.OpenAIResponsesResponse{Model: "gpt-4o"}
	// 非 Responses 源头方向与流式方向不在本分发内。
	for _, converter := range []string{
		ConverterOpenAIChatToClaudeMessages,
		ConverterOpenAIResponsesToGemini,
		ConverterNone,
		"unknown_converter",
	} {
		got, usage, err := ConvertResponseByID(nil, converter, resp, "id")
		assert.Nil(t, got, "converter %s", converter)
		assert.Nil(t, usage, "converter %s", converter)
		require.Error(t, err, "converter %s", converter)
		assert.True(t, errors.Is(err, ErrConverterNotImplemented), "converter %s err=%v", converter, err)
	}

	// 类型不对时返回类型错误（不是未实现错误）。
	_, _, err := ConvertResponseByID(nil, ConverterOpenAIResponsesToOpenAIChat, "not-a-response", "id")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "not implemented")
}

func TestConvertRequestByIDResponsesSourceNotImplemented(t *testing.T) {
	// 请求方向 10/10 已全部落地（responses->gemini 在第二轮 Step 2.2
	// 完成）；本测试保留作哨兵：以 Responses 为源头的转换器都不应再
	// 返回 ErrConverterNotImplemented。
	respReq := dto.OpenAIResponsesRequest{Model: "gpt-4o"}
	for _, converter := range []string{
		ConverterOpenAIResponsesToClaudeMessages,
		ConverterOpenAIResponsesToGemini,
		ConverterOpenAIResponsesToOpenAIChat,
	} {
		_, err := ConvertRequestByID(nil, nil, converter, respReq)
		require.NoError(t, err, "converter %s", converter)
	}
}

func TestConvertRequestByIDNonePassthrough(t *testing.T) {
	req := chatRequest()
	for _, converter := range []string{ConverterNone, "", "  none  "} {
		got, err := ConvertRequestByID(nil, nil, converter, req)
		require.NoError(t, err, "converter %q", converter)
		assert.Equal(t, req, got, "converter %q", converter)
	}
	// 非 chat 请求同样直通。
	claudeReq := dto.ClaudeRequest{Model: "claude-sonnet-4"}
	got, err := ConvertRequestByID(nil, nil, ConverterNone, claudeReq)
	require.NoError(t, err)
	assert.Equal(t, claudeReq, got)
}

func TestConvertRequestByIDErrors(t *testing.T) {
	// 未注册的转换器。
	_, err := ConvertRequestByID(nil, nil, "bogus_converter", chatRequest())
	require.Error(t, err)
	assert.False(t, errors.Is(err, ErrConverterNotImplemented))

	// dto 层允许、但不是请求转换器的 rerank 转换器：mini 分发不接。
	_, err = ConvertRequestByID(nil, nil, "jina_rerank_to_sglang", chatRequest())
	require.Error(t, err)
	assert.False(t, errors.Is(err, ErrConverterNotImplemented))

	// 请求类型与转换器方向不匹配。
	_, err = ConvertRequestByID(nil, nil, ConverterOpenAIChatToClaudeMessages, dto.ClaudeRequest{Model: "x"})
	require.Error(t, err)
	_, err = ConvertRequestByID(nil, nil, ConverterClaudeMessagesToOpenAIChat, chatRequest())
	require.Error(t, err)
}
