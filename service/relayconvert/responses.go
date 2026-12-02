package relayconvert

import (
	"github.com/55gY/new-api-lite/dto"
	claudemessages "github.com/55gY/new-api-lite/service/relayconvert/internal/claude_messages"
	oaichat "github.com/55gY/new-api-lite/service/relayconvert/internal/oai_chat"
	oairesponses "github.com/55gY/new-api-lite/service/relayconvert/internal/oai_responses"
)

// ChatToResponsesStreamState / ChatToResponsesStreamEvent 是
// internal/oai_chat 中 chat 流式分块转 Responses 流式事件的状态机与事件类型，
// 导出别名供 relay/channel 下的适配器复用同一份转换逻辑。
type ChatToResponsesStreamState = oaichat.ChatToResponsesStreamState
type ChatToResponsesStreamEvent = oaichat.ChatToResponsesStreamEvent

// ClaudeHostedStreamBridge / HostedToolStreamStart / HostedToolStreamResult
// 是 internal/claude_messages 中 Claude hosted-tool 流式帧的桥接器与
// 输入类型（第二轮 Phase 3），导出别名供 relay/channel 下的适配器复用。
type ClaudeHostedStreamBridge = claudemessages.ClaudeHostedStreamBridge
type HostedToolStreamStart = oaichat.HostedToolStreamStart
type HostedToolStreamResult = oaichat.HostedToolStreamResult

// NewClaudeHostedStreamBridge 新建 Claude hosted-tool 流式桥接器。
func NewClaudeHostedStreamBridge() *ClaudeHostedStreamBridge {
	return claudemessages.NewClaudeHostedStreamBridge()
}

// ChatCompletionsResponseToResponsesResponse 把 Chat Completions 完整响应
// 转为 Responses API 响应，并返回对应的用量统计。
func ChatCompletionsResponseToResponsesResponse(resp *dto.OpenAITextResponse, id string) (*dto.OpenAIResponsesResponse, *dto.Usage, error) {
	return oaichat.ChatCompletionsResponseToResponsesResponse(resp, id)
}

// ResponsesResponseToChatCompletionsResponse 把 Responses API 完整响应转
// 为 Chat Completions 响应，并返回对应的用量统计（第二轮 Phase 2）。
func ResponsesResponseToChatCompletionsResponse(resp *dto.OpenAIResponsesResponse, id string) (*dto.OpenAITextResponse, *dto.Usage, error) {
	return oairesponses.ResponsesResponseToChatCompletionsResponse(resp, id)
}

// ResponsesResponseToClaudeMessagesResponse 把 Responses API 完整响应转
// 为 Claude Messages 响应，并返回对应的用量统计（第二轮 Phase 2）。
func ResponsesResponseToClaudeMessagesResponse(resp *dto.OpenAIResponsesResponse) (*dto.ClaudeResponse, *dto.Usage, error) {
	return oairesponses.ResponsesResponseToClaudeMessagesResponse(resp)
}

// NewChatToResponsesStreamState 新建 chat 流式分块转 Responses 流式事件的状态机。
func NewChatToResponsesStreamState(id string, model string) *ChatToResponsesStreamState {
	return oaichat.NewChatToResponsesStreamState(id, model)
}

// ChatCompletionsStreamChunkToResponsesEvents 把一个 chat 流式分块转为
// 零个或多个 Responses 流式事件。
func ChatCompletionsStreamChunkToResponsesEvents(chunk *dto.ChatCompletionsStreamResponse, state *ChatToResponsesStreamState) ([]ChatToResponsesStreamEvent, error) {
	return oaichat.ChatCompletionsStreamChunkToResponsesEvents(chunk, state)
}

// FinalizeChatCompletionsStreamToResponses 在流结束时补发收尾事件
// （含 response.completed / response.incomplete，带最终用量）。
func FinalizeChatCompletionsStreamToResponses(state *ChatToResponsesStreamState) []ChatToResponsesStreamEvent {
	return oaichat.FinalizeChatCompletionsStreamToResponses(state)
}
