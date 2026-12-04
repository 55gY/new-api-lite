package controller

import (
	"testing"

	"github.com/55gY/new-api-lite/dto"
)

// UpdateUserSetting 侧栏/语言保留回归测试：PUT /api/user/setting 只管通知
// 设置，保存后此前存好的 SidebarModules 与 Language 必须原样保留；
// 切走的通知渠道专属字段则按原语义清空。
func TestUpdateUserSettingKeepsSidebarModulesAndLanguage(t *testing.T) {
	db := setupUpdateSelfTestDB(t)
	sidebarJSON := `{"chat":{"enabled":false},"console":{"enabled":true}}`
	seededSetting := dto.UserSetting{
		NotifyType:     "webhook",
		WebhookUrl:     "https://example.com/hook",
		SidebarModules: sidebarJSON,
		Language:       "en",
	}
	user := seedUpdateSelfUser(t, db, false, seededSetting)

	ctx, recorder := newAuthenticatedContext(t, "PUT", "/api/user/setting", map[string]any{
		"notify_type":        "email",
		"notification_email": "new@b.c",
	}, user.Id)
	UpdateUserSetting(ctx)

	resp := decodeAPIResponse(t, recorder)
	if !resp.Success {
		t.Fatalf("UpdateUserSetting should succeed, got success=false message=%q", resp.Message)
	}

	setting := reloadUpdateSelfUser(t, user.Id).GetSetting()
	if setting.SidebarModules != sidebarJSON {
		t.Fatalf("SidebarModules should be kept, got %q", setting.SidebarModules)
	}
	if setting.Language != "en" {
		t.Fatalf("Language should be kept, got %q", setting.Language)
	}
	if setting.NotifyType != "email" || setting.NotificationEmail != "new@b.c" {
		t.Fatalf("notification fields should be updated, got type=%q email=%q", setting.NotifyType, setting.NotificationEmail)
	}
	if setting.WebhookUrl != "" {
		t.Fatalf("WebhookUrl should be cleared after switching away from webhook, got %q", setting.WebhookUrl)
	}
}
