package gistbackup_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/55gY/new-api-lite/service/gistbackup"
)

func TestBackupDirDerivation(t *testing.T) {
	cases := []struct {
		dsn  string
		want string
	}{
		{"one-api.db?_pragma=busy_timeout(30000)", "backups"},
		{"/data/one-api.db?_pragma=busy_timeout(30000)", filepath.Join("/data", "backups")},
		{filepath.Join("data", "one-api.db"), filepath.Join("data", "backups")},
	}
	for _, tc := range cases {
		withSQLitePath(t, tc.dsn)
		if got := gistbackup.BackupDir(); got != tc.want {
			t.Errorf("DSN %q：本地副本目录为 %q，想要 %q", tc.dsn, got, tc.want)
		}
	}
}

func TestWriteLocalCopy(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))

	ciphertext := "-----BEGIN AGE ENCRYPTED FILE-----\ntest-ciphertext\n"
	hash := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

	path, err := gistbackup.WriteLocalCopy(ciphertext, hash)
	if err != nil {
		t.Fatalf("写本地副本失败：%v", err)
	}
	if got := filepath.Dir(path); got != gistbackup.BackupDir() {
		t.Fatalf("副本落在 %q，想要 %q", got, gistbackup.BackupDir())
	}
	base := filepath.Base(path)
	if !strings.HasSuffix(base, "-0123456789ab.age") {
		t.Fatalf("副本文件名 %q 不含内容哈希前缀", base)
	}
	if !strings.HasPrefix(base, time.Now().UTC().Format("20060102")) {
		t.Fatalf("副本文件名 %q 不含当天时间戳", base)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("副本文件不存在：%v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("副本文件权限为 %o，想要 0600", info.Mode().Perm())
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取副本失败：%v", err)
	}
	if string(content) != ciphertext {
		t.Fatal("副本内容与密文不一致")
	}
	// 同一份密文只存密文：副本里不得出现明文片段。
	if strings.Contains(string(content), "sk-") {
		t.Fatal("副本里居然出现了明文密钥格式")
	}
}

func TestWriteLocalCopyKeepsMultipleHashes(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))

	if _, err := gistbackup.WriteLocalCopy("cipher-a", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); err != nil {
		t.Fatalf("写副本 a 失败：%v", err)
	}
	if _, err := gistbackup.WriteLocalCopy("cipher-b", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"); err != nil {
		t.Fatalf("写副本 b 失败：%v", err)
	}
	entries, err := os.ReadDir(gistbackup.BackupDir())
	if err != nil {
		t.Fatalf("读副本目录失败：%v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("副本目录里有 %d 个文件，想要 2 个", len(entries))
	}
}

func TestPruneLocalCopiesKeepsNewestTen(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))
	backupDir := gistbackup.BackupDir()
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		t.Fatalf("建副本目录失败：%v", err)
	}

	// 12 份副本，修改时间各差 1 小时；另放一个无关文件，轮转不得误删。
	now := time.Now()
	for i := 0; i < 12; i++ {
		name := filepath.Join(backupDir, "20261202-000000-00000000000"+string(rune('a'+i))+".age")
		if err := os.WriteFile(name, []byte("x"), 0600); err != nil {
			t.Fatalf("写测试副本失败：%v", err)
		}
		mtime := now.Add(-time.Duration(11-i) * time.Hour)
		if err := os.Chtimes(name, mtime, mtime); err != nil {
			t.Fatalf("改测试副本时间失败：%v", err)
		}
	}
	keeper := filepath.Join(backupDir, "README.txt")
	if err := os.WriteFile(keeper, []byte("keep"), 0600); err != nil {
		t.Fatalf("写无关文件失败：%v", err)
	}

	if err := gistbackup.PruneLocalCopies(); err != nil {
		t.Fatalf("轮转失败：%v", err)
	}
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		t.Fatalf("读副本目录失败：%v", err)
	}
	if len(entries) != 11 {
		t.Fatalf("轮转后目录里有 %d 个文件，想要 11 个（10 份副本 + 1 个无关文件）", len(entries))
	}
	// 最旧的两份（a、b）应被删掉，最新的一份（l）必须留下。
	for _, gone := range []string{"20261202-000000-00000000000a.age", "20261202-000000-00000000000b.age"} {
		if _, err := os.Stat(filepath.Join(backupDir, gone)); !os.IsNotExist(err) {
			t.Fatalf("最旧的副本 %s 轮转后仍在", gone)
		}
	}
	if _, err := os.Stat(filepath.Join(backupDir, "20261202-000000-00000000000l.age")); err != nil {
		t.Fatalf("最新的副本轮转后居然没了：%v", err)
	}
	if _, err := os.Stat(keeper); err != nil {
		t.Fatalf("无关文件轮转后居然没了：%v", err)
	}
}

func TestPruneLocalCopiesDropsOlderThanThirtyDays(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))
	backupDir := gistbackup.BackupDir()
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		t.Fatalf("建副本目录失败：%v", err)
	}

	old := filepath.Join(backupDir, "20261101-000000-0000000000aa.age")
	if err := os.WriteFile(old, []byte("old"), 0600); err != nil {
		t.Fatalf("写旧副本失败：%v", err)
	}
	mtime := time.Now().AddDate(0, 0, -31)
	if err := os.Chtimes(old, mtime, mtime); err != nil {
		t.Fatalf("改旧副本时间失败：%v", err)
	}
	fresh := filepath.Join(backupDir, "20261202-000000-0000000000bb.age")
	if err := os.WriteFile(fresh, []byte("fresh"), 0600); err != nil {
		t.Fatalf("写新副本失败：%v", err)
	}

	if err := gistbackup.PruneLocalCopies(); err != nil {
		t.Fatalf("轮转失败：%v", err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("31 天前的副本轮转后仍在")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("新副本轮转后居然没了：%v", err)
	}
}

func TestPruneLocalCopiesMissingDirIsOK(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))
	// 副本目录根本不存在时轮转不得报错。
	if err := gistbackup.PruneLocalCopies(); err != nil {
		t.Fatalf("无副本目录时轮转失败：%v", err)
	}
}
