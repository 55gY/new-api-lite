package ollama

import (
	"testing"

	"github.com/55gY/new-api-lite/dto"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	relayconstant "github.com/55gY/new-api-lite/relay/constant"
	"github.com/55gY/new-api-lite/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetRequestURL(t *testing.T) {
	adaptor := &Adaptor{}
	base := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelBaseUrl: "http://localhost:11434",
		},
		RequestURLPath: "/v1/chat/completions",
		RelayMode:      relayconstant.RelayModeChatCompletions,
	}

	// 默认走原生 /api/chat
	url, err := adaptor.GetRequestURL(base)
	require.NoError(t, err)
	assert.Equal(t, "http://localhost:11434/api/chat", url)

	// 开关打开后走 OpenAI 兼容 /v1/chat/completions
	openAIChat := *base
	openAIChat.ChannelMeta = &relaycommon.ChannelMeta{
		ChannelBaseUrl:       "http://localhost:11434",
		ChannelOtherSettings: dto.ChannelOtherSettings{OllamaOpenAIChat: true},
	}
	openAIChat.RequestURLPath = "/v1/chat/completions"
	openAIChat.RelayMode = relayconstant.RelayModeChatCompletions
	url, err = adaptor.GetRequestURL(&openAIChat)
	require.NoError(t, err)
	assert.Equal(t, "http://localhost:11434/v1/chat/completions", url)

	// Responses 走 /v1/responses
	responses := *base
	responses.ChannelMeta = &relaycommon.ChannelMeta{
		ChannelBaseUrl: "http://localhost:11434",
	}
	responses.RequestURLPath = "/v1/responses"
	responses.RelayMode = relayconstant.RelayModeResponses
	url, err = adaptor.GetRequestURL(&responses)
	require.NoError(t, err)
	assert.Equal(t, "http://localhost:11434/v1/responses", url)

	// Claude 格式直通上游 /v1/messages
	claudeInfo := *base
	claudeInfo.ChannelMeta = &relaycommon.ChannelMeta{
		ChannelBaseUrl: "http://localhost:11434",
	}
	claudeInfo.RelayFormat = types.RelayFormatClaude
	url, err = adaptor.GetRequestURL(&claudeInfo)
	require.NoError(t, err)
	assert.Equal(t, "http://localhost:11434/v1/messages", url)
}
