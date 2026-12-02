package gistbackup_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/service/gistbackup"
)

func TestContentHashIgnoresCreatedAtAndStateKeys(t *testing.T) {
	base := `{"format":"new-api-lite.config-backup","version":1,"created_at":"2026-12-02T00:00:00Z","options":{"SystemName":"x","GistBackupLastSuccessAt":"2026-12-02T00:00:00Z","GistBackupLastContentHash":"oldhash","GistBackupLastStatus":"success"}}`
	onlyTimeChanged := `{"format":"new-api-lite.config-backup","version":1,"created_at":"2026-12-02T00:05:00Z","options":{"SystemName":"x","GistBackupLastSuccessAt":"2026-12-02T00:05:00Z","GistBackupLastContentHash":"newhash","GistBackupLastStatus":"success"}}`
	realChange := `{"format":"new-api-lite.config-backup","version":1,"created_at":"2026-12-02T00:05:00Z","options":{"SystemName":"y","GistBackupLastSuccessAt":"2026-12-02T00:05:00Z","GistBackupLastContentHash":"newhash","GistBackupLastStatus":"success"}}`

	h1, err := gistbackup.ContentHash([]byte(base))
	if err != nil {
		t.Fatalf("算内容哈希失败：%v", err)
	}
	if len(h1) != 64 {
		t.Fatalf("内容哈希为 %q，想要 64 位十六进制", h1)
	}
	h2, err := gistbackup.ContentHash([]byte(onlyTimeChanged))
	if err != nil {
		t.Fatalf("算内容哈希失败：%v", err)
	}
	if h2 != h1 {
		t.Fatal("仅 created_at 与内部状态 key 变化时哈希居然变了，去重会失效")
	}
	h3, err := gistbackup.ContentHash([]byte(realChange))
	if err != nil {
		t.Fatalf("算内容哈希失败：%v", err)
	}
	if h3 == h1 {
		t.Fatal("实质配置变化时哈希居然没变，去重会漏备")
	}
	if _, err := gistbackup.ContentHash([]byte("not json")); err == nil {
		t.Fatal("非法 JSON 居然算出了哈希")
	}
}

func TestPATFilePathDerivation(t *testing.T) {
	cases := []struct {
		dsn  string
		want string
	}{
		{"one-api.db?_pragma=busy_timeout(30000)", "gist-backup-pat.txt"},
		{"/data/one-api.db?_pragma=busy_timeout(30000)", filepath.Join("/data", "gist-backup-pat.txt")},
		{filepath.Join("data", "one-api.db"), filepath.Join("data", "gist-backup-pat.txt")},
	}
	for _, tc := range cases {
		withSQLitePath(t, tc.dsn)
		if got := gistbackup.PATFilePath(); got != tc.want {
			t.Errorf("DSN %q：PAT 文件路径为 %q，想要 %q", tc.dsn, got, tc.want)
		}
	}
}

func TestLoadPAT(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))

	// 文件不存在：报错，不静默用空 token。
	if _, err := gistbackup.LoadPAT(); err == nil {
		t.Fatal("PAT 文件不存在时居然读到了内容")
	}

	// 空文件与纯空白：报错。
	if err := os.WriteFile(gistbackup.PATFilePath(), []byte("  \n"), 0600); err != nil {
		t.Fatalf("写 PAT 测试文件失败：%v", err)
	}
	if _, err := gistbackup.LoadPAT(); err == nil {
		t.Fatal("PAT 文件为空时居然读到了内容")
	}

	// 正常内容去首尾空白；文件本身不由本轮改权限（Phase 3 设置接口负责）。
	if err := os.WriteFile(gistbackup.PATFilePath(), []byte("  ghp_testpat123\n"), 0600); err != nil {
		t.Fatalf("写 PAT 测试文件失败：%v", err)
	}
	pat, err := gistbackup.LoadPAT()
	if err != nil {
		t.Fatalf("读 PAT 失败：%v", err)
	}
	if pat != "ghp_testpat123" {
		t.Fatalf("读到的 PAT 为 %q，想要 ghp_testpat123", pat)
	}
}

func TestReadBackupStateFromOptionMap(t *testing.T) {
	common.OptionMapRWMutex.Lock()
	common.OptionMap = map[string]string{
		"GistBackupEnabled":         "true",
		"GistBackupGistID":          "g123",
		"GistBackupLastContentHash": "abc",
	}
	common.OptionMapRWMutex.Unlock()

	state := gistbackup.ReadBackupState()
	if !state.Enabled || state.GistID != "g123" || state.LastContentHash != "abc" {
		t.Fatalf("读到的备份状态为 %+v，想要 enabled/g123/abc", state)
	}
	if gistbackup.Enabled() != true {
		t.Fatal("Enabled() 应为 true")
	}

	common.OptionMapRWMutex.Lock()
	common.OptionMap["GistBackupEnabled"] = "false"
	common.OptionMapRWMutex.Unlock()
	if gistbackup.Enabled() {
		t.Fatal("开关关掉后 Enabled() 应为 false")
	}
}
