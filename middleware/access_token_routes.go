package middleware

import (
	"net/http"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/i18n"
	"github.com/55gY/new-api-lite/model"
	"github.com/55gY/new-api-lite/service"

	"github.com/gin-gonic/gin"
)

type accessTokenRuleKind int

const (
	// accessTokenRuleScope requires the token to carry scope.
	accessTokenRuleScope accessTokenRuleKind = iota + 1
	// accessTokenRuleAny accepts every valid scoped token; the handler applies
	// its own checks.
	accessTokenRuleAny
	// accessTokenRuleSession rejects every access token, legacy ones included.
	accessTokenRuleSession
)

type accessTokenRouteRule struct {
	kind  accessTokenRuleKind
	scope string
}

var (
	accessTokenAnyRule     = accessTokenRouteRule{kind: accessTokenRuleAny}
	accessTokenSessionRule = accessTokenRouteRule{kind: accessTokenRuleSession}
)

func accessTokenScopeRule(scope string) accessTokenRouteRule {
	return accessTokenRouteRule{kind: accessTokenRuleScope, scope: scope}
}

// accessTokenRouteRules declares the token rule of every dashboard route,
// keyed by method and gin full path. lite 说明：只含本项目实际存在的路由；
// 计费/订阅/兑换码/部署/任务插件/预填组等已删子系统路由不在此列。
var accessTokenRouteRules = map[string]accessTokenRouteRule{
	// router/api-router.go: top level
	"GET /api/models":      accessTokenScopeRule("profile:read"),
	"GET /api/status/test": accessTokenScopeRule("log:read"),
	"POST /api/verify":     accessTokenAnyRule,

	// router/api-router.go: /api/user (self)
	"GET /api/user/self":                    accessTokenScopeRule("profile:read"),
	"GET /api/user/models":                  accessTokenScopeRule("profile:read"),
	"PUT /api/user/self":                    accessTokenScopeRule("profile:write"),
	"DELETE /api/user/self":                 accessTokenScopeRule("account_security:write"),
	"GET /api/user/token":                   accessTokenSessionRule,
	"GET /api/user/aff":                     accessTokenScopeRule("profile:read"),
	"PUT /api/user/setting":                 accessTokenScopeRule("profile:write"),
	"GET /api/user/access_tokens":           accessTokenSessionRule,
	"GET /api/user/access_tokens/catalog":   accessTokenSessionRule,
	"GET /api/user/access_tokens/scopes":    accessTokenSessionRule,
	"POST /api/user/access_tokens":          accessTokenSessionRule,
	"PATCH /api/user/access_tokens/:id":     accessTokenSessionRule,
	"DELETE /api/user/access_tokens/:id":    accessTokenSessionRule,
	"GET /api/user/access_tokens/legacy":    accessTokenSessionRule,
	"DELETE /api/user/access_tokens/legacy": accessTokenSessionRule,
	"GET /api/user/2fa/status":              accessTokenScopeRule("account_security:read"),
	"POST /api/user/2fa/setup":              accessTokenScopeRule("account_security:write"),
	"POST /api/user/2fa/enable":             accessTokenScopeRule("account_security:write"),
	"POST /api/user/2fa/disable":            accessTokenScopeRule("account_security:write"),
	"POST /api/user/2fa/backup_codes":       accessTokenScopeRule("account_security:write"),

	// router/api-router.go: /api/user (admin)
	"GET /api/user/":           accessTokenScopeRule("user:read"),
	"GET /api/user/search":     accessTokenScopeRule("user:read"),
	"GET /api/user/:id":        accessTokenScopeRule("user:read"),
	"POST /api/user/":          accessTokenScopeRule("user:write"),
	"POST /api/user/manage":    accessTokenScopeRule("user:write"),
	"PUT /api/user/":           accessTokenScopeRule("user:write"),
	"DELETE /api/user/:id":     accessTokenScopeRule("user:write"),
	"GET /api/user/2fa/stats":  accessTokenScopeRule("user:read"),
	"DELETE /api/user/:id/2fa": accessTokenScopeRule("user:write"),

	// router/api-router.go: /api/option
	"GET /api/option/":                          accessTokenScopeRule("option:read"),
	"PUT /api/option/":                          accessTokenScopeRule("option:write"),
	"GET /api/option/request_policy":            accessTokenScopeRule("option:read"),
	"PATCH /api/option/request_policy":          accessTokenScopeRule("option:write"),
	"GET /api/option/config_backup/categories":  accessTokenScopeRule("option:read"),
	"POST /api/option/config_backup/export":     accessTokenScopeRule("option:read"),
	"POST /api/option/config_backup/restore":    accessTokenScopeRule("option:write"),
	"GET /api/option/channel_affinity_cache":    accessTokenScopeRule("option:read"),
	"DELETE /api/option/channel_affinity_cache": accessTokenScopeRule("option:write"),
	"POST /api/option/migrate_console_setting":  accessTokenScopeRule("option:write"),

	// router/api-router.go: /api/performance
	"GET /api/performance/stats":         accessTokenScopeRule("ops:read"),
	"DELETE /api/performance/disk_cache": accessTokenScopeRule("ops:write"),
	"POST /api/performance/reset_stats":  accessTokenScopeRule("ops:write"),
	"POST /api/performance/gc":           accessTokenScopeRule("ops:write"),
	"GET /api/performance/logs":          accessTokenScopeRule("ops:read"),
	"DELETE /api/performance/logs":       accessTokenScopeRule("ops:write"),

	// router/api-router.go: /api/channel
	"GET /api/channel/":                             accessTokenScopeRule("channel:read"),
	"GET /api/channel/search":                       accessTokenScopeRule("channel:read"),
	"GET /api/channel/models":                       accessTokenScopeRule("channel:read"),
	"GET /api/channel/models_enabled":               accessTokenScopeRule("channel:read"),
	"GET /api/channel/models_enabled_details":       accessTokenScopeRule("channel:read"),
	"GET /api/channel/:id/abilities":                accessTokenScopeRule("channel:read"),
	"PUT /api/channel/:id/abilities":                accessTokenScopeRule("channel:write"),
	"DELETE /api/channel/:id/models":                accessTokenScopeRule("channel:write"),
	"GET /api/channel/:id":                          accessTokenScopeRule("channel:read"),
	"GET /api/channel/test":                         accessTokenScopeRule("channel:read"),
	"GET /api/channel/test/:id":                     accessTokenScopeRule("channel:read"),
	"POST /api/channel/":                            accessTokenScopeRule("channel:write"),
	"PUT /api/channel/":                             accessTokenScopeRule("channel:write"),
	"PUT /api/channel/:id/status":                   accessTokenScopeRule("channel:write"),
	"DELETE /api/channel/disabled":                  accessTokenScopeRule("channel:write"),
	"DELETE /api/channel/:id":                       accessTokenScopeRule("channel:write"),
	"POST /api/channel/batch":                       accessTokenScopeRule("channel:write"),
	"POST /api/channel/fix":                         accessTokenScopeRule("channel:write"),
	"GET /api/channel/fetch_models/:id":             accessTokenScopeRule("channel:read"),
	"POST /api/channel/fetch_models":                accessTokenScopeRule("channel:write"),
	"POST /api/channel/codex/oauth/start":           accessTokenScopeRule("channel:write"),
	"POST /api/channel/codex/oauth/complete":        accessTokenScopeRule("channel:write"),
	"POST /api/channel/:id/codex/oauth/start":       accessTokenScopeRule("channel:write"),
	"POST /api/channel/:id/codex/oauth/complete":    accessTokenScopeRule("channel:write"),
	"POST /api/channel/:id/codex/refresh":           accessTokenScopeRule("channel:write"),
	"GET /api/channel/:id/codex/usage":              accessTokenScopeRule("channel:read"),
	"POST /api/channel/ollama/pull":                 accessTokenScopeRule("channel:write"),
	"POST /api/channel/ollama/pull/stream":          accessTokenScopeRule("channel:write"),
	"DELETE /api/channel/ollama/delete":             accessTokenScopeRule("channel:write"),
	"GET /api/channel/ollama/version/:id":           accessTokenScopeRule("channel:read"),
	"POST /api/channel/copy/:id":                    accessTokenScopeRule("channel:write"),
	"POST /api/channel/multi_key/manage":            accessTokenScopeRule("channel:write"),
	"POST /api/channel/upstream_updates/apply":      accessTokenScopeRule("channel:write"),
	"POST /api/channel/upstream_updates/apply_all":  accessTokenScopeRule("channel:write"),
	"POST /api/channel/upstream_updates/detect":     accessTokenScopeRule("channel:read"),
	"POST /api/channel/upstream_updates/detect_all": accessTokenScopeRule("channel:read"),
	"POST /api/channel/model/batch-delete":          accessTokenScopeRule("channel:write"),
	"POST /api/channel/model-mapping/batch":         accessTokenScopeRule("channel:write"),

	// router/api-router.go: /api/token
	"GET /api/token/":            accessTokenScopeRule("api_key:read"),
	"GET /api/token/search":      accessTokenScopeRule("api_key:read"),
	"GET /api/token/:id":         accessTokenScopeRule("api_key:read"),
	"POST /api/token/:id/key":    accessTokenScopeRule("api_key:reveal"),
	"POST /api/token/":           accessTokenScopeRule("api_key:write"),
	"PUT /api/token/":            accessTokenScopeRule("api_key:write"),
	"DELETE /api/token/:id":      accessTokenScopeRule("api_key:write"),
	"POST /api/token/batch":      accessTokenScopeRule("api_key:write"),
	"POST /api/token/batch/keys": accessTokenScopeRule("api_key:reveal"),

	// router/api-router.go: /api/audit, /api/log, /api/data
	"GET /api/audit":                            accessTokenScopeRule("log:read"),
	"GET /api/audit/self":                       accessTokenScopeRule("usage:read"),
	"GET /api/log/":                             accessTokenScopeRule("log:read"),
	"DELETE /api/log/":                          accessTokenScopeRule("log:write"),
	"GET /api/log/stat":                         accessTokenScopeRule("log:read"),
	"GET /api/log/self/stat":                    accessTokenScopeRule("usage:read"),
	"GET /api/log/channel_affinity_usage_cache": accessTokenScopeRule("log:read"),
	"GET /api/log/search":                       accessTokenScopeRule("log:read"),
	"GET /api/log/self":                         accessTokenScopeRule("usage:read"),
	"GET /api/log/self/search":                  accessTokenScopeRule("usage:read"),
	"GET /api/data/":                            accessTokenScopeRule("log:read"),
	"GET /api/data/users":                       accessTokenScopeRule("log:read"),
	"GET /api/data/self":                        accessTokenScopeRule("usage:read"),

	// router/api-router.go: /api/vendors
	"GET /api/vendors/":       accessTokenScopeRule("model:read"),
	"GET /api/vendors/search": accessTokenScopeRule("model:read"),
	"GET /api/vendors/:id":    accessTokenScopeRule("model:read"),
	"POST /api/vendors/":      accessTokenScopeRule("model:write"),
	"PUT /api/vendors/":       accessTokenScopeRule("model:write"),
	"DELETE /api/vendors/:id": accessTokenScopeRule("model:write"),
}

// AccessTokenRouteRule returns the rule for "METHOD /full/path".
func AccessTokenRouteRule(key string) (accessTokenRouteRule, bool) {
	rule, ok := accessTokenRouteRules[key]
	return rule, ok
}

// enforceAccessTokenRoute applies the route's access token rule (fail closed:
// scoped tokens cannot call undeclared routes). With abort set it writes the
// 403 response. Legacy tokens always pass.
func enforceAccessTokenRoute(c *gin.Context, lookup *dashboardAccessTokenLookup, abort bool) bool {
	key := c.Request.Method + " " + c.FullPath()
	rule, declared := AccessTokenRouteRule(key)
	switch {
	case declared && rule.kind == accessTokenRuleSession:
		if abort {
			c.JSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": common.TranslateMessage(c, i18n.MsgAuthInsufficientPrivilege),
				"code":    "AUTH_SESSION_REQUIRED",
			})
			c.Abort()
		}
		return false
	case lookup.legacy:
		return true
	case !declared:
		common.SysLog("access token route is not declared: " + key)
		if abort {
			c.JSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": common.TranslateMessage(c, i18n.MsgAuthInsufficientPrivilege),
				"code":    "ACCESS_TOKEN_ROUTE_UNDECLARED",
			})
			c.Abort()
		}
		return false
	case rule.kind == accessTokenRuleAny, service.AccessTokenScopeGranted(lookup.token.GetScopes(), rule.scope):
		return true
	default:
		if abort {
			c.JSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": "The access token lacks the required permission: " + rule.scope,
				"code":    "ACCESS_TOKEN_SCOPE_DENIED",
			})
			c.Abort()
		}
		return false
	}
}

// setAccessTokenContext exposes the token grant to handlers.
func setAccessTokenContext(c *gin.Context, lookup *dashboardAccessTokenLookup) {
	c.Set("access_token_legacy", lookup.legacy)
	c.Set("access_token_ref", lookup.ref)
	if lookup.legacy {
		c.Set("access_token_id", 0)
		c.Set("access_token_scopes", []string{})
		return
	}
	c.Set("access_token_id", lookup.token.Id)
	c.Set("access_token_scopes", lookup.token.GetScopes())
	c.Set("session_id", model.AccessTokenSessionID(lookup.token.Id))
}
