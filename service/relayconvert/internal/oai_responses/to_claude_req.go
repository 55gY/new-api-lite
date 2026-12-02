// 本文件是 Responses 请求转 Claude Messages 请求，对照上游
// relaykit/relayconvert/internal/oai_responses/to_claude_messages_req.go
// （upstream-new-api rc.52）移植，不引入 relaykit 模块。
//
// 与上游的差异（有意为之，见各处注释）：
//   - 推理映射不用上游 relaykit/reasoning 的能力矩阵（lite 没有该包）：
//     effort 按 lite 已有的 chat→claude 表映射为 manual thinking
//     （minimal 1024 / low 1280 / medium 2048 / high 4096，xhigh/max
//     钳制到 4096；none → disabled；未知 effort 报错）；Summary 非空时
//     在 enabled thinking 上加 Display "summarized"（上游 RenderClaude
//     的 IncludeThoughts 分支同款行为）。
//   - MaxTokens 默认值走 lite 的 model_setting（默认 8192），而不是上游
//     convmeta 选项；thinking 需要的最小 max_tokens 提升沿用上游公式
//     max(1280, budget+1)，只在显式小 MaxOutputTokens 时触发。
//   - 上游用 convdiag 记录转换诊断，lite 在此路径上无诊断通道：
//     Claude 无法承载的 audio/video part 直接跳过（上游记 error 诊断后
//     同样跳过）；其余无法承载的内容（取不到文件数据、不支持的 MIME）
//     返回错误，不静默丢弃。
//   - MediaBlock 是上游 shared/claude/media.go 的本地实现（lite 的
//     shared/claude 包没有该函数）。
package oairesponses

import (
	"encoding/json" // 仅作 json.RawMessage 类型引用，编解码走 common
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	relaymedia "github.com/55gY/new-api-lite/service/relayconvert/internal/media"
	sharedclaude "github.com/55gY/new-api-lite/service/relayconvert/internal/shared/claude"
	"github.com/55gY/new-api-lite/setting/model_setting"
	"github.com/gin-gonic/gin"
)

// ResponsesRequestToClaudeMessages 把 OpenAI Responses 请求转为 Claude
// Messages 请求。调用方须保证 req.Model 非空由本函数校验；MaxTokens 为空时
// 取 model_setting 的默认 max_tokens（默认 8192），仍为空则报错。
func ResponsesRequestToClaudeMessages(c *gin.Context, req *dto.OpenAIResponsesRequest) (*dto.ClaudeRequest, error) {
	if req == nil {
		return nil, errors.New("request is nil")
	}
	if req.Model == "" {
		return nil, errors.New("model is required")
	}
	if err := validateResponsesRequestChatUnsupportedFields(req); err != nil {
		return nil, err
	}

	claudeRequest := &dto.ClaudeRequest{
		Model:       req.Model,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		Stream:      req.Stream,
	}
	if req.MaxOutputTokens != nil && *req.MaxOutputTokens > 0 {
		claudeRequest.MaxTokens = common.GetPointer(*req.MaxOutputTokens)
	}
	functions, err := responsesRequestFunctionDeclarations(req.Tools)
	if err != nil {
		return nil, err
	}
	if len(functions) > 0 {
		claudeRequest.Tools = responsesFunctionDeclarationsToClaudeTools(functions)
	}

	toolChoice, err := responsesRequestToolChoiceToChat(req.ToolChoice)
	if err != nil {
		return nil, err
	}
	if toolChoice != nil || rawJSONPresent(req.ParallelToolCalls) {
		claudeRequest.ToolChoice = sharedclaude.MapOpenAIToolChoice(toolChoice, responsesParallelToolCalls(req.ParallelToolCalls))
	}
	thinking, err := responsesReasoningToClaudeThinking(req)
	if err != nil {
		return nil, err
	}
	claudeRequest.Thinking = thinking
	if claudeRequest.MaxTokens == nil {
		if defaultMaxTokens := model_setting.GetClaudeSettings().GetDefaultMaxTokens(claudeRequest.Model); defaultMaxTokens > 0 {
			claudeRequest.MaxTokens = common.GetPointer(uint(defaultMaxTokens))
		}
	}
	// Manual thinking 要求 max_tokens 大于 1024 的最小 budget；显式给小了
	// 就抬到 max(1280, budget+1)（上游 RenderClaude 的 raisedMaxTokens 公式）。
	// 默认 8192 时不触发。
	if thinking != nil && thinking.Type == "enabled" && thinking.BudgetTokens != nil &&
		claudeRequest.MaxTokens != nil && *claudeRequest.MaxTokens <= 1024 {
		raised := max(1280, *thinking.BudgetTokens+1)
		claudeRequest.MaxTokens = common.GetPointer(uint(raised))
	}

	systemMessages := make([]dto.ClaudeMediaMessage, 0)
	if rawJSONPresent(req.Instructions) {
		instructions, err := responsesJSONString(req.Instructions)
		if err != nil {
			return nil, fmt.Errorf("invalid instructions: %w", err)
		}
		if strings.TrimSpace(instructions) != "" {
			systemMessages = append(systemMessages, dto.ClaudeMediaMessage{
				Type: "text",
				Text: common.GetPointer(instructions),
			})
		}
	}

	inputItems, err := responsesInputItems(req.Input)
	if err != nil {
		return nil, err
	}
	for _, item := range inputItems {
		itemType := strings.TrimSpace(common.Interface2String(item["type"]))
		switch itemType {
		case responsesInputTypeFunctionCall:
			claudeRequest.Messages = appendClaudeToolUse(claudeRequest.Messages, responsesFunctionCallItemToClaudeToolUse(item))
		case responsesInputTypeCustomToolCall:
			name := responsesCallName(item)
			if name == "" {
				return nil, errors.New("custom_tool_call item is missing name")
			}
			// custom tool 在定义侧被声明为只接受一个字符串参数的 function，
			// 调用时原始 input 以该形态回放。
			claudeRequest.Messages = appendClaudeToolUse(claudeRequest.Messages, dto.ClaudeMediaMessage{
				Type:  "tool_use",
				Id:    responsesCallID(item),
				Name:  name,
				Input: map[string]any{customToolInputArgument: responsesArgumentsString(item["input"])},
			})
		case responsesInputTypeFunctionCallOutput, responsesInputTypeCustomToolOutput:
			claudeRequest.Messages = appendClaudeToolResult(claudeRequest.Messages, dto.ClaudeMediaMessage{
				Type:      "tool_result",
				ToolUseId: responsesCallID(item),
				Content:   responsesToolOutputToClaude(c, item["output"]),
			})
		default:
			sourceRole := strings.TrimSpace(common.Interface2String(item["role"]))
			role := responsesClaudeRole(sourceRole)
			parts, err := responsesInputContentToClaudeMediaMessages(c, item["content"])
			if err != nil {
				return nil, err
			}
			if sourceRole == "" && len(parts) == 0 {
				continue
			}
			if role == "system" {
				for _, part := range parts {
					if part.Type == "text" {
						systemMessages = append(systemMessages, part)
					}
				}
				continue
			}
			if len(parts) == 0 {
				parts = []dto.ClaudeMediaMessage{
					{
						Type: "text",
						Text: common.GetPointer("..."),
					},
				}
			}
			claudeRequest.Messages = append(claudeRequest.Messages, dto.ClaudeMessage{
				Role:    role,
				Content: parts,
			})
		}
	}
	claudeRequest.Messages = omitTrailingAssistantText(claudeRequest.Messages,
		func(message dto.ClaudeMessage) bool { return message.Role == "user" },
		func(message dto.ClaudeMessage) bool {
			return message.Role == "assistant" && !slices.ContainsFunc(claudeMessageContentParts(message.Content), func(part dto.ClaudeMediaMessage) bool { return part.Type == "tool_use" })
		})

	if len(systemMessages) > 0 {
		claudeRequest.System = systemMessages
	}
	if len(claudeRequest.Messages) > 0 || len(systemMessages) > 0 {
		claudeRequest.Messages = ensureClaudeMessagesStartWithUser(claudeRequest.Messages)
	}
	// 最后再校验一次：每个注入路径都有机会补上 MaxTokens。
	if claudeRequest.MaxTokens == nil {
		return nil, errors.New("claude max_tokens is required: set max_output_tokens or configure a default max_tokens")
	}
	return claudeRequest, nil
}

// responsesReasoningToClaudeThinking 把 Responses 的 reasoning 映射为
// Claude manual thinking（见文件头注释的映射表）。req.Reasoning 为空时
// 返回 nil（不开启 thinking）。
func responsesReasoningToClaudeThinking(req *dto.OpenAIResponsesRequest) (*dto.Thinking, error) {
	if req == nil || req.Reasoning == nil {
		return nil, nil
	}
	effort := strings.ToLower(strings.TrimSpace(req.Reasoning.Effort))
	if effort == "" {
		// 只有 Summary、没有 effort：不开启 thinking（上游只在 adaptive
		// 模型上用它改 Display，manual thinking 无对应字段）。
		return nil, nil
	}
	if effort == "none" {
		return &dto.Thinking{Type: "disabled"}, nil
	}
	var budget int
	switch effort {
	case "minimal":
		// Claude manual thinking 的最小 budget（上游 RenderClaude 注释）。
		budget = 1024
	case "low":
		budget = 1280
	case "medium":
		budget = 2048
	case "high":
		budget = 4096
	case "xhigh", "max":
		// 钳制到 lite 映射表的最大值。
		budget = 4096
	default:
		return nil, fmt.Errorf("unsupported reasoning effort %q", req.Reasoning.Effort)
	}
	thinking := &dto.Thinking{
		Type:         "enabled",
		BudgetTokens: common.GetPointer(budget),
	}
	if strings.TrimSpace(req.Reasoning.Summary) != "" {
		// 上游 FromOpenAIResponses 把 Summary 读成 IncludeThoughts，
		// RenderClaude 在 manual thinking 上把它写成 Display "summarized"。
		thinking.Display = "summarized"
	}
	return thinking, nil
}

func responsesFunctionDeclarationsToClaudeTools(functions []dto.FunctionRequest) []any {
	tools := make([]any, 0, len(functions))
	for _, function := range functions {
		// lite 的 FunctionParametersToInputSchema 只接受 map 形态；
		// Parameters 在此是 objectMember 留下的原始 JSON，先解成 map。
		var params map[string]any
		if raw, ok := function.Parameters.(json.RawMessage); ok && len(raw) > 0 {
			_ = common.Unmarshal(raw, &params)
		}
		tools = append(tools, &dto.Tool{
			Name:        function.Name,
			Description: function.Description,
			InputSchema: sharedclaude.FunctionParametersToInputSchema(params),
		})
	}
	return tools
}

func responsesInputContentToClaudeMediaMessages(c *gin.Context, content any) ([]dto.ClaudeMediaMessage, error) {
	contentParts, err := responsesContentParts(content)
	if err != nil {
		return nil, err
	}

	parts := make([]dto.ClaudeMediaMessage, 0, len(contentParts))
	for _, contentPart := range contentParts {
		partType := strings.TrimSpace(common.Interface2String(contentPart["type"]))
		switch partType {
		case "input_text", "output_text", "text":
			text := common.Interface2String(contentPart["text"])
			if text != "" {
				parts = append(parts, dto.ClaudeMediaMessage{
					Type: "text",
					Text: common.GetPointer(text),
				})
			}
		case "input_image", "input_file", "input_audio", "input_video":
			source := contentPartToFileSource(contentPart)
			if source == nil {
				continue
			}
			// Claude 内容块只承载图片、PDF 与文本文档；audio/video 没有
			// 对应块，上游记 error 诊断后跳过，lite 无诊断通道，直接跳过。
			if partType == "input_audio" || partType == "input_video" {
				continue
			}
			base64Data, mimeType, err := relaymedia.ResolveBase64Data(c, source, "formatting Responses input for Claude")
			if err != nil {
				return nil, fmt.Errorf("get file data failed: %s", err.Error())
			}
			block, reason := responsesMediaBlock(base64Data, mimeType, partType == "input_image")
			if reason != "" {
				continue
			}
			parts = append(parts, block)
		}
	}
	return parts, nil
}

// responsesMediaBlock 对照上游 shared/claude.MediaBlock：PDF 与文本文件
// 变成 document 块，可接受的图片变成 image 块；其余 MIME 返回原因
// （调用方跳过该 part，与上游记诊断后跳过等效）。
func responsesMediaBlock(base64Data string, mimeType string, declaredImage bool) (dto.ClaudeMediaMessage, string) {
	mediaType, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(mimeType)), ";")
	mediaType = strings.TrimSpace(mediaType)
	if mediaType == "image/jpg" {
		mediaType = "image/jpeg"
	}
	switch {
	case mediaType == "application/pdf":
		return dto.ClaudeMediaMessage{
			Type:   "document",
			Source: &dto.ClaudeMessageSource{Type: "base64", MediaType: mediaType, Data: base64Data},
		}, ""
	case isTextMimeType(mediaType):
		text, ok := decodeText(base64Data)
		if !ok {
			return dto.ClaudeMediaMessage{}, fmt.Sprintf("text file of MIME type %q could not be decoded as UTF-8 text", mimeType)
		}
		return dto.ClaudeMediaMessage{
			Type:   "document",
			Source: &dto.ClaudeMessageSource{Type: "text", MediaType: "text/plain", Data: text},
		}, ""
	case mediaType == "" && declaredImage:
		return dto.ClaudeMediaMessage{
			Type:   "image",
			Source: &dto.ClaudeMessageSource{Type: "base64", MediaType: mimeType, Data: base64Data},
		}, ""
	case mediaType == "application/octet-stream" && declaredImage:
		return dto.ClaudeMediaMessage{}, "the image format could not be identified"
	}
	if _, ok := responsesClaudeImageMediaTypes[mediaType]; ok {
		return dto.ClaudeMediaMessage{
			Type:   "image",
			Source: &dto.ClaudeMessageSource{Type: "base64", MediaType: mediaType, Data: base64Data},
		}, ""
	}
	if strings.HasPrefix(mediaType, "image/") {
		return dto.ClaudeMediaMessage{}, fmt.Sprintf("Claude accepts only JPEG, PNG, GIF, and WebP images, not %q", mimeType)
	}
	return dto.ClaudeMediaMessage{}, fmt.Sprintf("Claude Messages cannot carry content of MIME type %q", mimeType)
}

// responsesClaudeImageMediaTypes 是 Claude 接受的图片格式（上游同名表）。
var responsesClaudeImageMediaTypes = map[string]struct{}{
	"image/jpeg": {},
	"image/png":  {},
	"image/gif":  {},
	"image/webp": {},
}

func responsesFunctionCallItemToClaudeToolUse(item map[string]any) dto.ClaudeMediaMessage {
	return dto.ClaudeMediaMessage{
		Type:  "tool_use",
		Id:    responsesCallID(item),
		Name:  responsesCallName(item),
		Input: responsesObjectValue(item["arguments"], "arguments"),
	}
}

// responsesToolOutputToClaude 把 function_call_output 载荷映射到 Claude
// tool_result 内容：Responses 内容 part 数组变成 tool_result 接受的文本、
// 图片与文档块；直接字符串化会把 base64 媒体交给上游文本 tokenizer。
// 数组里有其他 part 类型、或媒体无法解析时保持字符串化形式；其他载荷
// 形态原样透传。
func responsesToolOutputToClaude(c *gin.Context, value any) any {
	rawParts, ok := value.([]any)
	if !ok || len(rawParts) == 0 {
		if value == nil {
			return ""
		}
		return value
	}
	labels := make([]string, 0, len(rawParts))
	for _, rawPart := range rawParts {
		part, isMap := rawPart.(map[string]any)
		if !isMap {
			return responseToolOutputToChatContent(value)
		}
		switch partType := strings.TrimSpace(common.Interface2String(part["type"])); partType {
		case "input_text", "output_text", "text":
		case "input_image", "input_file", "input_audio", "input_video":
			if label := "[" + strings.TrimPrefix(partType, "input_") + "]"; !slices.Contains(labels, label) {
				labels = append(labels, label)
			}
		default:
			return responseToolOutputToChatContent(value)
		}
	}
	blocks, err := responsesInputContentToClaudeMediaMessages(c, rawParts)
	if err != nil {
		return responseToolOutputToChatContent(value)
	}
	if len(blocks) == 0 {
		// 每个媒体 part 都被跳过了；写明原来有什么，不发空文本。
		return strings.Join(labels, " ")
	}
	return blocks
}

func appendClaudeToolUse(messages []dto.ClaudeMessage, toolUse dto.ClaudeMediaMessage) []dto.ClaudeMessage {
	if len(messages) > 0 && messages[len(messages)-1].Role == "assistant" {
		last := messages[len(messages)-1]
		parts := claudeMessageContentParts(last.Content)
		parts = append(parts, toolUse)
		last.Content = parts
		messages[len(messages)-1] = last
		return messages
	}
	return append(messages, dto.ClaudeMessage{
		Role:    "assistant",
		Content: []dto.ClaudeMediaMessage{toolUse},
	})
}

func appendClaudeToolResult(messages []dto.ClaudeMessage, toolResult dto.ClaudeMediaMessage) []dto.ClaudeMessage {
	if len(messages) > 0 && messages[len(messages)-1].Role == "user" {
		last := messages[len(messages)-1]
		parts := claudeMessageContentParts(last.Content)
		parts = append(parts, toolResult)
		last.Content = parts
		messages[len(messages)-1] = last
		return messages
	}
	return append(messages, dto.ClaudeMessage{
		Role:    "user",
		Content: []dto.ClaudeMediaMessage{toolResult},
	})
}

func claudeMessageContentParts(content any) []dto.ClaudeMediaMessage {
	switch typed := content.(type) {
	case []dto.ClaudeMediaMessage:
		return typed
	case string:
		if typed == "" {
			return nil
		}
		return []dto.ClaudeMediaMessage{
			{
				Type: "text",
				Text: common.GetPointer(typed),
			},
		}
	default:
		// 本转换器只产出上述两种形态；兜底走一次 JSON 往返，失败返回空。
		raw, err := common.Marshal(content)
		if err != nil {
			return nil
		}
		var parts []dto.ClaudeMediaMessage
		if err := common.Unmarshal(raw, &parts); err != nil {
			return nil
		}
		return parts
	}
}

func responsesClaudeRole(role string) string {
	switch role {
	case "assistant":
		return "assistant"
	case "system", "developer":
		return "system"
	default:
		return "user"
	}
}

func ensureClaudeMessagesStartWithUser(messages []dto.ClaudeMessage) []dto.ClaudeMessage {
	if len(messages) > 0 && messages[0].Role == "user" {
		return messages
	}
	return append([]dto.ClaudeMessage{
		{
			Role: "user",
			Content: []dto.ClaudeMediaMessage{
				{
					Type: "text",
					Text: common.GetPointer("..."),
				},
			},
		},
	}, messages...)
}
