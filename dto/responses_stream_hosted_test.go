package dto

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 修前对照：ResponsesOutput.MarshalJSON 与 NormalizeResponsesWebSearchAction
// 在实现前不存在，本文件编译失败即为 FAIL；实现后全部通过。

func TestResponsesOutputMarshalJSONHostedVariants(t *testing.T) {
	webSearch := ResponsesOutput{
		Type:   "web_search_call",
		ID:     "ws_1",
		Status: "completed",
		Action: []byte(`{"type":"search","query":"Paris"}`),
	}
	raw, err := common.Marshal(webSearch)
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"web_search_call","id":"ws_1","status":"completed","action":{"type":"search","query":"Paris"}}`, string(raw))

	mcp := ResponsesOutput{
		Type:        "mcp_call",
		ID:          "mcp_1",
		Name:        "get_weather",
		ServerLabel: "weather",
		Arguments:   []byte(`{"city":"Paris"}`),
		Status:      "completed",
		Output:      []byte(`"sunny"`),
	}
	raw, err = common.Marshal(mcp)
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"mcp_call","id":"mcp_1","name":"get_weather","server_label":"weather","arguments":{"city":"Paris"},"status":"completed","output":"sunny"}`, string(raw))

	reasoning := ResponsesOutput{Type: "reasoning", ID: "rs_1", Status: "completed"}
	raw, err = common.Marshal(reasoning)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"summary":[]`)

	message := ResponsesOutput{
		Type:   "message",
		ID:     "msg_1",
		Status: "completed",
		Role:   "assistant",
		Content: []ResponsesOutputContent{
			{Type: "output_text", Text: "hi"},
		},
	}
	raw, err = common.Marshal(message)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"type":"message"`)
	assert.Contains(t, string(raw), `"text":"hi"`)
}

func TestNormalizeResponsesWebSearchAction(t *testing.T) {
	normalized, err := NormalizeResponsesWebSearchAction([]byte(`{"query":"Paris"}`))
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"search","query":"Paris"}`, string(normalized))

	normalized, err = NormalizeResponsesWebSearchAction([]byte(`{"type":"search","queries":["a","b"]}`))
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"search","queries":["a","b"]}`, string(normalized))

	normalized, err = NormalizeResponsesWebSearchAction([]byte(`{"type":"open_page","url":"https://example.com"}`))
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"open_page","url":"https://example.com"}`, string(normalized))

	_, err = NormalizeResponsesWebSearchAction([]byte(`{"type":"search"}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "requires query or queries")

	_, err = NormalizeResponsesWebSearchAction([]byte(`{"type":"search","queries":["a",""]}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "must not be empty")

	_, err = NormalizeResponsesWebSearchAction([]byte(`{"type":"open_page"}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "requires url")

	_, err = NormalizeResponsesWebSearchAction([]byte(`{"type":"find","url":"https://example.com"}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "url and pattern")

	_, err = NormalizeResponsesWebSearchAction([]byte(`{"type":"teleport","query":"x"}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported")
}
