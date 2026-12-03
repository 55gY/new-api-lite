package gistbackup_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/service/gistbackup"
)

// roundTripFunc 是可注入的 mock transport：按预设剧本回放响应并记录请求。
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func newTestClient(t *testing.T, rt http.RoundTripper) *gistbackup.Client {
	t.Helper()
	return &gistbackup.Client{
		HTTP:    &http.Client{Transport: rt},
		Token:   "test-pat",
		BaseURL: "https://api.github.com",
	}
}

func TestClientCreateGistIsSecret(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotMethod, gotPath = r.Method, r.URL.Path
		body, _ := io.ReadAll(r.Body)
		if err := common.Unmarshal(body, &gotBody); err != nil {
			t.Fatalf("创建请求体不是合法 JSON：%v", err)
		}
		if r.Header.Get("Authorization") != "Bearer test-pat" {
			t.Fatalf("Authorization 头为 %q，想要 Bearer test-pat", r.Header.Get("Authorization"))
		}
		if r.Header.Get("X-GitHub-Api-Version") != "2022-11-28" {
			t.Fatalf("X-GitHub-Api-Version 头为 %q", r.Header.Get("X-GitHub-Api-Version"))
		}
		return jsonResponse(201, `{"id":"abc123","history":[{"version":"deadbeef"}]}`), nil
	})

	id, sha, err := newTestClient(t, rt).CreateGist(context.Background(), "new-api-lite", "ciphertext")
	if err != nil {
		t.Fatalf("创建 gist 失败：%v", err)
	}
	if id != "abc123" || sha != "deadbeef" {
		t.Fatalf("创建返回 id=%q sha=%q，想要 abc123/deadbeef", id, sha)
	}
	if gotMethod != "POST" || gotPath != "/gists" {
		t.Fatalf("创建请求为 %s %s，想要 POST /gists", gotMethod, gotPath)
	}
	// public 必须为 false，永不 public。
	public, ok := gotBody["public"].(bool)
	if !ok || public {
		t.Fatalf("创建请求 public=%v，想要 false", gotBody["public"])
	}
	files, ok := gotBody["files"].(map[string]any)
	if !ok {
		t.Fatalf("创建请求缺少 files 字段：%v", gotBody)
	}
	file, ok := files["new-api-lite"].(map[string]any)
	if !ok || file["content"] != "ciphertext" {
		t.Fatalf("创建请求文件内容不对：%v", files)
	}
}

func TestClientCreateGistRejectsEmptyToken(t *testing.T) {
	called := false
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		called = true
		return jsonResponse(201, `{}`), nil
	})
	c := newTestClient(t, rt)
	c.Token = ""
	if _, _, err := c.CreateGist(context.Background(), "new-api-lite", "x"); err == nil {
		t.Fatal("无 PAT 时创建居然发出了请求，想要先报错")
	}
	if called {
		t.Fatal("无 PAT 时居然发出了 HTTP 请求")
	}
}

func TestClientUpdateGist(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotMethod, gotPath = r.Method, r.URL.Path
		body, _ := io.ReadAll(r.Body)
		if err := common.Unmarshal(body, &gotBody); err != nil {
			t.Fatalf("更新请求体不是合法 JSON：%v", err)
		}
		return jsonResponse(200, `{"id":"abc123","history":[{"version":"cafebabe"}]}`), nil
	})

	sha, err := newTestClient(t, rt).UpdateGist(context.Background(), "abc123", "new-api-lite", "new-ciphertext")
	if err != nil {
		t.Fatalf("更新 gist 失败：%v", err)
	}
	if sha != "cafebabe" {
		t.Fatalf("更新返回 commit sha=%q，想要 cafebabe", sha)
	}
	if gotMethod != "PATCH" || gotPath != "/gists/abc123" {
		t.Fatalf("更新请求为 %s %s，想要 PATCH /gists/abc123", gotMethod, gotPath)
	}
	files, ok := gotBody["files"].(map[string]any)
	if !ok {
		t.Fatalf("更新请求缺少 files 字段：%v", gotBody)
	}
	file, ok := files["new-api-lite"].(map[string]any)
	if !ok || file["content"] != "new-ciphertext" {
		t.Fatalf("更新请求文件内容不对：%v", files)
	}
}

func TestClientUpdateGistDeletesLegacyFile(t *testing.T) {
	var gotBody map[string]any
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		if err := common.Unmarshal(body, &gotBody); err != nil {
			t.Fatalf("更新请求体不是合法 JSON：%v", err)
		}
		return jsonResponse(200, `{"id":"abc123","history":[{"version":"cafebabe"}]}`), nil
	})

	if _, err := newTestClient(t, rt).UpdateGist(context.Background(), "abc123", "new-api-lite", "new-ciphertext"); err != nil {
		t.Fatalf("更新 gist 失败：%v", err)
	}
	files, ok := gotBody["files"].(map[string]any)
	if !ok {
		t.Fatalf("更新请求缺少 files 字段：%v", gotBody)
	}
	file, ok := files["new-api-lite"].(map[string]any)
	if !ok || file["content"] != "new-ciphertext" {
		t.Fatalf("更新请求文件内容不对：%v", files)
	}
	// 过渡：旧名文件必须置 null 删掉，否则 gist 里新旧两个文件并存。
	legacy, hasLegacy := files[gistbackup.LegacyBackupFileName]
	if !hasLegacy {
		t.Fatalf("更新请求没有删除旧名文件：%v", files)
	}
	if legacy != nil {
		t.Fatalf("旧名文件删除项应为 null，实际为 %v", legacy)
	}
}

func TestClientUpdateGistLegacyNameNoSelfDelete(t *testing.T) {
	var gotBody map[string]any
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		if err := common.Unmarshal(body, &gotBody); err != nil {
			t.Fatalf("更新请求体不是合法 JSON：%v", err)
		}
		return jsonResponse(200, `{"id":"abc123","history":[{"version":"cafebabe"}]}`), nil
	})

	if _, err := newTestClient(t, rt).UpdateGist(context.Background(), "abc123", gistbackup.LegacyBackupFileName, "ciphertext"); err != nil {
		t.Fatalf("更新 gist 失败：%v", err)
	}
	files, ok := gotBody["files"].(map[string]any)
	if !ok {
		t.Fatalf("更新请求缺少 files 字段：%v", gotBody)
	}
	if len(files) != 1 {
		t.Fatalf("用旧名更新时 files 应只有 1 项（不得自删），实际为 %v", files)
	}
}

func TestClientGetGistFile(t *testing.T) {
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Path != "/gists/abc123" {
			t.Fatalf("读取请求为 %s %s，想要 GET /gists/abc123", r.Method, r.URL.Path)
		}
		return jsonResponse(200, `{"id":"abc123","history":[{"version":"v1"}],"files":{"new-api-lite":{"filename":"new-api-lite","content":"ciphertext","truncated":false,"size":10}}}`), nil
	})

	content, sha, err := newTestClient(t, rt).GetGistFile(context.Background(), "abc123", "new-api-lite")
	if err != nil {
		t.Fatalf("读取 gist 失败：%v", err)
	}
	if content != "ciphertext" || sha != "v1" {
		t.Fatalf("读取返回 content=%q sha=%q，想要 ciphertext/v1", content, sha)
	}
}

func TestClientGetGistFileTruncatedFollowsRawURL(t *testing.T) {
	requests := 0
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.URL.String() == "https://api.github.com/gists/abc123" {
			return jsonResponse(200, `{"id":"abc123","history":[{"version":"v2"}],"files":{"new-api-lite":{"filename":"new-api-lite","content":"partial","truncated":true,"raw_url":"https://gist.githubusercontent.com/u/abc123/raw/new-api-lite","size":2048}}}`), nil
		}
		if r.URL.String() == "https://gist.githubusercontent.com/u/abc123/raw/new-api-lite" {
			if r.Header.Get("Authorization") != "Bearer test-pat" {
				t.Fatalf("raw_url 请求缺少 Authorization 头")
			}
			return jsonResponse(200, "full-ciphertext"), nil
		}
		t.Fatalf("意外的请求：%s", r.URL.String())
		return nil, nil
	})

	content, sha, err := newTestClient(t, rt).GetGistFile(context.Background(), "abc123", "new-api-lite")
	if err != nil {
		t.Fatalf("截断文件读取失败：%v", err)
	}
	if content != "full-ciphertext" || sha != "v2" {
		t.Fatalf("截断读取返回 content=%q sha=%q，想要 full-ciphertext/v2", content, sha)
	}
	if requests != 2 {
		t.Fatalf("截断读取发了 %d 个请求，想要 2 个（GET gist + raw_url）", requests)
	}
}

func TestClientGetGistFileTooLargeErrors(t *testing.T) {
	requests := 0
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests++
		// 11MB：超过 raw_url 10MB 上限，必须明确报错，绝不静默取不全。
		return jsonResponse(200, `{"id":"abc123","history":[{"version":"v3"}],"files":{"new-api-lite":{"filename":"new-api-lite","content":"","truncated":true,"raw_url":"https://gist.githubusercontent.com/u/abc123/raw/new-api-lite","size":11534336}}}`), nil
	})

	if _, _, err := newTestClient(t, rt).GetGistFile(context.Background(), "abc123", "new-api-lite"); err == nil {
		t.Fatal("超过 10MB 的文件居然读取成功了，想要明确报错")
	}
	if requests != 1 {
		t.Fatalf("超大文件读取发了 %d 个请求，想要 1 个（不得再追 raw_url）", requests)
	}
}

func TestClientRateLimitError(t *testing.T) {
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		resp := jsonResponse(429, `{"message":"You have exceeded a secondary rate limit."}`)
		resp.Header.Set("Retry-After", "120")
		return resp, nil
	})

	_, _, err := newTestClient(t, rt).CreateGist(context.Background(), "new-api-lite", "x")
	if err == nil {
		t.Fatal("429 居然没报错")
	}
	var rl *gistbackup.ClientError
	if !errors.As(err, &rl) {
		t.Fatalf("429 返回的错误不是 *ClientError：%T", err)
	}
	if rl.StatusCode != 429 {
		t.Fatalf("状态码为 %d，想要 429", rl.StatusCode)
	}
	if rl.RetryAfter != 120*time.Second {
		t.Fatalf("Retry-After 为 %v，想要 120s", rl.RetryAfter)
	}
	if !gistbackup.IsRetryable(err) {
		t.Fatal("429 应判定为可重试")
	}
}

func TestClientRateLimitRetryAfterHTTPDate(t *testing.T) {
	when := time.Now().Add(90 * time.Second).UTC().Format(http.TimeFormat)
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		resp := jsonResponse(403, `{"message":"API rate limit exceeded"}`)
		resp.Header.Set("Retry-After", when)
		return resp, nil
	})

	_, _, err := newTestClient(t, rt).CreateGist(context.Background(), "new-api-lite", "x")
	if err == nil {
		t.Fatal("403 居然没报错")
	}
	var rl *gistbackup.ClientError
	if !errors.As(err, &rl) {
		t.Fatalf("403 返回的错误不是 *ClientError：%T", err)
	}
	if rl.RetryAfter < 80*time.Second || rl.RetryAfter > 100*time.Second {
		t.Fatalf("HTTP 日期型 Retry-After 解析为 %v，想要约 90s", rl.RetryAfter)
	}
	if !gistbackup.IsRetryable(err) {
		t.Fatal("403 限流应判定为可重试")
	}
}

func TestClientNonRetryableErrors(t *testing.T) {
	cases := []struct {
		status    int
		retryable bool
	}{
		{401, false},
		{404, false},
		{422, false},
		{500, true},
		{502, true},
	}
	for _, tc := range cases {
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return jsonResponse(tc.status, `{"message":"boom"}`), nil
		})
		_, _, err := newTestClient(t, rt).CreateGist(context.Background(), "new-api-lite", "x")
		if err == nil {
			t.Fatalf("HTTP %d 居然没报错", tc.status)
		}
		if got := gistbackup.IsRetryable(err); got != tc.retryable {
			t.Fatalf("HTTP %d 可重试=%v，想要 %v", tc.status, got, tc.retryable)
		}
	}
}

func TestClientTransportErrorIsRetryable(t *testing.T) {
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("dial tcp: connection refused")
	})
	_, _, err := newTestClient(t, rt).CreateGist(context.Background(), "new-api-lite", "x")
	if err == nil {
		t.Fatal("传输错误居然没报错")
	}
	if !gistbackup.IsRetryable(err) {
		t.Fatal("网络传输错误应判定为可重试")
	}
}

func TestClientErrorNotFound(t *testing.T) {
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResponse(404, `{"message":"Not Found"}`), nil
	})
	_, err := newTestClient(t, rt).UpdateGist(context.Background(), "dead-gist", "new-api-lite", "ciphertext")
	if err == nil {
		t.Fatal("404 居然没报错")
	}
	if !errors.Is(err, gistbackup.ErrGistNotFound) || !gistbackup.IsNotFound(err) {
		t.Fatalf("404 错误 %v 未被识别为 gist 不存在", err)
	}
	if gistbackup.IsRetryable(err) {
		t.Fatal("404 不应重试")
	}

	// 401 不是 gist 不存在。
	rt401 := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResponse(401, `{"message":"Bad credentials"}`), nil
	})
	_, err = newTestClient(t, rt401).UpdateGist(context.Background(), "g123", "new-api-lite", "ciphertext")
	if err == nil {
		t.Fatal("401 居然没报错")
	}
	if errors.Is(err, gistbackup.ErrGistNotFound) {
		t.Fatalf("401 错误 %v 被误判为 gist 不存在", err)
	}
}
