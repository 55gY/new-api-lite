package openai

import (
	"testing"

	"github.com/55gY/new-api-lite/constant"
	"github.com/55gY/new-api-lite/dto"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertOpenAIRequestGPT6(t *testing.T) {
	adaptor := &Adaptor{}
	for _, model := range []string{"gpt-6-astra", "gpt-6-sol", "gpt-6-luna", "gpt-6.2-astra", "gpt-6.2-sol"} {
		info := &relaycommon.RelayInfo{
			OriginModelName: model,
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:       constant.ChannelTypeOpenAI,
				UpstreamModelName: model,
			},
		}
		request := &dto.GeneralOpenAIRequest{
			Model:       model,
			MaxTokens:   func() *uint { v := uint(100); return &v }(),
			Temperature: func() *float64 { v := 0.7; return &v }(),
			TopP:        func() *float64 { v := 0.9; return &v }(),
			LogProbs:    func() *bool { v := true; return &v }(),
			Messages:    []dto.Message{{Role: "system", Content: "you are helpful"}},
		}
		converted, err := adaptor.ConvertOpenAIRequest(nil, info, request)
		require.NoError(t, err, model)
		got := converted.(*dto.GeneralOpenAIRequest)
		// max_tokens moves to max_completion_tokens.
		assert.Nil(t, got.MaxTokens, model)
		require.NotNil(t, got.MaxCompletionTokens, model)
		assert.Equal(t, uint(100), *got.MaxCompletionTokens, model)
		// Sampling parameters are dropped.
		assert.Nil(t, got.Temperature, model)
		assert.Nil(t, got.TopP, model)
		assert.Nil(t, got.LogProbs, model)
		// system role becomes developer.
		require.Len(t, got.Messages, 1, model)
		assert.Equal(t, "developer", got.Messages[0].Role, model)
	}
}

func TestConvertOpenAIRequestGPT4Untouched(t *testing.T) {
	adaptor := &Adaptor{}
	info := &relaycommon.RelayInfo{
		OriginModelName: "gpt-4o",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeOpenAI,
			UpstreamModelName: "gpt-4o",
		},
	}
	request := &dto.GeneralOpenAIRequest{
		Model:       "gpt-4o",
		MaxTokens:   func() *uint { v := uint(100); return &v }(),
		Temperature: func() *float64 { v := 0.7; return &v }(),
		Messages:    []dto.Message{{Role: "system", Content: "you are helpful"}},
	}
	converted, err := adaptor.ConvertOpenAIRequest(nil, info, request)
	require.NoError(t, err)
	got := converted.(*dto.GeneralOpenAIRequest)
	assert.NotNil(t, got.MaxTokens)
	assert.Nil(t, got.MaxCompletionTokens)
	assert.NotNil(t, got.Temperature)
	assert.Equal(t, "system", got.Messages[0].Role)
}
