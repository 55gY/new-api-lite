package gistbackup_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/55gY/new-api-lite/service/gistbackup"
)

// fakeGistAPI 记录每一次创建/更新调用，错误行为由 errFunc 决定。
type fakeGistAPI struct {
	mu              sync.Mutex
	creates         int
	updates         int
	updateGistID    string
	createFilenames []string
	contents        []string
	attemptTimes    []time.Time
	errFunc         func(call int) error
}

func (f *fakeGistAPI) CreateGist(ctx context.Context, filename, content string) (string, string, error) {
	return f.record("create", "", filename, content)
}

func (f *fakeGistAPI) UpdateGist(ctx context.Context, gistID, filename, content string) (string, error) {
	_, sha, err := f.record("update", gistID, filename, content)
	return sha, err
}

func (f *fakeGistAPI) record(op, gistID, filename, content string) (string, string, error) {
	f.mu.Lock()
	f.attemptTimes = append(f.attemptTimes, time.Now())
	call := f.creates + f.updates
	if op == "create" {
		f.creates++
		f.createFilenames = append(f.createFilenames, filename)
	} else {
		f.updates++
		f.updateGistID = gistID
	}
	f.contents = append(f.contents, content)
	errFunc := f.errFunc
	// 先放锁再调 errFunc：errFunc 可能阻塞（如模拟网络耗时），
	// 持锁调它会让 calls()/attemptTimes 的读方死锁。
	f.mu.Unlock()
	if errFunc != nil {
		if err := errFunc(call); err != nil {
			return "", "", err
		}
	}
	return "new-gist-id", "commit-sha", nil
}

func (f *fakeGistAPI) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.creates + f.updates
}

// fakeStateStore 是内存里的备份状态（enabled/gist id/上次哈希），
// 模拟 options 表的读写，供触发器测试注入。
type fakeStateStore struct {
	mu             sync.Mutex
	state          gistbackup.BackupState
	saves          int
	failureRecords []string
}

func (s *fakeStateStore) read() gistbackup.BackupState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *fakeStateStore) save(gistID, hash string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.GistID = gistID
	s.state.LastContentHash = hash
	s.saves++
	return nil
}

func (s *fakeStateStore) recordFailure(err error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failureRecords = append(s.failureRecords, err.Error())
	return nil
}

// fakeLogger 收集结构化日志，供测试断言“记了什么、没记什么”。
type fakeLogger struct {
	mu     sync.Mutex
	infos  []string
	errors []string
}

func (l *fakeLogger) info(msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.infos = append(l.infos, msg)
}

func (l *fakeLogger) errorf(msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.errors = append(l.errors, msg)
}

func (l *fakeLogger) joinedErrors() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.errors, "\n")
}

func (l *fakeLogger) joinedInfos() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.infos, "\n")
}

func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("超时等待 %s", what)
}

// withTestKeyFile 给测试准备临时数据库目录与真实密钥文件：触发器的
// 加密与本地副本走真实链路（只注入 builder/client/状态），
// 同时避免副本写到默认相对目录。缺密钥的测试不要调它。
func withTestKeyFile(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))
	id := newTestIdentity(t)
	content := "# public key: " + id.Recipient().String() + "\n" + id.String() + "\n"
	if err := gistbackup.WriteKeyFile([]byte(content)); err != nil {
		t.Fatalf("写测试密钥文件失败：%v", err)
	}
}

func newTestScheduler(t *testing.T, api *fakeGistAPI, store *fakeStateStore, logger *fakeLogger, builder func() ([]byte, error)) *gistbackup.Scheduler {
	t.Helper()
	s := gistbackup.NewScheduler(gistbackup.SchedulerConfig{
		Debounce:      20 * time.Millisecond,
		Retry:         gistbackup.RetryPolicy{Delays: []time.Duration{10 * time.Millisecond, 20 * time.Millisecond}, MaxElapsed: 150 * time.Millisecond},
		BuildBackup:   builder,
		NewClient:     func() (gistbackup.GistAPI, error) { return api, nil },
		ReadState:     store.read,
		SaveState:     store.save,
		RecordFailure: store.recordFailure,
		Log:           logger.info,
		LogError:      logger.errorf,
	})
	t.Cleanup(s.Stop)
	return s
}

func fixedBuilder(json string) func() ([]byte, error) {
	return func() ([]byte, error) { return []byte(json), nil }
}

func TestSchedulerDebounceCoalesces(t *testing.T) {
	withTestKeyFile(t)
	api := &fakeGistAPI{}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: true}}
	logger := &fakeLogger{}
	s := newTestScheduler(t, api, store, logger, fixedBuilder(`{"format":"new-api-lite.config-backup","version":1,"created_at":"2026-12-02T00:00:00Z","options":{"SystemName":"x"}}`))

	// 前端逐 key 保存会连调多次触发器：3 次 Schedule 必须合并成 1 次上传。
	s.Schedule("option:SystemName")
	s.Schedule("option:SystemName")
	s.Schedule("option:SystemName")

	waitFor(t, 2*time.Second, "1 次上传", func() bool { return api.calls() == 1 })
	time.Sleep(100 * time.Millisecond)
	if got := api.calls(); got != 1 {
		t.Fatalf("防抖后上传了 %d 次，想要 1 次", got)
	}
	if store.saves != 1 {
		t.Fatalf("成功后状态保存了 %d 次，想要 1 次", store.saves)
	}
	if !strings.Contains(logger.joinedInfos(), "commit-sha") {
		t.Fatalf("成功日志里没有 gist commit sha：%q", logger.joinedInfos())
	}
}

func TestSchedulerDedupSkipsUnchanged(t *testing.T) {
	withTestKeyFile(t)
	api := &fakeGistAPI{}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: true}}
	logger := &fakeLogger{}
	s := newTestScheduler(t, api, store, logger, fixedBuilder(`{"format":"new-api-lite.config-backup","version":1,"created_at":"2026-12-02T00:00:00Z","options":{"SystemName":"x"}}`))

	s.Schedule("option:SystemName")
	waitFor(t, 2*time.Second, "首次上传", func() bool { return api.calls() == 1 })

	// 内容没变时再触发也不上传。
	s.Schedule("option:SystemName")
	time.Sleep(150 * time.Millisecond)
	if got := api.calls(); got != 1 {
		t.Fatalf("内容无变化时又上传了，总计 %d 次，想要 1 次", got)
	}
	if !strings.Contains(logger.joinedInfos(), "跳过") {
		t.Fatalf("去重跳过时没有记日志：%q", logger.joinedInfos())
	}
}

func TestSchedulerDedupIgnoresCreatedAt(t *testing.T) {
	withTestKeyFile(t)
	api := &fakeGistAPI{}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: true}}
	logger := &fakeLogger{}
	createdAt := "2026-12-02T00:00:00Z"
	builder := func() ([]byte, error) {
		// 每次构建的 created_at 都变、实质内容不变：去重必须仍生效。
		createdAt = "2026-12-02T00:00:01Z"
		return []byte(`{"format":"new-api-lite.config-backup","version":1,"created_at":"` + createdAt + `","options":{"SystemName":"x"}}`), nil
	}
	s := newTestScheduler(t, api, store, logger, builder)

	s.Schedule("option:SystemName")
	waitFor(t, 2*time.Second, "首次上传", func() bool { return api.calls() == 1 })

	s.Schedule("option:SystemName")
	time.Sleep(150 * time.Millisecond)
	if got := api.calls(); got != 1 {
		t.Fatalf("仅 created_at 变化时又上传了，总计 %d 次，想要 1 次（created_at 不得算进哈希）", got)
	}
}

func TestSchedulerScheduleNeverBlocks(t *testing.T) {
	withTestKeyFile(t)
	release := make(chan struct{})
	api := &fakeGistAPI{errFunc: func(call int) error {
		<-release // 第一次上传卡住，模拟 gist 网络耗时。
		return errors.New("boom")
	}}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: true}}
	logger := &fakeLogger{}
	s := newTestScheduler(t, api, store, logger, fixedBuilder(`{"format":"x","version":1,"options":{}}`))

	s.Schedule("option:A")
	// 等上传真正开始（卡在网络里），再触发一次：Schedule 必须立即返回，
	// 绝不能被备份拖住，更不能死锁。
	waitFor(t, 2*time.Second, "上传开始", func() bool { return api.calls() == 1 })
	start := time.Now()
	s.Schedule("option:B")
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("备份进行中时 Schedule 耗时 %v，想要 <200ms（绝不阻塞保存接口）", elapsed)
	}
	close(release)
}

func TestSchedulerRetriesThenGivesUp(t *testing.T) {
	withTestKeyFile(t)
	api := &fakeGistAPI{errFunc: func(call int) error { return errors.New("dial tcp: connection refused") }}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: true}}
	logger := &fakeLogger{}
	s := newTestScheduler(t, api, store, logger, fixedBuilder(`{"format":"x","version":1,"options":{}}`))

	s.Schedule("option:A")
	// 退避 10ms→20ms→20ms…，上限 150ms 后必须停 retry 并记醒目日志。
	waitFor(t, 2*time.Second, "停止重试日志", func() bool {
		return strings.Contains(logger.joinedErrors(), "停止重试")
	})
	callsAfterGiveUp := api.calls()
	if callsAfterGiveUp < 2 {
		t.Fatalf("停止重试前只尝试了 %d 次，想要至少 2 次", callsAfterGiveUp)
	}
	time.Sleep(300 * time.Millisecond)
	if got := api.calls(); got != callsAfterGiveUp {
		t.Fatalf("停止重试后又尝试了 %d 次，想要停在 %d 次", got, callsAfterGiveUp)
	}
	if len(store.failureRecords) == 0 {
		t.Fatal("失败时没有记录失败状态")
	}
}

func TestSchedulerRetryAfterRespected(t *testing.T) {
	withTestKeyFile(t)
	api := &fakeGistAPI{errFunc: func(call int) error {
		if call == 0 {
			return &gistbackup.ClientError{StatusCode: 429, RetryAfter: 60 * time.Millisecond}
		}
		return nil
	}}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: true}}
	logger := &fakeLogger{}
	// 策略最长一级 100ms（大于 60ms 的 Retry-After），避免封顶干扰断言。
	s := gistbackup.NewScheduler(gistbackup.SchedulerConfig{
		Debounce:      20 * time.Millisecond,
		Retry:         gistbackup.RetryPolicy{Delays: []time.Duration{10 * time.Millisecond, 100 * time.Millisecond}, MaxElapsed: 500 * time.Millisecond},
		BuildBackup:   fixedBuilder(`{"format":"x","version":1,"options":{}}`),
		NewClient:     func() (gistbackup.GistAPI, error) { return api, nil },
		ReadState:     store.read,
		SaveState:     store.save,
		RecordFailure: store.recordFailure,
		Log:           logger.info,
		LogError:      logger.errorf,
	})
	t.Cleanup(s.Stop)

	s.Schedule("option:A")
	waitFor(t, 2*time.Second, "第 2 次尝试", func() bool { return api.calls() == 2 })
	api.mu.Lock()
	gap := api.attemptTimes[1].Sub(api.attemptTimes[0])
	api.mu.Unlock()
	if gap < 50*time.Millisecond {
		t.Fatalf("429 后两次尝试间隔 %v，想要 ≥50ms（须按 Retry-After 退避）", gap)
	}
	waitFor(t, 2*time.Second, "成功日志", func() bool {
		return strings.Contains(logger.joinedInfos(), "备份成功")
	})
}

func TestSchedulerNonRetryableErrorStopsImmediately(t *testing.T) {
	withTestKeyFile(t)
	api := &fakeGistAPI{errFunc: func(call int) error {
		return &gistbackup.ClientError{StatusCode: 401, Message: "Bad credentials"}
	}}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: true}}
	logger := &fakeLogger{}
	s := newTestScheduler(t, api, store, logger, fixedBuilder(`{"format":"x","version":1,"options":{}}`))

	s.Schedule("option:A")
	waitFor(t, 2*time.Second, "首次尝试", func() bool { return api.calls() == 1 })
	time.Sleep(200 * time.Millisecond)
	if got := api.calls(); got != 1 {
		t.Fatalf("401 不可重试错误又尝试了，总计 %d 次，想要 1 次", got)
	}
	if strings.Contains(logger.joinedErrors(), "停止重试") {
		t.Fatalf("401 不应走“达上限停止重试”分支：%q", logger.joinedErrors())
	}
}

func TestSchedulerDisabledSkips(t *testing.T) {
	api := &fakeGistAPI{}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: false}}
	logger := &fakeLogger{}
	s := newTestScheduler(t, api, store, logger, fixedBuilder(`{"format":"x","version":1,"options":{}}`))

	s.Schedule("option:A")
	time.Sleep(150 * time.Millisecond)
	if got := api.calls(); got != 0 {
		t.Fatalf("未启用时上传了 %d 次，想要 0 次", got)
	}
}

func TestSchedulerUpdateUsesExistingGistID(t *testing.T) {
	withTestKeyFile(t)
	api := &fakeGistAPI{}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: true, GistID: "g123"}}
	logger := &fakeLogger{}
	s := newTestScheduler(t, api, store, logger, fixedBuilder(`{"format":"x","version":1,"options":{"SystemName":"y"}}`))

	s.Schedule("channel:add")
	waitFor(t, 2*time.Second, "更新调用", func() bool { return api.calls() == 1 })
	if api.creates != 0 || api.updates != 1 {
		t.Fatalf("已有 gist id 时 create=%d update=%d，想要 0/1", api.creates, api.updates)
	}
	if api.updateGistID != "g123" {
		t.Fatalf("更新用的 gist id 为 %q，想要 g123", api.updateGistID)
	}
	if store.state.GistID != "g123" {
		t.Fatalf("更新后状态里的 gist id 为 %q，想要 g123", store.state.GistID)
	}
}

func TestSchedulerWritesLocalCopyBeforePush(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))

	// 真实密钥文件 + 真实加密链路：副本必须是能解密的密文。
	id := newTestIdentity(t)
	content := "# public key: " + id.Recipient().String() + "\n" + id.String() + "\n"
	if err := gistbackup.WriteKeyFile([]byte(content)); err != nil {
		t.Fatalf("写测试密钥文件失败：%v", err)
	}

	api := &fakeGistAPI{}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: true}}
	logger := &fakeLogger{}
	plaintext := `{"format":"new-api-lite.config-backup","version":1,"created_at":"2026-12-02T00:00:00Z","options":{"SystemName":"local-copy"}}`
	s := newTestScheduler(t, api, store, logger, fixedBuilder(plaintext))

	s.Schedule("option:SystemName")
	waitFor(t, 2*time.Second, "上传完成", func() bool { return api.calls() == 1 })

	entries, err := os.ReadDir(gistbackup.BackupDir())
	if err != nil {
		t.Fatalf("读副本目录失败：%v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("副本目录里有 %d 个文件，想要 1 个", len(entries))
	}
	ciphertext, err := os.ReadFile(filepath.Join(gistbackup.BackupDir(), entries[0].Name()))
	if err != nil {
		t.Fatalf("读副本失败：%v", err)
	}
	// 副本内容必须与推上 gist 的密文一致，且能用密钥解开。
	if len(api.contents) != 1 || api.contents[0] != string(ciphertext) {
		t.Fatal("本地副本内容与推送的密文不一致")
	}
	decrypted, err := gistbackup.Decrypt(string(ciphertext), id)
	if err != nil {
		t.Fatalf("本地副本解密失败：%v", err)
	}
	if string(decrypted) != plaintext {
		t.Fatalf("本地副本解密后为 %q，想要 %q", string(decrypted), plaintext)
	}
}

func TestSchedulerMissingKeySkipsUpload(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))

	api := &fakeGistAPI{}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: true}}
	logger := &fakeLogger{}
	s := newTestScheduler(t, api, store, logger, fixedBuilder(`{"format":"x","version":1,"options":{}}`))

	s.Schedule("option:A")
	time.Sleep(150 * time.Millisecond)
	if got := api.calls(); got != 0 {
		t.Fatalf("无密钥文件时上传了 %d 次，想要 0 次", got)
	}
	if !strings.Contains(logger.joinedErrors(), "密钥") {
		t.Fatalf("无密钥文件时错误日志没提密钥：%q", logger.joinedErrors())
	}
}

func TestSchedulerMissingPATSkipsUpload(t *testing.T) {
	dir := t.TempDir()
	withSQLitePath(t, filepath.Join(dir, "one-api.db"))

	// 有密钥文件、无 PAT 文件：用默认 NewClient（真实读 PAT 文件）。
	id := newTestIdentity(t)
	content := "# public key: " + id.Recipient().String() + "\n" + id.String() + "\n"
	if err := gistbackup.WriteKeyFile([]byte(content)); err != nil {
		t.Fatalf("写测试密钥文件失败：%v", err)
	}

	api := &fakeGistAPI{}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: true}}
	logger := &fakeLogger{}
	s := gistbackup.NewScheduler(gistbackup.SchedulerConfig{
		Debounce:      20 * time.Millisecond,
		Retry:         gistbackup.RetryPolicy{Delays: []time.Duration{10 * time.Millisecond}, MaxElapsed: 50 * time.Millisecond},
		BuildBackup:   fixedBuilder(`{"format":"x","version":1,"options":{}}`),
		ReadState:     store.read,
		SaveState:     store.save,
		RecordFailure: store.recordFailure,
		Log:           logger.info,
		LogError:      logger.errorf,
	})
	t.Cleanup(s.Stop)

	s.Schedule("option:A")
	time.Sleep(200 * time.Millisecond)
	if got := api.calls(); got != 0 {
		t.Fatalf("无 PAT 文件时上传了 %d 次，想要 0 次", got)
	}
	if !strings.Contains(logger.joinedErrors(), "PAT") {
		t.Fatalf("无 PAT 文件时错误日志没提 PAT：%q", logger.joinedErrors())
	}
}

func TestSchedulerLogsContainNoSecrets(t *testing.T) {
	withTestKeyFile(t)
	api := &fakeGistAPI{}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: true}}
	logger := &fakeLogger{}
	// 备份内容里含渠道 key 明文与 sk- token：日志里绝不能出现。
	plaintext := `{"format":"x","version":1,"options":{"SystemName":"s"},"channels":{"channels":[{"key":"sk-upstream-secret-123","name":"c"}]}}`
	s := newTestScheduler(t, api, store, logger, fixedBuilder(plaintext))

	s.Schedule("option:A")
	waitFor(t, 2*time.Second, "上传完成", func() bool { return api.calls() == 1 })
	time.Sleep(100 * time.Millisecond)

	allLogs := logger.joinedInfos() + "\n" + logger.joinedErrors()
	for _, secret := range []string{"sk-upstream-secret-123", "sk-", "SystemName", "channels"} {
		if strings.Contains(allLogs, secret) {
			t.Fatalf("日志里出现了不应出现的内容 %q：\n%s", secret, allLogs)
		}
	}
	if !strings.Contains(allLogs, "hash=") || !strings.Contains(allLogs, "gist_commit=") {
		t.Fatalf("成功日志缺少哈希或 commit sha：\n%s", allLogs)
	}
}

func TestRetryPolicyDelay(t *testing.T) {
	p := gistbackup.DefaultRetryPolicy()
	if got := p.Delay(0, 0); got != time.Minute {
		t.Fatalf("第 0 次退避为 %v，想要 1 分钟", got)
	}
	if got := p.Delay(1, 0); got != 5*time.Minute {
		t.Fatalf("第 1 次退避为 %v，想要 5 分钟", got)
	}
	if got := p.Delay(2, 0); got != 30*time.Minute {
		t.Fatalf("第 2 次退避为 %v，想要 30 分钟", got)
	}
	if got := p.Delay(3, 0); got != 2*time.Hour {
		t.Fatalf("第 3 次退避为 %v，想要 2 小时", got)
	}
	if got := p.Delay(9, 0); got != 2*time.Hour {
		t.Fatalf("超纲次数退避为 %v，想要封顶 2 小时", got)
	}
	if p.MaxElapsed != 24*time.Hour {
		t.Fatalf("重试总上限为 %v，想要 24 小时", p.MaxElapsed)
	}
	// 服务端给了 Retry-After 时优先用它，但不超过最长一级。
	if got := p.Delay(0, 90*time.Second); got != 90*time.Second {
		t.Fatalf("Retry-After 90s 时退避为 %v，想要 90s", got)
	}
	if got := p.Delay(0, 48*time.Hour); got != 2*time.Hour {
		t.Fatalf("Retry-After 48h 时退避为 %v，想要封顶 2 小时", got)
	}
}

var errTestClient = fmt.Errorf("test client error")

func TestSchedulerBuildFailureDoesNotRetry(t *testing.T) {
	// 先备好密钥文件：备份流程先验密钥再构建备份，缺密钥时测不到构建失败。
	withTestKeyFile(t)
	api := &fakeGistAPI{}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: true}}
	logger := &fakeLogger{}
	s := newTestScheduler(t, api, store, logger, func() ([]byte, error) {
		return nil, errTestClient
	})

	s.Schedule("option:A")
	time.Sleep(200 * time.Millisecond)
	if got := api.calls(); got != 0 {
		t.Fatalf("构建备份失败时上传了 %d 次，想要 0 次", got)
	}
	if !strings.Contains(logger.joinedErrors(), "构建配置备份失败") {
		t.Fatalf("构建失败时没有记错误日志：%q", logger.joinedErrors())
	}
}

// TestSchedulerUpdate404RecreatesGist：已绑定的 gist 在 GitHub 上被删了，
// 更新撞 404 时应丢弃失效 id、重建一个新 gist，本次备份照常完成。
func TestSchedulerUpdate404RecreatesGist(t *testing.T) {
	withTestKeyFile(t)
	api := &fakeGistAPI{errFunc: func(call int) error {
		if call == 0 {
			// 第一次更新撞上已删 gist 的 404。
			return &gistbackup.ClientError{StatusCode: 404, Message: "Not Found"}
		}
		return nil
	}}
	store := &fakeStateStore{state: gistbackup.BackupState{Enabled: true, GistID: "old-dead-gist"}}
	logger := &fakeLogger{}
	s := newTestScheduler(t, api, store, logger, fixedBuilder(`{"format":"x","version":1,"options":{"SystemName":"y"}}`))

	s.Schedule("channel:add")
	waitFor(t, 2*time.Second, "重建调用", func() bool { return api.calls() == 2 })
	if api.creates != 1 || api.updates != 1 {
		t.Fatalf("404 后 create=%d update=%d，想要 1/1", api.creates, api.updates)
	}
	if api.updateGistID != "old-dead-gist" {
		t.Fatalf("更新用的 gist id 为 %q，想要 old-dead-gist", api.updateGistID)
	}
	if len(api.createFilenames) != 1 || api.createFilenames[0] != gistbackup.BackupFileName {
		t.Fatalf("重建用的文件名为 %v，想要 [%s]", api.createFilenames, gistbackup.BackupFileName)
	}
	if store.state.GistID != "new-gist-id" {
		t.Fatalf("重建后状态里的 gist id 为 %q，想要 new-gist-id", store.state.GistID)
	}
	if !strings.Contains(logger.joinedInfos(), "重建新 gist") {
		t.Fatalf("重建日志缺失，infos=%q", logger.joinedInfos())
	}
	if len(store.failureRecords) != 0 {
		t.Fatalf("重建成功不应记失败，failureRecords=%v", store.failureRecords)
	}
}
