package gistbackup_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/55gY/new-api-lite/service/gistbackup"
)

// TestSchedulerRunNowBacksUpWhenDisabled：手动备份跳过启用开关检查，
// 自动备份关着也能由用户在设置页点一次立即备份（恢复前先手动备份就靠它）。
func TestSchedulerRunNowBacksUpWhenDisabled(t *testing.T) {
	withTestKeyFile(t)
	api := &fakeGistAPI{}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: false}}
	logger := &fakeLogger{}
	s := newTestScheduler(t, api, store, logger, fixedBuilder(`{"format":"new-api-lite.config-backup","version":1,"options":{"SystemName":"x"}}`))

	if err := s.RunNow(context.Background()); err != nil {
		t.Fatalf("手动备份失败：%v", err)
	}
	if got := api.calls(); got != 1 {
		t.Fatalf("手动备份上传了 %d 次，想要 1 次", got)
	}
	if store.saves != 1 {
		t.Fatalf("手动备份后保存状态 %d 次，想要 1 次", store.saves)
	}
}

// TestSchedulerRunNowDedupesUnchangedContent：内容无变化时第二次手动备份不上传。
func TestSchedulerRunNowDedupesUnchangedContent(t *testing.T) {
	withTestKeyFile(t)
	api := &fakeGistAPI{}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: false}}
	logger := &fakeLogger{}
	s := newTestScheduler(t, api, store, logger, fixedBuilder(`{"format":"new-api-lite.config-backup","version":1,"options":{"SystemName":"x"}}`))

	if err := s.RunNow(context.Background()); err != nil {
		t.Fatalf("第一次手动备份失败：%v", err)
	}
	if err := s.RunNow(context.Background()); err != nil {
		t.Fatalf("第二次手动备份失败：%v", err)
	}
	if got := api.calls(); got != 1 {
		t.Fatalf("内容无变化时上传了 %d 次，想要 1 次", got)
	}
}

// TestSchedulerRunNowFailsWithoutKey：无密钥文件时手动备份报错且不上传。
func TestSchedulerRunNowFailsWithoutKey(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))
	api := &fakeGistAPI{}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: true}}
	logger := &fakeLogger{}
	s := newTestScheduler(t, api, store, logger, fixedBuilder(`{"format":"x","version":1}`))

	err := s.RunNow(context.Background())
	if err == nil {
		t.Fatal("无密钥文件时手动备份应报错")
	}
	if !strings.Contains(err.Error(), "密钥") {
		t.Fatalf("无密钥文件时报错没提密钥：%v", err)
	}
	if got := api.calls(); got != 0 {
		t.Fatalf("无密钥文件时上传了 %d 次，想要 0 次", got)
	}
}

// TestBackupNowFailsFastWithoutKey：包级入口无密钥时直接报错，不碰网络、不碰数据库。
func TestBackupNowFailsFastWithoutKey(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))

	err := gistbackup.BackupNow(context.Background())
	if err == nil {
		t.Fatal("无密钥文件时 BackupNow 应报错")
	}
	if !strings.Contains(err.Error(), "密钥") {
		t.Fatalf("无密钥文件时 BackupNow 报错没提密钥：%v", err)
	}
}
