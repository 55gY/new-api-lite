package model

import (
	"testing"
	"time"

	"github.com/55gY/new-api-lite/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 未调 InitRedisClient 的进程里 RedisEnabled=true 但 RDB=nil；
// 缓存读写应回落数据库，不得 panic。defer 里异步写缓存的 gopool
// 任务同样不得 panic，测试末尾留出时间让它跑完再断言。
func openRedisNilTestDB(t *testing.T) {
	t.Helper()
	common.UsingSQLite = true
	common.MemoryCacheEnabled = false
	prevEnabled := common.RedisEnabled
	prevRDB := common.RDB
	common.RDB = nil
	common.RedisEnabled = true
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&User{}, &Token{}, &TwoFA{}, &TwoFABackupCode{}, &UserAccessToken{}))
	// 自建测试 DB 不走 InitDB，须手动初始化列名变量，否则 commonKeyCol 为空。
	initCol()
	DB = db
	LOG_DB = db
	t.Cleanup(func() {
		common.RedisEnabled = prevEnabled
		common.RDB = prevRDB
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
}

func TestGetTokenByKeyNilRedisFallsBackToDB(t *testing.T) {
	openRedisNilTestDB(t)
	require.NoError(t, DB.Create(&Token{Key: "sk-nil-redis", UserId: 1, Name: "k", Status: common.TokenStatusEnabled, ExpiredTime: -1}).Error)

	token, err := GetTokenByKey("sk-nil-redis", false)
	require.NoError(t, err)
	require.NotNil(t, token)
	require.Equal(t, "sk-nil-redis", token.Key)
	// 等待 defer 触发的异步写缓存任务跑完：RDB=nil 时它应直接跳过而非 panic。
	time.Sleep(200 * time.Millisecond)
}

func TestGetUserCacheNilRedisFallsBackToDB(t *testing.T) {
	openRedisNilTestDB(t)
	require.NoError(t, DB.Create(&User{Id: 1, Username: "alice", Group: "default", Status: common.UserStatusEnabled, Email: "alice@example.com"}).Error)

	cache, err := GetUserCache(1)
	require.NoError(t, err)
	require.NotNil(t, cache)
	require.Equal(t, "alice", cache.Username)
	require.Equal(t, "default", cache.Group)
	time.Sleep(200 * time.Millisecond)
}

func TestGetUserCacheNilRedisDeletedUserStillRecordNotFound(t *testing.T) {
	openRedisNilTestDB(t)
	require.NoError(t, DB.Create(&User{Id: 1, Username: "ghost", Status: common.UserStatusEnabled}).Error)
	require.NoError(t, DB.Unscoped().Delete(&User{}, 1).Error)

	_, err := GetUserCache(1)
	require.Error(t, err)
	// 401 语义：已删用户必须继续返回 ErrRecordNotFound（中间件据此回 401，
	// 而非把缓存未命中误当成 500 或返回空用户放行）。
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestGetUserGroupAndUsernameNilRedisFallsBackToDB(t *testing.T) {
	openRedisNilTestDB(t)
	require.NoError(t, DB.Create(&User{Id: 1, Username: "alice", Group: "vip", Status: common.UserStatusEnabled}).Error)

	group, err := GetUserGroup(1, false)
	require.NoError(t, err)
	require.Equal(t, "vip", group)
	username, err := GetUsernameById(1, false)
	require.NoError(t, err)
	require.Equal(t, "alice", username)
	time.Sleep(200 * time.Millisecond)
}

func TestValidateUserTokenExpiredNilRedisPersistsStatus(t *testing.T) {
	openRedisNilTestDB(t)
	require.NoError(t, DB.Create(&Token{Key: "sk-expired", UserId: 1, Name: "k", Status: common.TokenStatusEnabled, ExpiredTime: common.GetTimestamp() - 10}).Error)

	_, err := ValidateUserToken("sk-expired")
	require.ErrorIs(t, err, ErrTokenInvalid)
	// Redis 不可用时过期状态应写回数据库（与 RedisEnabled=false 时一致）。
	var token Token
	require.NoError(t, DB.Where(commonKeyCol+" = ?", "sk-expired").First(&token).Error)
	require.Equal(t, common.TokenStatusExpired, token.Status)
	time.Sleep(200 * time.Millisecond)
}

func TestInvalidateUserTokensCacheNilRedis(t *testing.T) {
	openRedisNilTestDB(t)
	require.NoError(t, DB.Create(&Token{Key: "sk-a", UserId: 1, Name: "a", Status: common.TokenStatusEnabled}).Error)
	require.NoError(t, DB.Create(&Token{Key: "sk-b", UserId: 1, Name: "b", Status: common.TokenStatusEnabled}).Error)

	require.NoError(t, InvalidateUserTokensCache(1))
	require.NoError(t, InvalidateUserCache(1))
}

func TestBatchDeleteTokensNilRedis(t *testing.T) {
	openRedisNilTestDB(t)
	require.NoError(t, DB.Create(&Token{Key: "sk-a", UserId: 1, Name: "a", Status: common.TokenStatusEnabled}).Error)
	require.NoError(t, DB.Create(&Token{Key: "sk-b", UserId: 1, Name: "b", Status: common.TokenStatusEnabled}).Error)

	n, err := BatchDeleteTokens([]int{1, 2}, 1)
	require.NoError(t, err)
	require.Equal(t, 2, n)
	// 删后异步清缓存的 gopool 任务同样不得 panic。
	time.Sleep(200 * time.Millisecond)
}

func TestHardDeleteUserByIdNilRedis(t *testing.T) {
	openRedisNilTestDB(t)
	require.NoError(t, DB.Create(&User{Id: 1, Username: "alice", Role: common.RoleCommonUser, Status: common.UserStatusEnabled}).Error)
	require.NoError(t, DB.Create(&Token{Key: "sk-alice", UserId: 1, Name: "alice-key"}).Error)
	require.NoError(t, DB.Create(&TwoFA{UserId: 1, Secret: "JBSWY3DPEHPK3PXP", IsEnabled: true}).Error)
	require.NoError(t, DB.Create(&TwoFABackupCode{UserId: 1, CodeHash: "hash1"}).Error)
	require.NoError(t, DB.Create(&UserAccessToken{UserId: 1, Name: "cli", TokenHash: "hash-alice", ExpiresAt: common.GetTimestamp() + 3600}).Error)

	require.NoError(t, HardDeleteUserById(1))

	var count int64
	require.NoError(t, DB.Unscoped().Model(&User{}).Where("id = ?", 1).Count(&count).Error)
	require.Zero(t, count)
}
