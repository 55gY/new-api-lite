package gistbackup_test

import (
	"fmt"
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

	// 明文密钥格式直接出现在待上传文本里，且调用方传入了该 key 的真实
	// 长片段：必须拦截。
	leaked := ciphertext + "\nsk-test-channel-key-123456"
	if err := gistbackup.ValidateBeforeUpload(leaked, "sk-test-channel-key-123456"); err == nil {
		t.Fatal("含 sk- 明文的文本居然通过了上传前检查")
	}

	// 调用方传入的已知渠道 key 明文片段出现在待上传文本里：即使没有 sk-
	// 前缀也要拦截（模拟某次实现 bug 把明文拼进了待上传文本）。
	leakedFragment := ciphertext + "\ntest-channel-key-123456"
	if err := gistbackup.ValidateBeforeUpload(leakedFragment, "test-channel-key-123456"); err == nil {
		t.Fatal("含渠道 key 明文片段的文本居然通过了上传前检查")
	}

	// age 私钥明文出现在待上传文本里，且调用方传入了身份私钥：必须拦截。
	leakedKey := ciphertext + "\n" + id.String()
	if err := gistbackup.ValidateBeforeUpload(leakedKey, id.String()); err == nil {
		t.Fatal("含 age 私钥明文的文本居然通过了上传前检查")
	}
}

// buildRealScaleBackupJSON 生成真实量级的备份 JSON（66 渠道 + 能力条目补到
// 约 350KB，对齐用户真机备份 359,311 字节），返回明文与各渠道 key。
func buildRealScaleBackupJSON(t *testing.T) (plaintext []byte, channelKeys []string) {
	t.Helper()
	var b strings.Builder
	b.WriteString(`{"format":"new-api-lite.config-backup","version":1,"categories":["system"],"channels":{"channels":[`)
	for i := 0; i < 66; i++ {
		key := fmt.Sprintf("sk-test-real-scale-key-%06d-abcdefghij0123456789", i)
		channelKeys = append(channelKeys, key)
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"id":%d,"type":1,"key":%q,"name":"test-channel-%d","models":"gpt-4,gpt-4o,claude-3-5-sonnet,gemini-1.5-pro,deepseek-chat,qwen-max,doubao-pro-32k,moonshot-v1-8k,glm-4-plus,abab6.5s-chat","group":"default","status":1}`, i+1, key, i)
	}
	b.WriteString(`],"abilities":[`)
	// 能力条目补到约 350KB：真实备份 1014 条能力约 359KB，条数不强求一致，
	// 以总大小对齐为准（误拦概率由密文大小决定）。
	n := 0
	for b.Len() < 350000 {
		if n > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"id":%d,"channel_id":%d,"model":"gpt-4-0123","group":"default","enabled":1}`, n+1, n%66+1)
		n++
	}
	b.WriteString(`]}}`)
	return []byte(b.String()), channelKeys
}

func TestValidateBeforeUploadRealScaleBackupNoFalsePositive(t *testing.T) {
	plaintext, channelKeys := buildRealScaleBackupJSON(t)
	if len(plaintext) < 300000 {
		t.Fatalf("真实量级备份只有 %d 字节，想要 ≥300000", len(plaintext))
	}
	// 20 次独立加密（每次随机临时密钥），带真实渠道 key 片段，上传前检查
	// 必须全过：旧的内置短模式 "AKIA" 在这个量级下约 34% 误拦。
	for i := 0; i < 20; i++ {
		id := newTestIdentity(t)
		ciphertext := encryptTestBackup(t, id, string(plaintext))
		if err := gistbackup.ValidateBeforeUpload(ciphertext, channelKeys...); err != nil {
			t.Fatalf("第 %d 次加密的真实量级备份上传前检查失败：%v", i, err)
		}
	}

	// 真泄露仍被拦：把一条完整渠道 key 拼进待上传文本。
	id := newTestIdentity(t)
	ciphertext := encryptTestBackup(t, id, string(plaintext))
	leaked := ciphertext + "\n" + channelKeys[0]
	if err := gistbackup.ValidateBeforeUpload(leaked, channelKeys...); err == nil {
		t.Fatal("含完整渠道 key 明文的文本居然通过了上传前检查")
	}
}

func TestContainsPlaintextSecret(t *testing.T) {
	// 真实长片段出现在文本里：检出。
	if !gistbackup.ContainsPlaintextSecret("key=vendor-key-fragment-123456", "vendor-key-fragment-123456") {
		t.Fatal("未检出调用方传入的明文长片段")
	}
	// 不存在的长片段：不误判。
	if gistbackup.ContainsPlaintextSecret("nothing here", "vendor-key-fragment-123456") {
		t.Fatal("不存在的明文片段被误判为泄露")
	}
	// 短片段一律忽略：即使文本里真有 "AKIA"/"sk-" 也不算泄露——
	// 短模式在随机 base64 密文里高概率撞上（AKIA 在真实量级密文里约 34%）。
	if gistbackup.ContainsPlaintextSecret("xxx AKIA yyy sk-abc", "AKIA", "sk-") {
		t.Fatal("短明文片段被误判为泄露")
	}
	// 合法 armor 文本、无片段：不误判。
	if gistbackup.ContainsPlaintextSecret("-----BEGIN AGE ENCRYPTED FILE-----\nQUJD\n-----END AGE ENCRYPTED FILE-----") {
		t.Fatal("合法 armor 文本被误判为含明文密钥")
	}
}
