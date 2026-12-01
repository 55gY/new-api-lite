package sub2api_test

import (
	"testing"

	"github.com/55gY/new-api-lite/constant"
	"github.com/55gY/new-api-lite/relay"
	"github.com/55gY/new-api-lite/relay/channel/sub2api"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	relayconstant "github.com/55gY/new-api-lite/relay/constant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetRequestURLAlphaSearch(t *testing.T) {
	adaptor := &sub2api.Adaptor{}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:    constant.ChannelTypeSub2API,
			ChannelBaseUrl: "https://sub2api.example",
		},
		RequestURLPath: "/v1/alpha/search",
		RelayMode:      relayconstant.RelayModeAlphaSearch,
	}

	url, err := adaptor.GetRequestURL(info)
	require.NoError(t, err)
	assert.Equal(t, "https://sub2api.example/v1/alpha/search", url)
}

func TestAdaptorInheritsNewAPIPassthrough(t *testing.T) {
	adaptor := &sub2api.Adaptor{}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:    constant.ChannelTypeSub2API,
			ChannelBaseUrl: "https://sub2api.example",
		},
		RequestURLPath: "/v1/responses/compact",
		RelayMode:      relayconstant.RelayModeResponsesCompact,
	}

	url, err := adaptor.GetRequestURL(info)
	require.NoError(t, err)
	assert.Equal(t, "https://sub2api.example/v1/responses/compact", url)
	assert.Equal(t, "sub2api", adaptor.GetChannelName())
	assert.Empty(t, adaptor.GetModelList())
}

func TestGetAdaptorSub2API(t *testing.T) {
	adaptor := relay.GetAdaptor(constant.APITypeSub2API)
	require.NotNil(t, adaptor)
	assert.Equal(t, "sub2api", adaptor.GetChannelName())
}

func TestGetRequestURLDeepSeekTools(t *testing.T) {
	for _, tc := range []struct {
		mode int
		path string
	}{
		{relayconstant.RelayModeToolsSearch, "/v1/tools/search"},
		{relayconstant.RelayModeToolsFetch, "/v1/tools/fetch"},
	} {
		adaptor := &sub2api.Adaptor{}
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:    constant.ChannelTypeSub2API,
				ChannelBaseUrl: "https://sub2api.example",
			},
			RequestURLPath: tc.path,
			RelayMode:      tc.mode,
		}
		url, err := adaptor.GetRequestURL(info)
		require.NoError(t, err)
		assert.Equal(t, "https://sub2api.example"+tc.path, url)
	}
}
