// 本文件是 Responses 响应转 Chat Completions 响应在 relayconvert 侧的
// thin delegate：规范实现在 service/openaicompat/responses_to_chat.go
// （历史入口，chat_via_responses 等在用）。反向委托的原因是 Go 的
// internal 规则不允许 service/openaicompat 导入
// relayconvert/internal 下的包；openaicompat 只依赖 dto/common，是
// 叶子包，relayconvert 侧引用它不形成环。
package oairesponses

import (
	"github.com/55gY/new-api-lite/dto"
	"github.com/55gY/new-api-lite/service/openaicompat"
)

const (
	responsesOutputTypeFunctionCall        = "function_call"
	responsesOutputTypeCustomToolCall      = "custom_tool_call"
	responsesOutputTypeMessage             = "message"
	responsesOutputTypeReasoning           = "reasoning"
	responsesIncompleteReasonContentFilter = "content_filter"
	responsesIncompleteReasonMaxTokens     = "max_output_tokens"
)

// ResponsesFinishReasonFromStatus 见 openaicompat 的同名函数。
func ResponsesFinishReasonFromStatus(resp *dto.OpenAIResponsesResponse) (string, bool) {
	return openaicompat.ResponsesFinishReasonFromStatus(resp)
}

// ResponsesResponseToChatCompletionsResponse 见 openaicompat 的同名函数。
func ResponsesResponseToChatCompletionsResponse(resp *dto.OpenAIResponsesResponse, id string) (*dto.OpenAITextResponse, *dto.Usage, error) {
	return openaicompat.ResponsesResponseToChatCompletionsResponse(resp, id)
}

// UsageFromResponsesUsage 见 openaicompat 的同名函数。
func UsageFromResponsesUsage(src *dto.Usage) *dto.Usage {
	return openaicompat.UsageFromResponsesUsage(src)
}

// ExtractOutputTextFromResponses 见 openaicompat 的同名函数。
func ExtractOutputTextFromResponses(resp *dto.OpenAIResponsesResponse) string {
	return openaicompat.ExtractOutputTextFromResponses(resp)
}

// ExtractReasoningTextFromResponses 见 openaicompat 的同名函数。
func ExtractReasoningTextFromResponses(resp *dto.OpenAIResponsesResponse) string {
	return openaicompat.ExtractReasoningTextFromResponses(resp)
}

func reasoningOutputText(output *dto.ResponsesOutput) string {
	return openaicompat.ReasoningOutputText(output)
}
