package dto

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/stretchr/testify/require"
)

// C1 第二轮 Phase 1：本轮 responses 转换真正需要的 4 个 DTO 字段往返测试。
// 其余上游漂移字段（见 .plan/20261201-07.md Phase 1 核对记录）本轮无消费方，
// 不补；补字段时先写修前 FAIL 对照：以下断言在字段补齐前因 JSON 往返丢字段而失败。

func TestResponsesRound2DTOFieldsRoundTrip(t *testing.T) {
	// ResponsesOutput.Summary：reasoning 输出的摘要文本，响应转换取推理文本用。
	var resp OpenAIResponsesResponse
	require.NoError(t, common.Unmarshal([]byte(`{"id":"resp_1","object":"response","created_at":1,"status":"completed","model":"gpt-4o","output":[{"type":"reasoning","id":"rs_1","summary":[{"type":"summary_text","text":"think step"}]}]}`), &resp))
	require.Len(t, resp.Output, 1)
	require.Len(t, resp.Output[0].Summary, 1)
	require.Equal(t, "think step", resp.Output[0].Summary[0].Text)
	data, err := common.Marshal(&resp)
	require.NoError(t, err)
	require.Contains(t, string(data), `"summary":[{"type":"summary_text","text":"think step"}]`)
	// 无摘要时省略，不污染输出。
	empty, err := common.Marshal(&ResponsesOutput{Type: "message", ID: "msg_1"})
	require.NoError(t, err)
	require.NotContains(t, string(empty), `"summary"`)

	// ClaudeMediaMessage.Citations：responses→claude 响应转换的引用落点。
	var block ClaudeMediaMessage
	require.NoError(t, common.Unmarshal([]byte(`{"type":"text","text":"hi","citations":[{"type":"web_search_result_location","url":"https://example.com","title":"t"}]}`), &block))
	require.Equal(t, "hi", block.GetText())
	require.JSONEq(t, `[{"type":"web_search_result_location","url":"https://example.com","title":"t"}]`, string(block.Citations))
	data, err = common.Marshal(&block)
	require.NoError(t, err)
	require.Contains(t, string(data), `"citations":[{"type":"web_search_result_location","url":"https://example.com","title":"t"}]`)
	emptyBlock, err := common.Marshal(&ClaudeMediaMessage{Type: "text", Text: func() *string { s := "x"; return &s }()})
	require.NoError(t, err)
	require.NotContains(t, string(emptyBlock), `"citations"`)

	// Message.Annotations：responses→chat 响应转换的注释落点。
	var msg Message
	require.NoError(t, common.Unmarshal([]byte(`{"role":"assistant","content":"hi","annotations":[{"type":"url_citation","url_citation":{"url":"https://example.com"}}]}`), &msg))
	require.JSONEq(t, `[{"type":"url_citation","url_citation":{"url":"https://example.com"}}]`, string(msg.Annotations))
	data, err = common.Marshal(&msg)
	require.NoError(t, err)
	require.Contains(t, string(data), `"annotations":[{"type":"url_citation"`)

	// Gemini FunctionCall.ID：responses→gemini 请求转换的 function_call 配对标识。
	var call FunctionCall
	require.NoError(t, common.Unmarshal([]byte(`{"id":"call_1","name":"get_weather","args":{"city":"x"}}`), &call))
	require.Equal(t, "call_1", call.ID)
	require.Equal(t, "get_weather", call.FunctionName)
	data, err = common.Marshal(&call)
	require.NoError(t, err)
	require.Contains(t, string(data), `"id":"call_1"`)
	emptyCall, err := common.Marshal(&FunctionCall{FunctionName: "f"})
	require.NoError(t, err)
	require.NotContains(t, string(emptyCall), `"id"`)
}
