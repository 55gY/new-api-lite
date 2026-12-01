package service

import (
	"fmt"
	"testing"
	"time"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/constant"
	"github.com/stretchr/testify/require"
)

// D12（上游 rc.46 #7877）：通知限流窗口按设定的 NOTIFICATION_LIMIT_DURATION_MINUTE
// 算，而不是按整点重置。旧实现把小时（2006010215）拼进键里，窗口恒为自然小时：
// 时长配 10 分钟时实际限 60 分钟，配 120 分钟时每小时整点就重置。
// 改后窗口由条目 Timestamp + 配置时长决定，内存与 Redis 两路一致。
func TestCheckNotificationLimitWindowByDuration(t *testing.T) {
	prevEnabled := common.RedisEnabled
	prevRDB := common.RDB
	prevLimit := constant.NotifyLimitCount
	prevDuration := constant.NotificationLimitDurationMinute
	common.RDB = nil
	common.RedisEnabled = true
	constant.NotifyLimitCount = 2
	constant.NotificationLimitDurationMinute = 10
	t.Cleanup(func() {
		common.RedisEnabled = prevEnabled
		common.RDB = prevRDB
		constant.NotifyLimitCount = prevLimit
		constant.NotificationLimitDurationMinute = prevDuration
	})

	userId := 987002
	ok, err := CheckNotificationLimit(userId, "email")
	require.NoError(t, err)
	require.True(t, ok, "第 1 次应放行")
	ok, err = CheckNotificationLimit(userId, "email")
	require.NoError(t, err)
	require.True(t, ok, "第 2 次应放行")
	ok, err = CheckNotificationLimit(userId, "email")
	require.NoError(t, err)
	require.False(t, ok, "第 3 次应超限拒绝")

	// 把窗口起点拨到 11 分钟前（超过 10 分钟窗口）：下一次调用应开启新窗口。
	key := fmt.Sprintf("%d:%s", userId, "email")
	value, loaded := notifyLimitStore.Load(key)
	require.True(t, loaded, "内存限流应有计数条目")
	limit := value.(limitCount)
	limit.Timestamp = time.Now().Add(-11 * time.Minute)
	notifyLimitStore.Store(key, limit)

	ok, err = CheckNotificationLimit(userId, "email")
	require.NoError(t, err)
	require.True(t, ok, "窗口过期后应开启新窗口并放行")
	ok, err = CheckNotificationLimit(userId, "email")
	require.NoError(t, err)
	require.True(t, ok, "新窗口第 2 次应放行")
	ok, err = CheckNotificationLimit(userId, "email")
	require.NoError(t, err)
	require.False(t, ok, "新窗口第 3 次应超限拒绝")
}
