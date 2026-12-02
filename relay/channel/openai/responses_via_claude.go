// OaiClaudeToResponsesHandler 把 Claude Messages 上游的完整（非流式）响应
// 回填为 Responses API 响应（responses→claude 方向的非流式回填）。
//
// 链路：Claude 响应 → Chat（relay/channel/claude.ResponseClaude2OpenAI，
// 与 Claude 原生通道共用）→ Responses（P2-2 已有的 service/relayconvert
// 导出包装 ChatCompletionsResponseToResponsesResponse），不复制实现。
// 用量优先用 Claude 原生 usage 映射（与 HandleClaudeResponseData 同款
// 口径）；上游没给 usage 时按 OaiChatToResponsesHandler 的做法估算。
//
// 流式版是第二轮 Phase 3 落地，见本文件末尾 OaiClaudeToResponsesStreamHandler。
package openai

import (
	"fmt"
	"io"
	"net/http"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	"github.com/55gY/new-api-lite/relay/channel/claude"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	"github.com/55gY/new-api-lite/relay/helper"
	"github.com/55gY/new-api-lite/service"
	"github.com/55gY/new-api-lite/service/relayconvert"
	"github.com/55gY/new-api-lite/types"

	"github.com/gin-gonic/gin"
)

func OaiClaudeToResponsesHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}
	defer service.CloseResponseBodyGracefully(resp)

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}

	var claudeResp dto.ClaudeResponse
	if err := common.Unmarshal(body, &claudeResp); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if claudeError := claudeResp.GetClaudeError(); claudeError != nil && claudeError.Type != "" {
		return nil, types.WithClaudeError(*claudeError, resp.StatusCode)
	}

	chatResp := claude.ResponseClaude2OpenAI(&claudeResp)
	responsesResp, usage, err := relayconvert.ChatCompletionsResponseToResponsesResponse(chatResp, helper.GetResponseID(c))
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if claudeResp.Usage != nil {
		usage = usageFromClaudeUsage(claudeResp.Usage)
		responsesResp.Usage = usage
	} else if usage == nil || usage.TotalTokens == 0 {
		text := service.ExtractOutputTextFromResponses(responsesResp)
		usage = service.ResponseText2Usage(c, text, info.UpstreamModelName, info.GetEstimatePromptTokens())
		responsesResp.Usage = usage
	}

	responseBody, err := common.Marshal(responsesResp)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
	}

	service.IOCopyBytesGracefully(c, resp, responseBody)
	return usage, nil
}

// usageFromClaudeUsage 把 Claude 原生 usage 映射为 lite 的 *dto.Usage，
// 与 relay/channel/claude.HandleClaudeResponseData 同款口径。
func usageFromClaudeUsage(claudeUsage *dto.ClaudeUsage) *dto.Usage {
	usage := &dto.Usage{}
	if claudeUsage == nil {
		return usage
	}
	usage.PromptTokens = claudeUsage.InputTokens
	usage.CompletionTokens = claudeUsage.OutputTokens
	usage.TotalTokens = claudeUsage.InputTokens + claudeUsage.OutputTokens
	usage.UsageSemantic = "anthropic"
	usage.PromptTokensDetails.CachedTokens = claudeUsage.CacheReadInputTokens
	usage.PromptTokensDetails.CachedCreationTokens = claudeUsage.CacheCreationInputTokens
	usage.ClaudeCacheCreation5mTokens = claudeUsage.GetCacheCreation5mTokens()
	usage.ClaudeCacheCreation1hTokens = claudeUsage.GetCacheCreation1hTokens()
	// thinking_tokens 记为推理 token（上游 rc.52 #8431 的用量口径部分，计费不移植）。
	usage.CompletionTokenDetails.ReasoningTokens = claudeUsage.GetThinkingTokens()
	return usage
}

// OaiClaudeToResponsesStreamHandler 把 Claude Messages 上游的流式响应回填
// 为 Responses API 流式事件。链路：Claude SSE 事件 → chat 分块
// （claudemessages.StreamResponseClaude2OpenAI，含 hosted-tool 桥）→
// chat→responses 状态机，与 OaiChatToResponsesStreamHandler 共用
// streamResponsesFromConverter。上游没有同名 handler（上游走 relaykit
// 两步链）；用量优先用 Claude 原生用量（message_start/message_delta
// 累积），缺失时按非流式 handler 的做法估算。
func OaiClaudeToResponsesStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	return streamResponsesFromConverter(c, info, resp, relayconvert.ConverterOpenAIResponsesToClaudeMessages)
}
