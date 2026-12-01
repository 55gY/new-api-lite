package service

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/stretchr/testify/require"
)

func TestAccessTokenCatalogByRole(t *testing.T) {
	commonGroups := AccessTokenCatalog(common.RoleCommonUser)
	require.Len(t, commonGroups, 1)
	require.Equal(t, AccessTokenGroupPersonal, commonGroups[0].Group)
	require.Len(t, commonGroups[0].Resources, 4)

	adminGroups := AccessTokenCatalog(common.RoleAdminUser)
	require.Len(t, adminGroups, 2)
	var adminResources int
	for _, g := range adminGroups {
		adminResources += len(g.Resources)
	}
	require.Equal(t, 8, adminResources) // personal 4 + admin 4（含 channel）

	rootGroups := AccessTokenCatalog(common.RoleRootUser)
	require.Len(t, rootGroups, 3)
}

func TestNormalizeAccessTokenScopes(t *testing.T) {
	scopes, err := NormalizeAccessTokenScopes(common.RoleCommonUser, []string{"profile:read", "api_key:reveal"})
	require.NoError(t, err)
	require.Equal(t, []string{"api_key:reveal", "profile:read"}, scopes)

	// 去重 + 排序。
	scopes, err = NormalizeAccessTokenScopes(common.RoleCommonUser, []string{"profile:read", "profile:read"})
	require.NoError(t, err)
	require.Equal(t, []string{"profile:read"}, scopes)

	// 未知 scope。
	_, err = NormalizeAccessTokenScopes(common.RoleCommonUser, []string{"wallet:read"})
	require.ErrorIs(t, err, ErrAccessTokenScopeInvalid)

	// 已知但无权授予（普通用户要 admin 的 user:read）。
	_, err = NormalizeAccessTokenScopes(common.RoleCommonUser, []string{"user:read"})
	require.ErrorIs(t, err, ErrAccessTokenScopeForbidden)

	// 管理员可授予 user:read。
	_, err = NormalizeAccessTokenScopes(common.RoleAdminUser, []string{"user:read"})
	require.NoError(t, err)

	// 空列表无效。
	_, err = NormalizeAccessTokenScopes(common.RoleCommonUser, nil)
	require.ErrorIs(t, err, ErrAccessTokenScopeInvalid)
}

func TestAccessTokenScopeGranted(t *testing.T) {
	require.True(t, AccessTokenScopeGranted([]string{"profile:read"}, "profile:read"))
	require.False(t, AccessTokenScopeGranted([]string{"profile:read"}, "profile:write"))
	require.False(t, AccessTokenScopeGranted(nil, "profile:read"))
	require.False(t, AccessTokenScopeGranted([]string{"profile:read"}, ""))
}
