package gistbackup

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"filippo.io/age"
)

// KeyFileName 是 age 身份文件的固定文件名，放在数据库文件所在目录。
const KeyFileName = "gist-backup.age.key"

// KeyFilePath 从数据库目录派生密钥文件路径（见 databaseDir）。
func KeyFilePath() string {
	return filepath.Join(databaseDir(), KeyFileName)
}

// ParseIdentityFile 解析并校验身份文件内容：必须恰好含一个 X25519 身份，
// 注释行与空行会被 age.ParseIdentities 忽略。非法内容一律拒绝并报错，
// 报错信息不含文件内容，避免私钥进日志。
func ParseIdentityFile(content []byte) (*age.X25519Identity, error) {
	identities, err := age.ParseIdentities(bytes.NewReader(content))
	if err != nil {
		return nil, fmt.Errorf("身份文件不是合法的 age 身份文件：%w", err)
	}
	if len(identities) != 1 {
		return nil, fmt.Errorf("身份文件须恰好含一个身份，实际含 %d 个", len(identities))
	}
	id, ok := identities[0].(*age.X25519Identity)
	if !ok {
		return nil, errors.New("身份文件不是 X25519 身份")
	}
	return id, nil
}

// LoadIdentity 从 KeyFilePath() 加载身份文件里的私钥。
func LoadIdentity() (*age.X25519Identity, error) {
	content, err := os.ReadFile(KeyFilePath())
	if err != nil {
		return nil, fmt.Errorf("读取密钥文件失败：%w", err)
	}
	return ParseIdentityFile(content)
}

// ReadKeyFileContent 读密钥文件的原始内容（供下载接口用）。内容含私钥，
// 调用方须保证只有 root 能调到它，且绝不把内容记进日志。
func ReadKeyFileContent() ([]byte, error) {
	content, err := os.ReadFile(KeyFilePath())
	if err != nil {
		return nil, fmt.Errorf("读取密钥文件失败：%w", err)
	}
	return content, nil
}

// writeKeyFile 把已校验过的内容写进密钥文件，权限强制 0600。flag 为
// os.O_CREATE|os.O_EXCL 时拒绝覆盖已存在的文件。
func writeKeyFile(content []byte, flag int) error {
	path := KeyFilePath()
	f, err := os.OpenFile(path, flag|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("写入密钥文件失败：%w", err)
	}
	if _, err := f.Write(content); err != nil {
		_ = f.Close()
		return fmt.Errorf("写入密钥文件失败：%w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("写入密钥文件失败：%w", err)
	}
	// 文件已存在时 OpenFile 的 0600 不生效，显式再收紧一次。
	if err := os.Chmod(path, 0600); err != nil {
		return fmt.Errorf("设置密钥文件权限失败：%w", err)
	}
	return nil
}

// GenerateKeyFile 生成新的 age 身份并写进密钥文件（0600）。文件已存在时
// 拒绝覆盖，避免静默作废用户正在用的密钥；要轮换请先备份旧文件再删。
func GenerateKeyFile() (*age.X25519Identity, error) {
	if _, err := os.Stat(KeyFilePath()); err == nil {
		return nil, fmt.Errorf("密钥文件已存在：%s，请先备份并删除旧文件再生成", KeyFilePath())
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("检查密钥文件失败：%w", err)
	}
	id, err := age.GenerateX25519Identity()
	if err != nil {
		return nil, fmt.Errorf("生成 age 身份失败：%w", err)
	}
	content := fmt.Sprintf("# created: %s\n# public key: %s\n%s\n",
		time.Now().Format(time.RFC3339), id.Recipient().String(), id.String())
	if err := writeKeyFile([]byte(content), os.O_CREATE|os.O_EXCL); err != nil {
		return nil, err
	}
	return id, nil
}

// WriteKeyFile 接受用户上传的身份文件内容：先解析校验为合法 age 身份文件
// 才落盘，非法拒绝并报错；写入权限 0600，已存在的文件会被覆盖。
func WriteKeyFile(content []byte) error {
	if _, err := ParseIdentityFile(content); err != nil {
		return err
	}
	return writeKeyFile(content, os.O_CREATE|os.O_TRUNC)
}

// KeyStatus 是密钥状态查询结果：是否存在、公钥、公钥指纹。
type KeyStatus struct {
	Exists      bool
	PublicKey   string
	Fingerprint string
}

// PublicKeyFingerprint 返回公钥的 SHA-256 指纹（64 位十六进制），供设置页
// 展示与核对，不含任何私钥材料。
func PublicKeyFingerprint(publicKey string) string {
	sum := sha256.Sum256([]byte(publicKey))
	return hex.EncodeToString(sum[:])
}

// GetKeyStatus 查询密钥状态：文件不存在时 Exists 为 false，不报错。
func GetKeyStatus() (KeyStatus, error) {
	if _, err := os.Stat(KeyFilePath()); os.IsNotExist(err) {
		return KeyStatus{Exists: false}, nil
	} else if err != nil {
		return KeyStatus{}, fmt.Errorf("检查密钥文件失败：%w", err)
	}
	id, err := LoadIdentity()
	if err != nil {
		return KeyStatus{}, err
	}
	publicKey := id.Recipient().String()
	return KeyStatus{
		Exists:      true,
		PublicKey:   publicKey,
		Fingerprint: PublicKeyFingerprint(publicKey),
	}, nil
}
