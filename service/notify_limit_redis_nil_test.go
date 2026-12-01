package service

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/constant"
	"github.com/stretchr/testify/require"
)

// RDB=nil + RedisEnabled=true 时通知限流应回落到内存限流，不得 panic，
// 且计数语义不变：限额内放行，超限拒绝。
func TestCheckNotificationLimitNilRedis(t *testing.T) {
	prevEnabled := common.RedisEnabled
	prevRDB := common.RDB
	prevLimit := constant.NotifyLimitCount
	prevDuration := constant.NotificationLimitDurationMinute
	common.RDB = nil
	common.RedisEnabled = true
	constant.NotifyLimitCount = 2
	// 测试进程不走 main 的 InitEnv()，窗口时长默认 0 会导致内存限流
	// 每次都认为条目已过期而重置计数；显式设为生产默认值 10 分钟。
	constant.NotificationLimitDurationMinute = 10
	t.Cleanup(func() {
		common.RedisEnabled = prevEnabled
		common.RDB = prevRDB
		constant.NotifyLimitCount = prevLimit
		constant.NotificationLimitDurationMinute = prevDuration
	})

	userId := 987001
	ok, err := CheckNotificationLimit(userId, "email")
	require.NoError(t, err)
	require.True(t, ok, "第 1 次应放行")
	ok, err = CheckNotificationLimit(userId, "email")
	require.NoError(t, err)
	require.True(t, ok, "第 2 次应放行")
	ok, err = CheckNotificationLimit(userId, "email")
	require.NoError(t, err)
	require.False(t, ok, "第 3 次应超限拒绝")
}
