package relayconvert

import (
	"fmt"
	"strings"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	claudemessages "github.com/55gY/new-api-lite/service/relayconvert/internal/claude_messages"
	geminichat "github.com/55gY/new-api-lite/service/relayconvert/internal/gemini_chat"
	oaichat "github.com/55gY/new-api-lite/service/relayconvert/internal/oai_chat"
)

// StreamResponseConverter 是 responses 源头方向的流式响应转换器：
// 上游 SSE 的一行 JSON（data: 之后的内容）喂给 ConvertChunk，产出零个
// 或多个 Responses 流式事件；流结束时 Finalize 补发收尾事件。
// 三个方向共用同一套 chat→responses 状态机（internal/oai_chat），
// 区别只在源头事件先转成 chat 分块的那一步：chat 直通、Claude 经
// claudemessages（含 hosted-tool 桥）、Gemini 经 geminichat。
//
// ConvertChunk 遇到上游错误包络或无法解析的行时，返回 Fail 事件与
// 非空错误：调用方先把 Fail 事件下发给客户端，再以该错误停流。
// （对照上游 relaykit response_registry 的流式三步：
// NewResponseStreamStateByID / ConvertStreamResponseChunk /
// FinalizeStreamResponse 的 mini 版。）
type StreamResponseConverter interface {
	ConvertChunk(data string) ([]ChatToResponsesStreamEvent, error)
	Finalize() []ChatToResponsesStreamEvent
	Fail(code, message, param string) []ChatToResponsesStreamEvent
	Usage() *dto.Usage
	SetUsage(usage *dto.Usage)
	UsageText() string
}

// ConvertStreamResponseByID 按转换器 ID 新建流式响应转换器。
// 覆盖 3 个 responses 源头流式方向（responses→chat/claude/gemini）；
// 其他转换器（非 Responses 源头、未知）返回 ErrConverterNotImplemented——
// 它们走各自协议的原生流式处理，不经 Responses 流式分发。
// 生产链路：chat/claude 方向由 relay/channel/openai 的两个流式 handler
// 使用；gemini 方向的生产链路仍走既有 GeminiResponsesStreamHandler，
// 本工厂的 gemini 变体只作分发口径统一与单测覆盖，不重写 handler。
func ConvertStreamResponseByID(converter string, id string, model string) (StreamResponseConverter, error) {
	switch strings.TrimSpace(converter) {
	case ConverterOpenAIResponsesToOpenAIChat:
		return newChatStreamConverter(id, model), nil
	case ConverterOpenAIResponsesToClaudeMessages:
		return newClaudeStreamConverter(id, model), nil
	case ConverterOpenAIResponsesToGemini:
		return newGeminiStreamConverter(id, model), nil
	default:
		return nil, fmt.Errorf("%w: %s", ErrConverterNotImplemented, converter)
	}
}

type responsesStreamConverterBase struct {
	state *oaichat.ChatToResponsesStreamState
}

func (b *responsesStreamConverterBase) Finalize() []ChatToResponsesStreamEvent {
	return oaichat.FinalizeChatCompletionsStreamToResponses(b.state)
}

func (b *responsesStreamConverterBase) Fail(code, message, param string) []ChatToResponsesStreamEvent {
	return b.state.Fail(code, message, param)
}

func (b *responsesStreamConverterBase) Usage() *dto.Usage {
	return b.state.Usage
}

func (b *responsesStreamConverterBase) SetUsage(usage *dto.Usage) {
	if b.state != nil && usage != nil {
		b.state.Usage = usage
	}
}

func (b *responsesStreamConverterBase) UsageText() string {
	return b.state.UsageText()
}

type chatStreamConverter struct {
	responsesStreamConverterBase
}

func newChatStreamConverter(id string, model string) *chatStreamConverter {
	return &chatStreamConverter{responsesStreamConverterBase{
		state: oaichat.NewChatToResponsesStreamState(id, model),
	}}
}

func (cv *chatStreamConverter) ConvertChunk(data string) ([]ChatToResponsesStreamEvent, error) {
	if strings.TrimSpace(data) == "" {
		return nil, nil
	}
	var errResp dto.OpenAITextResponse
	if err := common.UnmarshalJsonStr(data, &errResp); err == nil {
		if oaiErr := errResp.GetOpenAIError(); oaiErr != nil && oaiErr.Type != "" {
			return cv.state.Fail("server_error", oaiErr.Message, ""), fmt.Errorf("%s", oaiErr.Message)
		}
	}
	var chunk dto.ChatCompletionsStreamResponse
	if err := common.UnmarshalJsonStr(data, &chunk); err != nil {
		return cv.state.Fail("server_error", err.Error(), ""), err
	}
	return oaichat.ChatCompletionsStreamChunkToResponsesEvents(&chunk, cv.state)
}

type claudeStreamConverter struct {
	responsesStreamConverterBase
	bridge *claudemessages.ClaudeHostedStreamBridge
	info   *claudemessages.ClaudeResponseInfo
}

func newClaudeStreamConverter(id string, model string) *claudeStreamConverter {
	return &claudeStreamConverter{
		responsesStreamConverterBase: responsesStreamConverterBase{
			state: oaichat.NewChatToResponsesStreamState(id, model),
		},
		bridge: claudemessages.NewClaudeHostedStreamBridge(),
		info: &claudemessages.ClaudeResponseInfo{
			ResponseId: id,
			Created:    common.GetTimestamp(),
			Model:      model,
			Usage:      &dto.Usage{},
		},
	}
}

func (cv *claudeStreamConverter) ConvertChunk(data string) ([]ChatToResponsesStreamEvent, error) {
	if strings.TrimSpace(data) == "" {
		return nil, nil
	}
	var claudeResp dto.ClaudeResponse
	if err := common.UnmarshalJsonStr(data, &claudeResp); err != nil {
		return cv.state.Fail("server_error", err.Error(), ""), err
	}
	if claudeErr := claudeResp.GetClaudeError(); claudeErr != nil && claudeErr.Type != "" {
		return cv.state.Fail("server_error", claudeErr.Message, ""), fmt.Errorf("%s", claudeErr.Message)
	}
	events, skip, err := cv.bridge.Convert(&claudeResp, cv.state)
	if err != nil {
		return cv.state.Fail("server_error", err.Error(), ""), err
	}
	if skip {
		return events, nil
	}
	chunk := claudemessages.StreamResponseClaude2OpenAI(&claudeResp)
	if chunk == nil {
		return nil, nil
	}
	claudemessages.FormatClaudeResponseInfo(&claudeResp, chunk, cv.info)
	return oaichat.ChatCompletionsStreamChunkToResponsesEvents(chunk, cv.state)
}

// Usage 优先用 chat 分块自带的用量（Claude 分块不带），否则用
// message_start/message_delta 累积的 Claude 原生用量。
func (cv *claudeStreamConverter) Usage() *dto.Usage {
	if cv.state.Usage != nil && cv.state.Usage.TotalTokens > 0 {
		return cv.state.Usage
	}
	if cv.info.Usage != nil {
		usage := *cv.info.Usage
		if usage.TotalTokens == 0 {
			usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
		}
		if usage.TotalTokens > 0 {
			return &usage
		}
	}
	return cv.state.Usage
}

// Finalize 先把解析出的 Claude 原生用量写回状态机，收尾的
// response.completed 事件才携带同一份用量。
func (cv *claudeStreamConverter) Finalize() []ChatToResponsesStreamEvent {
	if usage := cv.Usage(); usage != nil && usage.TotalTokens > 0 {
		cv.state.Usage = usage
	}
	return oaichat.FinalizeChatCompletionsStreamToResponses(cv.state)
}

type geminiStreamConverter struct {
	responsesStreamConverterBase
}

func newGeminiStreamConverter(id string, model string) *geminiStreamConverter {
	return &geminiStreamConverter{responsesStreamConverterBase{
		state: oaichat.NewChatToResponsesStreamState(id, model),
	}}
}

func (cv *geminiStreamConverter) ConvertChunk(data string) ([]ChatToResponsesStreamEvent, error) {
	if strings.TrimSpace(data) == "" {
		return nil, nil
	}
	var geminiResp dto.GeminiChatResponse
	if err := common.UnmarshalJsonStr(data, &geminiResp); err != nil {
		return cv.state.Fail("server_error", err.Error(), ""), err
	}
	chunk, _ := geminichat.StreamResponseGeminiChat2OpenAI(&geminiResp)
	if chunk == nil {
		return nil, nil
	}
	if geminiResp.UsageMetadata.TotalTokenCount != 0 {
		chunk.Usage = geminichat.UsageFromGeminiMetadata(&geminiResp.UsageMetadata, 0)
	}
	return oaichat.ChatCompletionsStreamChunkToResponsesEvents(chunk, cv.state)
}
