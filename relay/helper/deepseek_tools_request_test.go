package helper

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/55gY/new-api-lite/dto"
	"github.com/55gY/new-api-lite/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// GetAndValidateDeepSeekToolsRequest 保留原始请求体供转发；body 里没有
// model 时也不报错，路由模型名由分发层按路径补齐。
func TestGetAndValidateDeepSeekToolsRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)

	newContext := func(path, body string) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		return c
	}

	t.Run("keeps raw body and unknown fields", func(t *testing.T) {
		body := `{"query":"deepseek","count":3,"unknown_field":"keep"}`
		req, err := GetAndValidateDeepSeekToolsRequest(newContext("/v1/tools/search", body))
		require.NoError(t, err)
		require.NotNil(t, req)
		assert.Empty(t, req.Model, "tools body names no model")
		assert.JSONEq(t, body, string(req.RawBody))
	})

	t.Run("model in body is kept", func(t *testing.T) {
		body := `{"url":"https://example.com/","model":"deepseek-fetch"}`
		req, err := GetAndValidateDeepSeekToolsRequest(newContext("/v1/tools/fetch", body))
		require.NoError(t, err)
		assert.Equal(t, "deepseek-fetch", req.Model)
		assert.JSONEq(t, body, string(req.RawBody))
	})

	t.Run("empty body is rejected", func(t *testing.T) {
		_, err := GetAndValidateDeepSeekToolsRequest(newContext("/v1/tools/search", ""))
		require.Error(t, err)
	})

	t.Run("dispatches by relay format", func(t *testing.T) {
		body := `{"query":"deepseek"}`
		req, err := GetAndValidateRequest(newContext("/v1/tools/search", body), types.RelayFormatDeepSeekTools)
		require.NoError(t, err)
		toolsReq, ok := req.(*dto.DeepSeekToolsRequest)
		require.True(t, ok, "expected *dto.DeepSeekToolsRequest, got %T", req)
		assert.JSONEq(t, body, string(toolsReq.RawBody))
	})
}
