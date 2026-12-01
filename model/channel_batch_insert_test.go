package model

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openChannelBatchTestDB(t *testing.T) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Channel{}, &Ability{}))
	DB = db
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
}

// D7：批量插入后调用方 slice 里的 Id 必须回填，否则创建渠道接口
// 返回的 ids 全是 0。旧实现用 lo.Chunk 复制元素，回填丢在副本里。
func TestBatchInsertChannelsFillsIDs(t *testing.T) {
	openChannelBatchTestDB(t)

	channels := []Channel{
		{Name: "batch-1", Type: 1, Key: "key-1", Models: "gpt-4", Group: "default", Status: common.ChannelStatusEnabled},
		{Name: "batch-2", Type: 1, Key: "key-2", Models: "gpt-4", Group: "default", Status: common.ChannelStatusEnabled},
		{Name: "batch-3", Type: 1, Key: "key-3", Models: "gpt-4", Group: "default", Status: common.ChannelStatusEnabled},
	}
	require.NoError(t, BatchInsertChannels(channels))
	for i, ch := range channels {
		assert.Greater(t, ch.Id, 0, "第 %d 个渠道 Id 应回填", i)
	}
	assert.NotEqual(t, channels[0].Id, channels[1].Id)
	assert.NotEqual(t, channels[1].Id, channels[2].Id)

	var count int64
	require.NoError(t, DB.Model(&Ability{}).Count(&count).Error)
	assert.Equal(t, int64(3), count, "每个渠道应建一条 ability")
}
