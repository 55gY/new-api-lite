package relayconvert

import (
	"errors"
	"fmt"
	"strings"

	"github.com/55gY/new-api-lite/dto"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	claudemessages "github.com/55gY/new-api-lite/service/relayconvert/internal/claude_messages"
	geminichat "github.com/55gY/new-api-lite/service/relayconvert/internal/gemini_chat"
	oaichat "github.com/55gY/new-api-lite/service/relayconvert/internal/oai_chat"
	oairesponses "github.com/55gY/new-api-lite/service/relayconvert/internal/oai_responses"
	"github.com/gin-gonic/gin"
)

// 本地 Converter ID 常量：对照上游 relaykit/relayconvert/request_registry.go
// （upstream-new-api rc.52）逐值移植，不引入 relaykit 模块。
// dto.AdvancedCustom* 侧各自定义了一份同值常量（dto 不能 import 本包，
// 会成环），两处值必须保持一致，见 converter_ids_test.go 的取值断言。
const (
	ConverterNone                            = "none"
	ConverterClaudeMessagesToOpenAIChat      = "anthropic_messages_to_openai_chat_completions"
	ConverterOpenAIChatToClaudeMessages      = "openai_chat_completions_to_anthropic_messages"
	ConverterOpenAIChatToOpenAIResponses     = "openai_chat_completions_to_openai_responses"
	ConverterOpenAIResponsesToOpenAIChat     = "openai_responses_to_openai_chat_completions"
	ConverterOpenAIResponsesToClaudeMessages = "openai_responses_to_claude_messages"
	ConverterOpenAIResponsesToGemini         = "openai_responses_to_gemini_generate_content"
	ConverterGeminiContentToOpenAIChat       = "gemini_generate_content_to_openai_chat_completions"
	ConverterOpenAIChatToGeminiContent       = "openai_chat_completions_to_gemini_generate_content"
	ConverterClaudeMessagesToOpenAIResponses = "claude_messages_to_openai_responses"
	ConverterGeminiContentToOpenAIResponses  = "gemini_generate_content_to_openai_responses"
)

// ErrConverterNotImplemented 表示该转换器不在 mini 分发内：请求方向 10/10
// 已全部落地（responses->gemini 在 C1 第二轮 Phase 2 Step 2.2 完成）；
// 非流式响应方向 2/2 已落地（Phase 2 Step 2.3）；流式响应方向 3/3 已
// 落地（Phase 3，ConvertStreamResponseByID）。剩余返回本错误的是
// 非 Responses 源头的响应/流式方向——它们走各自协议的原生处理，
// 不经 Responses 响应分发。
var ErrConverterNotImplemented = errors.New("converter not implemented")

// IsResponsesSourceConverter 报告转换器是否以 Responses 为源头。
func IsResponsesSourceConverter(converter string) bool {
	switch strings.TrimSpace(converter) {
	case ConverterOpenAIResponsesToOpenAIChat,
		ConverterOpenAIResponsesToClaudeMessages,
		ConverterOpenAIResponsesToGemini:
		return true
	default:
		return false
	}
}

// ConvertRequestByID 是 AdvancedCustom adaptor（Phase 2）用的 mini 分发：
// 按转换器 ID 把请求分发到 lite 已有转换器，返回转换后的请求（any，
// 调用方按方向断言具体类型，与上游 service.ConvertRequestByID 的
// result.Value 用法一致）。
//
// 覆盖 10/10 个请求方向（全部不以 Responses 为源头的 7 个方向 +
// responses->chat，P2-3；responses->claude，第二轮 Phase 2 Step 2.1；
// responses->gemini，第二轮 Phase 2 Step 2.2）：
//   - chat -> claude / gemini / responses：直接分发到已有转换器；
//   - claude / gemini -> chat：直接分发到已有转换器；
//   - claude / gemini -> responses：链式拼装（先转 chat，再 chat -> responses）；
//   - responses -> chat：P2-3 转换器；
//   - responses -> claude：第二轮 Phase 2 Step 2.1 转换器；
//   - responses -> gemini：第二轮 Phase 2 Step 2.2 转换器。
//
// ConverterNone（空字符串亦然）直通，原样返回请求。
// dto 层允许的 jina_rerank_to_sglang 不是请求转换器，不在此分发，
// 应由 adaptor 另行处理；未知转换器返回未注册错误。
// 各转换函数均不使用 gin.Context（仅透传），c 传 nil 亦可。
func ConvertRequestByID(c *gin.Context, info *relaycommon.RelayInfo, converter string, request any) (any, error) {
	converter = strings.TrimSpace(converter)
	if converter == "" {
		converter = ConverterNone
	}
	if converter == ConverterNone {
		return request, nil
	}
	if converter == ConverterOpenAIResponsesToOpenAIChat {
		req, err := asResponsesRequest(request, converter)
		if err != nil {
			return nil, err
		}
		return oairesponses.ResponsesRequestToChatCompletionsRequest(c, req)
	}
	if converter == ConverterOpenAIResponsesToClaudeMessages {
		req, err := asResponsesRequest(request, converter)
		if err != nil {
			return nil, err
		}
		return oairesponses.ResponsesRequestToClaudeMessages(c, req)
	}
	if converter == ConverterOpenAIResponsesToGemini {
		req, err := asResponsesRequest(request, converter)
		if err != nil {
			return nil, err
		}
		return oairesponses.ResponsesRequestToGeminiChat(c, req, info)
	}
	if IsResponsesSourceConverter(converter) {
		return nil, fmt.Errorf("%w: %s", ErrConverterNotImplemented, converter)
	}

	switch converter {
	case ConverterOpenAIChatToClaudeMessages:
		req, err := asChatRequest(request, converter)
		if err != nil {
			return nil, err
		}
		return oaichat.OpenAIChatRequestToClaudeMessages(c, req)
	case ConverterOpenAIChatToGeminiContent:
		req, err := asChatRequest(request, converter)
		if err != nil {
			return nil, err
		}
		return oaichat.OpenAIChatRequestToGeminiGenerateContent(c, req, info)
	case ConverterOpenAIChatToOpenAIResponses:
		req, err := asChatRequest(request, converter)
		if err != nil {
			return nil, err
		}
		return oaichat.ChatCompletionsRequestToResponsesRequest(&req)
	case ConverterClaudeMessagesToOpenAIChat:
		req, err := asClaudeRequest(request, converter)
		if err != nil {
			return nil, err
		}
		return claudemessages.ClaudeMessagesRequestToOpenAIChat(req, info)
	case ConverterGeminiContentToOpenAIChat:
		req, err := asGeminiRequest(request, converter)
		if err != nil {
			return nil, err
		}
		return geminichat.GeminiGenerateContentRequestToOpenAIChat(req, info)
	case ConverterClaudeMessagesToOpenAIResponses:
		req, err := asClaudeRequest(request, converter)
		if err != nil {
			return nil, err
		}
		chatReq, err := claudemessages.ClaudeMessagesRequestToOpenAIChat(req, info)
		if err != nil {
			return nil, err
		}
		return oaichat.ChatCompletionsRequestToResponsesRequest(chatReq)
	case ConverterGeminiContentToOpenAIResponses:
		req, err := asGeminiRequest(request, converter)
		if err != nil {
			return nil, err
		}
		chatReq, err := geminichat.GeminiGenerateContentRequestToOpenAIChat(req, info)
		if err != nil {
			return nil, err
		}
		return oaichat.ChatCompletionsRequestToResponsesRequest(chatReq)
	default:
		return nil, fmt.Errorf("converter %q is not registered", converter)
	}
}

// ConvertResponseByID 是 AdvancedCustom adaptor 用的 mini 分发（响应侧）：
// 按请求转换器 ID 把非流式 Responses 上游响应分发到 lite 已有转换器，
// 返回转换后的响应（any，调用方按方向断言具体类型）与用量统计。
//
// 覆盖 2 个非流式响应方向（第二轮 Phase 2 Step 2.3）：
//   - responses -> chat：ResponsesResponseToChatCompletionsResponse；
//   - responses -> claude：ResponsesResponseToClaudeMessagesResponse。
//
// 其他转换器（非 Responses 源头、流式响应）返回
// ErrConverterNotImplemented：流式响应方向走 ConvertStreamResponseByID
// （Phase 3）。各转换函数均不使用 gin.Context（仅透传），c 传 nil 亦可。
func ConvertResponseByID(c *gin.Context, converter string, response any, id string) (any, *dto.Usage, error) {
	_ = c
	converter = strings.TrimSpace(converter)
	switch converter {
	case ConverterOpenAIResponsesToOpenAIChat:
		resp, err := asResponsesResponse(response, converter)
		if err != nil {
			return nil, nil, err
		}
		return oairesponses.ResponsesResponseToChatCompletionsResponse(resp, id)
	case ConverterOpenAIResponsesToClaudeMessages:
		resp, err := asResponsesResponse(response, converter)
		if err != nil {
			return nil, nil, err
		}
		return oairesponses.ResponsesResponseToClaudeMessagesResponse(resp)
	default:
		return nil, nil, fmt.Errorf("%w: %s", ErrConverterNotImplemented, converter)
	}
}

func asResponsesResponse(response any, converter string) (*dto.OpenAIResponsesResponse, error) {
	switch resp := response.(type) {
	case dto.OpenAIResponsesResponse:
		return &resp, nil
	case *dto.OpenAIResponsesResponse:
		if resp == nil {
			return nil, fmt.Errorf("converter %q received nil OpenAI Responses response", converter)
		}
		return resp, nil
	default:
		return nil, fmt.Errorf("converter %q expects OpenAI Responses response, got %T", converter, response)
	}
}

func asResponsesRequest(request any, converter string) (*dto.OpenAIResponsesRequest, error) {
	switch req := request.(type) {
	case dto.OpenAIResponsesRequest:
		return &req, nil
	case *dto.OpenAIResponsesRequest:
		if req == nil {
			return nil, fmt.Errorf("converter %q received nil OpenAI Responses request", converter)
		}
		return req, nil
	default:
		return nil, fmt.Errorf("converter %q expects OpenAI Responses request, got %T", converter, request)
	}
}

func asChatRequest(request any, converter string) (dto.GeneralOpenAIRequest, error) {
	switch req := request.(type) {
	case dto.GeneralOpenAIRequest:
		return req, nil
	case *dto.GeneralOpenAIRequest:
		if req == nil {
			return dto.GeneralOpenAIRequest{}, fmt.Errorf("converter %q received nil chat completions request", converter)
		}
		return *req, nil
	default:
		return dto.GeneralOpenAIRequest{}, fmt.Errorf("converter %q expects chat completions request, got %T", converter, request)
	}
}

func asClaudeRequest(request any, converter string) (dto.ClaudeRequest, error) {
	switch req := request.(type) {
	case dto.ClaudeRequest:
		return req, nil
	case *dto.ClaudeRequest:
		if req == nil {
			return dto.ClaudeRequest{}, fmt.Errorf("converter %q received nil Claude request", converter)
		}
		return *req, nil
	default:
		return dto.ClaudeRequest{}, fmt.Errorf("converter %q expects Claude request, got %T", converter, request)
	}
}

func asGeminiRequest(request any, converter string) (*dto.GeminiChatRequest, error) {
	switch req := request.(type) {
	case *dto.GeminiChatRequest:
		if req == nil {
			return nil, fmt.Errorf("converter %q received nil Gemini request", converter)
		}
		return req, nil
	case dto.GeminiChatRequest:
		return &req, nil
	default:
		return nil, fmt.Errorf("converter %q expects Gemini request, got %T", converter, request)
	}
}
