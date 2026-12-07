package controller

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	"github.com/55gY/new-api-lite/model"
	"gorm.io/gorm"
)

// UpdateSelf 回归测试：不改密码的请求不得动 Setting，改密码必须校验原密码。
func setupUpdateSelfTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db := openTokenControllerTestDB(t)
	if err := db.AutoMigrate(&model.User{}, &model.AuditLog{}); err != nil {
		t.Fatalf("failed to migrate user/audit tables: %v", err)
	}
	return db
}

func seedUpdateSelfUser(t *testing.T, db *gorm.DB, withPassword bool, setting dto.UserSetting) *model.User {
	t.Helper()

	user := &model.User{
		Username:    "testuser",
		DisplayName: "Test",
		Role:        1,
		Status:      1,
	}
	if withPassword {
		hash, err := common.HashAccountPassword("oldpassword123")
		if err != nil {
			t.Fatalf("failed to hash password: %v", err)
		}
		user.Password = hash
	}
	user.SetSetting(setting)
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("failed to create user: %v", err)
	}
	return user
}

func reloadUpdateSelfUser(t *testing.T, id int) *model.User {
	t.Helper()

	user, err := model.GetUserById(id, true)
	if err != nil {
		t.Fatalf("failed to reload user: %v", err)
	}
	return user
}

func TestUpdateSelfKeepsSetting(t *testing.T) {
	db := setupUpdateSelfTestDB(t)
	user := seedUpdateSelfUser(t, db, true, dto.UserSetting{
		NotifyType:        "email",
		NotificationEmail: "a@b.c",
	})

	ctx, recorder := newAuthenticatedContext(t, "PUT", "/api/user/self", map[string]any{
		"display_name": "NewName",
	}, user.Id)
	UpdateSelf(ctx)

	resp := decodeAPIResponse(t, recorder)
	if !resp.Success {
		t.Fatalf("UpdateSelf should succeed, got success=false message=%q", resp.Message)
	}

	reloaded := reloadUpdateSelfUser(t, user.Id)
	if reloaded.DisplayName != "NewName" {
		t.Fatalf("display_name not updated: got %q", reloaded.DisplayName)
	}
	if setting := reloaded.GetSetting(); setting.NotifyType != "email" || setting.NotificationEmail != "a@b.c" {
		t.Fatalf("setting changed by UpdateSelf: got %+v", setting)
	}
}

func TestUpdateSelfPasswordChangeStillRequiresOriginalPassword(t *testing.T) {
	db := setupUpdateSelfTestDB(t)
	user := seedUpdateSelfUser(t, db, true, dto.UserSetting{})

	// 带正确原密码：改密码成功
	ctx, recorder := newAuthenticatedContext(t, "PUT", "/api/user/self", map[string]any{
		"original_password": "oldpassword123",
		"password":          "newpassword456",
	}, user.Id)
	UpdateSelf(ctx)
	if resp := decodeAPIResponse(t, recorder); !resp.Success {
		t.Fatalf("password change with correct original password should succeed, got message=%q", resp.Message)
	}
	reloaded := reloadUpdateSelfUser(t, user.Id)
	if !common.ValidatePasswordAndHash("newpassword456", reloaded.Password) {
		t.Fatalf("password was not changed to the new password")
	}

	// 不带原密码就改密码：必须报错，且密码保持上一次的值
	ctx, recorder = newAuthenticatedContext(t, "PUT", "/api/user/self", map[string]any{
		"password": "anotherpassword1",
	}, user.Id)
	UpdateSelf(ctx)
	if resp := decodeAPIResponse(t, recorder); resp.Success {
		t.Fatalf("password change without original password should fail")
	}
	reloaded = reloadUpdateSelfUser(t, user.Id)
	if !common.ValidatePasswordAndHash("newpassword456", reloaded.Password) {
		t.Fatalf("password changed despite failed password-change request")
	}
}
