package claudemessages

import (
	"testing"

	"github.com/55gY/new-api-lite/dto"
	"github.com/stretchr/testify/require"
)

// R14（上游 rc.52 #8431 的用量口径部分）：非流式 Claude 用量转 OpenAI 用量时，
// thinking_tokens 记为 reasoning_tokens，以 output_tokens 为上限。
func TestUsageFromClaudeAPIUsage_ThinkingTokens(t *testing.T) {
	usage := UsageFromClaudeAPIUsage(&dto.ClaudeUsage{
		InputTokens:         100,
		OutputTokens:        100,
		OutputTokensDetails: &dto.ClaudeOutputTokensDetails{ThinkingTokens: 50},
	})
	require.Equal(t, 50, usage.CompletionTokenDetails.ReasoningTokens)

	bounded := UsageFromClaudeAPIUsage(&dto.ClaudeUsage{
		InputTokens:         100,
		OutputTokens:        100,
		OutputTokensDetails: &dto.ClaudeOutputTokensDetails{ThinkingTokens: 150},
	})
	require.Equal(t, 100, bounded.CompletionTokenDetails.ReasoningTokens)

	none := UsageFromClaudeAPIUsage(&dto.ClaudeUsage{
		InputTokens:  100,
		OutputTokens: 100,
	})
	require.Equal(t, 0, none.CompletionTokenDetails.ReasoningTokens)
}
