package gistbackup

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/model"
)

// 配置与持久化状态（Phase 2）：启用开关、gist id、上次成功备份时间/哈希
// 存在 options 表（非敏感元数据）；PAT 与密钥文件走本地文件。

const (
	// PATFileName 是 PAT 文件名（数据库所在目录下，权限 600）。
	// 本轮只读 PAT 文件；设置 PAT 的接口是 Phase 3 的事。
	PATFileName = "gist-backup-pat.txt"
	// BackupFileName 是 gist 里的文件名（用户 2026-12-02 决定用项目名，
	// 不加 .age 后缀；文件内容仍是 age 密文）。
	BackupFileName = "new-api-lite"
	// LegacyBackupFileName 是改名前的 gist 文件名，只供过渡逻辑使用：
	// 更新时删旧文件、恢复时回退读取。待用户确认服务器上的 gist 已无
	// 旧文件后，可删掉本常量及引用它的过渡分支。
	LegacyBackupFileName = "backup.age"
)

// PATFilePath 从数据库目录派生 PAT 文件路径（见 databaseDir）。
func PATFilePath() string {
	return filepath.Join(databaseDir(), PATFileName)
}

// LoadPAT 读 PAT 文件并去首尾空白。文件不存在或内容为空时报错，
// 不静默用空 token 调 API。返回的 PAT 只放内存，不记日志。
func LoadPAT() (string, error) {
	raw, err := os.ReadFile(PATFilePath())
	if err != nil {
		return "", fmt.Errorf("读取 PAT 文件失败：%w", err)
	}
	pat := strings.TrimSpace(string(raw))
	if pat == "" {
		return "", errors.New("PAT 文件为空")
	}
	return pat, nil
}

// WritePAT 把 PAT 写进 PAT 文件（权限 0600），覆盖已存在的文件。
// 只接受去空白后非空、且不含空白字符的值；PAT 本身绝不进日志。
// 细粒度 PAT 形态可能变化，这里不强制 ghp_/github_pat_ 前缀。
func WritePAT(pat string) error {
	pat = strings.TrimSpace(pat)
	if pat == "" {
		return errors.New("PAT 不能为空")
	}
	if strings.ContainsAny(pat, " \t\r\n") {
		return errors.New("PAT 不能包含空白字符")
	}
	path := PATFilePath()
	if err := os.WriteFile(path, []byte(pat+"\n"), 0600); err != nil {
		return fmt.Errorf("写入 PAT 文件失败：%w", err)
	}
	// 文件已存在时 WriteFile 的 0600 不生效，显式再收紧一次。
	if err := os.Chmod(path, 0600); err != nil {
		return fmt.Errorf("设置 PAT 文件权限失败：%w", err)
	}
	return nil
}

// PATConfigured 检查 PAT 文件是否存在且非空。只返回是否已设置，
// 不读出 PAT 内容（设置页读取时只展示该布尔值，绝不回显 PAT）。
func PATConfigured() bool {
	pat, err := LoadPAT()
	return err == nil && pat != ""
}

// GetOptionValue 读内存里的 option 值（InitOptionMap 已登记默认值，
// loadOptionsFromDatabase 会用库内值覆盖）。
func GetOptionValue(key string) string {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return common.OptionMap[key]
}

// Enabled 读 Gist 备份启用开关。
func Enabled() bool {
	return GetOptionValue(model.GistBackupOptionEnabled) == "true"
}

// GistID 读已绑定的 gist id（为空表示尚未创建）。
func GistID() string {
	return GetOptionValue(model.GistBackupOptionGistID)
}

// LastContentHash 读上次成功上传的内容哈希（去重比对用）。
func LastContentHash() string {
	return GetOptionValue(model.GistBackupOptionLastContentHash)
}

// BackupState 是触发器每次运行读到的配置快照。
type BackupState struct {
	Enabled         bool
	GistID          string
	LastContentHash string
}

// ReadBackupState 从 options 表读当前备份状态。
func ReadBackupState() BackupState {
	return BackupState{
		Enabled:         Enabled(),
		GistID:          GistID(),
		LastContentHash: LastContentHash(),
	}
}

// SaveBackupState 把一次成功备份的结果写回 options 表（走
// model.UpdateOption，同时更新库与内存）。gist id 为空或与当前值
// 相同时不写，避免无意义的落盘；时间用 UTC RFC3339。
func SaveBackupState(gistID, contentHash string, successAt time.Time) error {
	if gistID != "" && gistID != GistID() {
		if err := model.UpdateOption(model.GistBackupOptionGistID, gistID); err != nil {
			return fmt.Errorf("保存 gist id 失败：%w", err)
		}
	}
	if err := model.UpdateOption(model.GistBackupOptionLastSuccessAt, successAt.UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("保存上次备份时间失败：%w", err)
	}
	if err := model.UpdateOption(model.GistBackupOptionLastContentHash, contentHash); err != nil {
		return fmt.Errorf("保存内容哈希失败：%w", err)
	}
	if err := model.UpdateOption(model.GistBackupOptionLastStatus, "success"); err != nil {
		return fmt.Errorf("保存备份状态失败：%w", err)
	}
	return nil
}

// SaveBackupFailure 把一次失败记进上次备份状态（错误信息截断到 200 字，
// 不含密钥、PAT、渠道 key、备份内容）。状态 key 的写入不触发新一轮备份。
func SaveBackupFailure(err error) error {
	msg := err.Error()
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return model.UpdateOption(model.GistBackupOptionLastStatus, "failed: "+msg)
}

// ContentHash 算备份 JSON 的内容哈希：去掉每次都变的 created_at，
// 再去掉触发器内部状态 key（上次成功时间/哈希/状态），否则去重失效。
// 返回 64 位十六进制 SHA-256。
func ContentHash(backupJSON []byte) (string, error) {
	var raw map[string]any
	if err := common.Unmarshal(backupJSON, &raw); err != nil {
		return "", fmt.Errorf("解析备份 JSON 失败：%w", err)
	}
	delete(raw, "created_at")
	if options, ok := raw["options"].(map[string]any); ok {
		delete(options, model.GistBackupOptionLastSuccessAt)
		delete(options, model.GistBackupOptionLastContentHash)
		delete(options, model.GistBackupOptionLastStatus)
	}
	// common.Marshal 对 map 按 key 排序输出，同一内容哈希稳定。
	canonical, err := common.Marshal(raw)
	if err != nil {
		return "", fmt.Errorf("规范化备份 JSON 失败：%w", err)
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

// DefaultBackupBuilder 构建全量（9 类）配置备份 JSON，供触发器默认调用。
// 复用 model.BuildConfigurationBackup，不改备份格式。
func DefaultBackupBuilder() ([]byte, error) {
	backup, err := model.BuildConfigurationBackup([]string{
		model.ConfigBackupCategorySystem,
		model.ConfigBackupCategoryModel,
		model.ConfigBackupCategoryCatalog,
		model.ConfigBackupCategoryOperation,
		model.ConfigBackupCategoryConsole,
		model.ConfigBackupCategoryPerformance,
		model.ConfigBackupCategorySecurity,
		model.ConfigBackupCategoryCredentials,
		model.ConfigBackupCategoryChannels,
	})
	if err != nil {
		return nil, err
	}
	return common.Marshal(backup)
}
