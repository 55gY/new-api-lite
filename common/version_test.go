package common

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// D6：版本号来源优先级：ldflags 注入 > 嵌入的 VERSION 文件 > VCS 修订号。
func TestResolveVersion(t *testing.T) {
	prevVersion := Version
	prevEmbedded := embeddedVersionFileContent
	t.Cleanup(func() {
		Version = prevVersion
		embeddedVersionFileContent = prevEmbedded
	})

	// ldflags 注入的真实版本号优先。
	Version = "v0.0.32"
	SetEmbeddedVersion("v0.0.31")
	require.Equal(t, "v0.0.32", ResolveVersion())

	// 未注入时（默认 v0.0.0）用 VERSION 文件兜底。
	Version = "v0.0.0"
	SetEmbeddedVersion("v0.0.32")
	require.Equal(t, "v0.0.32", ResolveVersion())

	// VERSION 文件为空白时不采用，退回 VCS 修订号或 v0.0.0，绝不返回空串。
	SetEmbeddedVersion("  \n")
	got := ResolveVersion()
	require.NotEmpty(t, got)
	require.True(t, got == "v0.0.0" || len(got) > len("v0.0.0-dev-"), "unexpected fallback version %q", got)
}
