package model

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// hookRecorder 记录 ConfigChangedHook 的调用，供埋点测试断言。
type hookRecorder struct {
	reasons []string
}

func (r *hookRecorder) hook(reason string) {
	r.reasons = append(r.reasons, reason)
}

func withHookRecorder(t *testing.T) *hookRecorder {
	t.Helper()
	recorder := &hookRecorder{}
	original := ConfigChangedHook
	ConfigChangedHook = recorder.hook
	t.Cleanup(func() { ConfigChangedHook = original })
	return recorder
}

func TestNotifyConfigChangedSkipsStateKeys(t *testing.T) {
	recorder := withHookRecorder(t)

	// 触发器内部记账 key 的写入不是用户改配置，不应再触发一轮备份。
	for _, key := range []string{
		GistBackupOptionLastSuccessAt,
		GistBackupOptionLastContentHash,
		GistBackupOptionLastStatus,
	} {
		notifyConfigChanged(key)
	}
	if len(recorder.reasons) != 0 {
		t.Fatalf("内部状态 key 触发了 %d 次备份，想要 0 次：%v", len(recorder.reasons), recorder.reasons)
	}

	// 普通配置 key 与启用开关的写入要触发。
	notifyConfigChanged("SystemName")
	notifyConfigChanged(GistBackupOptionEnabled)
	if len(recorder.reasons) != 2 {
		t.Fatalf("普通 key 触发了 %d 次，想要 2 次：%v", len(recorder.reasons), recorder.reasons)
	}
	if recorder.reasons[0] != "option:SystemName" {
		t.Fatalf("触发原因为 %q，想要 option:SystemName", recorder.reasons[0])
	}
}

func TestNotifyConfigChangedNilHookIsSafe(t *testing.T) {
	original := ConfigChangedHook
	ConfigChangedHook = nil
	t.Cleanup(func() { ConfigChangedHook = original })
	// hook 未注册时调用不得 panic。
	notifyConfigChanged("SystemName")
}

func TestUpdateOptionTriggersHook(t *testing.T) {
	recorder := withHookRecorder(t)
	withConfigBackupTestDatabase(t, func(db *gorm.DB) {
		setConfigBackupOptionMap(map[string]string{"SystemName": ""})
		require.NoError(t, UpdateOption("SystemName", "Hook Name"))
		require.NoError(t, UpdateOption(GistBackupOptionLastContentHash, "abc"))
	})
	if len(recorder.reasons) != 1 {
		t.Fatalf("UpdateOption 触发了 %d 次，想要 1 次（状态 key 不触发）：%v", len(recorder.reasons), recorder.reasons)
	}
	if recorder.reasons[0] != "option:SystemName" {
		t.Fatalf("触发原因为 %q，想要 option:SystemName", recorder.reasons[0])
	}
}

// 批量写入入口 UpdateOptionsBulk 已删除（仅测试引用），不存在等价批量
// 路径；hook 覆盖改走现存的 UpdateOption：逐 key 各触发一次。
func TestUpdateOptionTriggersHookPerKey(t *testing.T) {
	recorder := withHookRecorder(t)
	withConfigBackupTestDatabase(t, func(db *gorm.DB) {
		setConfigBackupOptionMap(map[string]string{"SystemName": "", "Footer": ""})
		require.NoError(t, UpdateOption("SystemName", "Bulk Name"))
		require.NoError(t, UpdateOption("Footer", "bulk footer"))
	})
	if len(recorder.reasons) != 2 {
		t.Fatalf("UpdateOption 触发了 %d 次，想要 2 次（每 key 一次）：%v", len(recorder.reasons), recorder.reasons)
	}
	if recorder.reasons[0] != "option:SystemName" || recorder.reasons[1] != "option:Footer" {
		t.Fatalf("触发原因为 %q，想要 [option:SystemName option:Footer]", recorder.reasons)
	}
}

func TestUpdateOptionStateKeysSkipHook(t *testing.T) {
	recorder := withHookRecorder(t)
	withConfigBackupTestDatabase(t, func(db *gorm.DB) {
		setConfigBackupOptionMap(map[string]string{})
		require.NoError(t, UpdateOption(GistBackupOptionLastSuccessAt, "2026-12-02T00:00:00Z"))
		require.NoError(t, UpdateOption(GistBackupOptionLastContentHash, "abc"))
	})
	if len(recorder.reasons) != 0 {
		t.Fatalf("状态 key 的写入触发了 %d 次，想要 0 次：%v", len(recorder.reasons), recorder.reasons)
	}
}
