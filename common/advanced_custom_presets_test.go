package common

import (
	"testing"

	"github.com/55gY/new-api-lite/constant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// C4：vLLM（62）/ SGLang（63）映射到 advanced_custom 渠道类型。

func TestVLLMSGLangMapToAdvancedCustomAPIType(t *testing.T) {
	for _, channelType := range []int{constant.ChannelTypeVLLM, constant.ChannelTypeSGLang} {
		apiType, ok := ChannelType2APIType(channelType)
		assert.True(t, ok, "channelType %d", channelType)
		assert.Equal(t, constant.APITypeAdvancedCustom, apiType, "channelType %d", channelType)
	}
}

func TestVLLMSGLangChannelTypeNamesAndBaseURLs(t *testing.T) {
	assert.Equal(t, "vLLM", constant.GetChannelTypeName(constant.ChannelTypeVLLM))
	assert.Equal(t, "SGLang", constant.GetChannelTypeName(constant.ChannelTypeSGLang))
	require.Greater(t, len(constant.ChannelBaseURLs), constant.ChannelTypeSGLang)
	assert.Equal(t, "", constant.ChannelBaseURLs[constant.ChannelTypeVLLM])
	assert.Equal(t, "", constant.ChannelBaseURLs[constant.ChannelTypeSGLang])
}

func TestVLLMSGLangEndpointTypes(t *testing.T) {
	// 与 dto.GetAdvancedCustomPreset 的路由映射一致（见
	// dto/advanced_custom_presets.go 落点说明；一致性另由
	// model/channel_presets_test.go 钉住）。
	vllm := GetEndpointTypesByChannelType(constant.ChannelTypeVLLM, "served-model")
	assert.Equal(t,
		[]constant.EndpointType{
			constant.EndpointTypeOpenAI,
			constant.EndpointTypeOpenAIResponse,
			constant.EndpointTypeEmbeddings,
			constant.EndpointTypeAnthropic,
		},
		vllm,
	)
	sglang := GetEndpointTypesByChannelType(constant.ChannelTypeSGLang, "served-model")
	assert.Equal(t,
		[]constant.EndpointType{
			constant.EndpointTypeOpenAI,
			constant.EndpointTypeOpenAIResponse,
			constant.EndpointTypeEmbeddings,
			constant.EndpointTypeAnthropic,
			constant.EndpointTypeJinaRerank,
		},
		sglang,
	)
}
