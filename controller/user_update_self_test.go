package controller

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	"github.com/55gY/new-api-lite/model"
	"gorm.io/gorm"
)

// UpdateSelf 侧栏保存回归测试：PUT /api/user/self 带 sidebar_modules 时，
// 后端必须把该值写进 users.setting（dto.UserSetting 的 JSON），保存后重读能读回。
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
		Group:       "default",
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

func TestUpdateSelfPersistsSidebarModules(t *testing.T) {
	db := setupUpdateSelfTestDB(t)
	seededSetting := dto.UserSetting{
		NotifyType:        "email",
		NotificationEmail: "a@b.c",
	}
	user := seedUpdateSelfUser(t, db, true, seededSetting)
	originalPasswordHash := user.Password

	sidebarJSON := `{"chat":{"enabled":false,"playground":true},"console":{"enabled":true}}`
	ctx, recorder := newAuthenticatedContext(t, "PUT", "/api/user/self", map[string]any{
		"sidebar_modules": sidebarJSON,
	}, user.Id)
	UpdateSelf(ctx)

	resp := decodeAPIResponse(t, recorder)
	if !resp.Success {
		t.Fatalf("sidebar-only UpdateSelf should succeed, got success=false message=%q", resp.Message)
	}

	reloaded := reloadUpdateSelfUser(t, user.Id)
	setting := reloaded.GetSetting()
	if setting.SidebarModules != sidebarJSON {
		t.Fatalf("sidebar_modules not persisted: got %q, want %q", setting.SidebarModules, sidebarJSON)
	}
	// 其余 Setting 字段原样保留
	if setting.NotifyType != "email" || setting.NotificationEmail != "a@b.c" {
		t.Fatalf("other setting fields changed: notify_type=%q email=%q", setting.NotifyType, setting.NotificationEmail)
	}
	// 密码路径不动：哈希原样
	if reloaded.Password != originalPasswordHash {
		t.Fatalf("password hash changed by sidebar-only request")
	}
}

func TestUpdateSelfWithoutSidebarModulesKeepsSetting(t *testing.T) {
	db := setupUpdateSelfTestDB(t)
	user := seedUpdateSelfUser(t, db, true, dto.UserSetting{
		NotifyType:     "email",
		SidebarModules: `{"chat":{"enabled":true}}`,
	})

	ctx, recorder := newAuthenticatedContext(t, "PUT", "/api/user/self", map[string]any{
		"display_name": "NewName",
	}, user.Id)
	UpdateSelf(ctx)

	resp := decodeAPIResponse(t, recorder)
	if !resp.Success {
		t.Fatalf("UpdateSelf without sidebar_modules should succeed, got success=false message=%q", resp.Message)
	}

	reloaded := reloadUpdateSelfUser(t, user.Id)
	if reloaded.DisplayName != "NewName" {
		t.Fatalf("display_name not updated: got %q", reloaded.DisplayName)
	}
	if reloaded.GetSetting().SidebarModules != `{"chat":{"enabled":true}}` {
		t.Fatalf("sidebar_modules changed by request without sidebar_modules: got %q", reloaded.GetSetting().SidebarModules)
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
