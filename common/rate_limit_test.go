package common

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInMemoryRateLimiterSlidingWindow(t *testing.T) {
	var limiter InMemoryRateLimiter
	limiter.Init(time.Minute)

	assert.True(t, limiter.Request("k", 2, 60))
	assert.True(t, limiter.Request("k", 2, 60))
	assert.False(t, limiter.Request("k", 2, 60))
	// 另一个 key 不受影响
	assert.True(t, limiter.Request("other", 2, 60))
}

func TestInMemoryRateLimiterExpiry(t *testing.T) {
	var limiter InMemoryRateLimiter
	limiter.Init(time.Minute)

	assert.True(t, limiter.Request("k", 1, 1))
	assert.False(t, limiter.Request("k", 1, 1))
	time.Sleep(1100 * time.Millisecond)
	assert.True(t, limiter.Request("k", 1, 1))
}

func TestInMemoryRateLimiterReserveAndComplete(t *testing.T) {
	var limiter InMemoryRateLimiter
	limiter.Init(time.Minute)

	reservation := limiter.Reserve("k", 1, 60)
	require.NotNil(t, reservation)
	// 在途预留占一个名额，第二次预留应被拒绝
	assert.Nil(t, limiter.Reserve("k", 1, 60))

	// 失败只释放名额，不计入窗口
	reservation.Complete(false)
	retried := limiter.Reserve("k", 1, 60)
	require.NotNil(t, retried)
	retried.Complete(false)

	// 成功计入窗口：再预留一次并成功完成，窗口已满
	reservation2 := limiter.Reserve("k", 1, 60)
	require.NotNil(t, reservation2)
	reservation2.Complete(true)
	assert.Nil(t, limiter.Reserve("k", 1, 60))
	assert.False(t, limiter.Request("k", 1, 60))

	// Complete 幂等：重复调用不重复扣/记
	reservation2.Complete(true)
	assert.False(t, limiter.Request("k", 1, 60))
}

func TestInMemoryRateLimiterInitOnce(t *testing.T) {
	var limiter InMemoryRateLimiter
	limiter.Init(time.Minute)
	// 第二次 Init 不重置已有状态
	assert.True(t, limiter.Request("k", 1, 60))
	limiter.Init(time.Hour)
	assert.False(t, limiter.Request("k", 1, 60))
}
