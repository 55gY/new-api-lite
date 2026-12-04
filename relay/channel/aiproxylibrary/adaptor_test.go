package aiproxylibrary_test

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/constant"
	"github.com/55gY/new-api-lite/relay"
	"github.com/55gY/new-api-lite/relay/channel/aiproxylibrary"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	relayconstant "github.com/55gY/new-api-lite/relay/constant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OpenAI 兼容映射：chat completions 直接拼到渠道 base URL 之后，
// 与 OpenRouter/Xinference 等复用 OpenAI adaptor 的渠道一致。
func TestGetRequestURLChatCompletions(t *testing.T) {
	adaptor := &aiproxylibrary.Adaptor{}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:    constant.ChannelTypeAIProxyLibrary,
			ChannelBaseUrl: "https://api.aiproxy.io",
		},
		RequestURLPath: "/v1/chat/completions",
		RelayMode:      relayconstant.RelayModeChatCompletions,
	}

	url, err := adaptor.GetRequestURL(info)
	require.NoError(t, err)
	assert.Equal(t, "https://api.aiproxy.io/v1/chat/completions", url)
	assert.Equal(t, "aiproxylibrary", adaptor.GetChannelName())
	// 知识库渠道无固定上游模型列表，模型由渠道配置决定。
	assert.Empty(t, adaptor.GetModelList())
}

func TestGetAdaptorAIProxyLibrary(t *testing.T) {
	apiType, ok := common.ChannelType2APIType(constant.ChannelTypeAIProxyLibrary)
	require.True(t, ok, "ChannelTypeAIProxyLibrary must map to an API type")
	assert.Equal(t, constant.APITypeAIProxyLibrary, apiType, "must not fall back to OpenAI")

	adaptor := relay.GetAdaptor(apiType)
	require.NotNil(t, adaptor)
	assert.Equal(t, "aiproxylibrary", adaptor.GetChannelName())
}
