package model

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/constant"
	"github.com/stretchr/testify/require"
)

// 18 号回归：剥离 User.Group 后，中继重试的 group 取值为空（token 未设
// group 时），渠道选择必须仍按“空 group = 全部组”工作，不得因拿不到用户
// 分组而选不到非 default 组的渠道。
func TestRelayGroupSelectionEmptyGroupCoversAllGroups(t *testing.T) {
	openRedisNilTestDB(t)
	require.NoError(t, DB.AutoMigrate(&Channel{}, &Ability{}))

	priority := int64(0)
	require.NoError(t, DB.Create(&Channel{
		Id:     1,
		Type:   constant.ChannelTypeOpenAI,
		Key:    "relay-strip-key",
		Name:   "relay-strip-vip-channel",
		Group:  "vip",
		Models: "relay-strip-model",
		Status: common.ChannelStatusEnabled,
	}).Error)
	require.NoError(t, DB.Create(&Ability{
		Group:     "vip",
		Model:     "relay-strip-model",
		ChannelId: 1,
		Status:    common.ChannelStatusEnabled,
		Enabled:   true,
		Priority:  &priority,
	}).Error)

	// 空 group 不加分组过滤：vip 组的渠道也能被选中。
	channel, err := GetRandomSatisfiedChannel("", "relay-strip-model", 0, false)
	require.NoError(t, err)
	require.NotNil(t, channel)
	require.Equal(t, 1, channel.Id)

	// 指定 default 组时，该渠道不在其中，选不到。
	channel, err = GetRandomSatisfiedChannel("default", "relay-strip-model", 0, false)
	require.NoError(t, err)
	require.Nil(t, channel)
}
