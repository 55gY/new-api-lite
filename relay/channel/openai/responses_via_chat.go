package openai

import (
	"fmt"
	"io"
	"net/http"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	"github.com/55gY/new-api-lite/relay/helper"
	"github.com/55gY/new-api-lite/service"
	"github.com/55gY/new-api-lite/service/relayconvert"
	"github.com/55gY/new-api-lite/types"

	"github.com/gin-gonic/gin"
)

// OaiChatToResponsesHandler 把 Chat Completions 上游的完整（非流式）响应回填
// 为 Responses API 响应。对照上游
// relay/channel/openai/responses_via_chat.go 的同名函数（upstream-new-api
// rc.52），转换本身复用 P2-2 已有的 service/relayconvert 导出包装
// ChatCompletionsResponseToResponsesResponse，不复制实现。
//
// 与上游的差异：
//   - lite 无 service.ConvertResponse，改调 relayconvert 的导出包装；
//   - lite 的 dto.OpenAIResponsesResponse.Usage 与 chat 用量是同一类型
//     *dto.Usage，用量回退时直接赋值，不必再经 UsageFromChatUsage 换算；
//   - lite 无 RelayInfo.ObserveResponseModel，跳过该调用；
//   - 响应 ID 沿用 helper.GetResponseID 的 chatcmpl-… 前缀（与 P2-2 的
//     Gemini relay_responses 同款已知局限）。
//
// 流式版 OaiChatToResponsesStreamHandler 是第二轮 Phase 3 落地，见本文件末尾。
func OaiChatToResponsesHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}
	defer service.CloseResponseBodyGracefully(resp)

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}

	var chatResp dto.OpenAITextResponse
	if err := common.Unmarshal(body, &chatResp); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if oaiError := chatResp.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
		return nil, types.WithOpenAIError(*oaiError, resp.StatusCode)
	}

	responsesResp, usage, err := relayconvert.ChatCompletionsResponseToResponsesResponse(&chatResp, helper.GetResponseID(c))
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if usage == nil || usage.TotalTokens == 0 {
		text := service.ExtractOutputTextFromResponses(responsesResp)
		usage = service.ResponseText2Usage(c, text, info.UpstreamModelName, info.GetEstimatePromptTokens())
		responsesResp.Usage = usage
	}

	responseBody, err := common.Marshal(responsesResp)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
	}

	service.IOCopyBytesGracefully(c, resp, responseBody)
	return usage, nil
}

// OaiChatToResponsesStreamHandler 把 Chat Completions 上游的流式响应回填
// 为 Responses API 流式事件。对照上游
// relay/channel/openai/responses_via_chat.go 的同名函数（upstream-new-api
// rc.52）：上游用 relaykit NewResponseStreamState + ConvertStreamResponseChunk
// + FinalizeStreamResponse + FailResponsesStream，lite 用 mini 版
// relayconvert.ConvertStreamResponseByID（同一状态机，见
// service/relayconvert/stream_response.go）。差异：lite 不发 sequence
// number（与 GeminiResponsesStreamHandler 一致）；用量缺失时按非流式
// handler 的做法估算。
func OaiChatToResponsesStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	return streamResponsesFromConverter(c, info, resp, relayconvert.ConverterOpenAIResponsesToOpenAIChat)
}

// streamResponsesFromConverter 把上游 SSE 经 relayconvert 流式转换器转为
// Responses SSE 下发。converterID 决定源头协议（chat/claude）；转换器
// 内部共用同一套 chat→responses 状态机，Claude 方向含 hosted-tool 桥。
// 上游错误包络或无法解析的行由转换器转成 Fail 事件（response.error +
// response.failed）先下发，再以错误停流。
func streamResponsesFromConverter(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response, converterID string) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}
	defer service.CloseResponseBodyGracefully(resp)

	converter, err := relayconvert.ConvertStreamResponseByID(converterID, helper.GetResponseID(c), info.UpstreamModelName)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	var streamErr *types.NewAPIError
	sendEvent := func(event relayconvert.ChatToResponsesStreamEvent) bool {
		data, err := common.Marshal(event.Payload)
		if err != nil {
			streamErr = types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
			return false
		}
		helper.ResponseChunkData(c, dto.ResponsesStreamResponse{Type: event.Type}, string(data))
		return true
	}
	sendEvents := func(events []relayconvert.ChatToResponsesStreamEvent) bool {
		for _, event := range events {
			if !sendEvent(event) {
				return false
			}
		}
		return true
	}

	info.StreamStatus.RequireTerminal()
	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {
		if streamErr != nil {
			sr.Stop(streamErr)
			return
		}
		events, err := converter.ConvertChunk(data)
		if err != nil {
			sendEvents(events)
			streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
			sr.Stop(streamErr)
			return
		}
		if !sendEvents(events) {
			sr.Stop(streamErr)
			return
		}
	})

	if streamErr != nil {
		return nil, streamErr
	}

	usage := converter.Usage()
	if usage == nil || usage.TotalTokens == 0 {
		usage = service.ResponseText2Usage(c, converter.UsageText(), info.UpstreamModelName, info.GetEstimatePromptTokens())
	}
	// 解析出的用量（上游原生用量或估算值）要写回转换器，收尾的
	// response.completed 事件才携带同一份用量——Claude 方向的原生用量
	// 只累积在转换器侧，不在 chat 分块里。
	converter.SetUsage(usage)

	// 客户端已断开：不再向已关闭的连接写收尾事件。
	if info.StreamStatus.EndReason == relaycommon.StreamEndReasonClientGone {
		return usage, nil
	}

	if !sendEvents(converter.Finalize()) {
		if streamErr != nil {
			return nil, streamErr
		}
		return usage, nil
	}
	return usage, nil
}
