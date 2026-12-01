package claude

import (
	"testing"

	"github.com/55gY/new-api-lite/dto"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClaudeEffortForModel(t *testing.T) {
	tests := []struct {
		model, effort, want string
	}{
		// Opus 4.5 takes at most high; max/xhigh used to 400.
		{"claude-opus-4-5-20251101", "max", "high"},
		{"claude-opus-4-5-20251101", "xhigh", "high"},
		{"claude-opus-4-5-20251101", "high", "high"},
		{"claude-opus-4-5-20251101", "minimal", "low"},
		// Opus 4.6 takes at most max; xhigh maps to max.
		{"claude-opus-4-6", "xhigh", "max"},
		{"claude-opus-4-6", "max", "max"},
		// Opus 4.7/4.8 and Haiku 5 take the full range.
		{"claude-opus-4-7", "xhigh", "xhigh"},
		{"claude-opus-4-7", "max", "max"},
		{"claude-opus-4-8", "xhigh", "xhigh"},
		{"claude-opus-4-8", "max", "max"},
		{"claude-haiku-5-5", "xhigh", "xhigh"},
		{"claude-haiku-5-5", "max", "max"},
		{"claude-haiku-5-5", "minimal", "low"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, claudeEffortForModel(tt.model, tt.effort), "%s %s", tt.model, tt.effort)
	}
}

func TestRequestOpenAI2ClaudeMessageEffortSuffixByModelTier(t *testing.T) {
	tests := []struct {
		model, wantModel, wantEffort string
	}{
		{"claude-opus-4-5-max", "claude-opus-4-5", "high"},
		{"claude-opus-4-5-xhigh", "claude-opus-4-5", "high"},
		{"claude-opus-4-6-xhigh", "claude-opus-4-6", "max"},
		{"claude-opus-4-7-max", "claude-opus-4-7", "max"},
		{"claude-opus-4-8-xhigh", "claude-opus-4-8", "xhigh"},
		{"claude-haiku-5-5-low", "claude-haiku-5-5", "low"},
	}
	for _, tt := range tests {
		request := dto.GeneralOpenAIRequest{
			Model: tt.model,
			Messages: []dto.Message{{
				Role:    "user",
				Content: "hi",
			}},
		}
		claudeRequest, err := RequestOpenAI2ClaudeMessage(nil, request)
		require.NoError(t, err)
		assert.Equal(t, tt.wantModel, claudeRequest.Model, tt.model)
		require.NotNil(t, claudeRequest.Thinking, tt.model)
		assert.Equal(t, "adaptive", claudeRequest.Thinking.Type, tt.model)
		assert.JSONEq(t, `{"effort":"`+tt.wantEffort+`"}`, string(claudeRequest.OutputConfig), tt.model)
	}
}

func TestRequestOpenAI2ClaudeMessageHaiku55ThinkingDefaultsMedium(t *testing.T) {
	request := dto.GeneralOpenAIRequest{
		Model: "claude-haiku-5-5-thinking",
		Messages: []dto.Message{{
			Role:    "user",
			Content: "hi",
		}},
	}
	claudeRequest, err := RequestOpenAI2ClaudeMessage(nil, request)
	require.NoError(t, err)
	assert.Equal(t, "claude-haiku-5-5", claudeRequest.Model)
	require.NotNil(t, claudeRequest.Thinking)
	assert.Equal(t, "adaptive", claudeRequest.Thinking.Type)
	assert.JSONEq(t, `{"effort":"medium"}`, string(claudeRequest.OutputConfig))
}

func TestConvertClaudeRequestEffortSuffix(t *testing.T) {
	adaptor := &Adaptor{}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "claude-opus-4-5-max"},
	}
	converted, err := adaptor.ConvertClaudeRequest(nil, info, &dto.ClaudeRequest{Model: "claude-opus-4-5-max"})
	require.NoError(t, err)
	claudeRequest := converted.(*dto.ClaudeRequest)
	assert.Equal(t, "claude-opus-4-5", claudeRequest.Model)
	require.NotNil(t, claudeRequest.Thinking)
	assert.Equal(t, "adaptive", claudeRequest.Thinking.Type)
	assert.JSONEq(t, `{"effort":"high"}`, string(claudeRequest.OutputConfig))

	// No suffix: request is left untouched.
	plain := &dto.ClaudeRequest{Model: "claude-opus-4-5-20251101"}
	converted, err = adaptor.ConvertClaudeRequest(nil, info, plain)
	require.NoError(t, err)
	assert.Same(t, plain, converted.(*dto.ClaudeRequest))
	assert.Nil(t, plain.Thinking)
	assert.Nil(t, plain.OutputConfig)
}

func TestModelListContainsOpus48(t *testing.T) {
	for _, want := range []string{
		"claude-opus-4-8", "claude-opus-4-8-max", "claude-opus-4-8-xhigh",
		"claude-opus-4-8-high", "claude-opus-4-8-medium", "claude-opus-4-8-low",
		"claude-opus-4-8-thinking",
	} {
		assert.Contains(t, ModelList, want)
	}
}
