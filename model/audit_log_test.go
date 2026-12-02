package model

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openAuditLogTestDB(t *testing.T) {
	t.Helper()
	common.UsingSQLite = true
	common.MemoryCacheEnabled = false
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&AuditLog{}))
	DB = db
	LOG_DB = db
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})
}

func TestRecordAuditLogAndGetAuditLogs(t *testing.T) {
	openAuditLogTestDB(t)
	RecordAuditLog(nil, AuditLog{
		UserId: 7, Username: "alice", ActorRole: common.RoleAdminUser,
		Category: AuditCategoryOperation, Action: "channel.create",
		Content: "Created channel demo (type 1, count 1)",
		Other: AuditOther{
			Op:        &AuditOperation{Action: "channel.create", Params: AuditFields{"name": "demo"}},
			AdminInfo: &AuditAdminInfo{AdminID: 7, AdminUsername: "alice", AdminRole: common.RoleAdminUser},
		},
		Success: true,
	})
	RecordLoginLog(7, common.RoleAdminUser, "alice", "Logged in successfully via password", "127.0.0.1", "login", map[string]any{"method": "password"}, AuditOther{LoginMethod: "password"})

	logs, total, err := GetAuditLogs(AuditLogFilter{}, 0, 10, common.RoleRootUser)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, logs, 2)
	// Root 看到全部字段：找到带 AdminInfo 的那条。
	var channelLog *AuditLog
	for _, entry := range logs {
		if entry.Action == "channel.create" {
			channelLog = entry
		}
	}
	require.NotNil(t, channelLog)
	require.NotNil(t, channelLog.Other.AdminInfo)

	// 按分类过滤。
	logs, total, err = GetAuditLogs(AuditLogFilter{Category: AuditCategoryLogin}, 0, 10, common.RoleRootUser)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, "login", logs[0].Action)

	// 普通用户视角：admin_info 被剥离。
	logs, _, err = GetAuditLogs(AuditLogFilter{}, 0, 10, common.RoleCommonUser)
	require.NoError(t, err)
	for _, entry := range logs {
		require.Nil(t, entry.Other.AdminInfo)
	}
	require.NotNil(t, logs[0].Other.Op)

	// 管理员视角：保留 admin_info，剥离 root_info。
	logs, _, err = GetAuditLogs(AuditLogFilter{}, 0, 10, common.RoleAdminUser)
	require.NoError(t, err)
	channelLog = nil
	for _, entry := range logs {
		if entry.Action == "channel.create" {
			channelLog = entry
		}
	}
	require.NotNil(t, channelLog)
	require.NotNil(t, channelLog.Other.AdminInfo)
	require.Nil(t, channelLog.Other.RootInfo)
}

func TestAccessTokenFingerprint(t *testing.T) {
	require.Equal(t, "", AccessTokenFingerprint(""))
	require.Equal(t, "", AccessTokenFingerprint("   "))
	require.Len(t, AccessTokenFingerprint("legacy_test-token"), 64)
	require.Equal(t, AccessTokenFingerprint("legacy_test-token"), AccessTokenFingerprint("legacy_test-token"))
	require.True(t, ValidTokenFingerprint(AccessTokenFingerprint("legacy_test-token")))
	require.False(t, ValidTokenFingerprint("xyz"))
	require.True(t, ValidTokenFingerprint(""))
}

func TestValidAuditCategory(t *testing.T) {
	require.True(t, ValidAuditCategory(""))
	require.True(t, ValidAuditCategory(AuditCategoryLogin))
	require.True(t, ValidAuditCategory(AuditCategoryAccessToken))
	require.False(t, ValidAuditCategory("billing"))
}
