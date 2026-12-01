package model

import (
	"testing"
	"time"

	"github.com/55gY/new-api-lite/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openHardDeleteTestDB(t *testing.T) {
	t.Helper()
	common.UsingSQLite = true
	common.MemoryCacheEnabled = false
	common.RedisEnabled = false
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&User{}, &Token{}, &TwoFA{}, &TwoFABackupCode{}, &UserAccessToken{}))
	DB = db
	LOG_DB = db
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})
}

func TestHardDeleteUserByIdCleansAuthData(t *testing.T) {
	openHardDeleteTestDB(t)
	require.NoError(t, DB.Create(&User{Id: 1, Username: "alice", Role: common.RoleCommonUser, Status: common.UserStatusEnabled}).Error)
	require.NoError(t, DB.Create(&User{Id: 2, Username: "bob", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "bob-aff"}).Error)

	// 待删用户的全部认证数据。
	require.NoError(t, DB.Create(&Token{Key: "sk-alice", UserId: 1, Name: "alice-key"}).Error)
	require.NoError(t, DB.Create(&TwoFA{UserId: 1, Secret: "JBSWY3DPEHPK3PXP", IsEnabled: true}).Error)
	require.NoError(t, DB.Create(&TwoFABackupCode{UserId: 1, CodeHash: "hash1"}).Error)
	require.NoError(t, CreateUserAccessToken(1, &UserAccessToken{Name: "cli", TokenHash: AccessTokenFingerprint("nap_alice-secret"), ExpiresAt: common.GetTimestamp() + 3600}, 20))
	// 另一用户的数据应原样保留。
	require.NoError(t, DB.Create(&Token{Key: "sk-bob", UserId: 2, Name: "bob-key"}).Error)
	require.NoError(t, DB.Create(&TwoFA{UserId: 2, Secret: "JBSWY3DPEHPK3PXQ", IsEnabled: true}).Error)

	require.NoError(t, HardDeleteUserById(1))

	var count int64
	require.NoError(t, DB.Unscoped().Model(&User{}).Where("id = ?", 1).Count(&count).Error)
	require.Zero(t, count)
	for _, tc := range []struct {
		model any
		where string
		args  []any
	}{
		{&Token{}, "user_id = ?", []any{1}},
		{&TwoFA{}, "user_id = ?", []any{1}},
		{&TwoFABackupCode{}, "user_id = ?", []any{1}},
		{&UserAccessToken{}, "user_id = ?", []any{1}},
	} {
		require.NoError(t, DB.Unscoped().Model(tc.model).Where(tc.where, tc.args...).Count(&count).Error)
		require.Zero(t, count, "%T", tc.model)
	}
	// 另一用户不受影响。
	require.NoError(t, DB.Unscoped().Model(&Token{}).Where("user_id = ?", 2).Count(&count).Error)
	require.Equal(t, int64(1), count)
	require.NoError(t, DB.Unscoped().Model(&TwoFA{}).Where("user_id = ?", 2).Count(&count).Error)
	require.Equal(t, int64(1), count)

	// 删空用户应报错（id 为空）。
	require.Error(t, HardDeleteUserById(0))
}

func TestUserHardDeleteMethod(t *testing.T) {
	openHardDeleteTestDB(t)
	require.NoError(t, DB.Create(&User{Id: 1, Username: "alice", Role: common.RoleCommonUser, Status: common.UserStatusEnabled}).Error)
	require.NoError(t, DB.Create(&Token{Key: "sk-alice", UserId: 1, Name: "alice-key"}).Error)
	_ = time.Now()

	require.NoError(t, (&User{Id: 1}).HardDelete())
	var count int64
	require.NoError(t, DB.Unscoped().Model(&User{}).Where("id = ?", 1).Count(&count).Error)
	require.Zero(t, count)
	require.NoError(t, DB.Unscoped().Model(&Token{}).Where("user_id = ?", 1).Count(&count).Error)
	require.Zero(t, count)
}
