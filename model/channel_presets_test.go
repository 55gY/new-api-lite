package model

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/constant"
	"github.com/55gY/new-api-lite/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// C4 预设接线：GetOtherSettings 对 vLLM / SGLang 用预设覆盖 advanced_custom，
// 对 58 类型渠道保留存储的配置。测试不触库（合法 JSON 不走 Save 分支）。

func TestGetOtherSettingsAppliesAdvancedCustomPreset(t *testing.T) {
	for _, channelType := range []int{constant.ChannelTypeVLLM, constant.ChannelTypeSGLang} {
		channel := &Channel{Type: channelType, OtherSettings: "{}"}
		settings := channel.GetOtherSettings()
		require.NotNil(t, settings.AdvancedCustom, "channelType %d", channelType)
		_, ok := settings.AdvancedCustom.ModelListRoute()
		assert.True(t, ok, "channelType %d 应有模型列表路由", channelType)
		require.NoError(t, settings.AdvancedCustom.Validate(), "channelType %d", channelType)
	}
}

func TestGetOtherSettingsPresetOverridesStoredConfig(t *testing.T) {
	// 62/63 渠道即使存了自定义 advanced_custom，读取时也以预设为准（上游行为）。
	channel := &Channel{
		Type:          constant.ChannelTypeVLLM,
		OtherSettings: `{"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"https://custom.example/v1/chat/completions","converter":"none"}]}}`,
	}
	settings := channel.GetOtherSettings()
	require.NotNil(t, settings.AdvancedCustom)
	require.Len(t, settings.AdvancedCustom.Routes, 6)
	assert.Equal(t, "/v1/chat/completions", settings.AdvancedCustom.Routes[0].IncomingPath)
	assert.Equal(t, "/v1/chat/completions", settings.AdvancedCustom.Routes[0].UpstreamPath)
}

func TestGetOtherSettingsPreservesAdvancedCustomChannelConfig(t *testing.T) {
	// 58 类型渠道无预设，存储的配置原样保留。
	channel := &Channel{
		Type:          constant.ChannelTypeAdvancedCustom,
		OtherSettings: `{"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"https://custom.example/v1/chat/completions","converter":"none"}]}}`,
	}
	settings := channel.GetOtherSettings()
	require.NotNil(t, settings.AdvancedCustom)
	require.Len(t, settings.AdvancedCustom.Routes, 1)
	assert.Equal(t, "https://custom.example/v1/chat/completions", settings.AdvancedCustom.Routes[0].UpstreamPath)
}

func TestPresetEndpointTypesMatchCommonEndpointTypes(t *testing.T) {
	// common 不能引用 dto，端点列表是按预设硬编码的；此处钉住两者一致，
	// 预设路由改了这里会先失败。
	for _, channelType := range []int{constant.ChannelTypeVLLM, constant.ChannelTypeSGLang} {
		preset := dto.GetAdvancedCustomPreset(channelType)
		require.NotNil(t, preset, "channelType %d", channelType)
		want := preset.SupportedEndpointTypesForModel("served-model")
		got := common.GetEndpointTypesByChannelType(channelType, "served-model")
		assert.Equal(t, want, got, "channelType %d", channelType)
	}
}
