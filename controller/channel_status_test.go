package controller

// 回归测试：A5-a（POST /channel/:id/status）手动禁用多密钥耗尽渠道后，
// enable_key 不应把渠道误恢复为启用；对照组确认本测试能检出该 bug。

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openChannelStatusPostTestDB(t *testing.T) {
	t.Helper()
	common.UsingSQLite = true
	common.MemoryCacheEnabled = false
	// 测试进程未调 InitRedisClient，RDB 为 nil；先按无 Redis 跑，
	// 否则 handler 的审计记录会走到 RedisHGetObj 空指针（与本次验证无关的另一处同类问题，见汇报）。
	oldRedisEnabled := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() { common.RedisEnabled = oldRedisEnabled })
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Ability{}, &model.User{}, &model.AuditLog{}))
	model.DB = db
	model.LOG_DB = db
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})
}

func makeExhaustedMultiKeyChannelForPostTest(t *testing.T, id int) *model.Channel {
	t.Helper()
	ch := &model.Channel{
		Id:     id,
		Type:   1,
		Key:    "key-a\nkey-b",
		Status: common.ChannelStatusAutoDisabled,
		Name:   "exhausted",
		Group:  "default",
		ChannelInfo: model.ChannelInfo{
			IsMultiKey:   true,
			MultiKeySize: 2,
			MultiKeyStatusList: map[int]int{
				0: common.ChannelStatusAutoDisabled,
				1: common.ChannelStatusAutoDisabled,
			},
		},
	}
	ch.SetOtherInfo(map[string]interface{}{
		"status_reason": model.ChannelStatusReasonAllKeysDisabled,
	})
	require.NoError(t, model.DB.Create(ch).Error)
	return ch
}

func TestChannelStatusPostManualDisableNotRevivedByEnableKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	openChannelStatusPostTestDB(t)
	makeExhaustedMultiKeyChannelForPostTest(t, 1)

	// 经 POST 端点 handler 手动禁用。
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/channel/1/status", bytes.NewBufferString(`{"status":2}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: "1"}}
	UpdateChannelStatus(c)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"success":true`)

	afterDisable, err := model.GetChannelById(1, true)
	require.NoError(t, err)
	require.Equal(t, common.ChannelStatusManuallyDisabled, afterDisable.Status)
	require.Equal(t, "manual operation", afterDisable.GetOtherInfo()["status_reason"])

	// 模拟 enable_key：删掉 0 号密钥的禁用记录，再走恢复判断。
	delete(afterDisable.ChannelInfo.MultiKeyStatusList, 0)
	restoreMultiKeyChannelIfAvailable(afterDisable)
	require.NoError(t, afterDisable.Update())

	afterEnableKey, err := model.GetChannelById(1, true)
	require.NoError(t, err)
	require.Equal(t, common.ChannelStatusManuallyDisabled, afterEnableKey.Status,
		"手动禁用的渠道不应被 enable_key 误恢复为启用")
}

func TestChannelStatusPostControlExhaustedReasonStillRevives(t *testing.T) {
	gin.SetMode(gin.TestMode)
	openChannelStatusPostTestDB(t)
	ch := makeExhaustedMultiKeyChannelForPostTest(t, 2)

	// 对照组：不经过手动禁用，原因仍是 All keys are disabled，enable_key 应恢复启用。
	delete(ch.ChannelInfo.MultiKeyStatusList, 0)
	restoreMultiKeyChannelIfAvailable(ch)
	require.NoError(t, ch.Update())

	after, err := model.GetChannelById(2, true)
	require.NoError(t, err)
	require.Equal(t, common.ChannelStatusEnabled, after.Status,
		"对照组应恢复为启用，否则本测试无法检出该 bug")
}
