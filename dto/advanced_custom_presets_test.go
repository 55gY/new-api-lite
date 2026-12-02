package dto

import (
	"testing"

	"github.com/55gY/new-api-lite/constant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 修前对照：GetAdvancedCustomPreset / ChannelTypeVLLM / ChannelTypeSGLang 在
// 实现前不存在，本文件编译失败即为 FAIL；实现后全部通过。

func routeIncomingPaths(preset *AdvancedCustomConfig) []string {
	paths := make([]string, 0, len(preset.Routes))
	for _, route := range preset.Routes {
		paths = append(paths, route.IncomingPath)
	}
	return paths
}

func TestGetAdvancedCustomPresetVLLM(t *testing.T) {
	preset := GetAdvancedCustomPreset(constant.ChannelTypeVLLM)
	require.NotNil(t, preset)
	require.Len(t, preset.Routes, 6)
	assert.Equal(t,
		[]string{"/v1/chat/completions", "/v1/completions", "/v1/responses", "/v1/embeddings", "/v1/messages", "/v1/models"},
		routeIncomingPaths(preset),
	)
	for _, route := range preset.Routes {
		assert.Equal(t, "none", route.Converter, "route %s", route.IncomingPath)
		assert.Equal(t, route.IncomingPath, route.UpstreamPath)
		require.NotNil(t, route.Auth, "route %s", route.IncomingPath)
		assert.Equal(t, "header", route.Auth.Type)
		assert.Equal(t, "Authorization", route.Auth.Name)
		assert.Equal(t, "Bearer {api_key}", route.Auth.Value)
	}
	require.NoError(t, preset.Validate())
	_, ok := preset.ModelListRoute()
	assert.True(t, ok)
}

func TestGetAdvancedCustomPresetSGLang(t *testing.T) {
	preset := GetAdvancedCustomPreset(constant.ChannelTypeSGLang)
	require.NotNil(t, preset)
	require.Len(t, preset.Routes, 8)
	assert.Equal(t,
		[]string{"/v1/chat/completions", "/v1/completions", "/v1/responses", "/v1/embeddings", "/v1/messages", "/v1/models", "/v1/rerank", "/rerank"},
		routeIncomingPaths(preset),
	)
	for _, route := range preset.Routes[6:] {
		assert.Equal(t, "/v1/rerank", route.UpstreamPath, "route %s", route.IncomingPath)
		assert.Equal(t, "jina_rerank_to_sglang", route.Converter, "route %s", route.IncomingPath)
		assert.Nil(t, route.Auth, "route %s", route.IncomingPath)
	}
	require.NoError(t, preset.Validate())
	_, ok := preset.ModelListRoute()
	assert.True(t, ok)
}

func TestGetAdvancedCustomPresetNonPresetTypes(t *testing.T) {
	assert.Nil(t, GetAdvancedCustomPreset(constant.ChannelTypeAdvancedCustom))
	assert.Nil(t, GetAdvancedCustomPreset(constant.ChannelTypeOpenAI))
	assert.Nil(t, GetAdvancedCustomPreset(0))
}

func TestGetAdvancedCustomPresetReturnsFreshCopy(t *testing.T) {
	a := GetAdvancedCustomPreset(constant.ChannelTypeVLLM)
	b := GetAdvancedCustomPreset(constant.ChannelTypeVLLM)
	a.Routes[0].IncomingPath = "/v1/changed"
	assert.NotEqual(t, "/v1/changed", b.Routes[0].IncomingPath)
}
