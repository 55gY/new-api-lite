package service

import (
	"testing"

	"github.com/55gY/new-api-lite/constant"
	"github.com/55gY/new-api-lite/dto"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	"github.com/stretchr/testify/require"
)

// R9（上游 rc.52 #8333）：由 chat 用量构建 Gemini usageMetadata 时，
// cachedContentTokenCount 必须上报 chat 用量里的缓存命中 token 数，
// 否则 Gemini 客户端看不到缓存命中量。旧实现四处都漏了这一项。
func TestResponseOpenAI2GeminiReportsCachedTokens(t *testing.T) {
	usage := dto.Usage{
		PromptTokens:     100,
		CompletionTokens: 20,
		TotalTokens:      120,
	}
	usage.PromptTokensDetails.CachedTokens = 30
	openAIResponse := &dto.OpenAITextResponse{
		Usage:   usage,
		Choices: []dto.OpenAITextResponseChoice{{Index: 0}},
	}
	openAIResponse.PromptTokens = 100
	openAIResponse.CompletionTokens = 20

	resp := ResponseOpenAI2Gemini(openAIResponse, &relaycommon.RelayInfo{})
	require.NotNil(t, resp)
	require.Equal(t, 30, resp.UsageMetadata.CachedContentTokenCount)
	require.Equal(t, 100, resp.UsageMetadata.PromptTokenCount)

	// 流式归一化后的用量把缓存数放在 InputTokensDetails 里，同样要上报。
	streamUsage := &dto.Usage{
		PromptTokens:     100,
		CompletionTokens: 20,
		TotalTokens:      120,
		InputTokensDetails: &dto.InputTokenDetails{
			CachedTokens: 40,
		},
	}
	finishReason := constant.FinishReasonStop
	streamResp := &dto.ChatCompletionsStreamResponse{
		Usage: streamUsage,
		Choices: []dto.ChatCompletionsStreamResponseChoice{
			{FinishReason: &finishReason},
		},
	}
	streamResp.Choices[0].Delta.SetContentString("hi")
	geminiResp := StreamResponseOpenAI2Gemini(streamResp, &relaycommon.RelayInfo{})
	require.NotNil(t, geminiResp)
	require.Equal(t, 40, geminiResp.UsageMetadata.CachedContentTokenCount)
}
