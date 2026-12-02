// 本文件是 Responses 响应转 Claude Messages 响应，对照上游
// relaykit/relayconvert/internal/oai_responses/to_claude_messages_resp.go
// （upstream-new-api rc.52，156 行）移植，不引入 relaykit 模块。
//
// 与上游的差异（有意为之，见各处注释）：
//   - Usage 经本地 responsesUsageToClaudeUsage：沿用 lite 的
//     sharedclaude.NormalizeCacheCreationSplit 与 dto.ClaudeUsage 字段，
//     语义与 lite 已有的 oai_chat.buildClaudeUsageFromOpenAIUsage 一致
//     （ProviderUsage 而非上游的 BillingUsage 快照，规则 7）；
//     上游 sharedclaude.UsageFromOpenAI 的 BillingUsage 分支不移植。
//   - 上游用 kitutil 编解码，lite 用 common（规则 1）。
//   - stop reason 经 lite 已有的 relay/reasonmap。
package oairesponses

import (
	"encoding/json" // 仅作 json.RawMessage 类型引用，编解码走 common
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	"github.com/55gY/new-api-lite/relay/reasonmap"
	sharedclaude "github.com/55gY/new-api-lite/service/relayconvert/internal/shared/claude"
)

// ResponsesResponseToClaudeMessagesResponse 把 OpenAI Responses 响应转为
// Claude Messages 响应。
func ResponsesResponseToClaudeMessagesResponse(resp *dto.OpenAIResponsesResponse) (*dto.ClaudeResponse, *dto.Usage, error) {
	if resp == nil {
		return nil, nil, errors.New("response is nil")
	}

	usage := UsageFromResponsesUsage(resp.Usage)
	claudeResponse := &dto.ClaudeResponse{
		Id:    resp.ID,
		Type:  "message",
		Role:  "assistant",
		Model: resp.Model,
		Usage: responsesUsageToClaudeUsage(usage),
	}
	sawToolCall := false
	for index := range resp.Output {
		output := resp.Output[index]
		if output.Type == responsesOutputTypeMessage && output.Role != "" && output.Role != "assistant" {
			continue
		}
		switch output.Type {
		case responsesOutputTypeReasoning:
			if thinking := reasoningOutputText(&output); thinking != "" {
				claudeResponse.Content = append(claudeResponse.Content, dto.ClaudeMediaMessage{
					Type:     "thinking",
					Thinking: common.GetPointer(thinking),
				})
			}
		case responsesOutputTypeMessage:
			for _, content := range output.Content {
				if content.Type != "output_text" {
					continue
				}
				block := dto.ClaudeMediaMessage{Type: "text", Text: common.GetPointer(content.Text)}
				if citations := responsesAnnotationsToClaude(content.Annotations, content.Text); len(citations) > 0 {
					encoded, err := common.Marshal(citations)
					if err == nil {
						block.Citations = encoded
					}
				}
				claudeResponse.Content = append(claudeResponse.Content, block)
			}
		case responsesOutputTypeFunctionCall, responsesOutputTypeCustomToolCall:
			sawToolCall = true
			callID := strings.TrimSpace(output.CallId)
			if callID == "" {
				callID = strings.TrimSpace(output.ID)
			}
			claudeResponse.Content = append(claudeResponse.Content, dto.ClaudeMediaMessage{
				Type:  "tool_use",
				Id:    callID,
				Name:  output.Name,
				Input: responsesArgumentsToClaudeInput(output.ArgumentsString()),
			})
		}
	}
	if len(claudeResponse.Content) == 0 {
		claudeResponse.Content = []dto.ClaudeMediaMessage{{Type: "text", Text: common.GetPointer("")}}
	}
	claudeResponse.StopReason = responsesClaudeStopReason(resp, sawToolCall)
	return claudeResponse, usage, nil
}

// responsesUsageToClaudeUsage 把 Chat 形态的 usage 映射为 Claude 形态：
// input_tokens 排除缓存读/写，cache creation 经
// sharedclaude.NormalizeCacheCreationSplit 拆 5m/1h；与 lite 已有的
// oai_chat.buildClaudeUsageFromOpenAIUsage 同款语义（ProviderUsage，
// 不含 BillingUsage）。
func responsesUsageToClaudeUsage(oaiUsage *dto.Usage) *dto.ClaudeUsage {
	if oaiUsage == nil {
		return nil
	}
	if providerUsage := dto.CloneProviderUsage(oaiUsage.ProviderUsage); providerUsage != nil && providerUsage.ClaudeUsage != nil {
		if providerUsage.Source == dto.ProviderUsageSourceClaudeMessages || providerUsage.Semantic == dto.ProviderUsageSemanticAnthropic {
			return providerUsage.ClaudeUsage
		}
	}
	providerUsage := dto.NewOpenAIChatProviderUsage(oaiUsage)
	if existingProviderUsage := dto.CloneProviderUsage(oaiUsage.ProviderUsage); existingProviderUsage != nil && existingProviderUsage.OpenAIUsage != nil {
		if existingProviderUsage.Source == dto.ProviderUsageSourceOAIChat ||
			existingProviderUsage.Source == dto.ProviderUsageSourceOAIResponses ||
			existingProviderUsage.Semantic == dto.ProviderUsageSemanticOpenAI {
			providerUsage = existingProviderUsage
		}
	}
	cacheCreation5m, cacheCreation1h := sharedclaude.NormalizeCacheCreationSplit(
		oaiUsage.PromptTokensDetails.CachedCreationTokens,
		oaiUsage.ClaudeCacheCreation5mTokens,
		oaiUsage.ClaudeCacheCreation1hTokens,
	)
	cacheCreationTokens := oaiUsage.PromptTokensDetails.CacheCreationTokensTotal()
	inputTokens := oaiUsage.PromptTokens
	if oaiUsage.PromptTokensDetails.CacheWriteTokens > 0 {
		// OpenAI native cache-write usage 把缓存读与 cache-write 都算进
		// prompt_tokens，而 Claude 语义把两者都排除在 input_tokens 外；
		// 两者都是未调整的前缀、可能重叠，负余数钳制到零。
		inputTokens = oaiUsage.PromptTokens - oaiUsage.PromptTokensDetails.CachedTokens - cacheCreationTokens
		if inputTokens < 0 {
			inputTokens = 0
		}
	}
	usage := &dto.ClaudeUsage{
		InputTokens:              inputTokens,
		OutputTokens:             oaiUsage.CompletionTokens,
		CacheCreationInputTokens: cacheCreationTokens,
		CacheReadInputTokens:     oaiUsage.PromptTokensDetails.CachedTokens,
		ProviderUsage:            providerUsage,
	}
	if cacheCreation5m > 0 || cacheCreation1h > 0 {
		usage.CacheCreation = &dto.ClaudeCacheCreationUsage{
			Ephemeral5mInputTokens: cacheCreation5m,
			Ephemeral1hInputTokens: cacheCreation1h,
		}
	}
	return usage
}

func responsesArgumentsToClaudeInput(arguments string) map[string]any {
	input := make(map[string]any)
	if strings.TrimSpace(arguments) == "" {
		return input
	}
	if err := common.Unmarshal([]byte(arguments), &input); err == nil && input != nil {
		return input
	}
	return map[string]any{"input": arguments}
}

func responsesClaudeStopReason(resp *dto.OpenAIResponsesResponse, sawToolCall bool) string {
	if finishReason, ok := ResponsesFinishReasonFromStatus(resp); ok {
		return reasonmap.OpenAIFinishReasonToClaudeStopReason(finishReason)
	}
	if sawToolCall {
		return "tool_use"
	}
	return "end_turn"
}

func responsesAnnotationsToClaude(annotations []any, text string) []json.RawMessage {
	citations := make([]json.RawMessage, 0, len(annotations))
	for _, rawAnnotation := range annotations {
		annotation, err := responsesAnnotationMap(rawAnnotation)
		if err != nil || strings.TrimSpace(common.Interface2String(annotation["type"])) != "url_citation" {
			continue
		}
		citation := annotation
		if nested, ok := annotation["url_citation"].(map[string]any); ok {
			citation = nested
		}
		url := strings.TrimSpace(common.Interface2String(citation["url"]))
		if url == "" {
			continue
		}
		converted := map[string]any{
			"type":  "web_search_result_location",
			"url":   url,
			"title": strings.TrimSpace(common.Interface2String(citation["title"])),
		}
		if citedText := common.Interface2String(citation["cited_text"]); citedText != "" {
			converted["cited_text"] = citedText
		} else if citedText := responsesCitedText(text, citation); citedText != "" {
			converted["cited_text"] = citedText
		}
		if encryptedIndex := common.Interface2String(citation["encrypted_index"]); encryptedIndex != "" {
			converted["encrypted_index"] = encryptedIndex
		}
		if converted["title"] == "" {
			delete(converted, "title")
		}
		encoded, err := common.Marshal(converted)
		if err == nil {
			citations = append(citations, encoded)
		}
	}
	return citations
}

func responsesAnnotationMap(raw any) (map[string]any, error) {
	if value, ok := raw.(map[string]any); ok {
		return value, nil
	}
	var converted map[string]any
	encoded, err := common.Marshal(raw)
	if err != nil {
		return nil, err
	}
	if err := common.Unmarshal(encoded, &converted); err != nil {
		return nil, err
	}
	return converted, nil
}

func responsesCitedText(text string, citation map[string]any) string {
	start, startOK := responsesAnnotationIndex(citation["start_index"])
	end, endOK := responsesAnnotationIndex(citation["end_index"])
	if !startOK || !endOK || start < 0 || end <= start || end > utf8.RuneCountInString(text) {
		return ""
	}
	runes := []rune(text)
	return string(runes[start:end])
}

func responsesAnnotationIndex(value any) (int, bool) {
	switch number := value.(type) {
	case float64:
		return int(number), number >= 0 && number == float64(int(number))
	case int:
		return number, number >= 0
	case json.Number:
		parsed, err := number.Int64()
		return int(parsed), err == nil && parsed >= 0
	default:
		return 0, false
	}
}
