package dto

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/constant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 修前对照：本文件引用的 AdvancedCustom* 符号在实现前不存在，
// go test 编译失败即为 FAIL；实现后全部通过。

func TestAdvancedCustomConfigJSONRoundTrip(t *testing.T) {
	raw := `{
		"advanced_routes": [
			{
				"incoming_path": "/v1/chat/completions",
				"upstream_path": "/v1/messages",
				"converter": "openai_chat_completions_to_anthropic_messages",
				"models": ["gpt-4o", "re:^gpt-"],
				"auth": {"type": "header", "name": "x-api-key", "value": "{api_key}"}
			},
			{
				"incoming_path": "/v1/responses",
				"upstream_path": "/v1/chat/completions",
				"converter": "openai_responses_to_openai_chat_completions"
			},
			{
				"incoming_path": "/v1/models",
				"upstream_path": "https://upstream.example/models",
				"converter": "none"
			},
			{
				"incoming_path": "/v1/chat/completions",
				"upstream_path": "/v1/chat/completions",
				"converter": "none",
				"pass_through_body_enabled": true
			}
		]
	}`
	var cfg AdvancedCustomConfig
	require.NoError(t, common.UnmarshalJsonStr(raw, &cfg))
	require.NoError(t, cfg.Validate())
	require.Len(t, cfg.Routes, 4)

	// 注意：上游 Validate 只在局部归一化空 converter，不回写；此处
	// 第 4 条路由显式写了 none，第 2 条不依赖回写。
	route := cfg.Routes[0]
	assert.Equal(t, "/v1/chat/completions", route.IncomingPath)
	assert.Equal(t, "openai_chat_completions_to_anthropic_messages", route.Converter)
	assert.Equal(t, []string{"gpt-4o", "re:^gpt-"}, route.Models)
	require.NotNil(t, route.Auth)
	assert.Equal(t, AdvancedCustomAuthTypeHeader, route.Auth.Type)
	assert.Equal(t, "x-api-key", route.Auth.Name)
	assert.Equal(t, "{api_key}", route.Auth.Value)
	assert.False(t, route.IsNative())
	assert.False(t, route.SupportsPassThroughBody())

	encoded, err := common.Marshal(cfg)
	require.NoError(t, err)
	var decoded AdvancedCustomConfig
	require.NoError(t, common.Unmarshal(encoded, &decoded))
	assert.Equal(t, cfg, decoded)

	// ChannelOtherSettings 嵌套字段往返：advanced_custom 应随设置 JSON 一起走。
	var settings ChannelOtherSettings
	require.NoError(t, common.UnmarshalJsonStr(`{"advanced_custom":`+raw+`}`, &settings))
	require.NotNil(t, settings.AdvancedCustom)
	require.Len(t, settings.AdvancedCustom.Routes, 4)
	encodedSettings, err := common.Marshal(settings)
	require.NoError(t, err)
	var decodedSettings ChannelOtherSettings
	require.NoError(t, common.Unmarshal(encodedSettings, &decodedSettings))
	assert.Equal(t, settings, decodedSettings)
}

func TestAdvancedCustomValidateConverterPath(t *testing.T) {
	valid := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: "/v1/responses", UpstreamPath: "/v1/chat/completions", Converter: "openai_responses_to_openai_chat_completions"},
	}}
	require.NoError(t, valid.Validate())

	invalid := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: "/v1/chat/completions", UpstreamPath: "/v1/chat/completions", Converter: "openai_responses_to_openai_chat_completions"},
	}}
	err := invalid.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "converter does not match incoming_path")

	unknown := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: "/v1/chat/completions", UpstreamPath: "/v1/chat/completions", Converter: "bogus_converter"},
	}}
	require.Error(t, unknown.Validate())

	require.Error(t, (&AdvancedCustomConfig{}).Validate())
	require.Error(t, (*AdvancedCustomConfig)(nil).Validate())
}

func TestAdvancedCustomValidateManagementRoutes(t *testing.T) {
	valid := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: AdvancedCustomModelListPath, UpstreamPath: "https://upstream.example/models", Converter: "none"},
		{IncomingPath: AdvancedCustomBalancePath, UpstreamPath: "/provider/balance", Converter: "none"},
	}}
	require.NoError(t, valid.Validate())
	route, ok := valid.ModelListRoute()
	require.True(t, ok)
	assert.Equal(t, "https://upstream.example/models", route.UpstreamPath)
	route, ok = valid.BalanceRoute()
	require.True(t, ok)
	assert.Equal(t, "/provider/balance", route.UpstreamPath)

	cases := []struct {
		name   string
		routes []AdvancedCustomRoute
		want   string
	}{
		{name: "model list with models", routes: []AdvancedCustomRoute{
			{IncomingPath: AdvancedCustomModelListPath, UpstreamPath: "/v1/models", Models: []string{"gpt-4o"}},
		}, want: "models must be empty"},
		{name: "model list with converter", routes: []AdvancedCustomRoute{
			{IncomingPath: AdvancedCustomModelListPath, UpstreamPath: "/v1/models", Converter: "openai_chat_completions_to_openai_responses"},
		}, want: "converter must be none"},
		{name: "model list with placeholder", routes: []AdvancedCustomRoute{
			{IncomingPath: AdvancedCustomModelListPath, UpstreamPath: "/v1/models/{model}"},
		}, want: "upstream_path must not contain {model}"},
		{name: "duplicate model list", routes: []AdvancedCustomRoute{
			{IncomingPath: AdvancedCustomModelListPath, UpstreamPath: "/v1/models"},
			{IncomingPath: AdvancedCustomModelListPath, UpstreamPath: "/provider/models"},
		}, want: "duplicates the /v1/models route"},
		{name: "balance with pass through", routes: []AdvancedCustomRoute{
			{IncomingPath: AdvancedCustomBalancePath, UpstreamPath: "/provider/balance", PassThroughBodyEnabled: true},
		}, want: "pass_through_body_enabled must be false"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := (&AdvancedCustomConfig{Routes: tc.routes}).Validate()
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}

func TestAdvancedCustomValidateDuplicateModels(t *testing.T) {
	disjoint := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: "/v1/responses", UpstreamPath: "/v1/chat/completions", Converter: "openai_responses_to_openai_chat_completions", Models: []string{"gpt-4o"}},
		{IncomingPath: "/v1/responses", UpstreamPath: "/v1beta/models/{model}:generateContent", Converter: "openai_responses_to_gemini_generate_content", Models: []string{"gemini-2.5-flash"}},
	}}
	require.NoError(t, disjoint.Validate())

	overlap := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: "/v1/responses", UpstreamPath: "/v1/chat/completions", Converter: "openai_responses_to_openai_chat_completions", Models: []string{"shared-model"}},
		{IncomingPath: "/v1/responses", UpstreamPath: "/v1beta/models/{model}:generateContent", Converter: "openai_responses_to_gemini_generate_content", Models: []string{"shared-model"}},
	}}
	err := overlap.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "models overlaps")

	twoCatchAll := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: "/v1/responses", UpstreamPath: "/v1/chat/completions", Converter: "openai_responses_to_openai_chat_completions"},
		{IncomingPath: "/v1/responses", UpstreamPath: "/v1beta/models/{model}:generateContent", Converter: "openai_responses_to_gemini_generate_content"},
	}}
	err = twoCatchAll.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "catch-all already exists")

	invalidRegex := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: "/v1/responses", UpstreamPath: "/v1/chat/completions", Converter: "openai_responses_to_openai_chat_completions", Models: []string{"re:["}},
	}}
	err = invalidRegex.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "regex is invalid")

	emptyRegex := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: "/v1/responses", UpstreamPath: "/v1/chat/completions", Converter: "openai_responses_to_openai_chat_completions", Models: []string{"re:"}},
	}}
	err = emptyRegex.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "regex is empty")
}

func TestAdvancedCustomMatchPathForModel(t *testing.T) {
	cfg := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: "/v1/responses", UpstreamPath: "/v1beta/models/{model}:generateContent", Converter: "openai_responses_to_gemini_generate_content", Models: []string{"re:^gemini-"}},
		{IncomingPath: "/v1/responses", UpstreamPath: "/v1/chat/completions", Converter: "openai_responses_to_openai_chat_completions", Models: []string{"gpt-4o"}},
		{IncomingPath: "/v1/responses", UpstreamPath: "/v1/responses", Converter: "none"},
	}}
	require.NoError(t, cfg.Validate())

	route, ok := cfg.MatchPathForModel("/v1/responses", "gemini-2.5-flash")
	require.True(t, ok)
	assert.Equal(t, "openai_responses_to_gemini_generate_content", route.Converter)

	route, ok = cfg.MatchPathForModel("/v1/responses", "gpt-4o")
	require.True(t, ok)
	assert.Equal(t, "openai_responses_to_openai_chat_completions", route.Converter)

	route, ok = cfg.MatchPathForModel("/v1/responses", "unknown-model")
	require.True(t, ok)
	assert.Equal(t, "none", route.Converter)
	assert.True(t, route.IsNative())
	assert.True(t, route.SupportsPassThroughBody())

	_, ok = cfg.MatchPathForModel("/v1/chat/completions", "gpt-4o")
	assert.False(t, ok)
	assert.True(t, cfg.SupportsPath("/v1/responses"))
	assert.False(t, cfg.SupportsPath("/v1/messages"))
	assert.True(t, cfg.SupportsPathForModel("/v1/responses", "gpt-4o"))
}

func TestAdvancedCustomMatchPathModelPlaceholder(t *testing.T) {
	cfg := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: "/v1beta/models/{model}:generateContent", UpstreamPath: "/v1beta/models/{model}:generateContent", Converter: "gemini_generate_content_to_openai_chat_completions"},
	}}
	route, ok := cfg.MatchPath("/v1beta/models/gemini-2.5-flash:generateContent")
	require.True(t, ok)
	assert.Equal(t, "gemini_generate_content_to_openai_chat_completions", route.Converter)
	// 流式等价路径：:generateContent 路由也匹配 :streamGenerateContent。
	route, ok = cfg.MatchPath("/v1beta/models/gemini-2.5-flash:streamGenerateContent")
	require.True(t, ok)
	assert.Equal(t, "gemini_generate_content_to_openai_chat_completions", route.Converter)
	_, ok = cfg.MatchPath("/v1beta/models/gemini-2.5-flash:embedContent")
	assert.False(t, ok)
}

func TestAdvancedCustomSupportedEndpointTypesForModel(t *testing.T) {
	cfg := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: "/v1/responses", UpstreamPath: "/v1beta/models/{model}:generateContent", Converter: "openai_responses_to_gemini_generate_content", Models: []string{"re:^gemini-"}},
		{IncomingPath: "/v1beta/models/{model}:generateContent", UpstreamPath: "/v1beta/models/{model}:generateContent", Models: []string{"re:^gemini-"}},
		{IncomingPath: "/v1/chat/completions", UpstreamPath: "/v1/chat/completions", Models: []string{"gpt-4o"}},
		{IncomingPath: "/v1/messages", UpstreamPath: "/v1/messages"},
		{IncomingPath: "/custom/endpoint", UpstreamPath: "/custom/endpoint"},
	}}
	require.NoError(t, cfg.Validate())
	assert.Equal(t, []constant.EndpointType{
		constant.EndpointTypeOpenAIResponse,
		constant.EndpointTypeGemini,
		constant.EndpointTypeAnthropic,
	}, cfg.SupportedEndpointTypesForModel("gemini-2.5-flash"))
	assert.Equal(t, []constant.EndpointType{
		constant.EndpointTypeOpenAI,
		constant.EndpointTypeAnthropic,
	}, cfg.SupportedEndpointTypesForModel("gpt-4o"))
	assert.Equal(t, []constant.EndpointType{
		constant.EndpointTypeAnthropic,
	}, cfg.SupportedEndpointTypesForModel("other-model"))
}

func TestAdvancedCustomRouteAuthAndConverterAllowed(t *testing.T) {
	assert.True(t, IsAdvancedCustomConverterAllowed("none"))
	assert.True(t, IsAdvancedCustomConverterAllowed(AdvancedCustomConverterSGLangRerank))
	assert.True(t, IsAdvancedCustomConverterAllowed("openai_chat_completions_to_anthropic_messages"))
	assert.True(t, IsAdvancedCustomConverterAllowed("claude_messages_to_openai_responses"))
	assert.True(t, IsAdvancedCustomConverterAllowed("gemini_generate_content_to_openai_responses"))
	assert.False(t, IsAdvancedCustomConverterAllowed("bogus"))
	assert.False(t, IsAdvancedCustomConverterAllowed(""))

	// SGLang rerank 只允许挂在 /v1/rerank（或 /rerank）上。
	rerank := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: "/v1/rerank", UpstreamPath: "/v1/rerank", Converter: AdvancedCustomConverterSGLangRerank, PassThroughBodyEnabled: true},
	}}
	require.NoError(t, rerank.Validate())
	assert.True(t, rerank.Routes[0].SupportsPassThroughBody())

	// auth 类型校验：header/query 必须有名有值，none 不校验。
	badAuth := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: "/v1/chat/completions", UpstreamPath: "/v1/chat/completions", Auth: &AdvancedCustomRouteAuth{Type: AdvancedCustomAuthTypeHeader, Name: "", Value: "v"}},
	}}
	err := badAuth.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "auth.name is required")

	badType := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: "/v1/chat/completions", UpstreamPath: "/v1/chat/completions", Auth: &AdvancedCustomRouteAuth{Type: "bogus"}},
	}}
	err = badType.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "auth.type is invalid")

	// query 认证不往 header 写、也不报错；none 同理。
	queryAuth := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: "/v1/chat/completions", UpstreamPath: "/v1/chat/completions", Auth: &AdvancedCustomRouteAuth{Type: AdvancedCustomAuthTypeQuery, Name: "key", Value: "{api_key}"}},
	}}
	require.NoError(t, queryAuth.Validate())
	assert.Equal(t, AdvancedCustomAuthTypeNone, "none")
	assert.Equal(t, "/v1/models", AdvancedCustomModelListPath)
	assert.Equal(t, "/v1/dashboard/billing/credit_grants", AdvancedCustomBalancePath)
}
