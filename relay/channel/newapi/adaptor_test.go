package newapi_test

import (
	"testing"

	"github.com/55gY/new-api-lite/constant"
	"github.com/55gY/new-api-lite/relay"
	"github.com/55gY/new-api-lite/relay/channel/newapi"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	relayconstant "github.com/55gY/new-api-lite/relay/constant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetRequestURLAlphaSearch(t *testing.T) {
	adaptor := &newapi.Adaptor{}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:    constant.ChannelTypeNewAPI,
			ChannelBaseUrl: "https://newapi.example",
		},
		RequestURLPath: "/v1/alpha/search",
		RelayMode:      relayconstant.RelayModeAlphaSearch,
	}

	url, err := adaptor.GetRequestURL(info)
	require.NoError(t, err)
	assert.Equal(t, "https://newapi.example/v1/alpha/search", url)
}

func TestGetRequestURLPassthrough(t *testing.T) {
	adaptor := &newapi.Adaptor{}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:    constant.ChannelTypeNewAPI,
			ChannelBaseUrl: "https://newapi.example",
		},
		RequestURLPath: "/v1/chat/completions",
		RelayMode:      relayconstant.RelayModeChatCompletions,
	}

	url, err := adaptor.GetRequestURL(info)
	require.NoError(t, err)
	assert.Equal(t, "https://newapi.example/v1/chat/completions", url)
	assert.Equal(t, "newapi", adaptor.GetChannelName())
	assert.Empty(t, adaptor.GetModelList())
}

func TestPath2RelayModeAlphaSearch(t *testing.T) {
	assert.Equal(t, relayconstant.RelayModeAlphaSearch, relayconstant.Path2RelayMode("/v1/alpha/search"))
}

func TestGetAdaptorNewAPI(t *testing.T) {
	adaptor := relay.GetAdaptor(constant.APITypeNewAPI)
	require.NotNil(t, adaptor)
	assert.Equal(t, "newapi", adaptor.GetChannelName())
}

func TestGetRequestURLDeepSeekTools(t *testing.T) {
	for _, tc := range []struct {
		mode int
		path string
	}{
		{relayconstant.RelayModeToolsSearch, "/v1/tools/search"},
		{relayconstant.RelayModeToolsFetch, "/v1/tools/fetch"},
	} {
		adaptor := &newapi.Adaptor{}
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:    constant.ChannelTypeNewAPI,
				ChannelBaseUrl: "https://newapi.example",
			},
			RequestURLPath: tc.path,
			RelayMode:      tc.mode,
		}
		url, err := adaptor.GetRequestURL(info)
		require.NoError(t, err)
		assert.Equal(t, "https://newapi.example"+tc.path, url)
	}
}
