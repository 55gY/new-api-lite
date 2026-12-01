package common

import (
	"strings"
	"testing"
)

func TestHashAccountPasswordArgon2idRoundTrip(t *testing.T) {
	hash, err := HashAccountPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashAccountPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}
	if !ValidatePasswordAndHash("correct horse battery staple", hash) {
		t.Fatal("argon2id hash did not validate")
	}
	if ValidatePasswordAndHash("wrong password", hash) {
		t.Fatal("argon2id hash validated a wrong password")
	}
}

func TestValidatePasswordAndHashLegacyBcrypt(t *testing.T) {
	// 历史 bcrypt 哈希必须继续可登录：先用旧入口生成，再用统一校验入口验证。
	hash, err := Password2Hash("legacy-password")
	if err != nil {
		t.Fatalf("Password2Hash: %v", err)
	}
	if !strings.HasPrefix(hash, "$2a$") && !strings.HasPrefix(hash, "$2b$") {
		t.Fatalf("unexpected bcrypt hash format: %s", hash)
	}
	if !ValidatePasswordAndHash("legacy-password", hash) {
		t.Fatal("legacy bcrypt hash did not validate")
	}
	if ValidatePasswordAndHash("wrong password", hash) {
		t.Fatal("legacy bcrypt hash validated a wrong password")
	}
}

func TestHashAccountPasswordUnicodeLength(t *testing.T) {
	// Unicode 按 rune 计数：8 个中文字符应通过，7 个应拒绝。
	if _, err := HashAccountPassword("密码密码密码密码"); err != nil {
		t.Fatalf("8-rune password should hash: %v", err)
	}
	if _, err := HashAccountPassword("密码密码密码密"); err == nil {
		t.Fatal("7-rune password should be rejected")
	}
	if _, err := HashAccountPassword("short"); err == nil {
		t.Fatal("short password should be rejected")
	}
}

func TestHashAccountPasswordBcryptMode(t *testing.T) {
	t.Setenv("ACCOUNT_PASSWORD_HASH_ALGORITHM", "bcrypt")
	hash, err := HashAccountPassword("bcrypt-mode-pass")
	if err != nil {
		t.Fatalf("HashAccountPassword in bcrypt mode: %v", err)
	}
	if !strings.HasPrefix(hash, "$2a$") && !strings.HasPrefix(hash, "$2b$") {
		t.Fatalf("bcrypt mode should emit bcrypt hash: %s", hash)
	}
	if !ValidatePasswordAndHash("bcrypt-mode-pass", hash) {
		t.Fatal("bcrypt-mode hash did not validate")
	}
}
