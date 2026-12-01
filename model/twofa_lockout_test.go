package model

import (
	"testing"
	"time"

	"github.com/55gY/new-api-lite/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openTwoFATestDB(t *testing.T) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&TwoFA{}))
	DB = db
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
}

func createTwoFA(t *testing.T, userID, failedAttempts int, lockedUntil *time.Time) *TwoFA {
	t.Helper()
	twoFA := &TwoFA{
		UserId:         userID,
		Secret:         "JBSWY3DPEHPK3PXP",
		IsEnabled:      true,
		FailedAttempts: failedAttempts,
		LockedUntil:    lockedUntil,
	}
	require.NoError(t, DB.Create(twoFA).Error)
	return twoFA
}

// 锁定期满后失败计数应重启：旧计数已满（5 次）且锁定已过期，
// 下一次失败从 1 开始，而不是立即重新锁定。
func TestIncrementFailedAttemptsResetsAfterLockoutExpires(t *testing.T) {
	openTwoFATestDB(t)
	expired := time.Now().Add(-time.Minute)
	twoFA := createTwoFA(t, 1, common.MaxFailAttempts, &expired)

	require.NoError(t, twoFA.IncrementFailedAttempts())
	assert.Equal(t, 1, twoFA.FailedAttempts)
	assert.Nil(t, twoFA.LockedUntil)
	assert.False(t, twoFA.IsLocked())

	// 新窗口内继续失败，到达阈值时应再次锁定。
	for i := 2; i < common.MaxFailAttempts; i++ {
		require.NoError(t, twoFA.IncrementFailedAttempts())
		assert.Equal(t, i, twoFA.FailedAttempts)
		assert.Nil(t, twoFA.LockedUntil)
	}
	require.NoError(t, twoFA.IncrementFailedAttempts())
	assert.Equal(t, common.MaxFailAttempts, twoFA.FailedAttempts)
	require.NotNil(t, twoFA.LockedUntil)
	assert.True(t, twoFA.IsLocked())
}

func TestIncrementFailedAttemptsNormalAndStillLocked(t *testing.T) {
	openTwoFATestDB(t)

	// 未锁定：正常累计。
	twoFA := createTwoFA(t, 1, 2, nil)
	require.NoError(t, twoFA.IncrementFailedAttempts())
	assert.Equal(t, 3, twoFA.FailedAttempts)
	assert.Nil(t, twoFA.LockedUntil)

	// 仍在锁定期内：不增加计数、不延长锁定。
	future := time.Now().Add(time.Minute)
	locked := createTwoFA(t, 2, common.MaxFailAttempts, &future)
	require.NoError(t, locked.IncrementFailedAttempts())
	assert.Equal(t, common.MaxFailAttempts, locked.FailedAttempts)
	require.NotNil(t, locked.LockedUntil)
	assert.Equal(t, future.Unix(), locked.LockedUntil.Unix())
}

// 端到端：锁定期满后输错一次验证码，只记 1 次失败，不重新锁定。
func TestValidateTOTPAndUpdateUsageAfterLockoutExpires(t *testing.T) {
	openTwoFATestDB(t)
	expired := time.Now().Add(-time.Minute)
	twoFA := createTwoFA(t, 1, common.MaxFailAttempts, &expired)

	valid, err := twoFA.ValidateTOTPAndUpdateUsage("000000")
	require.NoError(t, err)
	assert.False(t, valid)
	assert.Equal(t, 1, twoFA.FailedAttempts)
	assert.Nil(t, twoFA.LockedUntil)
	assert.False(t, twoFA.IsLocked())
}
