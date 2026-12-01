package model

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openModelConfiguredTestDB(t *testing.T) {
	t.Helper()
	common.UsingSQLite = true
	common.MemoryCacheEnabled = false
	initCol()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Ability{}))
	DB = db
	LOG_DB = db
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})
}

func TestIsModelConfiguredForGroups(t *testing.T) {
	openModelConfiguredTestDB(t)
	require.NoError(t, DB.Create(&Ability{Group: "default", Model: "gpt-4", ChannelId: 1, Status: 1, Enabled: true}).Error)
	require.NoError(t, DB.Create(&Ability{Group: "vip", Model: "gpt-4", ChannelId: 2, Status: 1, Enabled: true}).Error)
	require.NoError(t, DB.Create(&Ability{Group: "default", Model: "claude-3", ChannelId: 1, Status: 1, Enabled: false}).Error)

	require.True(t, IsModelConfiguredForGroups(nil, "gpt-4"))
	require.True(t, IsModelConfiguredForGroups([]string{"default"}, "gpt-4"))
	require.True(t, IsModelConfiguredForGroups([]string{"vip"}, "gpt-4"))
	require.False(t, IsModelConfiguredForGroups([]string{"other"}, "gpt-4"))
	// 只有已禁用的能力行也算已配置（渠道暂不可用，应返 503 而非 404）。
	require.True(t, IsModelConfiguredForGroups(nil, "claude-3"))
	// 从未配置过的模型。
	require.False(t, IsModelConfiguredForGroups(nil, "never-configured"))
	require.False(t, IsModelConfiguredForGroups(nil, ""))
}
