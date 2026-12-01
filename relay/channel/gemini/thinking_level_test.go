package gemini

import (
	"testing"

	"github.com/55gY/new-api-lite/dto"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	"github.com/55gY/new-api-lite/setting/model_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func enableGeminiThinkingAdapter(t *testing.T) {
	t.Helper()
	settings := model_setting.GetGeminiSettings()
	original := settings.ThinkingAdapterEnabled
	settings.ThinkingAdapterEnabled = true
	t.Cleanup(func() { settings.ThinkingAdapterEnabled = original })
}

func TestGeminiLevelForEffort(t *testing.T) {
	tests := []struct {
		model, effort, want string
	}{
		{"gemini-4-pro", "minimal", "low"},
		{"gemini-4-pro", "xhigh", "high"},
		{"gemini-4-pro", "max", "high"},
		{"gemini-4-neon", "xhigh", "xhigh"},
		{"gemini-4-neon", "max", "xhigh"},
		{"gemini-4-hydrogen", "max", "xhigh"},
		{"gemini-4-pro", "medium", "medium"},
		{"gemini-4-pro", "high", "high"},
		{"gemini-4-pro", "low", "low"},
		// Other families keep the level verbatim.
		{"gemini-2.5-pro", "minimal", "minimal"},
		{"gemini-3-pro", "xhigh", "xhigh"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, geminiLevelForEffort(tt.model, tt.effort), "%s %s", tt.model, tt.effort)
	}
}

func TestThinkingAdaptorGemini4EffortSuffix(t *testing.T) {
	enableGeminiThinkingAdapter(t)
	tests := []struct {
		model, wantLevel string
	}{
		{"gemini-4-pro-minimal", "low"},
		{"gemini-4-pro-xhigh", "high"},
		{"gemini-4-pro-max", "high"},
		{"gemini-4-neon-xhigh", "xhigh"},
		{"gemini-4-hydrogen-max", "xhigh"},
		{"gemini-4-pro-medium", "medium"},
		{"gemini-2.5-flash-low", "low"},
	}
	for _, tt := range tests {
		req := &dto.GeminiChatRequest{}
		info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: tt.model}}
		ThinkingAdaptor(req, info)
		config := req.GenerationConfig.ThinkingConfig
		require.NotNil(t, config, tt.model)
		assert.Equal(t, tt.wantLevel, config.ThinkingLevel, tt.model)
		assert.True(t, config.IncludeThoughts, tt.model)
		assert.Nil(t, config.ThinkingBudget, tt.model)
		assert.Equal(t, tt.wantLevel, info.ReasoningEffort, tt.model)
	}
}

func TestThinkingAdaptorGemini4ThinkingSuffix(t *testing.T) {
	enableGeminiThinkingAdapter(t)

	// Argon defaults to medium; other Gemini 4 models get no level.
	req := &dto.GeminiChatRequest{}
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-4-argon-thinking"}}
	ThinkingAdaptor(req, info)
	config := req.GenerationConfig.ThinkingConfig
	require.NotNil(t, config)
	assert.Equal(t, "medium", config.ThinkingLevel)
	assert.True(t, config.IncludeThoughts)
	assert.Nil(t, config.ThinkingBudget)

	req = &dto.GeminiChatRequest{}
	info = &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-4-pro-thinking"}}
	ThinkingAdaptor(req, info)
	config = req.GenerationConfig.ThinkingConfig
	require.NotNil(t, config)
	assert.Equal(t, "", config.ThinkingLevel)
	assert.True(t, config.IncludeThoughts)
	assert.Nil(t, config.ThinkingBudget)
}

func TestThinkingAdaptorGemini4ThinkingBudgetSuffix(t *testing.T) {
	enableGeminiThinkingAdapter(t)

	// Budget converts to the nearest effort, then to a Gemini 4 level.
	req := &dto.GeminiChatRequest{}
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-4-pro-thinking-2048"}}
	ThinkingAdaptor(req, info)
	config := req.GenerationConfig.ThinkingConfig
	require.NotNil(t, config)
	assert.Equal(t, "medium", config.ThinkingLevel)
	assert.Nil(t, config.ThinkingBudget)

	// Non-Gemini-4 models keep the budget behaviour.
	req = &dto.GeminiChatRequest{}
	info = &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-2.5-flash-thinking-2048"}}
	ThinkingAdaptor(req, info)
	config = req.GenerationConfig.ThinkingConfig
	require.NotNil(t, config)
	require.NotNil(t, config.ThinkingBudget)
	assert.Equal(t, 2048, *config.ThinkingBudget)
}

func TestThinkingAdaptorGemini4NoThinking(t *testing.T) {
	enableGeminiThinkingAdapter(t)

	// Gemini 4 cannot disable thinking; use its lowest level.
	req := &dto.GeminiChatRequest{}
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-4-pro-nothinking"}}
	ThinkingAdaptor(req, info)
	config := req.GenerationConfig.ThinkingConfig
	require.NotNil(t, config)
	assert.Equal(t, "low", config.ThinkingLevel)
	assert.Nil(t, config.ThinkingBudget)

	// Non-Gemini-4 models keep the zero budget.
	req = &dto.GeminiChatRequest{}
	info = &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-2.5-flash-nothinking"}}
	ThinkingAdaptor(req, info)
	config = req.GenerationConfig.ThinkingConfig
	require.NotNil(t, config)
	require.NotNil(t, config.ThinkingBudget)
	assert.Equal(t, 0, *config.ThinkingBudget)
}
