package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func postFetchModels(t *testing.T, body string) (int, []byte) {
	t.Helper()
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/channel/fetch_models", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	FetchModels(ctx)
	return recorder.Code, recorder.Body.Bytes()
}

func decodeFetchModelsResponse(t *testing.T, body []byte) (bool, string, []string) {
	t.Helper()
	var response struct {
		Success bool     `json:"success"`
		Message string   `json:"message"`
		Data    []string `json:"data"`
	}
	require.NoError(t, common.Unmarshal(body, &response))
	return response.Success, response.Message, response.Data
}

// TestFetchModelsGenericBranchTLSInsecureSkipVerify 回归：
// FetchModels 通用分支用请求体里的 settings 建客户端；
// 开启 tls_insecure_skip_verify 时自签上游能通，未开启时失败。
// 修前：通用分支用 &http.Client{}，自签上游固定报 x509 错误。
func TestFetchModelsGenericBranchTLSInsecureSkipVerify(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-4"}]}`))
	}))
	defer server.Close()

	code, body := postFetchModels(t, fmt.Sprintf(
		`{"base_url":%q,"type":%d,"key":"k","settings":{"tls_insecure_skip_verify":true}}`,
		server.URL, constant.ChannelTypeOpenAI))
	require.Equal(t, http.StatusOK, code)
	success, _, data := decodeFetchModelsResponse(t, body)
	require.True(t, success)
	assert.Equal(t, []string{"gpt-4"}, data)

	code, body = postFetchModels(t, fmt.Sprintf(
		`{"base_url":%q,"type":%d,"key":"k"}`,
		server.URL, constant.ChannelTypeOpenAI))
	require.Equal(t, http.StatusOK, code)
	success, message, _ := decodeFetchModelsResponse(t, body)
	require.False(t, success)
	assert.Contains(t, message, "certificate")
}

// TestFetchModelsGeminiBranchTLSInsecureSkipVerify 回归：
// FetchModels 的 Gemini 分支同样用请求体里的 settings。
func TestFetchModelsGeminiBranchTLSInsecureSkipVerify(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"name":"models/gemini-1.5-flash"}]}`))
	}))
	defer server.Close()

	code, body := postFetchModels(t, fmt.Sprintf(
		`{"base_url":%q,"type":%d,"key":"k","settings":{"tls_insecure_skip_verify":true}}`,
		server.URL, constant.ChannelTypeGemini))
	require.Equal(t, http.StatusOK, code)
	success, _, data := decodeFetchModelsResponse(t, body)
	require.True(t, success)
	assert.Equal(t, []string{"gemini-1.5-flash"}, data)
}

// TestFetchModelsOllamaBranchTLSInsecureSkipVerify 回归：
// FetchModels 的 Ollama 分支同样用请求体里的 settings。
func TestFetchModelsOllamaBranchTLSInsecureSkipVerify(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"name":"llama3"}]}`))
	}))
	defer server.Close()

	code, body := postFetchModels(t, fmt.Sprintf(
		`{"base_url":%q,"type":%d,"key":"k","settings":{"tls_insecure_skip_verify":true}}`,
		server.URL, constant.ChannelTypeOllama))
	require.Equal(t, http.StatusOK, code)
	success, _, data := decodeFetchModelsResponse(t, body)
	require.True(t, success)
	assert.Equal(t, []string{"llama3"}, data)
}
