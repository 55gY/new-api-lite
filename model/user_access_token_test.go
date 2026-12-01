package model

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openUserAccessTokenTestDB(t *testing.T) {
	t.Helper()
	common.UsingSQLite = true
	common.MemoryCacheEnabled = false
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&User{}, &UserAccessToken{}, &AuditLog{}))
	DB = db
	LOG_DB = db
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})
}

func TestUserAccessTokenCRUDAndLimit(t *testing.T) {
	openUserAccessTokenTestDB(t)
	require.NoError(t, DB.Create(&User{Id: 1, Username: "alice", Role: common.RoleCommonUser, Status: common.UserStatusEnabled}).Error)

	mk := func(name string) *UserAccessToken {
		token := &UserAccessToken{Name: name, TokenHash: AccessTokenFingerprint("nap_" + name + "-secret"), TokenHint: "cret", ExpiresAt: common.GetTimestamp() + 30*24*60*60}
		require.NoError(t, token.SetScopes([]string{"profile:read"}))
		return token
	}
	first := mk("first")
	require.NoError(t, CreateUserAccessToken(1, first, 2))
	require.NotZero(t, first.Id)
	require.False(t, first.Expired(common.GetTimestamp()))

	second := mk("second")
	require.NoError(t, CreateUserAccessToken(1, second, 2))
	// 上限 2，第 3 个应被拒绝。
	require.ErrorIs(t, CreateUserAccessToken(1, mk("third"), 2), ErrAccessTokenLimit)

	found, err := FindUserAccessTokenByHash(first.TokenHash)
	require.NoError(t, err)
	require.NotNil(t, found)
	require.Equal(t, "first", found.Name)
	require.Equal(t, []string{"profile:read"}, found.GetScopes())

	tokens, err := ListUserAccessTokens(1)
	require.NoError(t, err)
	require.Len(t, tokens, 2)

	updated, err := UpdateUserAccessToken(1, first.Id, "renamed", []string{"profile:read", "api_key:read"})
	require.NoError(t, err)
	require.Equal(t, "renamed", updated.Name)
	require.Equal(t, []string{"profile:read", "api_key:read"}, updated.GetScopes())

	deleted, err := DeleteUserAccessToken(1, first.Id)
	require.NoError(t, err)
	require.Equal(t, "renamed", deleted.Name)
	_, err = GetUserAccessToken(1, first.Id)
	require.ErrorIs(t, err, ErrAccessTokenNotFound)
}

func TestUserAccessTokenExpiryAndTouch(t *testing.T) {
	openUserAccessTokenTestDB(t)
	require.NoError(t, DB.Create(&User{Id: 1, Username: "alice", Role: common.RoleCommonUser, Status: common.UserStatusEnabled}).Error)
	now := common.GetTimestamp()

	expired := &UserAccessToken{Name: "old", TokenHash: AccessTokenFingerprint("nap_old-secret"), ExpiresAt: now - 10}
	require.NoError(t, CreateUserAccessToken(1, expired, 20))
	require.True(t, expired.Expired(now))

	live := &UserAccessToken{Name: "live", TokenHash: AccessTokenFingerprint("nap_live-secret"), ExpiresAt: now + 3600}
	require.NoError(t, CreateUserAccessToken(1, live, 20))
	require.NoError(t, TouchUserAccessToken(live.Id, "1.2.3.4", now))
	got, err := GetUserAccessToken(1, live.Id)
	require.NoError(t, err)
	require.Equal(t, now, got.LastUsedAt)
	require.Equal(t, "1.2.3.4", got.LastUsedIp)
	// 60 秒节流窗内再次 Touch 不更新。
	require.NoError(t, TouchUserAccessToken(live.Id, "5.6.7.8", now+30))
	got, err = GetUserAccessToken(1, live.Id)
	require.NoError(t, err)
	require.Equal(t, "1.2.3.4", got.LastUsedIp)

	// 清理过期令牌：只删 expired 的。
	require.NoError(t, DeleteExpiredUserAccessTokens(now))
	_, err = GetUserAccessToken(1, expired.Id)
	require.ErrorIs(t, err, ErrAccessTokenNotFound)
	_, err = GetUserAccessToken(1, live.Id)
	require.NoError(t, err)
}

func TestLegacyAccessTokenStatusAndRevoke(t *testing.T) {
	openUserAccessTokenTestDB(t)
	createdAt := common.GetTimestamp() - 100
	user := &User{Id: 1, Username: "alice", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AccessTokenCreatedAt: &createdAt}
	user.SetAccessToken("legacy-token-1234567890abcdef")
	require.NoError(t, DB.Create(user).Error)

	status, err := GetUserAccessTokenStatus(1)
	require.NoError(t, err)
	require.True(t, status.Exists)
	require.Equal(t, "cdef", status.TokenHint)
	require.Len(t, status.TokenRef, 64)
	require.NotNil(t, status.CreatedAt)
	require.Equal(t, createdAt, *status.CreatedAt)
	require.Nil(t, status.LastUsedAt) // 审计表为空，无最后使用记录。

	ref, err := RevokeUserAccessToken(1)
	require.NoError(t, err)
	require.Equal(t, status.TokenRef, ref)
	status, err = GetUserAccessTokenStatus(1)
	require.NoError(t, err)
	require.False(t, status.Exists)
	// 再次撤销为空操作，返回空指纹。
	ref, err = RevokeUserAccessToken(1)
	require.NoError(t, err)
	require.Equal(t, "", ref)
}
