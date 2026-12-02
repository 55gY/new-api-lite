package gistbackup_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/service/gistbackup"
)

// withSQLitePath 临时改 common.SQLitePath，测完恢复（路径派生只读该变量）。
func withSQLitePath(t *testing.T, dsn string) {
	t.Helper()
	old := common.SQLitePath
	common.SQLitePath = dsn
	t.Cleanup(func() { common.SQLitePath = old })
}

func TestKeyFilePathDerivation(t *testing.T) {
	cases := []struct {
		dsn  string
		want string
	}{
		// 默认相对路径：one-api.db?_pragma=... → 当前目录。
		{"one-api.db?_pragma=busy_timeout(30000)&_txlock=immediate", "gist-backup.age.key"},
		// 绝对路径 + DSN 参数：取文件所在目录。
		{"/data/one-api.db?_pragma=busy_timeout(30000)", filepath.Join("/data", "gist-backup.age.key")},
		// 不带 DSN 参数的相对路径。
		{filepath.Join("data", "one-api.db"), filepath.Join("data", "gist-backup.age.key")},
		// SQLITE_PATH 覆盖后的形态：绝对路径 + 自定义参数。
		{"/srv/app/db.sqlite?mode=rwc&_journal_mode=WAL", filepath.Join("/srv/app", "gist-backup.age.key")},
	}
	for _, tc := range cases {
		withSQLitePath(t, tc.dsn)
		if got := gistbackup.KeyFilePath(); got != tc.want {
			t.Errorf("DSN %q：路径派生得到 %q，想要 %q", tc.dsn, got, tc.want)
		}
	}
}

func TestGenerateKeyFile(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db?_pragma=busy_timeout(30000)"))

	id, err := gistbackup.GenerateKeyFile()
	if err != nil {
		t.Fatalf("生成密钥文件失败：%v", err)
	}
	if id == nil {
		t.Fatal("生成返回了空身份")
	}

	path := gistbackup.KeyFilePath()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("密钥文件不存在：%v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("密钥文件权限为 %o，想要 0600", info.Mode().Perm())
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取密钥文件失败：%v", err)
	}
	loaded, err := gistbackup.ParseIdentityFile(content)
	if err != nil {
		t.Fatalf("密钥文件内容不是合法 age 身份文件：%v", err)
	}
	if loaded.Recipient().String() != id.Recipient().String() {
		t.Fatal("密钥文件里的公钥与生成返回的身份不一致")
	}

	// 状态查询：存在、公钥、指纹齐全且稳定。
	status, err := gistbackup.GetKeyStatus()
	if err != nil {
		t.Fatalf("状态查询失败：%v", err)
	}
	if !status.Exists {
		t.Fatal("密钥文件已生成，状态却显示不存在")
	}
	if status.PublicKey != id.Recipient().String() {
		t.Fatalf("状态公钥 %q 与生成公钥 %q 不一致", status.PublicKey, id.Recipient().String())
	}
	if len(status.Fingerprint) != 64 {
		t.Fatalf("指纹长度为 %d，想要 64（SHA-256 十六进制）", len(status.Fingerprint))
	}
	status2, _ := gistbackup.GetKeyStatus()
	if status2.Fingerprint != status.Fingerprint {
		t.Fatal("同一公钥两次查询指纹不一致")
	}
}

func TestGenerateKeyFileRefusesOverwrite(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))

	if _, err := gistbackup.GenerateKeyFile(); err != nil {
		t.Fatalf("首次生成失败：%v", err)
	}
	if _, err := gistbackup.GenerateKeyFile(); err == nil {
		t.Fatal("密钥文件已存在时再次生成居然成功了，想要拒绝覆盖")
	}
}

func TestWriteKeyFileValidation(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))

	// 非法内容：拒绝写入，不落盘。
	if err := gistbackup.WriteKeyFile([]byte("not a key file\n")); err == nil {
		t.Fatal("非法身份文件居然被接受写入了")
	}
	if _, err := os.Stat(gistbackup.KeyFilePath()); !os.IsNotExist(err) {
		t.Fatal("非法内容被拒绝后密钥文件仍落盘了")
	}

	// 合法内容：写入成功，权限 0600，可正常加载。
	id := newTestIdentity(t)
	content := "# public key: " + id.Recipient().String() + "\n" + id.String() + "\n"
	if err := gistbackup.WriteKeyFile([]byte(content)); err != nil {
		t.Fatalf("合法身份文件写入失败：%v", err)
	}
	info, err := os.Stat(gistbackup.KeyFilePath())
	if err != nil {
		t.Fatalf("写入后密钥文件不存在：%v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("上传写入的密钥文件权限为 %o，想要 0600", info.Mode().Perm())
	}
	loaded, err := gistbackup.LoadIdentity()
	if err != nil {
		t.Fatalf("写入后加载身份失败：%v", err)
	}
	if loaded.Recipient().String() != id.Recipient().String() {
		t.Fatal("加载到的身份与上传的身份不一致")
	}
}

func TestParseIdentityFile(t *testing.T) {
	id := newTestIdentity(t)
	valid := "# public key: " + id.Recipient().String() + "\n\n" + id.String() + "\n"
	parsed, err := gistbackup.ParseIdentityFile([]byte(valid))
	if err != nil {
		t.Fatalf("合法身份文件解析失败：%v", err)
	}
	if parsed.Recipient().String() != id.Recipient().String() {
		t.Fatal("解析出的公钥与原文不一致")
	}

	invalid := []string{
		"",
		"hello\n",
		"AGE-SECRET-KEY-1QQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQ\n",
		id.String() + "\n" + id.String() + "\n",
	}
	for _, content := range invalid {
		if _, err := gistbackup.ParseIdentityFile([]byte(content)); err == nil {
			t.Fatalf("非法身份文件 %q 居然解析通过了", content)
		}
	}
}

func TestKeyStatusMissing(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))

	status, err := gistbackup.GetKeyStatus()
	if err != nil {
		t.Fatalf("无密钥文件时状态查询失败：%v", err)
	}
	if status.Exists {
		t.Fatal("无密钥文件时状态却显示存在")
	}
	if status.PublicKey != "" || status.Fingerprint != "" {
		t.Fatal("无密钥文件时状态仍返回了公钥或指纹")
	}

	if _, err := gistbackup.LoadIdentity(); err == nil {
		t.Fatal("无密钥文件时加载身份居然成功了")
	}
}

func TestFingerprint(t *testing.T) {
	id := newTestIdentity(t)
	pub := id.Recipient().String()
	fp := gistbackup.PublicKeyFingerprint(pub)
	if len(fp) != 64 || strings.Trim(fp, "0123456789abcdef") != "" {
		t.Fatalf("指纹 %q 不是 64 位十六进制", fp)
	}
	if gistbackup.PublicKeyFingerprint(pub) != fp {
		t.Fatal("同一公钥指纹不稳定")
	}
	other, _ := age.GenerateX25519Identity()
	if gistbackup.PublicKeyFingerprint(other.Recipient().String()) == fp {
		t.Fatal("不同公钥指纹居然相同")
	}
}

func TestReadKeyFileContent(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))

	// 无密钥文件时报错。
	if _, err := gistbackup.ReadKeyFileContent(); err == nil {
		t.Fatal("无密钥文件时 ReadKeyFileContent 应报错")
	}

	id, err := gistbackup.GenerateKeyFile()
	if err != nil {
		t.Fatalf("生成密钥文件失败：%v", err)
	}
	content, err := gistbackup.ReadKeyFileContent()
	if err != nil {
		t.Fatalf("读取密钥文件内容失败：%v", err)
	}
	// 下载内容须与落盘文件一致：含私钥行与公钥注释行。
	if !strings.Contains(string(content), id.String()) {
		t.Fatal("下载内容里没有私钥行")
	}
	if !strings.Contains(string(content), id.Recipient().String()) {
		t.Fatal("下载内容里没有公钥行")
	}
	raw, err := os.ReadFile(gistbackup.KeyFilePath())
	if err != nil {
		t.Fatalf("读取密钥文件失败：%v", err)
	}
	if string(content) != string(raw) {
		t.Fatal("下载内容与密钥文件内容不一致")
	}
}
