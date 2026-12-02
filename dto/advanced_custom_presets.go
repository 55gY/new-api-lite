package dto

import (
	"github.com/55gY/new-api-lite/constant"
)

// GetAdvancedCustomPreset 返回 vLLM / SGLang 渠道的默认 AdvancedCustom 配置
// （每次调用返回新对象，调用方可自由修改）。对照上游
// common/advanced_custom_presets.go（upstream-new-api rc.52）逐值移植。
// 58（AdvancedCustom）本身无预设，返回 nil，配置由用户在渠道编辑表单里
// 以 JSON 填写。
//
// 落点说明：上游的预设函数在 common 包（其 dto 在 relaykit 独立模块，不成
// 环）；lite 的 dto 引用 common，common 不能反向引用 dto，故预设函数放
// 在 dto 包。调用方：model/channel.go 的 GetOtherSettings、
// common/endpoint_type.go（后者因不成环，端点列表按本预设的路由硬编码，
// 一致性由 model/channel_presets_test.go 钉住）。
//
// 注意：vLLM / SGLang 渠道在上游是“预设固定”类型——GetOtherSettings 会用
// 本预设覆盖存储的 advanced_custom 配置，用户在前端 JSON 文本域里对
// 62/63 渠道的修改在下次读取时会被预设覆盖（与上游一致）；JSON 编辑器
// 真正起作用的是 58 类型渠道。
func GetAdvancedCustomPreset(channelType int) *AdvancedCustomConfig {
	if channelType != constant.ChannelTypeVLLM && channelType != constant.ChannelTypeSGLang {
		return nil
	}
	config := &AdvancedCustomConfig{}
	for _, path := range []string{"/v1/chat/completions", "/v1/completions", "/v1/responses", "/v1/embeddings", "/v1/messages", AdvancedCustomModelListPath} {
		config.Routes = append(config.Routes, AdvancedCustomRoute{
			IncomingPath: path, UpstreamPath: path, Converter: "none",
			Auth: &AdvancedCustomRouteAuth{Type: AdvancedCustomAuthTypeHeader, Name: "Authorization", Value: "Bearer {api_key}"},
		})
	}
	if channelType == constant.ChannelTypeSGLang {
		for _, path := range []string{"/v1/rerank", "/rerank"} {
			config.Routes = append(config.Routes, AdvancedCustomRoute{
				IncomingPath: path, UpstreamPath: "/v1/rerank", Converter: AdvancedCustomConverterSGLangRerank,
			})
		}
	}
	return config
}
