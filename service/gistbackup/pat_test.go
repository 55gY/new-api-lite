package gistbackup_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/55gY/new-api-lite/service/gistbackup"
)

func TestWritePAT(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))

	// 未设置前只返回“未设置”，不报错、不回显。
	if gistbackup.PATConfigured() {
		t.Fatal("未写 PAT 文件时 PATConfigured 应为 false")
	}

	// 空 PAT 与含空白字符的 PAT 均拒绝。
	if err := gistbackup.WritePAT(""); err == nil {
		t.Fatal("空 PAT 应被拒绝")
	}
	if err := gistbackup.WritePAT("   "); err == nil {
		t.Fatal("全空白 PAT 应被拒绝")
	}
	if err := gistbackup.WritePAT("github_pat_test 123"); err == nil {
		t.Fatal("含空白字符的 PAT 应被拒绝")
	}
	if gistbackup.PATConfigured() {
		t.Fatal("拒绝写入后 PATConfigured 仍应为 false")
	}

	// 正常写入：去首尾空白、文件权限 0600、可覆盖。
	if err := gistbackup.WritePAT("  github_pat_test123  "); err != nil {
		t.Fatalf("写入 PAT 失败：%v", err)
	}
	if !gistbackup.PATConfigured() {
		t.Fatal("写入后 PATConfigured 应为 true")
	}
	raw, err := os.ReadFile(gistbackup.PATFilePath())
	if err != nil {
		t.Fatalf("读取 PAT 文件失败：%v", err)
	}
	if strings.TrimSpace(string(raw)) != "github_pat_test123" {
		t.Fatalf("PAT 文件内容为 %q，想要 github_pat_test123", strings.TrimSpace(string(raw)))
	}
	info, err := os.Stat(gistbackup.PATFilePath())
	if err != nil {
		t.Fatalf("检查 PAT 文件失败：%v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("PAT 文件权限为 %o，想要 0600", info.Mode().Perm())
	}
	if pat, err := gistbackup.LoadPAT(); err != nil || pat != "github_pat_test123" {
		t.Fatalf("LoadPAT 得到 %q（err=%v），想要 github_pat_test123", pat, err)
	}

	// 覆盖写入：旧 PAT 被替换。
	if err := gistbackup.WritePAT("ghp_secondtest456"); err != nil {
		t.Fatalf("覆盖写入 PAT 失败：%v", err)
	}
	if pat, err := gistbackup.LoadPAT(); err != nil || pat != "ghp_secondtest456" {
		t.Fatalf("覆盖后 LoadPAT 得到 %q（err=%v），想要 ghp_secondtest456", pat, err)
	}
}
