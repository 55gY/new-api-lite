package common

import (
	"testing"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 未调 InitRedisClient 的进程里 RedisEnabled=true 但 RDB=nil；
// 此时所有 Redis 读写辅助函数都不得 panic，应回落为未命中/报错。
func setNilRedisClient(t *testing.T) {
	t.Helper()
	prevEnabled := RedisEnabled
	prevRDB := RDB
	RDB = nil
	RedisEnabled = true
	require.False(t, RedisAvailable(), "RDB=nil 时 RedisAvailable 应为 false")
	t.Cleanup(func() {
		RedisEnabled = prevEnabled
		RDB = prevRDB
	})
}

type redisNilTestStruct struct {
	Name    string
	Count   int
	Enabled bool
}

func TestRedisHGetObjNilClient(t *testing.T) {
	setNilRedisClient(t)
	var obj redisNilTestStruct
	err := RedisHGetObj("user:1", &obj)
	require.Error(t, err, "RDB=nil 时 RedisHGetObj 应返回未命中错误而非 panic")
	assert.Contains(t, err.Error(), "not found in Redis")
}

func TestRedisGetNilClient(t *testing.T) {
	setNilRedisClient(t)
	val, err := RedisGet("notify_limit:1:email:2026120114")
	assert.Empty(t, val)
	require.ErrorIs(t, err, redis.Nil, "RDB=nil 时 RedisGet 应按缓存未命中回落")
}

func TestRedisSetNilClient(t *testing.T) {
	setNilRedisClient(t)
	require.Error(t, RedisSet("k", "1", time.Minute))
}

func TestRedisDelNilClient(t *testing.T) {
	setNilRedisClient(t)
	require.Error(t, RedisDel("k"))
	require.Error(t, RedisDelKey("k"))
}

func TestRedisHSetObjNilClient(t *testing.T) {
	setNilRedisClient(t)
	require.Error(t, RedisHSetObj("token:x", &redisNilTestStruct{Name: "a"}, time.Minute))
}

func TestRedisIncrFamilyNilClient(t *testing.T) {
	setNilRedisClient(t)
	require.Error(t, RedisIncr("k", 1))
	require.Error(t, RedisHIncrBy("k", "f", 1))
	require.Error(t, RedisHSetField("k", "f", "v"))
}
