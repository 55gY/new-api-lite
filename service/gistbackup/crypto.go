// Package gistbackup 实现 Gist 加密备份的 age 加解密与密钥管理（Phase 1）。
//
// 加密用身份文件派生的公钥，解密用私钥；密文为 age 标准格式的 ASCII armor
// 文本，可直接放进 gist API 的字符串字段。本包不做任何网络调用、不碰
// options 表，Phase 2 的 gist 客户端与触发器会调用这里的函数。
package gistbackup

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"filippo.io/age"
	"filippo.io/age/armor"
)

// Encrypt 用接收方公钥加密明文，返回 ASCII armor 形式的 age 密文。
func Encrypt(plaintext []byte, recipient age.Recipient) (string, error) {
	if recipient == nil {
		return "", errors.New("加密需要接收方公钥")
	}
	var buf bytes.Buffer
	armorWriter := armor.NewWriter(&buf)
	encryptWriter, err := age.Encrypt(armorWriter, recipient)
	if err != nil {
		return "", fmt.Errorf("创建 age 加密器失败：%w", err)
	}
	if _, err := encryptWriter.Write(plaintext); err != nil {
		return "", fmt.Errorf("写入 age 密文失败：%w", err)
	}
	if err := encryptWriter.Close(); err != nil {
		return "", fmt.Errorf("关闭 age 加密器失败：%w", err)
	}
	if err := armorWriter.Close(); err != nil {
		return "", fmt.Errorf("关闭 armor 编码器失败：%w", err)
	}
	return buf.String(), nil
}

// Decrypt 用身份文件里的私钥解密 armor 密文。密文被篡改或身份不对时报错，
// 绝不会静默返回错误明文（age 的认证加密保证）。
func Decrypt(ciphertext string, identity age.Identity) ([]byte, error) {
	if identity == nil {
		return nil, errors.New("解密需要身份文件里的私钥")
	}
	reader, err := age.Decrypt(armor.NewReader(strings.NewReader(ciphertext)), identity)
	if err != nil {
		return nil, fmt.Errorf("age 解密失败：%w", err)
	}
	plaintext, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("读取解密结果失败：%w", err)
	}
	return plaintext, nil
}

// ValidateCiphertext 校验一段文本是否为格式合法的 armor age 密文，不需要密钥。
// 用一个临时生成的探针身份调用 age.Decrypt：头部解析失败（armor 破损、
// 头部非法）时先报错；头部合法但探针身份不匹配时返回 *age.NoIdentityMatchError，
// 恰好说明格式合法。头部 MAC 不在此验证，真正的认证在 Decrypt 时完成。
func ValidateCiphertext(ciphertext string) error {
	if strings.TrimSpace(ciphertext) == "" {
		return errors.New("密文为空")
	}
	probe, err := age.GenerateX25519Identity()
	if err != nil {
		return fmt.Errorf("生成校验探针身份失败：%w", err)
	}
	_, err = age.Decrypt(armor.NewReader(strings.NewReader(ciphertext)), probe)
	var noMatch *age.NoIdentityMatchError
	switch {
	case err == nil:
		// 探针身份恰好能解（实践中不可能），格式当然合法。
		return nil
	case errors.As(err, &noMatch):
		return nil
	default:
		return fmt.Errorf("密文不是合法的 age 格式：%w", err)
	}
}

// plaintextSecretPatterns 是上传前检查里内置的可识别明文密钥格式。armor 正文
// 是 base64，不含 "-"，所以这些带 "-" 的格式一旦出现即为明文泄露。
var plaintextSecretPatterns = []string{
	"sk-",
	"AGE-SECRET-KEY-1",
	"AKIA",
}

// ContainsPlaintextSecret 检查待上传文本里是否含有可识别的明文密钥格式，
// 或调用方传入的已知明文片段（如某条渠道 key）。返回 true 即必须拦截上传。
func ContainsPlaintextSecret(ciphertext string, fragments ...string) bool {
	lower := strings.ToLower(ciphertext)
	for _, pattern := range plaintextSecretPatterns {
		if strings.Contains(lower, strings.ToLower(pattern)) {
			return true
		}
	}
	for _, fragment := range fragments {
		if fragment != "" && strings.Contains(ciphertext, fragment) {
			return true
		}
	}
	return false
}

// ValidateBeforeUpload 是上传前的两道检查（供 Phase 2 的 gist 客户端调用）：
// ① 密文能过 age 格式校验；② 密文里不得含可识别明文密钥格式。
// 报错信息不回显任何明文片段，避免密钥进日志。
func ValidateBeforeUpload(ciphertext string, fragments ...string) error {
	if err := ValidateCiphertext(ciphertext); err != nil {
		return err
	}
	if ContainsPlaintextSecret(ciphertext, fragments...) {
		return errors.New("密文包含可识别的明文密钥格式，拒绝上传")
	}
	return nil
}
