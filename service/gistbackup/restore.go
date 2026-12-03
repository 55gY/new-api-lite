package gistbackup

import (
	"context"
	"errors"
	"fmt"

	"filippo.io/age"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/model"
)

// 从 Gist 恢复（Phase 3）：拉取→解密→校验 format/version/内容哈希，
// 校验通过后调用方再走 model.RestoreConfigurationBackup 做实际还原。
// 本文件不做还原、不写 options 表，恢复永远由用户手动触发。

// FetchedBackup 是从 gist 取回、解密并校验后的备份。
type FetchedBackup struct {
	// Backup 是解密后的配置备份原文（未做任何修改）。
	Backup model.ConfigurationBackup
	// ContentHash 是解密后明文的内容哈希（去掉 created_at，与上传时同口径）。
	ContentHash string
	// HashMatchesLast 表示该哈希是否与本地记录的上次成功备份哈希一致；
	// 不一致只说明 gist 上的不是最新一份，不代表备份无效，不作硬拒绝。
	HashMatchesLast bool
	// CommitSHA 是 gist 上该文件的最新 commit sha。
	CommitSHA string
}

// FetchBackup 从当前绑定的 gist 取回备份：拉取→解密→校验。
// 要求 PAT 文件、gist id、密钥文件都已就绪，否则报错。
func FetchBackup(ctx context.Context) (*FetchedBackup, error) {
	pat, err := LoadPAT()
	if err != nil {
		return nil, err
	}
	gistID := GistID()
	if gistID == "" {
		return nil, errors.New("尚未绑定 gist，请先做一次备份")
	}
	identity, err := LoadIdentity()
	if err != nil {
		return nil, err
	}
	return FetchBackupWithClient(ctx, NewClient(pat), gistID, identity)
}

// FetchBackupWithClient 用给定的客户端与身份取回并校验备份
// （测试可注入 mock transport 的客户端）。
func FetchBackupWithClient(ctx context.Context, client *Client, gistID string, identity age.Identity) (*FetchedBackup, error) {
	ciphertext, commitSHA, err := client.GetGistFile(ctx, gistID, BackupFileName)
	if err != nil {
		// 绑定的 gist 已在 GitHub 删除：给人能看懂的结论，不触发旧名回退
		//（同一已删 gist id 上旧名文件同样不存在）。
		if IsNotFound(err) {
			return nil, fmt.Errorf("绑定的 gist 已在 GitHub 删除，需在设置页手动备份一次重建新 gist：%w", ErrGistNotFound)
		}
		// 过渡：新名文件缺失时回退读旧名文件（改名前建的 gist 只有旧名）；
		// 其他错误（网络、限流等）不回退，直接返回。
		if !errors.Is(err, ErrGistFileNotFound) {
			return nil, fmt.Errorf("从 gist 拉取备份失败：%w", err)
		}
		ciphertext, commitSHA, err = client.GetGistFile(ctx, gistID, LegacyBackupFileName)
		if err != nil {
			if IsNotFound(err) {
				return nil, fmt.Errorf("绑定的 gist 已在 GitHub 删除，需在设置页手动备份一次重建新 gist：%w", ErrGistNotFound)
			}
			if errors.Is(err, ErrGistFileNotFound) {
				return nil, fmt.Errorf("gist 里没有备份文件（已找 %s 与 %s）", BackupFileName, LegacyBackupFileName)
			}
			return nil, fmt.Errorf("从 gist 拉取备份失败：%w", err)
		}
	}
	if err := ValidateCiphertext(ciphertext); err != nil {
		return nil, err
	}
	plaintext, err := Decrypt(ciphertext, identity)
	if err != nil {
		return nil, fmt.Errorf("解密 gist 备份失败：%w", err)
	}
	var backup model.ConfigurationBackup
	if err := common.Unmarshal(plaintext, &backup); err != nil {
		return nil, fmt.Errorf("gist 备份不是合法的配置备份 JSON：%w", err)
	}
	if backup.Format != model.ConfigBackupFormat {
		return nil, fmt.Errorf("不支持的配置备份格式：%s", backup.Format)
	}
	if backup.Version != model.ConfigBackupVersion {
		return nil, fmt.Errorf("不支持的配置备份版本：%d", backup.Version)
	}
	hash, err := ContentHash(plaintext)
	if err != nil {
		return nil, fmt.Errorf("计算 gist 备份内容哈希失败：%w", err)
	}
	return &FetchedBackup{
		Backup:          backup,
		ContentHash:     hash,
		HashMatchesLast: LastContentHash() != "" && hash == LastContentHash(),
		CommitSHA:       commitSHA,
	}, nil
}
