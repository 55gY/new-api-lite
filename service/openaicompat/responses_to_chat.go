// 本文件是 Responses 响应转 Chat Completions 响应的规范实现，对照上游
// relaykit/relayconvert/internal/oai_responses/to_oai_chat_resp.go
// （upstream-new-api rc.52）移植，不引入 relaykit 模块。
//
// 位置说明：规范实现放在这里而不是
// service/relayconvert/internal/oai_responses，是因为 Go 的 internal
// 规则不允许 service/openaicompat 导入 relayconvert/internal 下的包；
// 历史入口（chat_via_responses 等）本就走这里。relayconvert 侧的
// oai_responses/to_oai_chat_resp.go 是指向这里的 thin delegate。
//
// 与上游的差异（有意为之，见各处注释）：
//   - Usage 映射不含 Cost/BillingUsage（lite 规则 7：绝不重引计费；
//     上游的 BillingUsage 快照与 NewOpenAIResponsesBillingUsage 均不移植）。
//   - 上游用 kitutil 编解码，lite 用 common（规则 1）。
//   - lite 的 dto.InputTokenDetails 没有 Clone 方法，PromptTokensDetails
//     用值拷贝（CachedTokensDetails 指针浅拷贝）。
package openaicompat

import (
	"errors"
	"fmt"
	"strings"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
)

const (
	responsesOutputTypeFunctionCall        = "function_call"
	responsesOutputTypeCustomToolCall      = "custom_tool_call"
	responsesOutputTypeMessage             = "message"
	responsesOutputTypeReasoning           = "reasoning"
	responsesIncompleteReasonContentFilter = "content_filter"
	responsesIncompleteReasonMaxTokens     = "max_output_tokens"
)

// ResponsesFinishReasonFromStatus 把 Responses 的 incomplete 状态映射为
// Chat 的 finish_reason：content_filter → content_filter，其余 incomplete
// 原因（max_output_tokens 等）→ length；非 incomplete 返回 false。
func ResponsesFinishReasonFromStatus(resp *dto.OpenAIResponsesResponse) (string, bool) {
	if resp == nil {
		return "", false
	}
	if responseStatusString(resp) != "incomplete" {
		return "", false
	}
	reason := ""
	if resp.IncompleteDetails != nil {
		reason = strings.TrimSpace(resp.IncompleteDetails.Reason)
	}
	if reason == responsesIncompleteReasonContentFilter {
		return "content_filter", true
	}
	return "length", true
}

// ResponsesResponseToChatCompletionsResponse 把 OpenAI Responses 响应转为
// Chat Completions 响应。
func ResponsesResponseToChatCompletionsResponse(resp *dto.OpenAIResponsesResponse, id string) (*dto.OpenAITextResponse, *dto.Usage, error) {
	if resp == nil {
		return nil, nil, errors.New("response is nil")
	}

	text := ExtractOutputTextFromResponses(resp)
	reasoning := ExtractReasoningTextFromResponses(resp)

	usage := UsageFromResponsesUsage(resp.Usage)

	created := resp.CreatedAt

	var toolCalls []dto.ToolCallResponse
	if len(resp.Output) > 0 {
		for _, out := range resp.Output {
			if !isResponsesToolOutputType(out.Type) {
				continue
			}
			name := strings.TrimSpace(out.Name)
			if name == "" {
				continue
			}
			callId := strings.TrimSpace(out.CallId)
			if callId == "" {
				callId = strings.TrimSpace(out.ID)
			}
			toolCalls = append(toolCalls, dto.ToolCallResponse{
				ID:   callId,
				Type: "function",
				Function: dto.FunctionResponse{
					Name:      name,
					Arguments: out.ArgumentsString(),
				},
			})
		}
	}

	finishReason := "stop"
	if mappedReason, ok := ResponsesFinishReasonFromStatus(resp); ok {
		finishReason = mappedReason
	} else if len(toolCalls) > 0 {
		finishReason = "tool_calls"
	}

	msg := dto.Message{
		Role:    "assistant",
		Content: text,
	}
	if annotations, err := responsesAnnotationsToChat(resp); err != nil {
		return nil, nil, err
	} else if len(annotations) > 0 {
		msg.Annotations = annotations
	}
	if reasoning != "" {
		msg.ReasoningContent = &reasoning
	}
	if len(toolCalls) > 0 {
		msg.SetToolCalls(toolCalls)
	}

	out := &dto.OpenAITextResponse{
		Id:      id,
		Object:  "chat.completion",
		Created: created,
		Model:   resp.Model,
		Choices: []dto.OpenAITextResponseChoice{
			{
				Index:        0,
				Message:      msg,
				FinishReason: finishReason,
			},
		},
		Usage: *usage,
	}

	return out, usage, nil
}

func responsesAnnotationsToChat(resp *dto.OpenAIResponsesResponse) ([]byte, error) {
	annotations := make([]any, 0)
	for _, output := range resp.Output {
		if output.Type != responsesOutputTypeMessage {
			continue
		}
		for _, content := range output.Content {
			for _, annotation := range content.Annotations {
				converted, err := responseAnnotationToChat(annotation)
				if err != nil {
					return nil, err
				}
				annotations = append(annotations, converted)
			}
		}
	}
	if len(annotations) == 0 {
		return nil, nil
	}
	return common.Marshal(annotations)
}

func responseAnnotationToChat(annotation any) (map[string]any, error) {
	value, ok := annotation.(map[string]any)
	if !ok {
		var converted map[string]any
		raw, err := common.Marshal(annotation)
		if err != nil {
			return nil, fmt.Errorf("invalid Responses annotation: %w", err)
		}
		if err := common.Unmarshal(raw, &converted); err != nil {
			return nil, fmt.Errorf("invalid Responses annotation: %w", err)
		}
		value = converted
	}
	if strings.TrimSpace(common.Interface2String(value["type"])) != "url_citation" {
		return value, nil
	}
	citation := make(map[string]any, len(value)-1)
	for key, item := range value {
		if key != "type" {
			citation[key] = item
		}
	}
	return map[string]any{
		"type":         "url_citation",
		"url_citation": citation,
	}, nil
}

// UsageFromResponsesUsage 把 Responses 的 usage 映射为 Chat 形态：
// PromptTokensDetails 全量拷贝、CompletionTokenDetails 四字段、
// Claude 侧的 cache creation 5m/1h 透传；Cost/BillingUsage 按规则 7 跳过。
func UsageFromResponsesUsage(src *dto.Usage) *dto.Usage {
	usage := &dto.Usage{}
	if src == nil {
		return usage
	}
	usage.UsageSemantic = src.UsageSemantic
	usage.UsageSource = src.UsageSource
	if src.InputTokens != 0 {
		usage.PromptTokens = src.InputTokens
		usage.InputTokens = src.InputTokens
	}
	if src.OutputTokens != 0 {
		usage.CompletionTokens = src.OutputTokens
		usage.OutputTokens = src.OutputTokens
	}
	if src.TotalTokens != 0 {
		usage.TotalTokens = src.TotalTokens
	} else {
		usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
	}
	if src.InputTokensDetails != nil {
		usage.PromptTokensDetails = *src.InputTokensDetails
	}
	if src.CompletionTokenDetails.ReasoningTokens != 0 ||
		src.CompletionTokenDetails.TextTokens != 0 ||
		src.CompletionTokenDetails.AudioTokens != 0 ||
		src.CompletionTokenDetails.ImageTokens != 0 {
		usage.CompletionTokenDetails.ReasoningTokens = src.CompletionTokenDetails.ReasoningTokens
		usage.CompletionTokenDetails.TextTokens = src.CompletionTokenDetails.TextTokens
		usage.CompletionTokenDetails.AudioTokens = src.CompletionTokenDetails.AudioTokens
		usage.CompletionTokenDetails.ImageTokens = src.CompletionTokenDetails.ImageTokens
	}
	usage.ClaudeCacheCreation5mTokens = src.ClaudeCacheCreation5mTokens
	usage.ClaudeCacheCreation1hTokens = src.ClaudeCacheCreation1hTokens
	return usage
}

// ExtractOutputTextFromResponses 提取 Responses 响应里的 assistant 文本：
// 优先 assistant message 输出的 output_text；没有时退化为任意输出的文本。
// 多个输出之间以双换行分隔（上游 appendSeparatedText；旧实现直接拼接）。
func ExtractOutputTextFromResponses(resp *dto.OpenAIResponsesResponse) string {
	if resp == nil || len(resp.Output) == 0 {
		return ""
	}

	var sb strings.Builder

	// Prefer assistant message outputs.
	for _, out := range resp.Output {
		if out.Type != "message" {
			continue
		}
		if out.Role != "" && out.Role != "assistant" {
			continue
		}
		var outputText strings.Builder
		for _, c := range out.Content {
			if c.Type == "output_text" && c.Text != "" {
				outputText.WriteString(c.Text)
			}
		}
		appendSeparatedText(&sb, outputText.String())
	}
	if sb.Len() > 0 {
		return sb.String()
	}
	for _, out := range resp.Output {
		var outputText strings.Builder
		for _, c := range out.Content {
			if c.Text != "" {
				outputText.WriteString(c.Text)
			}
		}
		appendSeparatedText(&sb, outputText.String())
	}
	return sb.String()
}

// ExtractReasoningTextFromResponses 提取 reasoning 输出的文本（content
// 优先，否则读 summary；Summary 字段由 Phase 1 补齐）。
func ExtractReasoningTextFromResponses(resp *dto.OpenAIResponsesResponse) string {
	if resp == nil || len(resp.Output) == 0 {
		return ""
	}

	var sb strings.Builder
	for _, out := range resp.Output {
		if out.Type != responsesOutputTypeReasoning {
			continue
		}
		appendSeparatedText(&sb, ReasoningOutputText(&out))
	}
	return sb.String()
}

// ReasoningOutputText 取单个 reasoning 输出的文本：content 有文本时用
// content，否则读 summary。
func ReasoningOutputText(output *dto.ResponsesOutput) string {
	if output == nil {
		return ""
	}
	var text strings.Builder
	hasContentText := false
	for _, part := range output.Content {
		if part.Text != "" {
			hasContentText = true
			break
		}
	}
	if hasContentText {
		for _, part := range output.Content {
			appendSeparatedText(&text, part.Text)
		}
		return text.String()
	}
	for _, part := range output.Summary {
		appendSeparatedText(&text, part.Text)
	}
	return text.String()
}

// appendSeparatedText 把 text 追加到 builder 后面，中间补双换行分隔
// （已有的尾部换行与新文本的首部换行计入该双换行，不重复加）。
func appendSeparatedText(builder *strings.Builder, text string) {
	if builder == nil || text == "" {
		return
	}
	if builder.Len() > 0 {
		current := builder.String()
		trailingNewlines := 0
		for index := len(current) - 1; index >= 0 && trailingNewlines < 2 && current[index] == '\n'; index-- {
			trailingNewlines++
		}
		leadingNewlines := 0
		for leadingNewlines < len(text) && leadingNewlines < 2 && text[leadingNewlines] == '\n' {
			leadingNewlines++
		}
		for missing := 2 - trailingNewlines - leadingNewlines; missing > 0; missing-- {
			builder.WriteByte('\n')
		}
	}
	builder.WriteString(text)
}

func responseStatusString(resp *dto.OpenAIResponsesResponse) string {
	if resp == nil || len(resp.Status) == 0 {
		return ""
	}
	var status string
	_ = common.Unmarshal(resp.Status, &status)
	return strings.TrimSpace(status)
}

func isResponsesToolOutputType(outputType string) bool {
	return outputType == responsesOutputTypeFunctionCall || outputType == responsesOutputTypeCustomToolCall
}
