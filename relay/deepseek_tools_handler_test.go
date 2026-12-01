package relay

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/constant"
	"github.com/55gY/new-api-lite/dto"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	relayconstant "github.com/55gY/new-api-lite/relay/constant"
	"github.com/55gY/new-api-lite/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DeepSeekToolsHelper 把 /v1/tools/search 与 /v1/tools/fetch 的原始请求体
// 按渠道转发给上游、原样返回响应，不做计费。以下用本地 httptest 上游
// 覆盖 search/fetch 的直通、不支持的渠道类型与上游错误。
func TestDeepSeekToolsHelper(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var upstreamHits atomic.Int32
	var gotPath, gotBody, gotAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
		gotPath = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/tools/fetch" {
			_, _ = w.Write([]byte(`{"content":"hello","url":"https://example.com/"}`))
			return
		}
		_, _ = w.Write([]byte(`{"results":[{"title":"t","url":"https://example.com"}],"extra":1}`))
	}))
	defer upstream.Close()

	newContext := func(path, body string) (*gin.Context, *httptest.ResponseRecorder) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeDeepSeek)
		common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstream.URL)
		common.SetContextKey(c, constant.ContextKeyChannelKey, "test-key")
		common.SetContextKey(c, constant.ContextKeyChannelId, 1)
		common.SetContextKey(c, constant.ContextKeyOriginalModel, "deepseek-search")
		return c, w
	}
	newInfo := func(path, model string, mode int, req *dto.DeepSeekToolsRequest) *relaycommon.RelayInfo {
		return &relaycommon.RelayInfo{
			Request:         req,
			OriginModelName: model,
			RelayMode:       mode,
			RelayFormat:     types.RelayFormatDeepSeekTools,
			RequestURLPath:  path,
		}
	}

	t.Run("search passthrough", func(t *testing.T) {
		body := `{"query":"deepseek","count":3,"unknown_field":"keep"}`
		c, w := newContext("/v1/tools/search", body)
		req := &dto.DeepSeekToolsRequest{Model: "deepseek-search", RawBody: []byte(body)}
		err := DeepSeekToolsHelper(c, newInfo("/v1/tools/search", "deepseek-search", relayconstant.RelayModeToolsSearch, req))
		require.Nil(t, err)
		assert.Equal(t, 1, int(upstreamHits.Load()))
		assert.Equal(t, "/v1/tools/search", gotPath)
		assert.JSONEq(t, body, gotBody, "raw body must be forwarded unchanged, unknown fields intact")
		assert.Equal(t, "Bearer test-key", gotAuth)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.JSONEq(t, `{"results":[{"title":"t","url":"https://example.com"}],"extra":1}`, w.Body.String(), "upstream response must be returned unchanged")
	})

	t.Run("fetch passthrough", func(t *testing.T) {
		upstreamHits.Store(0)
		body := `{"url":"https://example.com/"}`
		c, w := newContext("/v1/tools/fetch", body)
		common.SetContextKey(c, constant.ContextKeyOriginalModel, "deepseek-fetch")
		req := &dto.DeepSeekToolsRequest{Model: "deepseek-fetch", RawBody: []byte(body)}
		err := DeepSeekToolsHelper(c, newInfo("/v1/tools/fetch", "deepseek-fetch", relayconstant.RelayModeToolsFetch, req))
		require.Nil(t, err)
		assert.Equal(t, 1, int(upstreamHits.Load()))
		assert.Equal(t, "/v1/tools/fetch", gotPath)
		assert.JSONEq(t, body, gotBody)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.JSONEq(t, `{"content":"hello","url":"https://example.com/"}`, w.Body.String())
	})

	t.Run("unsupported channel type retries elsewhere", func(t *testing.T) {
		upstreamHits.Store(0)
		body := `{"query":"deepseek"}`
		c, _ := newContext("/v1/tools/search", body)
		common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeOpenAI)
		req := &dto.DeepSeekToolsRequest{Model: "deepseek-search", RawBody: []byte(body)}
		err := DeepSeekToolsHelper(c, newInfo("/v1/tools/search", "deepseek-search", relayconstant.RelayModeToolsSearch, req))
		require.NotNil(t, err)
		assert.Contains(t, err.Error(), "does not support")
		assert.Equal(t, 0, int(upstreamHits.Load()), "unsupported channel must not call upstream")
	})
}

func TestDeepSeekToolsHelperUpstreamError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":{"message":"upstream boom","type":"server_error","code":"bad_gateway"}}`))
	}))
	defer upstream.Close()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"query":"deepseek"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/tools/search", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeDeepSeek)
	common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstream.URL)
	common.SetContextKey(c, constant.ContextKeyChannelKey, "test-key")
	common.SetContextKey(c, constant.ContextKeyChannelId, 1)
	common.SetContextKey(c, constant.ContextKeyOriginalModel, "deepseek-search")
	info := &relaycommon.RelayInfo{
		Request:         &dto.DeepSeekToolsRequest{Model: "deepseek-search", RawBody: []byte(body)},
		OriginModelName: "deepseek-search",
		RelayMode:       relayconstant.RelayModeToolsSearch,
		RelayFormat:     types.RelayFormatDeepSeekTools,
		RequestURLPath:  "/v1/tools/search",
	}
	err := DeepSeekToolsHelper(c, info)
	require.NotNil(t, err)
	assert.Equal(t, http.StatusBadGateway, err.StatusCode)
}
