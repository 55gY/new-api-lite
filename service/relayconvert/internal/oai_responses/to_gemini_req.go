// 本文件是 Responses 请求转 Gemini GenerateContent 请求，对照上游
// relaykit/relayconvert/internal/oai_responses/to_gemini_chat_req.go
// （upstream-new-api rc.52）移植，不引入 relaykit 模块。
//
// 与上游的差异（有意为之，见各处注释）：
//   - 推理映射不用上游 relaykit/reasoning 的能力矩阵（lite 没有该包）：
//     先走 lite 已有的 sharedgemini.ApplyThinkingConfig（模型后缀与
//     ThinkingAdapter 行为，与 chat→gemini 同款）；它没产出 ThinkingConfig
//     时再按 effort 补一个：2.5 系用 lite 已有的 effort→budget 表
//     （ThinkingBudgetForEffort），3/4 系用 ThinkingLevel（上游
//     geminiLevelForEffort 的通用分支：minimal/low/medium/high 原样，
//     xhigh/max → high，none → minimal）；未知模型不合成强度，只应用
//     Summary 对应的 IncludeThoughts。
//   - 安全设置沿用 lite 的 chat→gemini 做法：全部类别都发，阈值取
//     model_setting（默认 OFF）；上游只发已配置的类别。
//   - text.format 的 JSON Schema 沿用 lite 的 chat→gemini 做法：
//     ResponseMimeType + 清洗后的 ResponseSchema，不按模型分流
//     ResponseJsonSchema（lite 无上游的 SupportsJSONSchemaModel 表）。
//   - 上游用 convdiag 记录转换诊断，lite 在此路径上无诊断通道：
//     无法承载的媒体直接跳过或报错（见各处注释），不记诊断。
//   - AttachFunctionCallThoughtSignature 用 lite 的无 opts 版本。
package oairesponses

import (
	"encoding/json" // 仅作 json.RawMessage 类型引用，编解码走 common
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	relaymedia "github.com/55gY/new-api-lite/service/relayconvert/internal/media"
	relaymeta "github.com/55gY/new-api-lite/service/relayconvert/internal/meta"
	sharedgemini "github.com/55gY/new-api-lite/service/relayconvert/internal/shared/gemini"
	"github.com/55gY/new-api-lite/setting/model_setting"
	"github.com/gin-gonic/gin"
)

// ResponsesRequestToGeminiChat 把 OpenAI Responses 请求转为 Gemini
// GenerateContent 请求。info 可为 nil（此时模型名取 req.Model，
// ThinkingConfig 的 adapter 分支不生效）；真实 adaptor 流程里总有 info。
func ResponsesRequestToGeminiChat(c *gin.Context, req *dto.OpenAIResponsesRequest, info *relaycommon.RelayInfo) (*dto.GeminiChatRequest, error) {
	if req == nil {
		return nil, errors.New("request is nil")
	}
	if req.Model == "" {
		return nil, errors.New("model is required")
	}
	if err := validateResponsesRequestChatUnsupportedFields(req); err != nil {
		return nil, err
	}

	geminiRequest := &dto.GeminiChatRequest{
		GenerationConfig: dto.GeminiChatGenerationConfig{
			Temperature: req.Temperature,
		},
	}
	if req.TopP != nil {
		geminiRequest.GenerationConfig.TopP = common.GetPointer(*req.TopP)
	}
	if req.MaxOutputTokens != nil {
		geminiRequest.GenerationConfig.MaxOutputTokens = common.GetPointer(*req.MaxOutputTokens)
	}

	upstreamModelName := req.Model
	if modelName := relaymeta.RelayInfoUpstreamModelName(info); modelName != "" {
		upstreamModelName = modelName
	}
	if model_setting.IsGeminiModelSupportImagine(upstreamModelName) {
		geminiRequest.GenerationConfig.ResponseModalities = []string{"TEXT", "IMAGE"}
	}
	if err := applyResponsesTextToGemini(req.Text, geminiRequest); err != nil {
		return nil, err
	}
	if err := applyResponsesReasoningToGemini(c, req, geminiRequest, info, upstreamModelName); err != nil {
		return nil, err
	}

	safetySettings := make([]dto.GeminiChatSafetySettings, 0, len(sharedgemini.SafetySettingCategories))
	for _, category := range sharedgemini.SafetySettingCategories {
		safetySettings = append(safetySettings, dto.GeminiChatSafetySettings{
			Category:  category,
			Threshold: model_setting.GetGeminiSafetySetting(category),
		})
	}
	if len(safetySettings) > 0 {
		geminiRequest.SafetySettings = safetySettings
	}

	functions, err := responsesRequestFunctionDeclarations(req.Tools)
	if err != nil {
		return nil, err
	}
	for i := range functions {
		parameters, err := cleanResponsesFunctionParameters(functions[i].Parameters)
		if err != nil {
			return nil, fmt.Errorf("invalid tool parameters: %w", err)
		}
		functions[i].Parameters = parameters
	}
	if len(functions) > 0 {
		geminiRequest.SetTools([]dto.GeminiChatTool{
			{FunctionDeclarations: functions},
		})
	}

	toolChoice, err := responsesRequestToolChoiceToChat(req.ToolChoice)
	if err != nil {
		return nil, err
	}
	if toolChoice != nil {
		geminiRequest.ToolConfig = sharedgemini.OpenAIToolChoiceToConfig(toolChoice)
	}

	systemTexts := make([]string, 0)
	if rawJSONPresent(req.Instructions) {
		instructions, err := responsesJSONString(req.Instructions)
		if err != nil {
			return nil, fmt.Errorf("invalid instructions: %w", err)
		}
		if strings.TrimSpace(instructions) != "" {
			systemTexts = append(systemTexts, instructions)
		}
	}

	inputItems, err := responsesInputItems(req.Input)
	if err != nil {
		return nil, err
	}
	// Gemini 3 支持 functionResponse.parts 里的多模态内容；1.x/2.x 只能把
	// 工具媒体当作同一轮的普通 inlineData part 跟在 function response 后面。
	modelID := strings.TrimPrefix(strings.ToLower(upstreamModelName), "models/")
	toolMediaInFunctionResponse := !strings.HasPrefix(modelID, "gemini-1.") && !strings.HasPrefix(modelID, "gemini-2.")
	callNames := make(map[string]string)
	for _, item := range inputItems {
		itemType := strings.TrimSpace(common.Interface2String(item["type"]))
		switch itemType {
		case responsesInputTypeFunctionCall, responsesInputTypeCustomToolCall:
			part, callID, err := responsesFunctionCallItemToGeminiPart(item, itemType)
			if err != nil {
				return nil, err
			}
			sharedgemini.AttachFunctionCallThoughtSignature(&part)
			if callID != "" {
				callNames[callID] = part.FunctionCall.FunctionName
			}
			appendGeminiContentPart(geminiRequest, "model", part)
		case responsesInputTypeFunctionCallOutput, responsesInputTypeCustomToolOutput:
			part, media, err := responsesFunctionOutputItemToGeminiPart(c, item, callNames, toolMediaInFunctionResponse)
			if err != nil {
				return nil, err
			}
			appendGeminiContentPart(geminiRequest, "user", part)
			turn := &geminiRequest.Contents[len(geminiRequest.Contents)-1]
			turn.Parts = append(turn.Parts, media...)
		default:
			role := responsesGeminiRole(item)
			parts, err := responsesInputContentToGeminiParts(c, item["content"])
			if err != nil {
				return nil, err
			}
			if role == "system" {
				for _, part := range parts {
					if part.Text != "" {
						systemTexts = append(systemTexts, part.Text)
					}
				}
				continue
			}
			if len(parts) > 0 {
				geminiRequest.Contents = append(geminiRequest.Contents, dto.GeminiChatContent{
					Role:  role,
					Parts: parts,
				})
			}
		}
	}
	geminiRequest.Contents = omitTrailingAssistantText(geminiRequest.Contents,
		func(content dto.GeminiChatContent) bool { return content.Role == "user" },
		func(content dto.GeminiChatContent) bool {
			return content.Role == "model" && !slices.ContainsFunc(content.Parts, func(part dto.GeminiPart) bool { return part.FunctionCall != nil })
		})

	if len(systemTexts) > 0 {
		geminiRequest.SystemInstructions = &dto.GeminiChatContent{
			Parts: []dto.GeminiPart{{Text: strings.Join(systemTexts, "\n")}},
		}
	}

	return geminiRequest, nil
}

// applyResponsesTextToGemini 把 Responses 的 text.format 映射到 Gemini 的
// JSON 输出配置（沿用 lite 的 chat→gemini 做法，见文件头注释）。
func applyResponsesTextToGemini(raw json.RawMessage, geminiRequest *dto.GeminiChatRequest) error {
	responseFormat, err := responsesRequestTextToChatResponseFormat(raw)
	if err != nil {
		return err
	}
	if responseFormat == nil || (responseFormat.Type != "json_schema" && responseFormat.Type != "json_object") {
		return nil
	}

	geminiRequest.GenerationConfig.ResponseMimeType = "application/json"
	if len(responseFormat.JsonSchema) == 0 {
		return nil
	}
	var jsonSchema dto.FormatJsonSchema
	if err := common.Unmarshal(responseFormat.JsonSchema, &jsonSchema); err != nil {
		return nil
	}
	geminiRequest.GenerationConfig.ResponseSchema = sharedgemini.RemoveAdditionalProperties(jsonSchema.Schema, 0)
	return nil
}

// applyResponsesReasoningToGemini 把 Responses 的 reasoning 映射到 Gemini
// ThinkingConfig：先走 lite 的 ApplyThinkingConfig（模型后缀与 adapter
// 行为），它没产出配置时再按 effort 合成（见文件头注释）；Summary 非空
// 时要求返回思考内容（IncludeThoughts=true）。
func applyResponsesReasoningToGemini(c *gin.Context, req *dto.OpenAIResponsesRequest, geminiRequest *dto.GeminiChatRequest, info *relaycommon.RelayInfo, upstreamModelName string) error {
	_ = c
	if req.Reasoning == nil {
		return nil
	}
	effort := strings.ToLower(strings.TrimSpace(req.Reasoning.Effort))
	if effort != "" {
		switch effort {
		case "none", "minimal", "low", "medium", "high", "xhigh", "max":
		default:
			return fmt.Errorf("unsupported reasoning effort %q", req.Reasoning.Effort)
		}
	}
	// pivot 走 GeneralOpenAIRequest，与 lite 的 chat→gemini 共用同一套
	// ApplyThinkingConfig（ReasoningEffort/Model/MaxCompletionTokens）。
	pivot := dto.GeneralOpenAIRequest{
		Model:               req.Model,
		MaxCompletionTokens: req.MaxOutputTokens,
		ReasoningEffort:     effort,
	}
	sharedgemini.ApplyThinkingConfig(geminiRequest, info, pivot)

	if effort != "" && geminiRequest.GenerationConfig.ThinkingConfig == nil {
		thinking, err := responsesEffortToGeminiThinkingConfig(upstreamModelName, effort)
		if err != nil {
			return err
		}
		geminiRequest.GenerationConfig.ThinkingConfig = thinking
	}
	if strings.TrimSpace(req.Reasoning.Summary) != "" {
		// 上游 FromOpenAIResponses 把 Summary 读成 IncludeThoughts。
		config := geminiRequest.GenerationConfig.ThinkingConfig
		if config == nil {
			config = &dto.GeminiThinkingConfig{}
			geminiRequest.GenerationConfig.ThinkingConfig = config
		}
		// ThinkingBudget 0 表示关掉思考，不与之冲突。
		if config.ThinkingBudget == nil || *config.ThinkingBudget > 0 {
			config.IncludeThoughts = true
		}
	}
	return nil
}

// responsesEffortToGeminiThinkingConfig 按模型族把 effort 合成 ThinkingConfig
// （上游 RenderGemini 的结构，数值走 lite 已有的表）：2.5 系用 budget，
// 3/4 系用 level；未知模型返回 nil（不合成强度，与上游一致）。
func responsesEffortToGeminiThinkingConfig(modelName string, effort string) (*dto.GeminiThinkingConfig, error) {
	model := strings.ToLower(strings.TrimSpace(modelName))
	switch {
	case isGeminiBudgetThinkingModel(model):
		if effort == "none" {
			// 2.5 Pro 关不掉思考（上游用最小 budget）；其他 2.5 系用 0 关掉。
			if strings.HasPrefix(model, "gemini-2.5-pro") {
				return nil, nil
			}
			return &dto.GeminiThinkingConfig{ThinkingBudget: common.GetPointer(0)}, nil
		}
		return &dto.GeminiThinkingConfig{ThinkingBudget: common.GetPointer(sharedgemini.ThinkingBudgetForEffort(model, effort))}, nil
	case isGeminiLevelThinkingModel(model):
		if effort == "none" {
			// level 族关不掉思考，用最低 level（上游 disabled 分支同款）。
			return &dto.GeminiThinkingConfig{ThinkingLevel: "minimal"}, nil
		}
		level := effort
		if effort == "xhigh" || effort == "max" {
			level = "high"
		}
		return &dto.GeminiThinkingConfig{ThinkingLevel: level}, nil
	default:
		return nil, nil
	}
}

// isGeminiBudgetThinkingModel 报告模型是否用 thinkingBudget（2.5 系，
// 不含 image/live/tts/native-audio 这类不可配置思考的变体）。
func isGeminiBudgetThinkingModel(model string) bool {
	if !strings.HasPrefix(model, "gemini-2.5-") {
		return false
	}
	for _, excluded := range []string{"-image", "-live", "-tts", "-native-audio"} {
		if strings.Contains(model, excluded) {
			return false
		}
	}
	return true
}

// isGeminiLevelThinkingModel 报告模型是否用 thinkingLevel（3/4 系与
// latest 别名）。
func isGeminiLevelThinkingModel(model string) bool {
	if strings.HasPrefix(model, "gemini-3") || strings.HasPrefix(model, "gemini-4-") {
		return true
	}
	switch model {
	case "gemini-flash-latest", "gemini-pro-latest", "gemini-flash-lite-latest":
		return true
	default:
		return false
	}
}

// cleanResponsesFunctionParameters 把工具参数解成 map 后清洗（去 Gemini
// 不接受的 schema 关键字；空 properties 视为无参数）；与 lite 的
// chat→gemini 的内联做法一致。
func cleanResponsesFunctionParameters(parameters any) (any, error) {
	if parameters == nil {
		return nil, nil
	}
	var params any
	switch raw := parameters.(type) {
	case json.RawMessage:
		if len(raw) == 0 {
			return nil, nil
		}
		if err := common.Unmarshal(raw, &params); err != nil {
			return nil, err
		}
	default:
		params = raw
	}
	if paramsMap, ok := params.(map[string]any); ok {
		if props, hasProps := paramsMap["properties"].(map[string]any); hasProps && len(props) == 0 {
			return nil, nil
		}
	}
	return sharedgemini.CleanFunctionParameters(params), nil
}

func responsesInputContentToGeminiParts(c *gin.Context, content any) ([]dto.GeminiPart, error) {
	contentParts, err := responsesContentParts(content)
	if err != nil {
		return nil, err
	}

	parts := make([]dto.GeminiPart, 0, len(contentParts))
	for _, contentPart := range contentParts {
		nextParts, err := responsesContentPartToGeminiParts(c, contentPart)
		if err != nil {
			return nil, err
		}
		parts = append(parts, nextParts...)
	}
	return parts, nil
}

func responsesContentPartToGeminiParts(c *gin.Context, part map[string]any) ([]dto.GeminiPart, error) {
	partType := strings.TrimSpace(common.Interface2String(part["type"]))
	switch partType {
	case "input_text", "output_text", "text":
		text := common.Interface2String(part["text"])
		if text == "" {
			return nil, nil
		}
		return []dto.GeminiPart{{Text: text}}, nil
	case "input_image", "input_file", "input_audio", "input_video":
		source := contentPartToFileSource(part)
		if source == nil {
			return nil, nil
		}
		base64Data, mimeType, err := relaymedia.ResolveBase64Data(c, source, "formatting Responses input for Gemini")
		if err != nil {
			return nil, fmt.Errorf("get file data from '%s' failed: %w", source.GetIdentifier(), err)
		}
		if _, ok := sharedgemini.SupportedMimeTypes[strings.ToLower(mimeType)]; !ok {
			return nil, fmt.Errorf("mime type is not supported by Gemini: '%s', url: '%s', supported types are: %v", mimeType, source.GetIdentifier(), sharedgemini.SupportedMimeTypesList())
		}
		return []dto.GeminiPart{
			{
				InlineData: &dto.GeminiInlineData{
					MimeType: mimeType,
					Data:     base64Data,
				},
			},
		}, nil
	default:
		return nil, nil
	}
}

func responsesFunctionCallItemToGeminiPart(item map[string]any, itemType string) (dto.GeminiPart, string, error) {
	name := responsesCallName(item)
	if name == "" {
		return dto.GeminiPart{}, "", fmt.Errorf("%s item is missing name", itemType)
	}
	var arguments map[string]any
	if itemType == responsesInputTypeCustomToolCall {
		// custom tool 在定义侧被声明为只接受一个字符串参数的 function，
		// 调用时原始 input 以该形态回放。
		arguments = map[string]any{customToolInputArgument: responsesArgumentsString(item["input"])}
	} else {
		arguments = responsesObjectValue(item["arguments"], "arguments")
	}
	callID := responsesCallID(item)
	return dto.GeminiPart{
		FunctionCall: &dto.FunctionCall{
			ID:           callID,
			FunctionName: name,
			Arguments:    arguments,
		},
	}, callID, nil
}

// responsesFunctionOutputItemToGeminiPart 返回 functionResponse part；
// mediaInParts 为真时工具媒体放进 functionResponse.parts，否则作为独立
// part 跟在同一轮后面（由调用方追加）。
func responsesFunctionOutputItemToGeminiPart(c *gin.Context, item map[string]any, callNames map[string]string, mediaInParts bool) (dto.GeminiPart, []dto.GeminiPart, error) {
	callID := responsesCallID(item)
	name := strings.TrimSpace(common.Interface2String(item["name"]))
	if name == "" {
		name = callNames[callID]
	}
	output, media := responsesToolOutputToGemini(c, item["output"], mediaInParts)
	response := &dto.GeminiFunctionResponse{
		Name:     name,
		Response: output,
	}
	if mediaInParts && len(media) > 0 {
		parts, err := common.Marshal(media)
		if err != nil {
			return dto.GeminiPart{}, nil, fmt.Errorf("failed to marshal function response parts: %w", err)
		}
		response.Parts = parts
		media = nil
	}
	if callID != "" {
		id, err := common.Marshal(callID)
		if err != nil {
			return dto.GeminiPart{}, nil, fmt.Errorf("failed to marshal function response ID: %w", err)
		}
		response.ID = id
	}
	return dto.GeminiPart{
		FunctionResponse: response,
	}, media, nil
}

// responsesToolOutputToGemini 把 function_call_output 载荷映射到 Gemini
// functionResponse：内容 part 数组的文本留在 response 里，媒体作为
// inlineData part 返回；直接字符串化会把 base64 媒体交给上游文本
// tokenizer。媒体无法加载或无法承载时跳过（上游记 error 诊断，lite 无
// 诊断通道）；数组里有其他 part 类型、以及其他载荷形态时保持历史的
// response map 形式。
func responsesToolOutputToGemini(c *gin.Context, value any, mediaInParts bool) (map[string]any, []dto.GeminiPart) {
	rawParts, ok := value.([]any)
	if !ok || len(rawParts) == 0 {
		return responsesGeminiResponseMap(value), nil
	}
	parts := make([]map[string]any, 0, len(rawParts))
	for _, rawPart := range rawParts {
		part, isMap := rawPart.(map[string]any)
		if !isMap {
			return responsesGeminiResponseMap(value), nil
		}
		switch strings.TrimSpace(common.Interface2String(part["type"])) {
		case "input_text", "output_text", "text", "input_image", "input_file", "input_audio", "input_video":
		default:
			return responsesGeminiResponseMap(value), nil
		}
		parts = append(parts, part)
	}

	texts := make([]string, 0, len(parts))
	labels := make([]string, 0, len(parts))
	media := make([]dto.GeminiPart, 0, len(parts))
	for _, part := range parts {
		partType := strings.TrimSpace(common.Interface2String(part["type"]))
		switch partType {
		case "input_text", "output_text", "text":
			if text := common.Interface2String(part["text"]); text != "" {
				texts = append(texts, text)
			}
			continue
		}
		kind := strings.TrimPrefix(partType, "input_")
		if label := "[" + kind + "]"; !slices.Contains(labels, label) {
			labels = append(labels, label)
		}
		source := contentPartToFileSource(part)
		if source == nil {
			continue
		}
		// Gemini 3 的多模态 function response 只接受图片与文档；独立 part
		// 可带 Gemini 接受的全部类型；audio/video 在 functionResponse 里
		// 会被忽略。
		carried := true
		var mediaPart dto.GeminiPart
		if !mediaInParts || kind == "image" || kind == "file" {
			base64Data, mimeType, err := relaymedia.ResolveBase64Data(c, source, "formatting Responses tool output for Gemini")
			topLevelType, _, _ := strings.Cut(strings.ToLower(mimeType), "/")
			switch {
			case err != nil:
				carried = false
			case isGeminiSupportedMimeType(mimeType) && (!mediaInParts || topLevelType != "audio" && topLevelType != "video"):
				mediaPart = dto.GeminiPart{InlineData: &dto.GeminiInlineData{MimeType: mimeType, Data: base64Data}}
			default:
				carried = false
			}
		} else {
			carried = false
		}
		if carried {
			media = append(media, mediaPart)
		}
	}

	switch {
	case len(texts) > 0:
		return responsesGeminiResponseMap(strings.Join(texts, "\n")), media
	case len(media) > 0:
		return map[string]any{}, media
	default:
		// 每个媒体 part 都被跳过了；写明原来有什么，不发空文本。
		return responsesGeminiResponseMap(strings.Join(labels, " ")), nil
	}
}

func isGeminiSupportedMimeType(mimeType string) bool {
	_, ok := sharedgemini.SupportedMimeTypes[strings.ToLower(strings.TrimSpace(mimeType))]
	return ok
}

func appendGeminiContentPart(req *dto.GeminiChatRequest, role string, part dto.GeminiPart) {
	if len(req.Contents) > 0 && req.Contents[len(req.Contents)-1].Role == role {
		parts := req.Contents[len(req.Contents)-1].Parts
		insertAt := len(parts)
		switch {
		case role == "model" && part.FunctionCall != nil:
			insertAt = 0
			for insertAt < len(parts) && parts[insertAt].FunctionCall != nil {
				insertAt++
			}
		case part.FunctionResponse != nil:
			// 工具媒体以独立 part 跟在同一轮的 function response 后面，
			// 后到的 response 插到它们前面。
			for i := len(parts) - 1; i >= 0; i-- {
				if parts[i].FunctionResponse != nil {
					insertAt = i + 1
					break
				}
			}
		}
		req.Contents[len(req.Contents)-1].Parts = slices.Insert(parts, insertAt, part)
		return
	}
	req.Contents = append(req.Contents, dto.GeminiChatContent{
		Role:  role,
		Parts: []dto.GeminiPart{part},
	})
}

func responsesGeminiRole(item map[string]any) string {
	switch strings.TrimSpace(common.Interface2String(item["role"])) {
	case "assistant":
		return "model"
	case "system", "developer":
		return "system"
	case "model":
		return "model"
	default:
		return "user"
	}
}
