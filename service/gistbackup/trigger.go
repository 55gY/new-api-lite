package gistbackup

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/model"
)

// 统一触发器（Phase 2）：配置保存成功后由各埋点调 Schedule(reason)，
// 后台异步执行一次加密备份，绝不阻塞保存接口、失败绝不让保存报错。
//
// 	BuildConfigurationBackup（全量 9 类）→ 内容哈希去重 → age 加密
// 	→ 上传前检查 → 写本地加密副本 → PATCH/POST 到 secret gist
//
// 防抖：窗口内多次触发合并为一次；重试：指数退避，24 小时后停 retry。

// GistAPI 是触发器对 gist 客户端的最小接口，便于测试注入 fake。
type GistAPI interface {
	CreateGist(ctx context.Context, filename, content string) (gistID, commitSHA string, err error)
	UpdateGist(ctx context.Context, gistID, filename, content string) (commitSHA string, err error)
}

// BackupBuilder 构建一次备份的 JSON（默认 DefaultBackupBuilder）。
type BackupBuilder func() ([]byte, error)

// StateReader 读当前备份状态（默认 ReadBackupState）。
type StateReader func() BackupState

// StateSaver 保存一次成功备份的结果（默认 SaveBackupState）。
type StateSaver func(gistID, contentHash string, successAt time.Time) error

// FailureRecorder 记录一次失败（默认 SaveBackupFailure）。
type FailureRecorder func(err error) error

// RetryPolicy 是失败重试策略：指数退避 + 总上限。
type RetryPolicy struct {
	// Delays 是各级退避时长（默认 1 分钟→5 分钟→30 分钟→2 小时）；
	// 用完后一直用最后一级。
	Delays []time.Duration
	// MaxElapsed 是从首次失败起算的总重试上限（默认 24 小时），
	// 到达后记醒目日志并停 retry。
	MaxElapsed time.Duration
}

// DefaultRetryPolicy 返回计划定的默认重试策略。
func DefaultRetryPolicy() RetryPolicy {
	return RetryPolicy{
		Delays:     []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour},
		MaxElapsed: 24 * time.Hour,
	}
}

// Delay 返回第 attempt 次失败（attempt 从 0 计）后的退避时长；
// 服务端给了 Retry-After 时优先用它，但单次不超过最长一级（2 小时）。
func (p RetryPolicy) Delay(attempt int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		if max := p.Delays[len(p.Delays)-1]; retryAfter > max {
			return max
		}
		return retryAfter
	}
	if attempt < len(p.Delays) {
		return p.Delays[attempt]
	}
	return p.Delays[len(p.Delays)-1]
}

// SchedulerConfig 是触发器的可注入配置；留空的项由 NewScheduler
// 填生产默认值，测试可逐项替换。
type SchedulerConfig struct {
	// Debounce 是防抖窗口（默认 10 秒，计划要求 5–30 秒）。
	Debounce time.Duration
	Retry    RetryPolicy
	// BuildBackup/NewClient/ReadState/SaveState/RecordFailure 均为可注入依赖。
	BuildBackup   BackupBuilder
	NewClient     func() (GistAPI, error)
	ReadState     StateReader
	SaveState     StateSaver
	RecordFailure FailureRecorder
	// Log/LogError 是结构化日志出口（默认 common.SysLog/SysError 加前缀）。
	Log      func(msg string)
	LogError func(msg string)
}

// Scheduler 是统一触发器：Schedule 只改状态、绝不阻塞；
// 真正的备份在防抖定时器或重试定时器回调里执行。
type Scheduler struct {
	cfg SchedulerConfig

	mu            sync.Mutex
	pending       bool
	reason        string
	debounceTimer *time.Timer
	retryTimer    *time.Timer
	retryAttempt  int
	retryStart    time.Time
	running       bool
	stopped       bool
}

// NewScheduler 按配置建触发器，空项填生产默认值。
func NewScheduler(cfg SchedulerConfig) *Scheduler {
	if cfg.Debounce <= 0 {
		cfg.Debounce = 10 * time.Second
	}
	if len(cfg.Retry.Delays) == 0 {
		cfg.Retry = DefaultRetryPolicy()
	}
	if cfg.Retry.MaxElapsed <= 0 {
		cfg.Retry.MaxElapsed = 24 * time.Hour
	}
	if cfg.BuildBackup == nil {
		cfg.BuildBackup = DefaultBackupBuilder
	}
	if cfg.NewClient == nil {
		cfg.NewClient = defaultNewClient
	}
	if cfg.ReadState == nil {
		cfg.ReadState = ReadBackupState
	}
	if cfg.SaveState == nil {
		cfg.SaveState = SaveBackupState
	}
	if cfg.RecordFailure == nil {
		cfg.RecordFailure = SaveBackupFailure
	}
	if cfg.Log == nil {
		cfg.Log = func(msg string) { common.SysLog("[gist-backup] " + msg) }
	}
	if cfg.LogError == nil {
		cfg.LogError = func(msg string) { common.SysError("[gist-backup] " + msg) }
	}
	return &Scheduler{cfg: cfg}
}

func defaultNewClient() (GistAPI, error) {
	pat, err := LoadPAT()
	if err != nil {
		return nil, err
	}
	return NewClient(pat), nil
}

// defaultScheduler 是生产用的全局触发器；model 埋点与各 controller
// 调包级 Schedule 即可，不用自己持有实例。
var defaultScheduler = NewScheduler(SchedulerConfig{})

// Schedule 是统一触发器入口：只记一次待执行请求并（按需）启动防抖
// 定时器，立即返回，绝不阻塞调用方、绝不因备份失败而报错。
// reason 只进日志（如 option:SystemName、channel:add）。
func Schedule(reason string) {
	defaultScheduler.Schedule(reason)
}

// Schedule 记一次待执行请求：防抖窗口内多次调用合并为一次备份。
func (s *Scheduler) Schedule(reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return
	}
	s.pending = true
	s.reason = reason
	if s.debounceTimer == nil && !s.running {
		s.debounceTimer = time.AfterFunc(s.cfg.Debounce, s.onDebounce)
	}
}

// Stop 停掉触发器（测试清理用）：已排队的防抖/重试不再执行。
func (s *Scheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopped = true
	s.pending = false
	if s.debounceTimer != nil {
		s.debounceTimer.Stop()
		s.debounceTimer = nil
	}
	if s.retryTimer != nil {
		s.retryTimer.Stop()
		s.retryTimer = nil
	}
}

func (s *Scheduler) log(msg string) {
	s.cfg.Log(msg)
}

func (s *Scheduler) logError(msg string) {
	s.cfg.LogError(msg)
}

// onDebounce 是防抖定时器回调：取出待执行请求并执行一次备份。
func (s *Scheduler) onDebounce() {
	s.mu.Lock()
	s.debounceTimer = nil
	if s.stopped || !s.pending {
		s.mu.Unlock()
		return
	}
	s.pending = false
	reason := s.reason
	s.reason = ""
	s.mu.Unlock()
	s.execute(reason)
}

// onRetry 是重试定时器回调：按退避策略再执行一次备份。
func (s *Scheduler) onRetry() {
	s.mu.Lock()
	s.retryTimer = nil
	if s.stopped {
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	s.execute("retry")
}

// execute 执行一次备份并处理重试 bookkeeping。同一时间只跑一份备份；
// 已在跑时后来者只记 pending，跑完后由收尾逻辑再排一次防抖。
func (s *Scheduler) execute(reason string) {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return
	}
	if s.running {
		s.pending = true
		if s.reason == "" {
			s.reason = reason
		}
		s.mu.Unlock()
		return
	}
	s.running = true
	s.mu.Unlock()

	retryable, retryAfter, runErr := s.run(reason)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.running = false
	switch {
	case runErr == nil:
		// 成功：清重试计数，停掉可能挂着的重试定时器。
		s.retryAttempt = 0
		s.stopRetryTimerLocked()
	case retryable:
		if s.retryAttempt == 0 {
			s.retryStart = time.Now()
		}
		delay := s.cfg.Retry.Delay(s.retryAttempt, retryAfter)
		if time.Since(s.retryStart)+delay >= s.cfg.Retry.MaxElapsed {
			s.logError(fmt.Sprintf("备份重试已达 %s 上限，停止重试 reason=%s err=%v，请检查网络与 PAT 后手动触发备份", s.cfg.Retry.MaxElapsed, reason, runErr))
			s.retryAttempt = 0
		} else {
			s.retryAttempt++
			s.logError(fmt.Sprintf("备份失败，将在 %s 后重试（第 %d 次） reason=%s err=%v", delay, s.retryAttempt, reason, runErr))
			s.retryTimer = time.AfterFunc(delay, s.onRetry)
		}
	default:
		// 不可重试的失败（如 401、配置缺失）：不等上限，直接停。
		s.retryAttempt = 0
	}

	if s.pending && s.debounceTimer == nil {
		s.debounceTimer = time.AfterFunc(s.cfg.Debounce, s.onDebounce)
	}
}

func (s *Scheduler) stopRetryTimerLocked() {
	if s.retryTimer != nil {
		s.retryTimer.Stop()
		s.retryTimer = nil
	}
}

// run 是防抖/重试回调的入口：走统一的 runBackup，自动备份受启用开关门控。
func (s *Scheduler) run(reason string) (retryable bool, retryAfter time.Duration, err error) {
	return runBackup(context.Background(), s.cfg, reason, false)
}

// RunNow 同步执行一次备份（设置页“手动立即备份”入口）：跳过启用开关
// 检查，立即返回本次结果；不参与防抖与重试 bookkeeping。
func (s *Scheduler) RunNow(ctx context.Context) error {
	_, _, err := runBackup(ctx, s.cfg, "manual", true)
	return err
}

// BackupNow 用生产默认触发器同步执行一次手动备份。
func BackupNow(ctx context.Context) error {
	return defaultScheduler.RunNow(ctx)
}

// extractBackupSecretFragments 从备份 JSON 里提取真实长密钥片段，供上传前
// 检查比对：channels[].key（长度 ≥ 16 的才有比对意义，短 key 不参与）。
// 解析失败时返回 nil——只影响防泄露检查的第二层，格式检查仍在，不阻断备份。
func extractBackupSecretFragments(backupJSON []byte) []string {
	var backup model.ConfigurationBackup
	if err := common.Unmarshal(backupJSON, &backup); err != nil {
		return nil
	}
	if backup.Channels == nil {
		return nil
	}
	var fragments []string
	for _, ch := range backup.Channels.Channels {
		if len(ch.Key) >= minSecretFragmentLength {
			fragments = append(fragments, ch.Key)
		}
	}
	return fragments
}

// runBackup 执行一次备份全流程，返回（是否可重试、服务端要求的退避时长、错误）。
// force=true 时跳过启用开关检查（手动备份入口）；其余步骤与自动备份完全一致。
// 配置缺失（未启用、无密钥、无 PAT、构建失败）不重试；网络/限流/5xx 可重试。
func runBackup(ctx context.Context, cfg SchedulerConfig, reason string, force bool) (retryable bool, retryAfter time.Duration, err error) {
	state := cfg.ReadState()
	if !force && !state.Enabled {
		return false, 0, nil
	}
	// 先加载密钥再构建备份：无密钥时直接失败，不碰数据库、不碰网络。
	identity, err := LoadIdentity()
	if err != nil {
		cfg.LogError(fmt.Sprintf("加载密钥文件失败 reason=%s err=%v，请先生成或上传密钥文件", reason, err))
		return false, 0, err
	}
	backupJSON, err := cfg.BuildBackup()
	if err != nil {
		cfg.LogError(fmt.Sprintf("构建配置备份失败 reason=%s err=%v", reason, err))
		return false, 0, err
	}
	hash, err := ContentHash(backupJSON)
	if err != nil {
		cfg.LogError(fmt.Sprintf("计算备份内容哈希失败 reason=%s err=%v", reason, err))
		return false, 0, err
	}
	if hash == state.LastContentHash {
		cfg.Log(fmt.Sprintf("内容无变化，跳过上传 reason=%s hash=%s", reason, hash))
		return false, 0, nil
	}
	ciphertext, err := Encrypt(backupJSON, identity.Recipient())
	if err != nil {
		cfg.LogError(fmt.Sprintf("加密备份失败 reason=%s err=%v", reason, err))
		return false, 0, err
	}
	// 上传前检查的第二道：用备份里真实的长密钥片段（渠道 key + 身份私钥）
	// 比对，短模式会误拦所以不在这里出现；提取失败时只用身份片段，
	// 格式检查仍在，不阻断备份。
	fragments := extractBackupSecretFragments(backupJSON)
	fragments = append(fragments, identity.String())
	if err := ValidateBeforeUpload(ciphertext, fragments...); err != nil {
		cfg.LogError(fmt.Sprintf("上传前检查失败 reason=%s err=%v", reason, err))
		return false, 0, err
	}
	// 先写本地加密副本，再推 gist；本地写失败不阻断推送，只记日志。
	if _, err := WriteLocalCopy(ciphertext, hash); err != nil {
		cfg.LogError(fmt.Sprintf("写本地副本失败 reason=%s err=%v", reason, err))
	}
	client, err := cfg.NewClient()
	if err != nil {
		cfg.LogError(fmt.Sprintf("加载 PAT 失败 reason=%s err=%v，请先在服务器上放 PAT 文件", reason, err))
		return false, 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var commitSHA string
	gistID := state.GistID
	if gistID == "" {
		var newID string
		newID, commitSHA, err = client.CreateGist(ctx, BackupFileName, ciphertext)
		if err == nil {
			gistID = newID
		}
	} else {
		commitSHA, err = client.UpdateGist(ctx, gistID, BackupFileName, ciphertext)
		if err != nil && IsNotFound(err) {
			// 原 gist 已在 GitHub 删除：丢弃失效 id，重建一个新 gist，
			// 本次备份照常完成，不用用户手动清 id。
			cfg.Log(fmt.Sprintf("原 gist 已不存在（可能已在 GitHub 删除），重建新 gist reason=%s old_gist_id=%s", reason, gistID))
			var newID string
			newID, commitSHA, err = client.CreateGist(ctx, BackupFileName, ciphertext)
			if err == nil {
				gistID = newID
			}
		}
	}
	if err != nil {
		cfg.LogError(fmt.Sprintf("推送 gist 失败 reason=%s hash=%s err=%v", reason, hash, err))
		if recordErr := cfg.RecordFailure(err); recordErr != nil {
			cfg.LogError(fmt.Sprintf("记录备份失败状态失败 err=%v", recordErr))
		}
		return IsRetryable(err), RetryAfterOf(err), err
	}
	if err := cfg.SaveState(gistID, hash, time.Now()); err != nil {
		cfg.LogError(fmt.Sprintf("保存备份状态失败 reason=%s hash=%s err=%v", reason, hash, err))
	}
	// 结构化日志：只记时间（日志前缀自带）、触发原因、内容哈希、
	// gist commit sha、结果；不记密钥、PAT、渠道 key、备份内容。
	cfg.Log(fmt.Sprintf("备份成功 reason=%s hash=%s gist_id=%s gist_commit=%s", reason, hash, gistID, commitSHA))
	return false, 0, nil
}
