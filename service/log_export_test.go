package service

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/stretchr/testify/require"
)

// 同一用户同时只能跑一个导出；释放后可再次获取；不同用户互不干扰。
// 测试强制走内存锁分支（Redis 未启用时上游同款逻辑）。
func TestAcquireLogExportLock(t *testing.T) {
	prev := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() { common.RedisEnabled = prev })

	release, ok, err := AcquireLogExportLock(7)
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, release)

	_, ok2, err := AcquireLogExportLock(7)
	require.NoError(t, err)
	require.False(t, ok2, "同一用户第二个导出必须被拒绝")

	release3, ok3, err := AcquireLogExportLock(8)
	require.NoError(t, err)
	require.True(t, ok3, "不同用户不应互相阻塞")
	release3()

	release()
	release4, ok4, err := AcquireLogExportLock(7)
	require.NoError(t, err)
	require.True(t, ok4, "释放后应可再次获取")
	release4()
}

// RDB=nil + RedisEnabled=true 时导出锁应回落到内存锁，不得 panic；
// 语义与 Redis 未启用时一致：同一用户互斥，不同用户互不干扰。
func TestAcquireLogExportLockNilRedis(t *testing.T) {
	prev := common.RedisEnabled
	prevRDB := common.RDB
	common.RedisEnabled = true
	common.RDB = nil
	t.Cleanup(func() {
		common.RedisEnabled = prev
		common.RDB = prevRDB
	})

	release, ok, err := AcquireLogExportLock(71)
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, release)

	_, ok2, err := AcquireLogExportLock(71)
	require.NoError(t, err)
	require.False(t, ok2, "同一用户第二个导出必须被拒绝")

	release()
	release3, ok3, err := AcquireLogExportLock(71)
	require.NoError(t, err)
	require.True(t, ok3, "释放后应可再次获取")
	release3()
}
