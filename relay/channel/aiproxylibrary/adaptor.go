package aiproxylibrary

import (
	"github.com/55gY/new-api-lite/relay/channel/openai"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
)

// Adaptor 是 AIProxyLibrary（渠道类型 21）的 OpenAI 兼容适配器。
//
// 按决策 36（审计附录 D）补 OpenAI 兼容映射：复用 openai.Adaptor 的
// 全部中继行为，仅覆写渠道名与模型列表，与 OpenRouter/Xinference
// 复用 OpenAI adaptor 的模式一致。
//
// 注意：上游 one-api 的 aiproxy 适配器走的是独立的知识库协议
// （LibraryRequest，含 libraryId），不是 OpenAI 兼容协议；
// 本映射未实现该协议，渠道表单里的“知识库 ID”（other 字段）
// 目前不会发往上游，请求按普通 chat completions 走
// {base}/v1/chat/completions。若之后要接知识库问答协议，
// 在本包内实现 ConvertOpenAIRequest/GetRequestURL 即可。
type Adaptor struct {
	openai.Adaptor
}

// Init 透传给内嵌的 OpenAI adaptor，记录渠道类型。
func (a *Adaptor) Init(info *relaycommon.RelayInfo) {
	a.Adaptor.Init(info)
}

func (a *Adaptor) GetChannelName() string {
	return ChannelName
}

func (a *Adaptor) GetModelList() []string {
	return ModelList
}
