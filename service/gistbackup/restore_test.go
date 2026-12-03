package gistbackup_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/model"
	"github.com/55gY/new-api-lite/service/gistbackup"
)

// gistFileJSONAs 拼一个 GET /gists/{id} 的响应体，files 里只有指定文件名的文件。
func gistFileJSONAs(t *testing.T, filename, content string) string {
	t.Helper()
	body, err := common.Marshal(map[string]any{
		"id": "test-gist-id",
		"files": map[string]any{
			filename: map[string]any{
				"filename":  filename,
				"content":   content,
				"truncated": false,
				"size":      len(content),
			},
		},
		"history": []any{map[string]any{"version": "commit-sha-test"}},
	})
	if err != nil {
		t.Fatalf("构造 gist 响应失败：%v", err)
	}
	return string(body)
}

// gistFileJSON 拼一个 GET /gists/{id} 的响应体，files 里只有新名文件。
func gistFileJSON(t *testing.T, content string) string {
	t.Helper()
	return gistFileJSONAs(t, gistbackup.BackupFileName, content)
}

// withLastContentHash 临时把上次成功备份的内容哈希写进 OptionMap，测完恢复。
func withLastContentHash(t *testing.T, hash string) {
	t.Helper()
	common.OptionMapRWMutex.Lock()
	oldMap := common.OptionMap
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	oldValue, hadOld := common.OptionMap[model.GistBackupOptionLastContentHash]
	common.OptionMap[model.GistBackupOptionLastContentHash] = hash
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		if oldMap == nil {
			common.OptionMap = nil
			return
		}
		common.OptionMap = oldMap
		if hadOld {
			common.OptionMap[model.GistBackupOptionLastContentHash] = oldValue
		} else {
			delete(common.OptionMap, model.GistBackupOptionLastContentHash)
		}
	})
}

func TestFetchBackupWithClientSuccess(t *testing.T) {
	plaintext := `{"format":"new-api-lite.config-backup","version":1,"created_at":"2026-12-02T00:00:00Z","categories":["system","channels"],"options":{"SystemName":"Gist Name"}}`
	id := newTestIdentity(t)
	ciphertext, err := gistbackup.Encrypt([]byte(plaintext), id.Recipient())
	if err != nil {
		t.Fatalf("加密测试备份失败：%v", err)
	}
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Path != "/gists/test-gist-id" {
			t.Errorf("拉取请求为 %s %s，想要 GET /gists/test-gist-id", r.Method, r.URL.Path)
		}
		return jsonResponse(200, gistFileJSON(t, ciphertext)), nil
	})
	fetched, err := gistbackup.FetchBackupWithClient(context.Background(), newTestClient(t, rt), "test-gist-id", id)
	if err != nil {
		t.Fatalf("取回备份失败：%v", err)
	}
	if fetched.Backup.Format != model.ConfigBackupFormat || fetched.Backup.Version != model.ConfigBackupVersion {
		t.Fatalf("取回的备份 format=%q version=%d，想要 %q/1", fetched.Backup.Format, fetched.Backup.Version, model.ConfigBackupFormat)
	}
	if len(fetched.Backup.Categories) != 2 || fetched.Backup.Options["SystemName"] != "Gist Name" {
		t.Fatalf("取回的备份内容不对：%+v", fetched.Backup)
	}
	if fetched.CommitSHA != "commit-sha-test" {
		t.Fatalf("commit sha 为 %q，想要 commit-sha-test", fetched.CommitSHA)
	}
	wantHash, err := gistbackup.ContentHash([]byte(plaintext))
	if err != nil {
		t.Fatalf("计算期望哈希失败：%v", err)
	}
	if fetched.ContentHash != wantHash {
		t.Fatalf("内容哈希为 %q，想要 %q", fetched.ContentHash, wantHash)
	}
	// 未记上次哈希时不算“与上次一致”。
	if fetched.HashMatchesLast {
		t.Fatal("未记上次哈希时 HashMatchesLast 应为 false")
	}
}

func TestFetchBackupWithClientHashMatchesLast(t *testing.T) {
	plaintext := `{"format":"new-api-lite.config-backup","version":1,"created_at":"2026-12-02T00:00:00Z","categories":["system"],"options":{"SystemName":"Gist Name"}}`
	wantHash, err := gistbackup.ContentHash([]byte(plaintext))
	if err != nil {
		t.Fatalf("计算期望哈希失败：%v", err)
	}
	withLastContentHash(t, wantHash)
	id := newTestIdentity(t)
	ciphertext, err := gistbackup.Encrypt([]byte(plaintext), id.Recipient())
	if err != nil {
		t.Fatalf("加密测试备份失败：%v", err)
	}
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResponse(200, gistFileJSON(t, ciphertext)), nil
	})
	fetched, err := gistbackup.FetchBackupWithClient(context.Background(), newTestClient(t, rt), "test-gist-id", id)
	if err != nil {
		t.Fatalf("取回备份失败：%v", err)
	}
	if !fetched.HashMatchesLast {
		t.Fatal("内容哈希与上次一致时 HashMatchesLast 应为 true")
	}
}

func TestFetchBackupWithClientRejectsTamperedCiphertext(t *testing.T) {
	plaintext := `{"format":"new-api-lite.config-backup","version":1,"categories":["system"],"options":{}}`
	id := newTestIdentity(t)
	ciphertext, err := gistbackup.Encrypt([]byte(plaintext), id.Recipient())
	if err != nil {
		t.Fatalf("加密测试备份失败：%v", err)
	}
	// 篡改 armor 正文中间一个字符：格式校验或解密必须失败，绝不返回错误明文。
	mid := len(ciphertext) / 2
	tampered := ciphertext[:mid] + "A" + ciphertext[mid+1:]
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResponse(200, gistFileJSON(t, tampered)), nil
	})
	if _, err := gistbackup.FetchBackupWithClient(context.Background(), newTestClient(t, rt), "test-gist-id", id); err == nil {
		t.Fatal("篡改后的密文应被拒绝")
	}
}

func TestFetchBackupWithClientRejectsWrongFormatOrVersion(t *testing.T) {
	cases := []struct {
		name      string
		plaintext string
	}{
		{"格式不对", `{"format":"other.backup","version":1,"categories":["system"],"options":{}}`},
		{"版本不对", `{"format":"new-api-lite.config-backup","version":2,"categories":["system"],"options":{}}`},
		{"不是 JSON", `not json at all`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id := newTestIdentity(t)
			ciphertext, err := gistbackup.Encrypt([]byte(tc.plaintext), id.Recipient())
			if err != nil {
				t.Fatalf("加密测试备份失败：%v", err)
			}
			rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return jsonResponse(200, gistFileJSON(t, ciphertext)), nil
			})
			if _, err := gistbackup.FetchBackupWithClient(context.Background(), newTestClient(t, rt), "test-gist-id", id); err == nil {
				t.Fatalf("%s 的备份应被拒绝", tc.name)
			}
		})
	}
}

func TestFetchBackupWithClientRejectsWrongIdentity(t *testing.T) {
	plaintext := `{"format":"new-api-lite.config-backup","version":1,"categories":["system"],"options":{}}`
	id := newTestIdentity(t)
	ciphertext, err := gistbackup.Encrypt([]byte(plaintext), id.Recipient())
	if err != nil {
		t.Fatalf("加密测试备份失败：%v", err)
	}
	otherID := newTestIdentity(t)
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResponse(200, gistFileJSON(t, ciphertext)), nil
	})
	// 用另一把密钥解密：必须失败，不能解出别人的备份。
	if _, err := gistbackup.FetchBackupWithClient(context.Background(), newTestClient(t, rt), "test-gist-id", otherID); err == nil {
		t.Fatal("用错误的身份解密应失败")
	}
}

func TestFetchBackupWithClientMissingFile(t *testing.T) {
	body, err := common.Marshal(map[string]any{
		"id":      "test-gist-id",
		"files":   map[string]any{},
		"history": []any{},
	})
	if err != nil {
		t.Fatalf("构造 gist 响应失败：%v", err)
	}
	id := newTestIdentity(t)
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResponse(200, string(body)), nil
	})
	_, err = gistbackup.FetchBackupWithClient(context.Background(), newTestClient(t, rt), "test-gist-id", id)
	if err == nil {
		t.Fatal("gist 里没有备份文件时应报错")
	}
	if !strings.Contains(err.Error(), gistbackup.BackupFileName) || !strings.Contains(err.Error(), gistbackup.LegacyBackupFileName) {
		t.Fatalf("报错没提两个文件名：%v", err)
	}
}

// TestFetchBackupWithClientFallsBackToLegacyFile：gist 里只有旧名文件时，
// 恢复回退读旧名，仍能取回备份。
func TestFetchBackupWithClientFallsBackToLegacyFile(t *testing.T) {
	plaintext := `{"format":"new-api-lite.config-backup","version":1,"created_at":"2026-12-02T00:00:00Z","categories":["system"],"options":{"SystemName":"Legacy Name"}}`
	id := newTestIdentity(t)
	ciphertext, err := gistbackup.Encrypt([]byte(plaintext), id.Recipient())
	if err != nil {
		t.Fatalf("加密测试备份失败：%v", err)
	}
	// 第一次 GET：gist 里没有新名文件；第二次 GET：回退读旧名文件。
	calls := 0
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return jsonResponse(200, gistFileJSONAs(t, "other.txt", "x")), nil
		}
		return jsonResponse(200, gistFileJSONAs(t, gistbackup.LegacyBackupFileName, ciphertext)), nil
	})
	fetched, err := gistbackup.FetchBackupWithClient(context.Background(), newTestClient(t, rt), "test-gist-id", id)
	if err != nil {
		t.Fatalf("回退读旧名文件失败：%v", err)
	}
	if fetched.Backup.Options["SystemName"] != "Legacy Name" {
		t.Fatalf("回退取回的备份内容不对：%+v", fetched.Backup)
	}
	if calls != 2 {
		t.Fatalf("回退读取发了 %d 个请求，想要 2 个（先新名、再旧名）", calls)
	}
}

// TestFetchBackupWithClientPrefersNewFile：gist 里新旧两个文件都在时，
// 恢复读新文件，不读旧文件。
func TestFetchBackupWithClientPrefersNewFile(t *testing.T) {
	newPlaintext := `{"format":"new-api-lite.config-backup","version":1,"created_at":"2026-12-02T00:00:00Z","categories":["system"],"options":{"SystemName":"New Name"}}`
	legacyPlaintext := `{"format":"new-api-lite.config-backup","version":1,"created_at":"2026-12-02T00:00:00Z","categories":["system"],"options":{"SystemName":"Legacy Name"}}`
	id := newTestIdentity(t)
	newCiphertext, err := gistbackup.Encrypt([]byte(newPlaintext), id.Recipient())
	if err != nil {
		t.Fatalf("加密测试备份失败：%v", err)
	}
	legacyCiphertext, err := gistbackup.Encrypt([]byte(legacyPlaintext), id.Recipient())
	if err != nil {
		t.Fatalf("加密测试备份失败：%v", err)
	}
	body, err := common.Marshal(map[string]any{
		"id": "test-gist-id",
		"files": map[string]any{
			gistbackup.BackupFileName: map[string]any{
				"filename":  gistbackup.BackupFileName,
				"content":   newCiphertext,
				"truncated": false,
				"size":      len(newCiphertext),
			},
			gistbackup.LegacyBackupFileName: map[string]any{
				"filename":  gistbackup.LegacyBackupFileName,
				"content":   legacyCiphertext,
				"truncated": false,
				"size":      len(legacyCiphertext),
			},
		},
		"history": []any{map[string]any{"version": "commit-sha-test"}},
	})
	if err != nil {
		t.Fatalf("构造 gist 响应失败：%v", err)
	}
	calls := 0
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return jsonResponse(200, string(body)), nil
	})
	fetched, err := gistbackup.FetchBackupWithClient(context.Background(), newTestClient(t, rt), "test-gist-id", id)
	if err != nil {
		t.Fatalf("取回备份失败：%v", err)
	}
	if fetched.Backup.Options["SystemName"] != "New Name" {
		t.Fatalf("新旧文件并存时应读新文件，实际取回：%+v", fetched.Backup)
	}
	if calls != 1 {
		t.Fatalf("新文件存在时应只发 1 个请求，实际 %d 个", calls)
	}
}

// TestFetchBackupWithClientGistDeleted：绑定的 gist 已在 GitHub 删除时，
// 恢复应报人能看懂的结论（需手动备份重建），而不是裸 404，且不回退读旧名。
func TestFetchBackupWithClientGistDeleted(t *testing.T) {
	calls := 0
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return jsonResponse(404, `{"message":"Not Found"}`), nil
	})
	id := newTestIdentity(t)
	_, err := gistbackup.FetchBackupWithClient(context.Background(), newTestClient(t, rt), "dead-gist-id", id)
	if err == nil {
		t.Fatal("已删 gist 恢复时应报错")
	}
	if !strings.Contains(err.Error(), "已在 GitHub 删除") || !strings.Contains(err.Error(), "手动备份") {
		t.Fatalf("报错没给可读结论：%v", err)
	}
	if !errors.Is(err, gistbackup.ErrGistNotFound) {
		t.Fatalf("报错 %v 未保留 gist 不存在判定", err)
	}
	if calls != 1 {
		t.Fatalf("已删 gist 恢复发了 %d 个请求，想要 1 个（不回退读旧名）", calls)
	}
}
