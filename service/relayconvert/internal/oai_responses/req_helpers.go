// 本文件是共享的 Responses 请求解析 helper，对照上游
// relaykit/relayconvert/internal/oai_responses/req_helpers.go 移植。
//
// 与上游的差异（有意为之）：
//   - 上游用 convdiag 记录转换诊断，lite 在此路径上无诊断通道，
//     omitTrailingAssistantText 不带 context 参数、不记诊断，只保留裁剪行为；
//   - 其余 helper 与上游逐行对应；本包已有的 helper（rawJSONPresent、
//     responsesJSONString、objectMember、contentPartToFileSource、
//     responsesCallID、responsesCallName、responsesArgumentsString 等）在
//     to_oai_chat_req.go 里，不重复定义。
package oairesponses

import (
	"encoding/json" // 仅作 json.RawMessage 类型引用，编解码走 common
	"fmt"
	"strings"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
)

// responsesInputItems 把 Responses 请求的 input 字段解析为 item 列表：
// 字符串 input 视为一条 user 文本 item；数组 input 直接解析；其他类型报错。
func responsesInputItems(raw json.RawMessage) ([]map[string]any, error) {
	if !rawJSONPresent(raw) {
		return nil, nil
	}

	switch common.GetJsonType(raw) {
	case "string":
		input, err := responsesJSONString(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid input string: %w", err)
		}
		return []map[string]any{
			{
				"role":    "user",
				"content": input,
			},
		}, nil
	case "array":
		var items []map[string]any
		if err := common.Unmarshal(raw, &items); err != nil {
			return nil, fmt.Errorf("invalid input array: %w", err)
		}
		return items, nil
	default:
		return nil, fmt.Errorf("unsupported responses input type %q", common.GetJsonType(raw))
	}
}

// responsesContentParts 把一个 Responses input item 的 content 归一化为
// part 列表：字符串 content 视为一条 input_text；非对象元素按原样 JSON
// 字符串化为 input_text。
func responsesContentParts(content any) ([]map[string]any, error) {
	switch typed := content.(type) {
	case nil:
		return nil, nil
	case string:
		return []map[string]any{{"type": "input_text", "text": typed}}, nil
	case []map[string]any:
		return typed, nil
	case []any:
		parts := make([]map[string]any, 0, len(typed))
		for _, item := range typed {
			switch part := item.(type) {
			case string:
				parts = append(parts, map[string]any{"type": "input_text", "text": part})
			case map[string]any:
				parts = append(parts, part)
			default:
				raw, err := common.Marshal(part)
				if err != nil {
					return nil, err
				}
				parts = append(parts, map[string]any{"type": "input_text", "text": string(raw)})
			}
		}
		return parts, nil
	default:
		raw, err := common.Marshal(typed)
		if err != nil {
			return nil, err
		}
		return []map[string]any{{"type": "input_text", "text": string(raw)}}, nil
	}
}

// responsesRequestFunctionDeclarations 从 Responses tools 里取出 function
// 类型的声明；custom tool 与内置工具（web_search 等）不在此列。
// 无名 function 跳过（与上游一致）；parameters 保留客户端原始字节。
func responsesRequestFunctionDeclarations(raw json.RawMessage) ([]dto.FunctionRequest, error) {
	if !rawJSONPresent(raw) {
		return nil, nil
	}

	var tools []json.RawMessage
	if err := common.Unmarshal(raw, &tools); err != nil {
		return nil, fmt.Errorf("invalid tools: %w", err)
	}

	functions := make([]dto.FunctionRequest, 0, len(tools))
	for _, rawTool := range tools {
		var tool map[string]any
		if err := common.Unmarshal(rawTool, &tool); err != nil {
			return nil, fmt.Errorf("invalid tools: %w", err)
		}
		if strings.TrimSpace(common.Interface2String(tool["type"])) != "function" {
			continue
		}
		name := strings.TrimSpace(common.Interface2String(tool["name"]))
		if name == "" {
			continue
		}
		functions = append(functions, dto.FunctionRequest{
			Name:        name,
			Description: common.Interface2String(tool["description"]),
			Parameters:  objectMember(rawTool, "parameters"),
		})
	}
	return functions, nil
}

// responsesObjectValue 把工具调用参数归一化为对象：已是对象时原样返回；
// 字符串先试 JSON 对象、再试 JSON 数组（包进 fallbackKey）、最后当裸字符串；
// 数组与标量包进 fallbackKey；nil 返回空对象。
func responsesObjectValue(value any, fallbackKey string) map[string]any {
	switch typed := value.(type) {
	case nil:
		return map[string]any{}
	case map[string]any:
		return typed
	case string:
		var object map[string]any
		if err := common.Unmarshal([]byte(typed), &object); err == nil {
			return object
		}
		var array []any
		if err := common.Unmarshal([]byte(typed), &array); err == nil {
			return map[string]any{fallbackKey: array}
		}
		return map[string]any{fallbackKey: typed}
	case []any:
		return map[string]any{fallbackKey: typed}
	default:
		return map[string]any{fallbackKey: typed}
	}
}

// responsesGeminiResponseMap 把 function_call_output 载荷归一化为 Gemini
// functionResponse 的 response 对象：对象原样返回；字符串先试 JSON 对象、
// 再试 JSON 数组（包进 result）、最后包进 content；数组包进 result。
func responsesGeminiResponseMap(value any) map[string]any {
	switch typed := value.(type) {
	case nil:
		return map[string]any{}
	case map[string]any:
		return typed
	case string:
		var object map[string]any
		if err := common.Unmarshal([]byte(typed), &object); err == nil {
			return object
		}
		var array []any
		if err := common.Unmarshal([]byte(typed), &array); err == nil {
			return map[string]any{"result": array}
		}
		return map[string]any{"content": typed}
	case []any:
		return map[string]any{"result": typed}
	default:
		return map[string]any{"content": typed}
	}
}

// responsesParallelToolCalls 从原始 JSON 里读 parallel_tool_calls 的布尔值；
// 缺失、null 或非布尔时返回 nil（调用方据此决定是否设置 ToolChoice）。
func responsesParallelToolCalls(raw json.RawMessage) *bool {
	if !rawJSONPresent(raw) || common.GetJsonType(raw) != "boolean" {
		return nil
	}
	var parallelToolCalls bool
	if err := common.Unmarshal(raw, &parallelToolCalls); err != nil {
		return nil
	}
	return &parallelToolCalls
}

// omitTrailingAssistantText 丢掉跟在最后一条 user 消息或 tool 结果后面、
// 不带工具调用的 assistant 轮次：在 Responses 里它们是历史记录，模型会
// 另起新 item 作答；Claude 与 Gemini 会把它们当成 prefill 续写，新模型会
// 直接报 400。末尾没有 user 轮次时不裁剪。
func omitTrailingAssistantText[T any](turns []T, isUser, isAssistantText func(T) bool) []T {
	end := len(turns)
	for end > 0 && isAssistantText(turns[end-1]) {
		end--
	}
	if end == len(turns) || end == 0 || !isUser(turns[end-1]) {
		return turns
	}
	return turns[:end]
}
