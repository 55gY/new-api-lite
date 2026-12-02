package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// TestGistBackupRoutesRequireRootAuth：Gist 备份接口挂在 option 组下，
// 与现有配置备份接口同级鉴权 RootAuth；未登录时一律 401，
// 绝不能绕过鉴权摸到 handler。
func TestGistBackupRoutesRequireRootAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	store := cookie.NewStore([]byte("test-session-secret-for-router-test"))
	engine.Use(sessions.Sessions("session", store))
	SetApiRouter(engine)

	routes := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/option/config_backup/gist/status"},
		{http.MethodPost, "/api/option/config_backup/gist/key/generate"},
		{http.MethodGet, "/api/option/config_backup/gist/key/download"},
		{http.MethodPost, "/api/option/config_backup/gist/key/upload"},
		{http.MethodPost, "/api/option/config_backup/gist/pat"},
		{http.MethodPost, "/api/option/config_backup/gist/backup"},
		{http.MethodPost, "/api/option/config_backup/gist/restore"},
	}
	for _, route := range routes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			req := httptest.NewRequest(route.method, route.path, nil)
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, req)
			require.Equal(t, http.StatusUnauthorized, recorder.Code,
				"%s %s 未登录时应返回 401", route.method, route.path)
			require.Contains(t, recorder.Body.String(), `"success":false`)
		})
	}
}
