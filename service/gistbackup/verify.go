package gistbackup

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/55gY/new-api-lite/common"
	"github.com/bytedance/gopkg/util/gopool"
)

// 每日校验任务（Phase 4）：每天一次拉 gist 密文做解密校验 + 哈希比对，
// 不一致时记醒目告警日志。只读 gist，不写 options、不推新备份；
// 与主线自动备份不冲突——校验失败不触发重试、不影响保存接口。
//
// 启动入口参照 main.go 现有任务（StartCodexCredentialAutoRefreshTask
// 模式）：sync.Once + 仅主节点 + goroutine 里 ticker 驱动，启动时先跑一次。

// 每日校验间隔：24 小时。环境变量
// GIST_BACKUP_DAILY_VERIFY_TASK_ENABLED=false 可停用（默认启用）。
const dailyVerifyInterval = 24 * time.Hour

// VerifyStatus 是单次每日校验的结果分类。
type VerifyStatus string

const (
	// VerifyOK 是校验通过：解密成功且哈希与本地记录一致（或本地尚无记录）。
	VerifyOK VerifyStatus = "ok"
	// VerifySkipped 是跳过：未启用、尚未绑定 gist、或 PAT/密钥未配置。
	VerifySkipped VerifyStatus = "skipped"
	// VerifyHashMismatch 是 gist 上的备份哈希与本地上次成功备份不一致。
	VerifyHashMismatch VerifyStatus = "hash_mismatch"
	// VerifyDecryptFailed 是 gist 上的密文解密或格式校验失败。
	VerifyDecryptFailed VerifyStatus = "decrypt_failed"
	// VerifyFetchFailed 是拉取 gist 失败（网络、限流、服务端错误等）。
	VerifyFetchFailed VerifyStatus = "fetch_failed"
	// VerifyGistDeleted 是绑定的 gist 已在 GitHub 删除，需手动备份重建。
	VerifyGistDeleted VerifyStatus = "gist_deleted"
)

// VerifyResult 是单次每日校验的结果。
type VerifyResult struct {
	Status VerifyStatus
	// ContentHash 是 gist 上备份解密后的内容哈希（取回失败时为空）。
	ContentHash string
	// CommitSHA 是 gist 上该文件的最新 commit sha（取回失败时为空）。
	CommitSHA string
	// Err 是导致非通过结果的原始错误（通过/跳过时为 nil）。
	Err error
}

// VerifyConfig 是每日校验的可注入配置；留空的项由 VerifyOnce
// 填生产默认值，测试可逐项替换。
type VerifyConfig struct {
	// Fetch 拉取并校验 gist 备份（默认 FetchBackup）。
	Fetch func(ctx context.Context) (*FetchedBackup, error)
	// ReadState 读当前备份状态（默认 ReadBackupState）。
	ReadState StateReader
	// Log/LogError 是日志出口（默认 common.SysLog/SysError 加前缀）。
	Log      func(msg string)
	LogError func(msg string)
}

func (c VerifyConfig) withDefaults() VerifyConfig {
	if c.Fetch == nil {
		c.Fetch = FetchBackup
	}
	if c.ReadState == nil {
		c.ReadState = ReadBackupState
	}
	if c.Log == nil {
		c.Log = func(msg string) { common.SysLog("[gist-backup] " + msg) }
	}
	if c.LogError == nil {
		c.LogError = func(msg string) { common.SysError("[gist-backup] " + msg) }
	}
	return c
}

// VerifyOnce 执行一次每日校验：拉 gist 密文做解密校验 + 哈希比对。
// 校验只记日志与返回结果，不写 options、不推备份、不重试。
// 日志里只出现内容哈希与 commit sha，不含密钥、PAT、渠道 key、备份内容。
func VerifyOnce(ctx context.Context, cfg VerifyConfig) VerifyResult {
	cfg = cfg.withDefaults()
	state := cfg.ReadState()
	if !state.Enabled {
		cfg.Log("每日校验跳过：Gist 加密备份未启用")
		return VerifyResult{Status: VerifySkipped}
	}
	if state.GistID == "" {
		cfg.Log("每日校验跳过：尚未绑定 gist")
		return VerifyResult{Status: VerifySkipped}
	}
	fetched, err := cfg.Fetch(ctx)
	if err != nil {
		return classifyVerifyFetchError(cfg, err)
	}
	if state.LastContentHash != "" && fetched.ContentHash != state.LastContentHash {
		cfg.LogError(fmt.Sprintf("[Gist 备份校验告警] gist 上的备份内容哈希与本地上次成功备份不一致：gist_hash=%s 本地_hash=%s commit=%s，gist 上的备份可能不是最新一份或已被外部改动，请核查 gist 内容与最近的备份记录", fetched.ContentHash, state.LastContentHash, fetched.CommitSHA))
		return VerifyResult{Status: VerifyHashMismatch, ContentHash: fetched.ContentHash, CommitSHA: fetched.CommitSHA}
	}
	cfg.Log(fmt.Sprintf("每日校验通过 hash=%s commit=%s", fetched.ContentHash, fetched.CommitSHA))
	return VerifyResult{Status: VerifyOK, ContentHash: fetched.ContentHash, CommitSHA: fetched.CommitSHA}
}

// classifyVerifyFetchError 把一次拉取失败归类：未配置（PAT/密钥缺失）
// 只算跳过；解密或格式校验失败是醒目告警；其余（网络/限流/服务端
// 错误）记一条错误日志。归类只看错误文案里的固定短语，不回显密文。
func classifyVerifyFetchError(cfg VerifyConfig, err error) VerifyResult {
	msg := err.Error()
	switch {
	case errors.Is(err, ErrGistNotFound):
		// 绑定的 gist 已在 GitHub 删除：醒目告警一次，不重试；每日校验每天
		// 提醒一次，直到用户在设置页手动备份重建成功。
		cfg.LogError("[Gist 备份校验告警] 绑定的 gist 已在 GitHub 删除，需在设置页手动备份一次重建新 gist")
		return VerifyResult{Status: VerifyGistDeleted, Err: err}
	case strings.Contains(msg, "PAT") || strings.Contains(msg, "密钥") || strings.Contains(msg, "尚未绑定 gist"):
		cfg.Log(fmt.Sprintf("每日校验跳过：备份未配齐（%s），请先在设置页完成 PAT 与密钥配置", msg))
		return VerifyResult{Status: VerifySkipped, Err: err}
	case strings.Contains(msg, "解密") || strings.Contains(msg, "age 格式") || strings.Contains(msg, "配置备份格式") || strings.Contains(msg, "配置备份版本") || strings.Contains(msg, "配置备份 JSON"):
		cfg.LogError(fmt.Sprintf("[Gist 备份校验告警] gist 上的备份解密或格式校验失败：%s，备份可能已损坏、密钥不对或内容被改动，请检查密钥文件与 gist 内容", msg))
		return VerifyResult{Status: VerifyDecryptFailed, Err: err}
	default:
		cfg.LogError(fmt.Sprintf("每日校验拉取 gist 备份失败：%s", msg))
		return VerifyResult{Status: VerifyFetchFailed, Err: err}
	}
}

var (
	dailyVerifyTaskOnce sync.Once
	dailyVerifyRunning  atomic.Bool
)

// StartDailyVerifyTask 启动每日校验任务：每天一次执行 VerifyOnce。
// 参照 StartCodexCredentialAutoRefreshTask 的模式：只跑一次注册、
// 仅主节点执行、启动时先跑一次、之后每 24 小时跑一次。
func StartDailyVerifyTask() {
	dailyVerifyTaskOnce.Do(func() {
		if !common.IsMasterNode {
			return
		}
		if !common.GetEnvOrDefaultBool("GIST_BACKUP_DAILY_VERIFY_TASK_ENABLED", true) {
			common.SysLog("gist backup daily verify task disabled by GIST_BACKUP_DAILY_VERIFY_TASK_ENABLED")
			return
		}
		gopool.Go(func() {
			common.SysLog(fmt.Sprintf("gist backup daily verify task started: interval=%s", dailyVerifyInterval))
			runDailyVerifyOnce()
			ticker := time.NewTicker(dailyVerifyInterval)
			defer ticker.Stop()
			for range ticker.C {
				runDailyVerifyOnce()
			}
		})
	})
}

// runDailyVerifyOnce 执行一次每日校验，同一时间只跑一份；
// 超时 2 分钟，避免一次挂住的网络请求拖住后续周期。
func runDailyVerifyOnce() {
	if !dailyVerifyRunning.CompareAndSwap(false, true) {
		return
	}
	defer dailyVerifyRunning.Store(false)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	VerifyOnce(ctx, VerifyConfig{})
}
