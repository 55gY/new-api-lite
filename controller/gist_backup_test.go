package controller

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/model"
	"github.com/55gY/new-api-lite/service/gistbackup"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// withGistBackupTestSQLitePath 把数据库路径指到临时目录（密钥/PAT/本地副本
// 都从这里派生），测完恢复。
func withGistBackupTestSQLitePath(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	old := common.SQLitePath
	common.SQLitePath = filepath.Join(dir, "one-api.db")
	t.Cleanup(func() { common.SQLitePath = old })
}

// setGistBackupTestOptionMap 临时替换内存 OptionMap，测完恢复。
func setGistBackupTestOptionMap(t *testing.T, values map[string]string) {
	t.Helper()
	common.OptionMapRWMutex.Lock()
	old := common.OptionMap
	next := make(map[string]string, len(values))
	for k, v := range values {
		next[k] = v
	}
	common.OptionMap = next
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		common.OptionMap = old
	})
}

// callGistBackupHandler 直接调 handler（鉴权由路由层 RootAuth 负责，
// 见 router 包的整路由测试），返回 recorder。
func callGistBackupHandler(t *testing.T, handler gin.HandlerFunc, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	ctx.Request = httptest.NewRequest(method, "/", reader)
	ctx.Request.Header.Set("Content-Type", "application/json")
	handler(ctx)
	return recorder
}

func parseGistBackupResponse(t *testing.T, recorder *httptest.ResponseRecorder) (success bool, message string, data map[string]any) {
	t.Helper()
	var response struct {
		Success bool           `json:"success"`
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	return response.Success, response.Message, response.Data
}

func newGistBackupTestIdentity(t *testing.T) (*age.X25519Identity, string) {
	t.Helper()
	id, err := age.GenerateX25519Identity()
	require.NoError(t, err)
	content := "# public key: " + id.Recipient().String() + "\n" + id.String() + "\n"
	return id, content
}

func TestGetGistBackupStatus(t *testing.T) {
	withGistBackupTestSQLitePath(t)
	setGistBackupTestOptionMap(t, map[string]string{
		model.GistBackupOptionEnabled:         "true",
		model.GistBackupOptionGistID:          "gist-id-test",
		model.GistBackupOptionLastSuccessAt:   "2026-12-02T00:00:00Z",
		model.GistBackupOptionLastContentHash: "abc123hash",
		model.GistBackupOptionLastStatus:      "success",
	})
	id, err := gistbackup.GenerateKeyFile()
	require.NoError(t, err)
	require.NoError(t, gistbackup.WritePAT("ghp_testpat123"))

	recorder := callGistBackupHandler(t, GetGistBackupStatus, http.MethodGet, "")
	require.Equal(t, http.StatusOK, recorder.Code)
	success, _, data := parseGistBackupResponse(t, recorder)
	require.True(t, success)
	require.Equal(t, true, data["enabled"])
	require.Equal(t, "gist-id-test", data["gist_id"])
	require.Equal(t, true, data["key_exists"])
	require.Equal(t, id.Recipient().String(), data["key_public_key"])
	require.Equal(t, gistbackup.PublicKeyFingerprint(id.Recipient().String()), data["key_fingerprint"])
	require.Equal(t, true, data["pat_configured"])
	require.Equal(t, "2026-12-02T00:00:00Z", data["last_success_at"])
	require.Equal(t, "abc123hash", data["last_content_hash"])
	require.Equal(t, "success", data["last_status"])
	// PAT 绝不回显：响应体里不得出现 PAT 本身。
	require.NotContains(t, recorder.Body.String(), "ghp_testpat123")
}

func TestGenerateGistBackupKey(t *testing.T) {
	withGistBackupTestSQLitePath(t)

	recorder := callGistBackupHandler(t, GenerateGistBackupKey, http.MethodPost, "")
	require.Equal(t, http.StatusOK, recorder.Code)
	success, _, data := parseGistBackupResponse(t, recorder)
	require.True(t, success)
	publicKey, _ := data["public_key"].(string)
	require.True(t, strings.HasPrefix(publicKey, "age1"), "公钥应以 age1 开头，实际 %q", publicKey)
	fingerprint, _ := data["fingerprint"].(string)
	require.Len(t, fingerprint, 64)
	require.FileExists(t, gistbackup.KeyFilePath())

	// 已存在时拒绝覆盖，避免静默作废正在用的密钥。
	recorder = callGistBackupHandler(t, GenerateGistBackupKey, http.MethodPost, "")
	success, _, _ = parseGistBackupResponse(t, recorder)
	require.False(t, success)
}

func TestDownloadGistBackupKey(t *testing.T) {
	withGistBackupTestSQLitePath(t)

	// 无密钥文件时报错。
	recorder := callGistBackupHandler(t, DownloadGistBackupKey, http.MethodGet, "")
	success, _, _ := parseGistBackupResponse(t, recorder)
	require.False(t, success)

	id, content := newGistBackupTestIdentity(t)
	require.NoError(t, gistbackup.WriteKeyFile([]byte(content)))
	recorder = callGistBackupHandler(t, DownloadGistBackupKey, http.MethodGet, "")
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Header().Get("Content-Disposition"), "attachment")
	require.Contains(t, recorder.Header().Get("Content-Disposition"), gistbackup.KeyFileName)
	require.Equal(t, content, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), id.String())
}

func TestUploadGistBackupKey(t *testing.T) {
	withGistBackupTestSQLitePath(t)

	// 非法内容拒绝。
	recorder := callGistBackupHandler(t, UploadGistBackupKey, http.MethodPost, `{"content":"not a key"}`)
	success, _, _ := parseGistBackupResponse(t, recorder)
	require.False(t, success)
	// 空内容拒绝。
	recorder = callGistBackupHandler(t, UploadGistBackupKey, http.MethodPost, `{"content":"  "}`)
	success, _, _ = parseGistBackupResponse(t, recorder)
	require.False(t, success)

	id, content := newGistBackupTestIdentity(t)
	body, err := common.Marshal(map[string]string{"content": content})
	require.NoError(t, err)
	recorder = callGistBackupHandler(t, UploadGistBackupKey, http.MethodPost, string(body))
	require.Equal(t, http.StatusOK, recorder.Code)
	success, _, data := parseGistBackupResponse(t, recorder)
	require.True(t, success)
	require.Equal(t, id.Recipient().String(), data["public_key"])
	// 落盘后状态查询能认出这把密钥。
	status, err := gistbackup.GetKeyStatus()
	require.NoError(t, err)
	require.True(t, status.Exists)
	require.Equal(t, id.Recipient().String(), status.PublicKey)
}

func TestSetGistBackupPAT(t *testing.T) {
	withGistBackupTestSQLitePath(t)

	// 空 PAT 拒绝。
	recorder := callGistBackupHandler(t, SetGistBackupPAT, http.MethodPost, `{"pat":""}`)
	success, _, _ := parseGistBackupResponse(t, recorder)
	require.False(t, success)

	recorder = callGistBackupHandler(t, SetGistBackupPAT, http.MethodPost, `{"pat":"ghp_testpat999"}`)
	require.Equal(t, http.StatusOK, recorder.Code)
	success, _, data := parseGistBackupResponse(t, recorder)
	require.True(t, success)
	require.Equal(t, true, data["pat_configured"])
	// 响应里绝不回显 PAT。
	require.NotContains(t, recorder.Body.String(), "ghp_testpat999")
	pat, err := gistbackup.LoadPAT()
	require.NoError(t, err)
	require.Equal(t, "ghp_testpat999", pat)
	require.True(t, gistbackup.PATConfigured())
}

func TestBackupGistNow(t *testing.T) {
	withGistBackupTestSQLitePath(t)
	setGistBackupTestOptionMap(t, map[string]string{
		model.GistBackupOptionEnabled: "false",
		model.GistBackupOptionGistID:  "",
	})

	oldRunner := gistBackupRunner
	t.Cleanup(func() { gistBackupRunner = oldRunner })

	// 备份失败时接口返回失败，不谎报成功。
	gistBackupRunner = func(ctx context.Context) error { return errors.New("模拟推送失败") }
	recorder := callGistBackupHandler(t, BackupGistNow, http.MethodPost, "")
	success, message, _ := parseGistBackupResponse(t, recorder)
	require.False(t, success)
	require.Contains(t, message, "模拟推送失败")

	// 备份成功时返回当前状态。
	gistBackupRunner = func(ctx context.Context) error { return nil }
	recorder = callGistBackupHandler(t, BackupGistNow, http.MethodPost, "")
	success, _, data := parseGistBackupResponse(t, recorder)
	require.True(t, success)
	require.NotNil(t, data)
	require.Equal(t, false, data["enabled"])
}

// withGistRestoreTestDB 给还原测试准备临时 SQLite 库并换上 model.DB。
func withGistRestoreTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "gist-restore.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Option{}, &model.Channel{}, &model.Ability{}, &model.Vendor{}, &model.Model{}))
	originalDB, originalLogDB := model.DB, model.LOG_DB
	model.DB, model.LOG_DB = db, db
	t.Cleanup(func() {
		model.DB, model.LOG_DB = originalDB, originalLogDB
	})
	return db
}

func TestRestoreGistBackupSuccess(t *testing.T) {
	withGistBackupTestSQLitePath(t)
	setGistBackupTestOptionMap(t, map[string]string{"SystemName": "Current Name"})
	db := withGistRestoreTestDB(t)

	oldFetcher := gistBackupFetcher
	t.Cleanup(func() { gistBackupFetcher = oldFetcher })
	gistBackupFetcher = func(ctx context.Context) (*gistbackup.FetchedBackup, error) {
		return &gistbackup.FetchedBackup{
			Backup: model.ConfigurationBackup{
				Format:     model.ConfigBackupFormat,
				Version:    model.ConfigBackupVersion,
				Categories: []string{model.ConfigBackupCategorySystem},
				Options:    map[string]string{"SystemName": "Gist Restored"},
			},
			ContentHash:     "hash-from-gist",
			HashMatchesLast: true,
			CommitSHA:       "commit-sha-test",
		}, nil
	}

	// system 类别不含敏感内容，无需确认即可还原。
	recorder := callGistBackupHandler(t, RestoreGistBackup, http.MethodPost, `{}`)
	require.Equal(t, http.StatusOK, recorder.Code)
	success, _, data := parseGistBackupResponse(t, recorder)
	require.True(t, success)
	restored, _ := data["restore"].(map[string]any)
	require.Equal(t, float64(1), restored["options_restored"])
	require.Equal(t, "hash-from-gist", data["content_hash"])
	require.Equal(t, true, data["hash_matches_last"])

	var option model.Option
	require.NoError(t, db.Where("`key` = ?", "SystemName").First(&option).Error)
	require.Equal(t, "Gist Restored", option.Value)
}

func TestRestoreGistBackupRequiresConfirms(t *testing.T) {
	withGistBackupTestSQLitePath(t)
	setGistBackupTestOptionMap(t, map[string]string{"SystemName": "Current Name"})
	withGistRestoreTestDB(t)

	oldFetcher := gistBackupFetcher
	t.Cleanup(func() { gistBackupFetcher = oldFetcher })
	gistBackupFetcher = func(ctx context.Context) (*gistbackup.FetchedBackup, error) {
		return &gistbackup.FetchedBackup{
			Backup: model.ConfigurationBackup{
				Format:     model.ConfigBackupFormat,
				Version:    model.ConfigBackupVersion,
				Categories: []string{model.ConfigBackupCategorySystem, model.ConfigBackupCategoryChannels},
				Options:    map[string]string{"SystemName": "Gist Restored"},
				Channels: &model.ConfigurationChannelData{
					Channels: []model.ConfigurationChannel{
						{Id: 11, Name: "gist-channel", Models: "gpt-test", Group: "default"},
					},
					Abilities: []model.ConfigurationAbility{
						{Group: "default", Model: "gpt-test", ChannelId: 11, Enabled: true},
					},
				},
			},
			ContentHash: "hash-from-gist",
		}, nil
	}

	// 两项确认都没给：拒绝（先卡敏感确认）。
	recorder := callGistBackupHandler(t, RestoreGistBackup, http.MethodPost, `{}`)
	success, message, _ := parseGistBackupResponse(t, recorder)
	require.False(t, success)
	require.Contains(t, message, "敏感")

	// 只确认渠道、不确认敏感：仍拒绝。
	recorder = callGistBackupHandler(t, RestoreGistBackup, http.MethodPost, `{"confirm_channels":true}`)
	success, message, _ = parseGistBackupResponse(t, recorder)
	require.False(t, success)
	require.Contains(t, message, "敏感")

	// 只确认敏感、不确认渠道：拒绝（渠道全量替换必须确认）。
	recorder = callGistBackupHandler(t, RestoreGistBackup, http.MethodPost, `{"confirm_sensitive":true}`)
	success, message, _ = parseGistBackupResponse(t, recorder)
	require.False(t, success)
	require.Contains(t, message, "渠道")

	// 两项确认都给：还原成功，渠道全量替换生效。
	recorder = callGistBackupHandler(t, RestoreGistBackup, http.MethodPost, `{"confirm_sensitive":true,"confirm_channels":true}`)
	require.Equal(t, http.StatusOK, recorder.Code)
	success, _, data := parseGistBackupResponse(t, recorder)
	require.True(t, success)
	restored, _ := data["restore"].(map[string]any)
	require.Equal(t, float64(1), restored["channels_restored"])
}

func TestRestoreGistBackupFetchFailure(t *testing.T) {
	withGistBackupTestSQLitePath(t)

	oldFetcher := gistBackupFetcher
	t.Cleanup(func() { gistBackupFetcher = oldFetcher })
	gistBackupFetcher = func(ctx context.Context) (*gistbackup.FetchedBackup, error) {
		return nil, errors.New("模拟拉取失败")
	}

	recorder := callGistBackupHandler(t, RestoreGistBackup, http.MethodPost, `{"confirm_sensitive":true,"confirm_channels":true}`)
	success, message, _ := parseGistBackupResponse(t, recorder)
	require.False(t, success)
	require.Contains(t, message, "模拟拉取失败")
}
