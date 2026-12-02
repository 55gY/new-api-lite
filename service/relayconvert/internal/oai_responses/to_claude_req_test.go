package oairesponses

import (
	"encoding/base64"
	"encoding/json" // 仅作 json.RawMessage 类型引用，编解码走 common
	"strings"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	relaymedia "github.com/55gY/new-api-lite/service/relayconvert/internal/media"
	"github.com/55gY/new-api-lite/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 修前对照：本文件引用的 ResponsesRequestToClaudeMessages 在实现前不存在，
// go test 编译失败即为 FAIL；实现后全部通过。

func claudeTextParts(t *testing.T, content any) []dto.ClaudeMediaMessage {
	t.Helper()
	return claudeMessageContentParts(content)
}

func TestResponsesRequestToClaudeBasic(t *testing.T) {
	temperature := 0.7
	topP := 0.9
	maxOutputTokens := uint(100)
	req := &dto.OpenAIResponsesRequest{
		Model:           "claude-sonnet-4-5",
		Instructions:    json.RawMessage(`"Be helpful"`),
		Input:           json.RawMessage(`"hello"`),
		Temperature:     &temperature,
		TopP:            &topP,
		MaxOutputTokens: &maxOutputTokens,
	}
	got, err := ResponsesRequestToClaudeMessages(nil, req)
	require.NoError(t, err)
	assert.Equal(t, "claude-sonnet-4-5", got.Model)
	require.NotNil(t, got.Temperature)
	assert.Equal(t, 0.7, *got.Temperature)
	require.NotNil(t, got.TopP)
	assert.Equal(t, 0.9, *got.TopP)
	require.NotNil(t, got.MaxTokens)
	assert.Equal(t, uint(100), *got.MaxTokens)
	require.Len(t, got.Messages, 1)
	assert.Equal(t, "user", got.Messages[0].Role)
	parts := claudeTextParts(t, got.Messages[0].Content)
	require.Len(t, parts, 1)
	assert.Equal(t, "text", parts[0].Type)
	assert.Equal(t, "hello", parts[0].GetText())
	system, ok := got.System.([]dto.ClaudeMediaMessage)
	require.True(t, ok, "system %T", got.System)
	require.Len(t, system, 1)
	assert.Equal(t, "Be helpful", system[0].GetText())
}

func TestResponsesRequestToClaudeReasoningEffort(t *testing.T) {
	// effort → manual thinking 映射表（与 lite 的 chat→claude 表一致，
	// minimal 取 Claude 最小 budget 1024，xhigh/max 钳制到表最大值 4096）。
	cases := []struct {
		effort string
		budget int
	}{
		{"minimal", 1024},
		{"low", 1280},
		{"medium", 2048},
		{"high", 4096},
		{"xhigh", 4096},
		{"max", 4096},
	}
	for _, tc := range cases {
		req := responsesRequest("claude-sonnet-4-5", json.RawMessage(`"hi"`))
		req.Reasoning = &dto.Reasoning{Effort: tc.effort}
		got, err := ResponsesRequestToClaudeMessages(nil, req)
		require.NoError(t, err, "effort %s", tc.effort)
		require.NotNil(t, got.Thinking, "effort %s", tc.effort)
		assert.Equal(t, "enabled", got.Thinking.Type, "effort %s", tc.effort)
		require.NotNil(t, got.Thinking.BudgetTokens, "effort %s", tc.effort)
		assert.Equal(t, tc.budget, *got.Thinking.BudgetTokens, "effort %s", tc.effort)
	}

	// effort none → disabled；Summary 非空 → Display summarized。
	req := responsesRequest("claude-sonnet-4-5", json.RawMessage(`"hi"`))
	req.Reasoning = &dto.Reasoning{Effort: "none"}
	got, err := ResponsesRequestToClaudeMessages(nil, req)
	require.NoError(t, err)
	require.NotNil(t, got.Thinking)
	assert.Equal(t, "disabled", got.Thinking.Type)

	req = responsesRequest("claude-sonnet-4-5", json.RawMessage(`"hi"`))
	req.Reasoning = &dto.Reasoning{Effort: "high", Summary: "detailed"}
	got, err = ResponsesRequestToClaudeMessages(nil, req)
	require.NoError(t, err)
	require.NotNil(t, got.Thinking)
	assert.Equal(t, "enabled", got.Thinking.Type)
	assert.Equal(t, "summarized", got.Thinking.Display)

	// 未知 effort 报错，不静默丢弃。
	req = responsesRequest("claude-sonnet-4-5", json.RawMessage(`"hi"`))
	req.Reasoning = &dto.Reasoning{Effort: "turbo"}
	_, err = ResponsesRequestToClaudeMessages(nil, req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported reasoning effort")
}

func TestResponsesRequestToClaudeMaxTokensRaisedForThinking(t *testing.T) {
	// 显式小 MaxOutputTokens + thinking：抬到 max(1280, budget+1)。
	maxOutputTokens := uint(100)
	req := responsesRequest("claude-sonnet-4-5", json.RawMessage(`"hi"`))
	req.MaxOutputTokens = &maxOutputTokens
	req.Reasoning = &dto.Reasoning{Effort: "high"}
	got, err := ResponsesRequestToClaudeMessages(nil, req)
	require.NoError(t, err)
	require.NotNil(t, got.MaxTokens)
	assert.Equal(t, uint(4097), *got.MaxTokens)

	// 不给 MaxOutputTokens 时走默认 8192，不触发抬升。
	req = responsesRequest("claude-sonnet-4-5", json.RawMessage(`"hi"`))
	req.Reasoning = &dto.Reasoning{Effort: "high"}
	got, err = ResponsesRequestToClaudeMessages(nil, req)
	require.NoError(t, err)
	require.NotNil(t, got.MaxTokens)
	assert.Equal(t, uint(8192), *got.MaxTokens)
}

func TestResponsesRequestToClaudeToolsAndToolChoice(t *testing.T) {
	req := responsesRequest("claude-sonnet-4-5", json.RawMessage(`"hi"`))
	req.Tools = json.RawMessage(`[{"type":"function","name":"get_weather","description":"weather","parameters":{"type":"object","properties":{"city":{"type":"string"}}}}]`)
	req.ToolChoice = json.RawMessage(`{"type":"function","name":"get_weather"}`)
	req.ParallelToolCalls = json.RawMessage(`false`)
	got, err := ResponsesRequestToClaudeMessages(nil, req)
	require.NoError(t, err)
	tools, ok := got.Tools.([]any)
	require.True(t, ok, "tools %T", got.Tools)
	require.Len(t, tools, 1)
	tool, ok := tools[0].(*dto.Tool)
	require.True(t, ok, "tool %T", tools[0])
	assert.Equal(t, "get_weather", tool.Name)
	assert.Equal(t, "weather", tool.Description)
	require.NotNil(t, tool.InputSchema["properties"])
	choice, ok := got.ToolChoice.(*dto.ClaudeToolChoice)
	require.True(t, ok, "tool choice %T", got.ToolChoice)
	assert.Equal(t, "tool", choice.Type)
	assert.Equal(t, "get_weather", choice.Name)
	require.NotNil(t, choice.DisableParallelToolUse)
	assert.True(t, *choice.DisableParallelToolUse)

	// 字符串 tool_choice + 无 parallel_tool_calls。
	req = responsesRequest("claude-sonnet-4-5", json.RawMessage(`"hi"`))
	req.ToolChoice = json.RawMessage(`"auto"`)
	got, err = ResponsesRequestToClaudeMessages(nil, req)
	require.NoError(t, err)
	choice, ok = got.ToolChoice.(*dto.ClaudeToolChoice)
	require.True(t, ok, "tool choice %T", got.ToolChoice)
	assert.Equal(t, "auto", choice.Type)
	assert.Nil(t, choice.DisableParallelToolUse)
}

func TestResponsesRequestToClaudeMessageArrayWithToolCalls(t *testing.T) {
	req := responsesRequest("claude-sonnet-4-5", json.RawMessage(`[
		{"role":"user","content":"weather in Paris?"},
		{"role":"assistant","content":[{"type":"output_text","text":"checking"}]},
		{"type":"function_call","call_id":"call_1","name":"get_weather","arguments":"{\"city\":\"Paris\"}"},
		{"type":"function_call_output","call_id":"call_1","output":"sunny, 21C"},
		{"type":"custom_tool_call","call_id":"call_2","name":"search","input":"{\"q\":\"x\"}"},
		{"type":"custom_tool_call_output","call_id":"call_2","output":"found"},
		{"role":"user","content":"thanks"}
	]`))
	got, err := ResponsesRequestToClaudeMessages(nil, req)
	require.NoError(t, err)
	// custom_tool_call / custom_tool_call_output 各起一条新消息
	//（appendClaudeToolUse/Result 只合并到同角色的上一条消息），
	// 最后的 user 文本同样单起一条消息，与上游行为一致。
	require.Len(t, got.Messages, 6)
	assert.Equal(t, "user", got.Messages[0].Role)
	assert.Equal(t, "weather in Paris?", claudeTextParts(t, got.Messages[0].Content)[0].GetText())
	assert.Equal(t, "assistant", got.Messages[1].Role)
	assistantParts := claudeTextParts(t, got.Messages[1].Content)
	require.Len(t, assistantParts, 2)
	assert.Equal(t, "checking", assistantParts[0].GetText())
	assert.Equal(t, "tool_use", assistantParts[1].Type)
	assert.Equal(t, "call_1", assistantParts[1].Id)
	assert.Equal(t, "get_weather", assistantParts[1].Name)
	assert.Equal(t, "user", got.Messages[2].Role)
	userParts := claudeTextParts(t, got.Messages[2].Content)
	require.Len(t, userParts, 1)
	assert.Equal(t, "tool_result", userParts[0].Type)
	assert.Equal(t, "call_1", userParts[0].ToolUseId)
	assert.Equal(t, "sunny, 21C", userParts[0].Content)
	assert.Equal(t, "assistant", got.Messages[3].Role)
	customUse := claudeTextParts(t, got.Messages[3].Content)
	require.Len(t, customUse, 1)
	assert.Equal(t, "tool_use", customUse[0].Type)
	assert.Equal(t, "call_2", customUse[0].Id)
	assert.Equal(t, "search", customUse[0].Name)
	assert.Equal(t, map[string]any{"input": `{"q":"x"}`}, customUse[0].Input)
	assert.Equal(t, "user", got.Messages[4].Role)
	customResult := claudeTextParts(t, got.Messages[4].Content)
	require.Len(t, customResult, 1)
	assert.Equal(t, "tool_result", customResult[0].Type)
	assert.Equal(t, "call_2", customResult[0].ToolUseId)
	assert.Equal(t, "found", customResult[0].Content)
	assert.Equal(t, "user", got.Messages[5].Role)
	assert.Equal(t, "thanks", claudeTextParts(t, got.Messages[5].Content)[0].GetText())
}

func TestResponsesRequestToClaudeTrailingAssistantOmittedAndStartWithUser(t *testing.T) {
	// 末尾跟在 user 消息后的纯文本 assistant 轮次会被裁掉（否则 Claude
	// 当 prefill 续写而报 400）；以 assistant 开头时前面补 "..." user 消息。
	req := responsesRequest("claude-sonnet-4-5", json.RawMessage(`[
		{"role":"assistant","content":"prefill?"},
		{"role":"user","content":"hi"},
		{"role":"assistant","content":"trailing"}
	]`))
	got, err := ResponsesRequestToClaudeMessages(nil, req)
	require.NoError(t, err)
	// 末尾 assistant 文本被裁掉；开头的 assistant 保留，前面补 "..." user 消息。
	require.Len(t, got.Messages, 3)
	assert.Equal(t, "user", got.Messages[0].Role)
	assert.Equal(t, "...", claudeTextParts(t, got.Messages[0].Content)[0].GetText())
	assert.Equal(t, "assistant", got.Messages[1].Role)
	assert.Equal(t, "prefill?", claudeTextParts(t, got.Messages[1].Content)[0].GetText())
	assert.Equal(t, "user", got.Messages[2].Role)
	assert.Equal(t, "hi", claudeTextParts(t, got.Messages[2].Content)[0].GetText())
}

func TestResponsesRequestToClaudeImageAndFile(t *testing.T) {
	// 桩 media 解析器：按数据源里的 MIME 区分，PDF 返回 PDF 数据，其余返回 1x1 PNG。
	pngBase64 := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
	pdfBase64 := base64.StdEncoding.EncodeToString([]byte("%PDF-fake"))
	relaymedia.SetMediaResolver(relaymedia.MediaResolver{
		GetBase64Data: func(c *gin.Context, source types.FileSource, reason ...string) (string, string, error) {
			if strings.Contains(source.GetRawData(), "application/pdf") {
				return pdfBase64, "application/pdf", nil
			}
			return pngBase64, "image/png", nil
		},
	})
	t.Cleanup(func() { relaymedia.SetMediaResolver(relaymedia.MediaResolver{}) })

	req := responsesRequest("claude-sonnet-4-5", json.RawMessage(`[
		{"role":"user","content":[{"type":"input_text","text":"look"},
			{"type":"input_image","image_url":"data:image/png;base64,`+pngBase64+`"},
			{"type":"input_audio","input_audio":{"data":"AAAA","format":"mp3"}}]}
	]`))
	got, err := ResponsesRequestToClaudeMessages(nil, req)
	require.NoError(t, err)
	require.Len(t, got.Messages, 1)
	parts := claudeTextParts(t, got.Messages[0].Content)
	// 文本 + 图片块；audio 没有 Claude 块，直接跳过。
	require.Len(t, parts, 2)
	assert.Equal(t, "text", parts[0].Type)
	assert.Equal(t, "image", parts[1].Type)
	require.NotNil(t, parts[1].Source)
	assert.Equal(t, "base64", parts[1].Source.Type)
	assert.Equal(t, "image/png", parts[1].Source.MediaType)
	assert.Equal(t, pngBase64, parts[1].Source.Data)

	// PDF 文件变成 document 块。
	req = responsesRequest("claude-sonnet-4-5", json.RawMessage(`[
		{"role":"user","content":[{"type":"input_file","file_data":"data:application/pdf;base64,JVBERi1mYWtl","filename":"doc.pdf"}]}
	]`))
	got, err = ResponsesRequestToClaudeMessages(nil, req)
	require.NoError(t, err)
	require.Len(t, got.Messages, 1)
	parts = claudeTextParts(t, got.Messages[0].Content)
	require.Len(t, parts, 1)
	assert.Equal(t, "document", parts[0].Type)
	require.NotNil(t, parts[0].Source)
	assert.Equal(t, "base64", parts[0].Source.Type)
	assert.Equal(t, "application/pdf", parts[0].Source.MediaType)
	assert.Equal(t, pdfBase64, parts[0].Source.Data)
}

func TestResponsesRequestToClaudeUnsupportedAndInvalid(t *testing.T) {
	_, err := ResponsesRequestToClaudeMessages(nil, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "request is nil")

	_, err = ResponsesRequestToClaudeMessages(nil, &dto.OpenAIResponsesRequest{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "model is required")

	req := responsesRequest("claude-sonnet-4-5", json.RawMessage(`"hi"`))
	req.PreviousResponseID = "resp_1"
	_, err = ResponsesRequestToClaudeMessages(nil, req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "previous_response_id")

	req = responsesRequest("claude-sonnet-4-5", json.RawMessage(`"hi"`))
	req.Conversation = json.RawMessage(`{"id":"conv_1"}`)
	_, err = ResponsesRequestToClaudeMessages(nil, req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "conversation")

	// 无名 custom_tool_call 报错。
	req = responsesRequest("claude-sonnet-4-5", json.RawMessage(`[{"type":"custom_tool_call","call_id":"call_1","input":"{}"}]`))
	_, err = ResponsesRequestToClaudeMessages(nil, req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing name")

	// 非法 input 类型报错。
	_, err = ResponsesRequestToClaudeMessages(nil, responsesRequest("claude-sonnet-4-5", json.RawMessage(`{"role":"user"}`)))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported responses input type")

	// Marshal 校验：转出的请求可正常序列化回 Claude wire 格式。
	req = responsesRequest("claude-sonnet-4-5", json.RawMessage(`"hi"`))
	got, err := ResponsesRequestToClaudeMessages(nil, req)
	require.NoError(t, err)
	data, err := common.Marshal(got)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"model":"claude-sonnet-4-5"`)
}
