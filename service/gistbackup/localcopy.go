package gistbackup

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// 本地加密副本（Phase 2）：每次备份先把密文写到数据库目录下的
// backups/，再推 gist；本地副本只存密文。保留最近 10 份或 30 天。

const (
	// BackupDirName 是本地副本目录名（在数据库所在目录下）。
	BackupDirName = "backups"
	// localCopyRetentionCount 是本地副本最多保留份数。
	localCopyRetentionCount = 10
	// localCopyRetentionDays 是本地副本最长保留天数。
	localCopyRetentionDays = 30
)

// BackupDir 返回本地副本目录（数据库目录 + backups），不写死绝对路径。
func BackupDir() string {
	return filepath.Join(databaseDir(), BackupDirName)
}

// WriteLocalCopy 把密文写进本地副本，文件名含 UTC 时间戳与内容哈希前缀，
// 权限 0600；写完后做一次轮转（轮转失败不影响本次写入结果）。
func WriteLocalCopy(ciphertext, contentHash string) (string, error) {
	dir := BackupDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("创建本地副本目录失败：%w", err)
	}
	shortHash := contentHash
	if len(shortHash) > 12 {
		shortHash = shortHash[:12]
	}
	name := fmt.Sprintf("%s-%s.age", time.Now().UTC().Format("20060102-150405"), shortHash)
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(ciphertext), 0600); err != nil {
		return "", fmt.Errorf("写本地副本失败：%w", err)
	}
	// 文件已存在时 WriteFile 的 0600 不生效，显式再收紧一次。
	if err := os.Chmod(path, 0600); err != nil {
		return "", fmt.Errorf("设置本地副本权限失败：%w", err)
	}
	// 轮转是尽力而为：失败只影响旧副本清理，不让本次备份失败。
	_ = PruneLocalCopies()
	return path, nil
}

// PruneLocalCopies 清理本地副本：先删 30 天前的，再把总数压到最近 10 份；
// 只处理 *.age 文件，目录里其他文件不动；目录不存在时直接返回 nil。
func PruneLocalCopies() error {
	dir := BackupDir()
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("读取本地副本目录失败：%w", err)
	}
	type candidate struct {
		path    string
		modTime time.Time
	}
	files := make([]candidate, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".age") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, candidate{path: filepath.Join(dir, entry.Name()), modTime: info.ModTime()})
	}
	// 按修改时间升序：最旧的在前，先删。
	sort.Slice(files, func(i, j int) bool { return files[i].modTime.Before(files[j].modTime) })

	cutoff := time.Now().AddDate(0, 0, -localCopyRetentionDays)
	keep := files[:0]
	for _, file := range files {
		if file.modTime.Before(cutoff) {
			_ = os.Remove(file.path)
			continue
		}
		keep = append(keep, file)
	}
	for len(keep) > localCopyRetentionCount {
		_ = os.Remove(keep[0].path)
		keep = keep[1:]
	}
	return nil
}
