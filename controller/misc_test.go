package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGetStatusExposesCoreLiteContractFields(t *testing.T) {
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)

	GetStatus(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Success bool           `json:"success"`
		Data    map[string]any `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success)

	for _, key := range []string{
		"version",
		"system_name",
		"enable_data_export",
	} {
		require.Containsf(t, response.Data, key, "core Lite field %q must be public", key)
	}

	// 注册已随多用户收尾移除、残留设置已全清：以下字段不得再出现在公开状态里。
	for _, key := range []string{
		"register_enabled",
		"password_register_enabled",
		"email_verification",
		"password_login_enabled",
		"default_collapse_sidebar",
		"default_use_auto_group",
		"log_export_enabled",
		"HeaderNavModules",
		"user_agreement_enabled",
		"privacy_policy_enabled",
	} {
		require.NotContainsf(t, response.Data, key, "removed registration field %q must stay private", key)
	}
}
