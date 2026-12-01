package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/setting"

	"github.com/gin-gonic/gin"
)

// 回归测试：common.RedisEnabled 默认 true，但测试进程（以及任何未调
// InitRedisClient 的进程）里 common.RDB 仍是 nil。限流分发若只看
// RedisEnabled，就会走 Redis 分支并在 nil 客户端上 panic（B5 时发现）。
// 修复后分发应以 RedisAvailable()（RedisEnabled && RDB != nil）为准，
// RDB 未初始化时回落到内存限流，请求正常放行。

func setupUninitializedRedis(t *testing.T) {
	t.Helper()
	oldEnabled, oldRDB := common.RedisEnabled, common.RDB
	common.RedisEnabled = true
	common.RDB = nil
	t.Cleanup(func() {
		common.RedisEnabled = oldEnabled
		common.RDB = oldRDB
	})
}

// serveThrough 让请求走一遍给定的中间件链，返回是否 panic 与最终状态码。
// 不挂 gin Recovery，让 panic 直接浮到这里被 recover 捕获，便于断言。
func serveThrough(handlers ...gin.HandlerFunc) (panicked bool, code int) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(handlers...)
	r.GET("/t", func(c *gin.Context) { c.Status(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "/t", nil)
	rec := httptest.NewRecorder()
	defer func() {
		if v := recover(); v != nil {
			panicked = true
		}
	}()
	r.ServeHTTP(rec, req)
	code = rec.Code
	return panicked, code
}

func TestRateLimitFallsBackToMemoryWhenRedisUninitialized(t *testing.T) {
	setupUninitializedRedis(t)

	t.Run("GlobalRateLimitFactory", func(t *testing.T) {
		panicked, code := serveThrough(rateLimitFactory(100, 60, "TESTNILGW"))
		if panicked {
			t.Fatal("rateLimitFactory handler panicked with uninitialized Redis")
		}
		if code != http.StatusOK {
			t.Fatalf("expected 200 via memory fallback, got %d", code)
		}
	})

	t.Run("UserRateLimitFactory", func(t *testing.T) {
		setUser := func(c *gin.Context) {
			c.Set("id", 1)
			c.Next()
		}
		panicked, code := serveThrough(setUser, userRateLimitFactory(100, 60, "TESTNILUC"))
		if panicked {
			t.Fatal("userRateLimitFactory handler panicked with uninitialized Redis")
		}
		if code != http.StatusOK {
			t.Fatalf("expected 200 via memory fallback, got %d", code)
		}
	})

	t.Run("EmailVerificationRateLimit", func(t *testing.T) {
		panicked, code := serveThrough(EmailVerificationRateLimit())
		if panicked {
			t.Fatal("EmailVerificationRateLimit panicked with uninitialized Redis")
		}
		if code != http.StatusOK {
			t.Fatalf("expected 200 via memory fallback, got %d", code)
		}
	})

	t.Run("ModelRequestRateLimit", func(t *testing.T) {
		oldEnabled := setting.ModelRequestRateLimitEnabled
		setting.ModelRequestRateLimitEnabled = true
		t.Cleanup(func() { setting.ModelRequestRateLimitEnabled = oldEnabled })

		panicked, code := serveThrough(ModelRequestRateLimit())
		if panicked {
			t.Fatal("ModelRequestRateLimit panicked with uninitialized Redis")
		}
		if code != http.StatusOK {
			t.Fatalf("expected 200 via memory fallback, got %d", code)
		}
	})
}

// redisFixedWindowTake 本身已有 nil 判据，应返回干净错误而非 panic；
// 锁住这道防线，避免将来有人删掉它。
func TestRedisFixedWindowTakeNilClientReturnsError(t *testing.T) {
	_, _, _, err := redisFixedWindowTake(context.Background(), "TESTNILKEY", 10, 60)
	if err == nil {
		t.Fatal("expected error for nil Redis client, got nil")
	}
}
