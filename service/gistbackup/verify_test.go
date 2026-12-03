package gistbackup_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/55gY/new-api-lite/service/gistbackup"
)

// 每日校验任务（Phase 4）：每天一次拉 gist 密文做解密校验 + 哈希比对，
// 不一致时记醒目告警日志。测试用 mock transport，不碰真实 GitHub。

// verifyLogs 收集 VerifyOnce 的两路日志输出。
type verifyLogs struct {
	info  []string
	alarm []string
}

func newVerifyConfig(t *testing.T, fetch func(context.Context) (*gistbackup.FetchedBackup, error), state gistbackup.BackupState) (gistbackup.VerifyConfig, *verifyLogs) {
	t.Helper()
	logs := &verifyLogs{}
	cfg := gistbackup.VerifyConfig{
		Fetch:     fetch,
		ReadState: func() gistbackup.BackupState { return state },
		Log:       func(msg string) { logs.info = append(logs.info, msg) },
		LogError:  func(msg string) { logs.alarm = append(logs.alarm, msg) },
	}
	return cfg, logs
}

const verifyPlaintext = `{"format":"new-api-lite.config-backup","version":1,"created_at":"2026-12-02T00:00:00Z","categories":["system"],"options":{"SystemName":"Gist Name"}}`

func TestVerifyOncePass(t *testing.T) {
	plaintext := verifyPlaintext
	wantHash, err := gistbackup.ContentHash([]byte(plaintext))
	if err != nil {
		t.Fatalf("计算期望哈希失败：%v", err)
	}
	id := newTestIdentity(t)
	ciphertext, err := gistbackup.Encrypt([]byte(plaintext), id.Recipient())
	if err != nil {
		t.Fatalf("加密测试备份失败：%v", err)
	}
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResponse(200, gistFileJSON(t, ciphertext)), nil
	})
	fetch := func(ctx context.Context) (*gistbackup.FetchedBackup, error) {
		return gistbackup.FetchBackupWithClient(ctx, newTestClient(t, rt), "test-gist-id", id)
	}
	cfg, logs := newVerifyConfig(t, fetch, gistbackup.BackupState{Enabled: true, GistID: "test-gist-id", LastContentHash: wantHash})
	result := gistbackup.VerifyOnce(context.Background(), cfg)
	if result.Status != gistbackup.VerifyOK {
		t.Fatalf("校验状态为 %q，想要 ok（err=%v）", result.Status, result.Err)
	}
	if result.ContentHash != wantHash {
		t.Fatalf("返回的哈希为 %q，想要 %q", result.ContentHash, wantHash)
	}
	if len(logs.alarm) != 0 {
		t.Fatalf("校验通过时不应记告警日志，实际 %v", logs.alarm)
	}
	if len(logs.info) == 0 || !strings.Contains(logs.info[0], "校验通过") {
		t.Fatalf("校验通过时应记一条通过日志，实际 %v", logs.info)
	}
}

func TestVerifyOnceHashMismatch(t *testing.T) {
	plaintext := verifyPlaintext
	id := newTestIdentity(t)
	ciphertext, err := gistbackup.Encrypt([]byte(plaintext), id.Recipient())
	if err != nil {
		t.Fatalf("加密测试备份失败：%v", err)
	}
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResponse(200, gistFileJSON(t, ciphertext)), nil
	})
	fetch := func(ctx context.Context) (*gistbackup.FetchedBackup, error) {
		return gistbackup.FetchBackupWithClient(ctx, newTestClient(t, rt), "test-gist-id", id)
	}
	// 本地记录的上次哈希故意写错：gist 上的备份与本地记录不一致。
	cfg, logs := newVerifyConfig(t, fetch, gistbackup.BackupState{Enabled: true, GistID: "test-gist-id", LastContentHash: "0000000000000000000000000000000000000000000000000000000000000000"})
	result := gistbackup.VerifyOnce(context.Background(), cfg)
	if result.Status != gistbackup.VerifyHashMismatch {
		t.Fatalf("校验状态为 %q，想要 hash_mismatch（err=%v）", result.Status, result.Err)
	}
	if len(logs.alarm) == 0 || !strings.Contains(logs.alarm[0], "告警") {
		t.Fatalf("哈希不一致时应记醒目告警日志，实际 %v", logs.alarm)
	}
	if !strings.Contains(logs.alarm[0], result.ContentHash) {
		t.Fatalf("告警日志应含 gist 上的内容哈希，实际 %v", logs.alarm)
	}
}

func TestVerifyOnceDecryptFailed(t *testing.T) {
	plaintext := verifyPlaintext
	id := newTestIdentity(t)
	ciphertext, err := gistbackup.Encrypt([]byte(plaintext), id.Recipient())
	if err != nil {
		t.Fatalf("加密测试备份失败：%v", err)
	}
	// 篡改 armor 正文中间一个字符：解密校验必须失败。
	mid := len(ciphertext) / 2
	tampered := ciphertext[:mid] + "A" + ciphertext[mid+1:]
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResponse(200, gistFileJSON(t, tampered)), nil
	})
	fetch := func(ctx context.Context) (*gistbackup.FetchedBackup, error) {
		return gistbackup.FetchBackupWithClient(ctx, newTestClient(t, rt), "test-gist-id", id)
	}
	cfg, logs := newVerifyConfig(t, fetch, gistbackup.BackupState{Enabled: true, GistID: "test-gist-id", LastContentHash: "whatever"})
	result := gistbackup.VerifyOnce(context.Background(), cfg)
	if result.Status != gistbackup.VerifyDecryptFailed {
		t.Fatalf("校验状态为 %q，想要 decrypt_failed（err=%v）", result.Status, result.Err)
	}
	if len(logs.alarm) == 0 || !strings.Contains(logs.alarm[0], "告警") {
		t.Fatalf("解密失败时应记醒目告警日志，实际 %v", logs.alarm)
	}
}

func TestVerifyOnceSkippedWhenDisabled(t *testing.T) {
	called := false
	fetch := func(ctx context.Context) (*gistbackup.FetchedBackup, error) {
		called = true
		return nil, nil
	}
	cfg, logs := newVerifyConfig(t, fetch, gistbackup.BackupState{Enabled: false, GistID: "test-gist-id"})
	result := gistbackup.VerifyOnce(context.Background(), cfg)
	if result.Status != gistbackup.VerifySkipped {
		t.Fatalf("校验状态为 %q，想要 skipped", result.Status)
	}
	if called {
		t.Fatal("未启用时不应拉取 gist")
	}
	if len(logs.alarm) != 0 {
		t.Fatalf("跳过时不应记告警日志，实际 %v", logs.alarm)
	}
}

func TestVerifyOnceSkippedWhenNoGist(t *testing.T) {
	called := false
	fetch := func(ctx context.Context) (*gistbackup.FetchedBackup, error) {
		called = true
		return nil, nil
	}
	cfg, _ := newVerifyConfig(t, fetch, gistbackup.BackupState{Enabled: true, GistID: ""})
	result := gistbackup.VerifyOnce(context.Background(), cfg)
	if result.Status != gistbackup.VerifySkipped {
		t.Fatalf("校验状态为 %q，想要 skipped", result.Status)
	}
	if called {
		t.Fatal("尚未绑定 gist 时不应拉取 gist")
	}
}

// TestVerifyOnceGistDeleted：绑定的 gist 已在 GitHub 删除时，每日校验
// 应报 gist_deleted，而不是裸 404 的 fetch_failed。
func TestVerifyOnceGistDeleted(t *testing.T) {
	fetch := func(ctx context.Context) (*gistbackup.FetchedBackup, error) {
		return nil, fmt.Errorf("从 gist 拉取备份失败：%w", gistbackup.ErrGistNotFound)
	}
	cfg, logs := newVerifyConfig(t, fetch, gistbackup.BackupState{Enabled: true, GistID: "dead-gist-id"})
	result := gistbackup.VerifyOnce(context.Background(), cfg)
	if result.Status != gistbackup.VerifyGistDeleted {
		t.Fatalf("校验状态为 %q，想要 gist_deleted", result.Status)
	}
	joined := strings.Join(logs.alarm, "\n")
	if !strings.Contains(joined, "已在 GitHub 删除") || !strings.Contains(joined, "手动备份") {
		t.Fatalf("校验告警没给可读结论：%q", joined)
	}
}
