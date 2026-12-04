package controller

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/constant"
	"github.com/55gY/new-api-lite/model"
	"github.com/55gY/new-api-lite/setting"
	"github.com/stretchr/testify/require"
)

// 18 号回归：GetUserModels 取的模型范围来自 token/channel 维度的可用组配置
// （setting.UserUsableGroups），不再依赖 users 表的 group 列；vip 默认值
// 剥离后，默认配置里只有 default 组。
func TestGetUserModelsFollowsUsableGroupsSetting(t *testing.T) {
	db := setupModelListControllerTestDB(t)

	originalGroups, err := common.Marshal(setting.GetUserUsableGroupsCopy())
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(string(originalGroups)))
	})
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"默认分组"}`))

	require.NoError(t, db.Create(&model.User{
		Id:       2001,
		Username: "group-strip-user",
		Status:   common.UserStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&model.Channel{
		Id:     1,
		Type:   constant.ChannelTypeOpenAI,
		Key:    "group-strip-default-key",
		Name:   "group-strip-default-channel",
		Group:  "default",
		Models: "group-strip-default-model",
		Status: common.ChannelStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&model.Channel{
		Id:     2,
		Type:   constant.ChannelTypeOpenAI,
		Key:    "group-strip-vip-key",
		Name:   "group-strip-vip-channel",
		Group:  "vip",
		Models: "group-strip-vip-model",
		Status: common.ChannelStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&model.Ability{
		Group:     "default",
		Model:     "group-strip-default-model",
		ChannelId: 1,
		Status:    common.ChannelStatusEnabled,
		Enabled:   true,
	}).Error)
	require.NoError(t, db.Create(&model.Ability{
		Group:     "vip",
		Model:     "group-strip-vip-model",
		ChannelId: 2,
		Status:    common.ChannelStatusEnabled,
		Enabled:   true,
	}).Error)

	callGetUserModels := func() []string {
		t.Helper()
		ctx, recorder := newAuthenticatedContext(t, "GET", "/api/user/models", nil, 2001)
		GetUserModels(ctx)
		resp := decodeAPIResponse(t, recorder)
		require.True(t, resp.Success, "GetUserModels 应成功，message=%q", resp.Message)
		var models []string
		require.NoError(t, common.Unmarshal(resp.Data, &models))
		return models
	}

	// 默认配置只有 default 组：只返回 default 组的模型。
	models := callGetUserModels()
	require.Contains(t, models, "group-strip-default-model")
	require.NotContains(t, models, "group-strip-vip-model")

	// 把 vip 加进可用组配置后，vip 组的模型随之出现。
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"默认分组","vip":"vip分组"}`))
	models = callGetUserModels()
	require.Contains(t, models, "group-strip-default-model")
	require.Contains(t, models, "group-strip-vip-model")
}

// 18 号回归：可用组默认值只剩 default，vip 默认值已剥离。
func TestUsableGroupsDefaultHasNoVip(t *testing.T) {
	groups := setting.GetUserUsableGroupsCopy()
	require.Contains(t, groups, "default")
	_, hasVip := groups["vip"]
	require.False(t, hasVip, "可用组默认值不应再含 vip，当前为 %v", groups)
}

// 18 号回归：渠道测试没有 token，取不到 token 的 group，上下文里的分组
// 固定为 channelTestGroup（此前管理员用户 group 的取值 "default"）。
func TestChannelTestGroupIsDefault(t *testing.T) {
	require.Equal(t, "default", channelTestGroup)
}

// 18 号回归：GetSelf 不再返回用户分组字段 group。
func TestGetSelfOmitsUserGroupField(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.Create(&model.User{
		Id:       2002,
		Username: "group-strip-self-user",
		Role:     common.RoleRootUser,
		Status:   common.UserStatusEnabled,
	}).Error)

	ctx, recorder := newAuthenticatedContext(t, "GET", "/api/user/self", nil, 2002)
	ctx.Set("role", common.RoleRootUser)
	GetSelf(ctx)

	resp := decodeAPIResponse(t, recorder)
	require.True(t, resp.Success, "GetSelf 应成功，message=%q", resp.Message)
	var data map[string]any
	require.NoError(t, common.Unmarshal(resp.Data, &data))
	_, hasGroup := data["group"]
	require.False(t, hasGroup, "GetSelf 不应再返回 group 字段，当前 data=%v", data)
}
