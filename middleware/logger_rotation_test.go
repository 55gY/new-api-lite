package middleware

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// swapGinWriters 把 gin 的默认输出换成测试 buffer，测试结束恢复，
// 模拟日志轮转时 SetupLogger 对 gin.DefaultWriter 的替换。
func swapGinWriters(t *testing.T, out, errOut io.Writer) {
	t.Helper()
	oldOut := gin.DefaultWriter
	oldErrOut := gin.DefaultErrorWriter
	gin.DefaultWriter = out
	gin.DefaultErrorWriter = errOut
	t.Cleanup(func() {
		gin.DefaultWriter = oldOut
		gin.DefaultErrorWriter = oldErrOut
	})
}

func TestCurrentLogWriterFollowsRotation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	first := &bytes.Buffer{}
	second := &bytes.Buffer{}
	firstErr := &bytes.Buffer{}
	secondErr := &bytes.Buffer{}

	swapGinWriters(t, first, firstErr)
	_, err := common.LogWriter.Write([]byte("first\n"))
	require.NoError(t, err)
	_, err = common.ErrorLogWriter.Write([]byte("first-err\n"))
	require.NoError(t, err)

	// 轮转：换掉 gin 的 writer（SetupLogger 的行为）。
	swapGinWriters(t, second, secondErr)
	_, err = common.LogWriter.Write([]byte("second\n"))
	require.NoError(t, err)
	_, err = common.ErrorLogWriter.Write([]byte("second-err\n"))
	require.NoError(t, err)

	assert.Equal(t, "first\n", first.String())
	assert.Equal(t, "second\n", second.String())
	assert.Equal(t, "first-err\n", firstErr.String())
	assert.Equal(t, "second-err\n", secondErr.String())
}

func TestAccessLogFollowsRotation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	server := gin.New()
	SetUpLogger(server)
	server.GET("/ping", func(c *gin.Context) {
		c.String(http.StatusOK, "pong")
	})

	first := &bytes.Buffer{}
	swapGinWriters(t, first, first)
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/ping", nil))
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, first.String(), "[GIN]")
	require.Contains(t, first.String(), "/ping")

	// 轮转后访问日志应写新文件，而不是启动时绑定的旧 writer。
	second := &bytes.Buffer{}
	swapGinWriters(t, second, second)
	recorder = httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/ping", nil))
	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Contains(t, second.String(), "[GIN]")
	assert.Contains(t, second.String(), "/ping")
	// first 只收到第一次请求的日志行（一条 [GIN] 行）。
	assert.Equal(t, 1, bytes.Count(first.Bytes(), []byte("[GIN]")))
}

func TestPanicRecoverFollowsRotation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	server := gin.New()
	server.Use(PanicRecover())
	server.GET("/boom", func(c *gin.Context) {
		panic("boom")
	})

	errBuf := &bytes.Buffer{}
	swapGinWriters(t, io.Discard, errBuf)
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/boom", nil))
	assert.Equal(t, http.StatusInternalServerError, recorder.Code)
	assert.Contains(t, errBuf.String(), "boom")
}
