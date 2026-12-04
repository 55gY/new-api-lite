package relay

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/constant"
	"github.com/55gY/new-api-lite/relay/channel/advancedcustom"
	"github.com/55gY/new-api-lite/relay/channel/aiproxylibrary"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 修前对照：ChannelTypeAdvancedCustom（58）到 APIType 的映射与
// GetAdaptor 分支在实现前不存在；映射失败会回退到 OpenAI adaptor，
// 本测试在实现前 FAIL，实现后通过。
// 注意：GetAdaptor 的入参是 APIType 不是 ChannelType，58 是渠道类型，
// 故先经 ChannelType2APIType(58) 映射再查 GetAdaptor。

func TestGetAdaptorAdvancedCustom(t *testing.T) {
	apiType, ok := common.ChannelType2APIType(constant.ChannelTypeAdvancedCustom)
	require.True(t, ok, "ChannelTypeAdvancedCustom must map to an API type")
	assert.NotEqual(t, constant.APITypeOpenAI, apiType, "must not fall back to OpenAI")

	adaptor := GetAdaptor(apiType)
	require.NotNil(t, adaptor)
	ac, ok := adaptor.(*advancedcustom.Adaptor)
	require.True(t, ok, "got %T", adaptor)
	require.NotNil(t, ac)
	assert.Equal(t, "advanced_custom", adaptor.GetChannelName())
	assert.NotEmpty(t, adaptor.GetModelList())
}

// 修前对照：渠道类型 21（AIProxyLibrary）到 APIType 的映射一直存在，
// 但 GetAdaptor 无对应 case、返回 nil，所有 handler 遇 nil 即报
// invalid api type。本测试在实现前 FAIL，实现后通过。

func TestGetAdaptorAIProxyLibrary(t *testing.T) {
	apiType, ok := common.ChannelType2APIType(constant.ChannelTypeAIProxyLibrary)
	require.True(t, ok, "ChannelTypeAIProxyLibrary must map to an API type")
	assert.Equal(t, constant.APITypeAIProxyLibrary, apiType, "must not fall back to OpenAI")

	adaptor := GetAdaptor(apiType)
	require.NotNil(t, adaptor)
	apl, ok := adaptor.(*aiproxylibrary.Adaptor)
	require.True(t, ok, "got %T", adaptor)
	require.NotNil(t, apl)
	assert.Equal(t, "aiproxylibrary", adaptor.GetChannelName())
}
