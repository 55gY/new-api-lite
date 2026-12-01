package middleware

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/gin-contrib/static"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestGlobalWebRateLimitSkipsFrontendFiles 覆盖 A15：前端构建里已有的静态文件
// 不再占用页面限流额度；页面本身仍按原限流计数。
func TestGlobalWebRateLimitSkipsFrontendFiles(t *testing.T) {
	gin.SetMode(gin.TestMode)
	frontendDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(frontendDir, "static", "js"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(frontendDir, "static", "js", "app.js"), []byte("console.log(1);\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(frontendDir, "index.html"), []byte("<html></html>"), 0o644))
	frontendFS := static.LocalFile(frontendDir, false)

	// 保存并恢复全局限流开关，避免影响同包其他测试。
	oldWebEnable, oldWebNum, oldWebDuration := common.GlobalWebRateLimitEnable, common.GlobalWebRateLimitNum, common.GlobalWebRateLimitDuration
	oldStaticEnable, oldStaticNum, oldStaticDuration := common.GlobalStaticRateLimitEnable, common.GlobalStaticRateLimitNum, common.GlobalStaticRateLimitDuration
	t.Cleanup(func() {
		common.GlobalWebRateLimitEnable, common.GlobalWebRateLimitNum, common.GlobalWebRateLimitDuration = oldWebEnable, oldWebNum, oldWebDuration
		common.GlobalStaticRateLimitEnable, common.GlobalStaticRateLimitNum, common.GlobalStaticRateLimitDuration = oldStaticEnable, oldStaticNum, oldStaticDuration
	})

	common.GlobalWebRateLimitEnable = true
	common.GlobalWebRateLimitNum = 2
	common.GlobalWebRateLimitDuration = 60
	common.GlobalStaticRateLimitEnable = false

	newRouter := func() *gin.Engine {
		router := gin.New()
		router.Use(GlobalWebRateLimit(frontendFS))
		router.GET("/static/js/app.js", func(c *gin.Context) {
			c.String(http.StatusOK, "js")
		})
		router.GET("/dashboard", func(c *gin.Context) {
			c.String(http.StatusOK, "page")
		})
		return router
	}
	doGet := func(router *gin.Engine, target string) int {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
		return recorder.Code
	}

	// 静态限流默认关闭：连续 5 次静态文件请求全部放行，不占页面额度。
	router := newRouter()
	for i := 0; i < 5; i++ {
		assert.Equal(t, http.StatusOK, doGet(router, "/static/js/app.js"), "第 %d 次静态请求", i+1)
	}
	// 页面限流仍生效：额度 2，第 3 次 429（冷加载的静态文件不再提前耗尽它）。
	assert.Equal(t, http.StatusOK, doGet(router, "/dashboard"))
	assert.Equal(t, http.StatusOK, doGet(router, "/dashboard"))
	assert.Equal(t, http.StatusTooManyRequests, doGet(router, "/dashboard"))

	// 静态限流开启后，静态文件走独立的 GS 额度。
	common.GlobalStaticRateLimitEnable = true
	common.GlobalStaticRateLimitNum = 1
	common.GlobalStaticRateLimitDuration = 60
	router = newRouter()
	assert.Equal(t, http.StatusOK, doGet(router, "/static/js/app.js"))
	assert.Equal(t, http.StatusTooManyRequests, doGet(router, "/static/js/app.js"))
}
