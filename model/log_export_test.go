package model

import (
	"context"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openLogExportTestDB(t *testing.T) {
	t.Helper()
	common.UsingSQLite = true
	common.MemoryCacheEnabled = false
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Log{}))
	DB = db
	LOG_DB = db
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})
}

func seedLogExportTestDB(t *testing.T) {
	t.Helper()
	logs := []*Log{
		{UserId: 1, Username: "alice", CreatedAt: 1000, Type: LogTypeUsage, ModelName: "gpt-4", TokenName: "tok-a", PromptTokens: 10, CompletionTokens: 5},
		{UserId: 1, Username: "alice", CreatedAt: 2000, Type: LogTypeUsage, ModelName: "gpt-4", TokenName: "tok-a", PromptTokens: 20, CompletionTokens: 5},
		{UserId: 2, Username: "bob", CreatedAt: 3000, Type: LogTypeError, ModelName: "claude", TokenName: "tok-b"},
		{UserId: 1, Username: "alice", CreatedAt: 4000, Type: LogTypeUsage, ModelName: "gemini", TokenName: "tok-a", PromptTokens: 1, CompletionTokens: 1},
	}
	for _, log := range logs {
		require.NoError(t, LOG_DB.Create(log).Error)
	}
}

func collectExportLogs(t *testing.T, filter LogExportFilter, all bool, userId int) []*Log {
	t.Helper()
	var got []*Log
	err := StreamExportLogs(context.Background(), filter, all, userId, func(log *Log) error {
		got = append(got, log)
		return nil
	})
	require.NoError(t, err)
	return got
}

func TestStreamExportLogs(t *testing.T) {
	openLogExportTestDB(t)
	seedLogExportTestDB(t)

	// 管理员导出全部：最新在前。
	got := collectExportLogs(t, LogExportFilter{}, true, 0)
	require.Len(t, got, 4)
	require.Equal(t, int64(4000), got[0].CreatedAt)
	require.Equal(t, int64(1000), got[3].CreatedAt)

	// 按类型过滤。
	got = collectExportLogs(t, LogExportFilter{Type: LogTypeError}, true, 0)
	require.Len(t, got, 1)
	require.Equal(t, "bob", got[0].Username)

	// 按模型名过滤。
	got = collectExportLogs(t, LogExportFilter{ModelName: "gpt-4"}, true, 0)
	require.Len(t, got, 2)

	// 按时间范围过滤。
	got = collectExportLogs(t, LogExportFilter{StartTimestamp: 2000, EndTimestamp: 3000}, true, 0)
	require.Len(t, got, 2)

	// 普通用户只能导出自己的日志，且看不到渠道名。
	got = collectExportLogs(t, LogExportFilter{}, false, 1)
	require.Len(t, got, 3)
	for _, log := range got {
		require.Equal(t, 1, log.UserId)
		require.Equal(t, "", log.ChannelName)
	}
	got = collectExportLogs(t, LogExportFilter{}, false, 2)
	require.Len(t, got, 1)
	require.Equal(t, "bob", got[0].Username)

	// 无匹配时返回空，不报错。
	got = collectExportLogs(t, LogExportFilter{ModelName: "不存在的模型"}, true, 0)
	require.Empty(t, got)
}
