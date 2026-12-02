package gistbackup_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/model"
	"github.com/55gY/new-api-lite/service/gistbackup"
)

// gistFileJSON 拼一个 GET /gists/{id} 的响应体，files 里只有 backup.age。
func gistFileJSON(t *testing.T, content string) string {
	t.Helper()
	body, err := common.Marshal(map[string]any{
		"id": "test-gist-id",
		"files": map[string]any{
			"backup.age": map[string]any{
				"filename":  "backup.age",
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
	if !strings.Contains(err.Error(), "backup.age") {
		t.Fatalf("报错没提文件名：%v", err)
	}
}
