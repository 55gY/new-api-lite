package middleware

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRedisRateLimitKeysNamespaced(t *testing.T) {
	assert.Equal(t, "rateLimit:v2:ip:GW:1.2.3.4", redisIPRateLimitKey("GW", "1.2.3.4"))
	assert.Equal(t, "rateLimit:v2:user:UC:login:42", redisUserRateLimitKey("UC:login", 42))
}

func TestRedisReplyInteger(t *testing.T) {
	value, err := redisReplyInteger(int64(7))
	require.NoError(t, err)
	assert.Equal(t, int64(7), value)

	value, err = redisReplyInteger("12")
	require.NoError(t, err)
	assert.Equal(t, int64(12), value)

	value, err = redisReplyInteger([]byte("3"))
	require.NoError(t, err)
	assert.Equal(t, int64(3), value)

	_, err = redisReplyInteger(1.5)
	assert.Error(t, err)
}

func TestWriteRateLimitedSetsRetryAfter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	writeRateLimited(c, 30)
	// gin 的测试上下文里 Status 只记在 writer 上，不直通 recorder；
	// 以 writer 的状态与 recorder 的响应头为准。
	assert.Equal(t, 429, c.Writer.Status())
	assert.Equal(t, "30", w.Header().Get("Retry-After"))

	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	writeRateLimited(c, 0)
	assert.Equal(t, 429, c.Writer.Status())
	assert.Equal(t, "", w.Header().Get("Retry-After"))
}
