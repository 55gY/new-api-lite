package gemini

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/constant"
	"github.com/55gY/new-api-lite/dto"
	"github.com/55gY/new-api-lite/logger"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	"github.com/55gY/new-api-lite/relay/helper"
	"github.com/55gY/new-api-lite/service"
	"github.com/55gY/new-api-lite/service/relayconvert"
	"github.com/55gY/new-api-lite/types"

	"github.com/gin-gonic/gin"
)

// GeminiResponsesHandler 处理 Gemini generateContent 的非流式响应，
// 经 gemini→chat→responses 两步转为 OpenAI Responses API 响应。
func GeminiResponsesHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	logger.LogDebug(c, "Gemini responses response body: %s", responseBody)

	var geminiResponse dto.GeminiChatResponse
	if err := common.Unmarshal(responseBody, &geminiResponse); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if len(geminiResponse.Candidates) == 0 {
		usage := buildUsageFromGeminiMetadata(geminiResponse.UsageMetadata, info.GetEstimatePromptTokens())
		if geminiResponse.PromptFeedback != nil && geminiResponse.PromptFeedback.BlockReason != nil {
			info.PerformanceBusinessRejection = true
			common.SetContextKey(c, constant.ContextKeyAdminRejectReason, fmt.Sprintf("gemini_block_reason=%s", *geminiResponse.PromptFeedback.BlockReason))
			return &usage, types.NewOpenAIError(
				errors.New("request blocked by Gemini API: "+*geminiResponse.PromptFeedback.BlockReason),
				types.ErrorCodePromptBlocked,
				http.StatusBadRequest,
			)
		}
		common.SetContextKey(c, constant.ContextKeyAdminRejectReason, "gemini_empty_candidates")
		return &usage, types.NewOpenAIError(
			errors.New("empty response from Gemini API"),
			types.ErrorCodeEmptyResponse,
			http.StatusInternalServerError,
		)
	}

	chatResp := responseGeminiChat2OpenAI(c, &geminiResponse)
	chatResp.Model = info.UpstreamModelName
	usage := buildUsageFromGeminiMetadata(geminiResponse.UsageMetadata, info.GetEstimatePromptTokens())
	chatResp.Usage = usage

	responsesResp, convertedUsage, err := relayconvert.ChatCompletionsResponseToResponsesResponse(chatResp, helper.GetResponseID(c))
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	responsesResp.Model = info.UpstreamModelName

	responseBody, err = common.Marshal(responsesResp)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
	}
	service.IOCopyBytesGracefully(c, resp, responseBody)
	return convertedUsage, nil
}

// GeminiResponsesStreamHandler 处理 Gemini streamGenerateContent 的流式响应，
// 每块先转 chat 流式分块，再经 chat→responses 状态机转为 Responses 流式事件下发。
func GeminiResponsesStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	id := helper.GetResponseID(c)
	created := common.GetTimestamp()
	state := relayconvert.NewChatToResponsesStreamState(id, info.UpstreamModelName)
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

	usage, streamAPIError := geminiStreamHandler(c, info, resp, func(_ string, geminiResponse *dto.GeminiChatResponse) bool {
		chatChunk, _ := streamResponseGeminiChat2OpenAI(geminiResponse)
		chatChunk.Id = id
		chatChunk.Created = created
		chatChunk.Model = info.UpstreamModelName
		if geminiResponse.UsageMetadata.TotalTokenCount != 0 {
			chunkUsage := buildUsageFromGeminiMetadata(geminiResponse.UsageMetadata, info.GetEstimatePromptTokens())
			chatChunk.Usage = &chunkUsage
		}
		events, err := relayconvert.ChatCompletionsStreamChunkToResponsesEvents(chatChunk, state)
		if err != nil {
			streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
			return false
		}
		for _, event := range events {
			if !sendEvent(event) {
				return false
			}
		}
		return true
	})
	if streamAPIError != nil {
		return usage, streamAPIError
	}
	if streamErr != nil {
		return nil, streamErr
	}
	for _, event := range relayconvert.FinalizeChatCompletionsStreamToResponses(state) {
		if !sendEvent(event) {
			if streamErr != nil {
				return usage, streamErr
			}
			return usage, nil
		}
	}
	return usage, nil
}

// responsesRequestToChatRequest 把 Responses API 请求转为 Chat Completions
// 请求，再由已有的 CovertOpenAI2Gemini 转为 Gemini generateContent 请求。
// 链路：Responses input（string / 消息数组 / function_call /
// function_call_output）→ chat messages；instructions → system 消息；
// tools（function / web_search_preview / code_interpreter）与 tool_choice、
// text.format、temperature / top_p / max_output_tokens / reasoning.effort
// 一并透传。previous_response_id 需服务端存取上一轮响应，Gemini
// generateContent 无此能力，明确报错而非静默丢弃。
func responsesRequestToChatRequest(req *dto.OpenAIResponsesRequest) (*dto.GeneralOpenAIRequest, error) {
	if req == nil {
		return nil, errors.New("request is nil")
	}
	if req.PreviousResponseID != "" {
		return nil, errors.New("previous_response_id is not supported for Gemini channel")
	}

	chatReq := &dto.GeneralOpenAIRequest{
		Model:               req.Model,
		Temperature:         req.Temperature,
		TopP:                req.TopP,
		MaxCompletionTokens: req.MaxOutputTokens,
	}
	if req.Reasoning != nil {
		chatReq.ReasoningEffort = req.Reasoning.Effort
	}

	if len(req.Instructions) > 0 {
		if text, err := responsesRawString(req.Instructions); err == nil && strings.TrimSpace(text) != "" {
			chatReq.Messages = append(chatReq.Messages, dto.Message{Role: "system", Content: text})
		}
	}

	messages, err := responsesInputToMessages(req.Input)
	if err != nil {
		return nil, err
	}
	chatReq.Messages = append(chatReq.Messages, messages...)

	tools, err := responsesToolsToChatTools(req.Tools)
	if err != nil {
		return nil, err
	}
	chatReq.Tools = tools

	if len(req.ToolChoice) > 0 {
		var toolChoice any
		if err := common.Unmarshal(req.ToolChoice, &toolChoice); err != nil {
			return nil, fmt.Errorf("invalid tool_choice: %w", err)
		}
		chatReq.ToolChoice = toolChoice
	}

	if format, err := responsesTextFormat(req.Text); err != nil {
		return nil, err
	} else if format != nil {
		chatReq.ResponseFormat = format
	}

	return chatReq, nil
}

// responsesRawString 把一段 RawMessage 解析为 JSON 字符串；不是 JSON
// 字符串时返回错误，由调用方按数组等其他形状继续解析。
func responsesRawString(raw []byte) (string, error) {
	var text string
	if err := common.Unmarshal(raw, &text); err != nil {
		return "", err
	}
	return text, nil
}

func responsesInputToMessages(input []byte) ([]dto.Message, error) {
	if len(input) == 0 {
		return nil, nil
	}
	if text, err := responsesRawString(input); err == nil {
		return []dto.Message{{Role: "user", Content: text}}, nil
	}

	var items []any
	if err := common.Unmarshal(input, &items); err != nil {
		return nil, fmt.Errorf("invalid input: %w", err)
	}

	messages := make([]dto.Message, 0, len(items))
	for _, rawItem := range items {
		item, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		msg, ok, err := responsesInputItemToMessage(item)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		messages = append(messages, msg)
	}
	return messages, nil
}

func responsesInputItemToMessage(item map[string]any) (dto.Message, bool, error) {
	switch responsesStringField(item, "type") {
	case "message":
		role := responsesMessageRole(responsesStringField(item, "role"))
		parts := responsesContentParts(item["content"])
		if len(parts) == 0 {
			return dto.Message{}, false, nil
		}
		if len(parts) == 1 && parts[0].Type == dto.ContentTypeText {
			return dto.Message{Role: role, Content: parts[0].Text}, true, nil
		}
		contents := make([]any, 0, len(parts))
		for _, part := range parts {
			contents = append(contents, part)
		}
		return dto.Message{Role: role, Content: contents}, true, nil
	case "function_call":
		name := responsesStringField(item, "name")
		if name == "" {
			return dto.Message{}, false, errors.New("function_call item is missing name")
		}
		toolCalls, err := common.Marshal([]dto.ToolCallRequest{{
			ID:   responsesStringField(item, "call_id"),
			Type: "function",
			Function: dto.FunctionRequest{
				Name:      name,
				Arguments: responsesArgumentsString(item["arguments"]),
			},
		}})
		if err != nil {
			return dto.Message{}, false, err
		}
		return dto.Message{Role: "assistant", ToolCalls: toolCalls}, true, nil
	case "function_call_output":
		output, err := responsesToolOutputString(item["output"])
		if err != nil {
			return dto.Message{}, false, err
		}
		msg := dto.Message{
			Role:       "tool",
			ToolCallId: responsesStringField(item, "call_id"),
			Content:    output,
		}
		if name := responsesStringField(item, "name"); name != "" {
			msg.Name = common.GetPointer(name)
		}
		return msg, true, nil
	default:
		// reasoning / web_search_call 等中间产物不进入下一轮上下文。
		return dto.Message{}, false, nil
	}
}

func responsesMessageRole(role string) string {
	switch strings.TrimSpace(role) {
	case "assistant", "model":
		return "assistant"
	case "system", "developer":
		return "system"
	default:
		return "user"
	}
}

// responsesContentParts 把 Responses 消息 content（字符串或内容段数组）
// 转为 chat 内容段。input_image / input_file / input_audio 走
// MediaContent，后续由 CovertOpenAI2Gemini 经 ToFileSource 取数据。
func responsesContentParts(content any) []dto.MediaContent {
	if content == nil {
		return nil
	}
	if text, ok := content.(string); ok {
		if text == "" {
			return nil
		}
		return []dto.MediaContent{{Type: dto.ContentTypeText, Text: text}}
	}
	parts, ok := content.([]any)
	if !ok {
		return nil
	}
	out := make([]dto.MediaContent, 0, len(parts))
	for _, rawPart := range parts {
		part, ok := rawPart.(map[string]any)
		if !ok {
			continue
		}
		switch responsesStringField(part, "type") {
		case "input_text", "output_text", "text":
			if text := responsesStringField(part, "text"); text != "" {
				out = append(out, dto.MediaContent{Type: dto.ContentTypeText, Text: text})
			}
		case "input_image":
			if url := responsesFileURL(part, "image_url"); url != "" {
				out = append(out, dto.MediaContent{
					Type:     dto.ContentTypeImageURL,
					ImageUrl: &dto.MessageImageUrl{Url: url},
				})
			}
		case "input_file":
			if url := responsesFileURL(part, "file_url"); url != "" {
				out = append(out, dto.MediaContent{
					Type: dto.ContentTypeFile,
					File: &dto.MessageFile{FileData: url},
				})
			} else if data := responsesStringField(part, "file_data"); data != "" {
				out = append(out, dto.MediaContent{
					Type: dto.ContentTypeFile,
					File: &dto.MessageFile{
						FileName: responsesStringField(part, "filename"),
						FileData: data,
					},
				})
			}
		case "input_audio":
			if data := responsesStringField(part, "input_audio"); data != "" {
				out = append(out, dto.MediaContent{
					Type:       dto.ContentTypeInputAudio,
					InputAudio: &dto.MessageInputAudio{Data: data},
				})
			} else if audio, ok := part["input_audio"].(map[string]any); ok {
				out = append(out, dto.MediaContent{
					Type: dto.ContentTypeInputAudio,
					InputAudio: &dto.MessageInputAudio{
						Data:   responsesStringField(audio, "data"),
						Format: responsesStringField(audio, "format"),
					},
				})
			}
		}
	}
	return out
}

// responsesFileURL 取 image_url / file_url 字段，兼容字符串与 {"url": ...} 两种写法。
func responsesFileURL(part map[string]any, key string) string {
	switch v := part[key].(type) {
	case string:
		return v
	case map[string]any:
		return responsesStringField(v, "url")
	default:
		return ""
	}
}

func responsesArgumentsString(arguments any) string {
	switch v := arguments.(type) {
	case nil:
		return ""
	case string:
		return v
	default:
		raw, err := common.Marshal(v)
		if err != nil {
			return ""
		}
		return string(raw)
	}
}

// responsesToolOutputString 把 function_call_output 的 output 转为 chat
// tool 消息文本：字符串原样，多段内容只拼文本段，其余形状转 JSON。
func responsesToolOutputString(output any) (string, error) {
	switch v := output.(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	case []any:
		texts := make([]string, 0, len(v))
		for _, rawPart := range v {
			part, ok := rawPart.(map[string]any)
			if !ok {
				continue
			}
			switch responsesStringField(part, "type") {
			case "input_text", "output_text", "text":
				if text := responsesStringField(part, "text"); text != "" {
					texts = append(texts, text)
				}
			}
		}
		if len(texts) > 0 {
			return strings.Join(texts, "\n"), nil
		}
		raw, err := common.Marshal(v)
		if err != nil {
			return "", err
		}
		return string(raw), nil
	default:
		raw, err := common.Marshal(v)
		if err != nil {
			return "", err
		}
		return string(raw), nil
	}
}

// responsesToolsToChatTools 把 Responses tools 转为 chat tools：function
// 工具直转；web_search_preview / web_search 与 code_interpreter 分别映射
// 为 CovertOpenAI2Gemini 识别的 googleSearch / codeExecution 伪工具；
// 其余内置工具（file_search、mcp 等）Gemini 侧无对应物，跳过。
func responsesToolsToChatTools(raw []byte) ([]dto.ToolCallRequest, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var tools []map[string]any
	if err := common.Unmarshal(raw, &tools); err != nil {
		return nil, fmt.Errorf("invalid tools: %w", err)
	}
	out := make([]dto.ToolCallRequest, 0, len(tools))
	for _, tool := range tools {
		switch responsesStringField(tool, "type") {
		case "function":
			out = append(out, dto.ToolCallRequest{
				Type: "function",
				Function: dto.FunctionRequest{
					Name:        responsesStringField(tool, "name"),
					Description: responsesStringField(tool, "description"),
					Parameters:  tool["parameters"],
				},
			})
		case "web_search_preview", "web_search":
			out = append(out, dto.ToolCallRequest{
				Type:     "function",
				Function: dto.FunctionRequest{Name: "googleSearch"},
			})
		case "code_interpreter":
			out = append(out, dto.ToolCallRequest{
				Type:     "function",
				Function: dto.FunctionRequest{Name: "codeExecution"},
			})
		}
	}
	return out, nil
}

// responsesTextFormat 把 Responses text.format 转为 chat ResponseFormat，
// 兼容 Responses 扁平写法（schema 与 format 同级）与 chat 嵌套写法
// （json_schema 子对象）。
func responsesTextFormat(raw []byte) (*dto.ResponseFormat, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var text struct {
		Format []byte `json:"format"`
	}
	if err := common.Unmarshal(raw, &text); err != nil || len(text.Format) == 0 {
		return nil, nil
	}
	var format map[string]any
	if err := common.Unmarshal(text.Format, &format); err != nil {
		return nil, fmt.Errorf("invalid text.format: %w", err)
	}
	formatType := responsesStringField(format, "type")
	if formatType != "json_schema" && formatType != "json_object" {
		return nil, nil
	}
	rf := &dto.ResponseFormat{Type: formatType}
	if formatType == "json_schema" {
		schema := dto.FormatJsonSchema{Name: responsesStringField(format, "name")}
		if nested, ok := format["json_schema"].(map[string]any); ok {
			if name := responsesStringField(nested, "name"); name != "" {
				schema.Name = name
			}
			schema.Schema = nested["schema"]
			schema.Strict = responsesRawField(nested, "strict")
		} else {
			schema.Schema = format["schema"]
			schema.Strict = responsesRawField(format, "strict")
		}
		jsonSchema, err := common.Marshal(schema)
		if err != nil {
			return nil, err
		}
		rf.JsonSchema = jsonSchema
	}
	return rf, nil
}

func responsesStringField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	text, _ := m[key].(string)
	return text
}

func responsesRawField(m map[string]any, key string) []byte {
	if m == nil {
		return nil
	}
	raw, err := common.Marshal(m[key])
	if err != nil || string(raw) == "null" {
		return nil
	}
	return raw
}
