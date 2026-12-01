package aws

import (
	"net/http"
	"strings"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 客户端发来的 safeguards / context_management 在重组 InvokeModel 请求体时
// 不得丢弃；显式零值（top_p: 0、max_tokens: 0）也应原样保留。
func TestFormatRequestKeepsSafeguardsAndExplicitZeros(t *testing.T) {
	body := `{
		"anthropic_version": "bedrock-2023-05-31",
		"messages": [{"role": "user", "content": "hi"}],
		"max_tokens": 0,
		"top_p": 0,
		"safeguards": [{"type": "content_policy", "config": {"blocked": true}}],
		"context_management": {"edits": [{"type": "clear_tool_uses_20250919"}]}
	}`
	req, err := formatRequest(strings.NewReader(body), http.Header{})
	require.NoError(t, err)
	require.NotNil(t, req.MaxTokens)
	assert.Equal(t, uint(0), *req.MaxTokens)
	require.NotNil(t, req.TopP)
	assert.Equal(t, float64(0), *req.TopP)
	assert.JSONEq(t, `[{"type":"content_policy","config":{"blocked":true}}]`, string(req.Safeguards))
	assert.JSONEq(t, `{"edits":[{"type":"clear_tool_uses_20250919"}]}`, string(req.ContextManagement))

	// 重新 marshal 给上游时这些字段仍在。
	out, err := common.Marshal(req)
	require.NoError(t, err)
	assert.Contains(t, string(out), `"safeguards"`)
	assert.Contains(t, string(out), `"context_management"`)
	assert.Contains(t, string(out), `"max_tokens":0`)
	assert.Contains(t, string(out), `"top_p":0`)
}

// 未传的字段保持省略，不凭空发零值给上游。
func TestFormatRequestOmitsAbsentOptionalFields(t *testing.T) {
	body := `{
		"anthropic_version": "bedrock-2023-05-31",
		"messages": [{"role": "user", "content": "hi"}]
	}`
	req, err := formatRequest(strings.NewReader(body), http.Header{})
	require.NoError(t, err)
	assert.Nil(t, req.MaxTokens)
	assert.Nil(t, req.TopP)
	assert.Nil(t, req.TopK)
	assert.Nil(t, req.Safeguards)
	assert.Nil(t, req.ContextManagement)

	out, err := common.Marshal(req)
	require.NoError(t, err)
	assert.NotContains(t, string(out), `"max_tokens"`)
	assert.NotContains(t, string(out), `"top_p"`)
	assert.NotContains(t, string(out), `"safeguards"`)
	assert.NotContains(t, string(out), `"context_management"`)
}
