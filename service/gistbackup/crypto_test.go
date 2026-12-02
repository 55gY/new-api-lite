package gistbackup_test

import (
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/55gY/new-api-lite/service/gistbackup"
)

// newTestIdentity 生成仅供测试使用的临时身份文件，不含任何真实密钥。
func newTestIdentity(t *testing.T) *age.X25519Identity {
	t.Helper()
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatalf("生成测试身份失败：%v", err)
	}
	return id
}

func encryptTestBackup(t *testing.T, id *age.X25519Identity, plaintext string) string {
	t.Helper()
	ciphertext, err := gistbackup.Encrypt([]byte(plaintext), id.Recipient())
	if err != nil {
		t.Fatalf("加密失败：%v", err)
	}
	return ciphertext
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	id := newTestIdentity(t)
	plaintext := `{"format":"new-api-lite.config-backup","version":1,"categories":["system"]}`

	ciphertext := encryptTestBackup(t, id, plaintext)
	if !strings.HasPrefix(ciphertext, "-----BEGIN AGE ENCRYPTED FILE-----") {
		t.Fatalf("密文不是 ASCII armor 文本：%.60q", ciphertext)
	}

	decrypted, err := gistbackup.Decrypt(ciphertext, id)
	if err != nil {
		t.Fatalf("解密失败：%v", err)
	}
	if string(decrypted) != plaintext {
		t.Fatalf("解密结果与明文不一致：得到 %q，想要 %q", decrypted, plaintext)
	}
}

func TestDecryptTamperedCiphertextFails(t *testing.T) {
	id := newTestIdentity(t)
	ciphertext := encryptTestBackup(t, id, "备份内容")

	// 篡改 armor 正文中的一个 base64 字符，认证标签必须检出篡改。
	runes := []rune(ciphertext)
	tampered := false
	for i := 60; i < len(runes); i++ {
		if runes[i] >= 'A' && runes[i] <= 'Y' {
			runes[i]++
			tampered = true
			break
		}
	}
	if !tampered {
		t.Fatal("未找到可篡改的字符位置")
	}
	if _, err := gistbackup.Decrypt(string(runes), id); err == nil {
		t.Fatal("篡改后的密文解密居然成功了，想要解密失败")
	}
}

func TestDecryptWrongIdentityFails(t *testing.T) {
	encryptID := newTestIdentity(t)
	decryptID := newTestIdentity(t)
	ciphertext := encryptTestBackup(t, encryptID, "备份内容")

	if _, err := gistbackup.Decrypt(ciphertext, decryptID); err == nil {
		t.Fatal("用错误的身份解密居然成功了，想要解密失败")
	}
}

func TestValidateCiphertext(t *testing.T) {
	id := newTestIdentity(t)
	valid := encryptTestBackup(t, id, "备份内容")
	if err := gistbackup.ValidateCiphertext(valid); err != nil {
		t.Fatalf("合法密文校验失败：%v", err)
	}

	for _, bad := range []string{
		"",
		"hello world",
		`{"format":"new-api-lite.config-backup"}`,
		"-----BEGIN AGE ENCRYPTED FILE-----\nAAAA\n-----END AGE ENCRYPTED FILE-----",
	} {
		if err := gistbackup.ValidateCiphertext(bad); err == nil {
			t.Fatalf("非法密文 %q 居然通过了格式校验", bad)
		}
	}
}

func TestValidateBeforeUploadRejectsPlaintextSecret(t *testing.T) {
	id := newTestIdentity(t)
	plaintext := `{"channels":[{"key":"sk-test-channel-key-123456"}]}`
	ciphertext := encryptTestBackup(t, id, plaintext)

	// 正常密文：两道检查都通过。
	if err := gistbackup.ValidateBeforeUpload(ciphertext); err != nil {
		t.Fatalf("正常密文上传前检查失败：%v", err)
	}

	// 明文密钥格式直接出现在待上传文本里：必须拦截。
	leaked := ciphertext + "\nsk-test-channel-key-123456"
	if err := gistbackup.ValidateBeforeUpload(leaked); err == nil {
		t.Fatal("含 sk- 明文的文本居然通过了上传前检查")
	}

	// 调用方传入的已知渠道 key 明文片段出现在待上传文本里：即使没有 sk-
	// 前缀也要拦截（模拟某次实现 bug 把明文拼进了待上传文本）。
	leakedFragment := ciphertext + "\ntest-channel-key-123456"
	if err := gistbackup.ValidateBeforeUpload(leakedFragment, "test-channel-key-123456"); err == nil {
		t.Fatal("含渠道 key 明文片段的文本居然通过了上传前检查")
	}

	// age 私钥明文出现在待上传文本里：必须拦截。
	leakedKey := ciphertext + "\n" + id.String()
	if err := gistbackup.ValidateBeforeUpload(leakedKey); err == nil {
		t.Fatal("含 age 私钥明文的文本居然通过了上传前检查")
	}
}

func TestContainsPlaintextSecret(t *testing.T) {
	if !gistbackup.ContainsPlaintextSecret("xxx AGE-SECRET-KEY-1QQQQ yyy") {
		t.Fatal("未检出 AGE-SECRET-KEY-1 明文")
	}
	if !gistbackup.ContainsPlaintextSecret("key=sk-abc123") {
		t.Fatal("未检出 sk- 明文")
	}
	if !gistbackup.ContainsPlaintextSecret("key=vendor-key-fragment-123", "vendor-key-fragment") {
		t.Fatal("未检出调用方传入的明文片段")
	}
	if gistbackup.ContainsPlaintextSecret("nothing here", "vendor-key-fragment") {
		t.Fatal("不存在的明文片段被误判为泄露")
	}
	if gistbackup.ContainsPlaintextSecret("-----BEGIN AGE ENCRYPTED FILE-----\nQUJD\n-----END AGE ENCRYPTED FILE-----") {
		t.Fatal("合法 armor 文本被误判为含明文密钥")
	}
}
