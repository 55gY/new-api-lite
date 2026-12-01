package oaichat

import (
	"testing"

	"github.com/55gY/new-api-lite/dto"
	"github.com/stretchr/testify/require"
)

// R9（上游 rc.52 #8333）：relayconvert 这份 ResponseOpenAI2Gemini 同样要上报
// cachedContentTokenCount；ProviderUsage 里没有 Gemini 元数据时走字面量分支。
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

	resp := ResponseOpenAI2Gemini(openAIResponse)
	require.NotNil(t, resp)
	require.Equal(t, 30, resp.UsageMetadata.CachedContentTokenCount)
}
