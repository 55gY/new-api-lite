package gistbackup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/55gY/new-api-lite/common"
)

// Gist API 客户端（Phase 2）。HTTP transport 可注入，便于 mock 测试；
// 本文件不做任何重试——重试策略由触发器按 RetryPolicy 统一执行。
// 全程只传 age 密文，绝不传明文备份。

const (
	// DefaultGistAPIBaseURL 是 GitHub REST API 根地址。
	DefaultGistAPIBaseURL = "https://api.github.com"

	// gistRawMaxBytes 是 raw_url 能取回的上限（10MB）；超过须走 git clone，
	// 本客户端不实现 clone，直接明确报错，绝不静默取不全。
	gistRawMaxBytes = 10 << 20
)

// Client 是最小的 Gist API 客户端：创建 / 全量覆盖更新 / 读取单个文件。
type Client struct {
	// HTTP 可注入自定义 Transport（测试用 mock）；为 nil 时用默认客户端。
	HTTP *http.Client
	// Token 是细粒度 PAT（仅 Gists Read and write）；只放内存，不落盘、不记日志。
	Token string
	// BaseURL 默认 DefaultGistAPIBaseURL，测试可指向本地地址。
	BaseURL string
}

// NewClient 建一个带 30 秒超时的默认客户端。
func NewClient(token string) *Client {
	return &Client{
		HTTP:    &http.Client{Timeout: 30 * time.Second},
		Token:   token,
		BaseURL: DefaultGistAPIBaseURL,
	}
}

func (c *Client) baseURL() string {
	if c.BaseURL != "" {
		return strings.TrimSuffix(c.BaseURL, "/")
	}
	return DefaultGistAPIBaseURL
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

// ErrGistFileNotFound 表示 gist 里没有指定文件；恢复路径用它判断
// 是否回退读旧名文件，其他错误不触发回退。
var ErrGistFileNotFound = errors.New("gist 里没有该文件")

// ErrGistNotFound 表示 gist 不存在（可能已在 GitHub 上被删除）。
// 用 errors.Is(err, ErrGistNotFound) 判定；404 的 ClientError 匹配它，
// 同时错误仍保持 *ClientError 类型，IsRetryable(404) 仍为 false。
var ErrGistNotFound = errors.New("gist 不存在，可能已被删除")

// Is 用于 errors.Is 判定：404 的 ClientError 即 gist 不存在。
func (e *ClientError) Is(target error) bool {
	if e == nil {
		return false
	}
	return target == ErrGistNotFound && e.StatusCode == http.StatusNotFound
}

// IsNotFound 判断一次 gist 调用失败是否为 gist 不存在（HTTP 404）。
func IsNotFound(err error) bool {
	return errors.Is(err, ErrGistNotFound)
}

// ClientError 是 Gist API 返回的非 2xx 错误；RetryAfter 只在
// 403/429 且服务端给了 Retry-After 头时才有值。
type ClientError struct {
	StatusCode int
	Message    string
	RetryAfter time.Duration
}

func (e *ClientError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("gist API 返回 HTTP %d：%s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("gist API 返回 HTTP %d", e.StatusCode)
}

// IsRetryable 判断一次失败是否值得重试：403/429（限流）、5xx 与
// 网络传输错误可重试；401/404/422 等 4xx 直接失败，不重试。
func IsRetryable(err error) bool {
	var ce *ClientError
	if errors.As(err, &ce) {
		if ce.StatusCode == http.StatusForbidden || ce.StatusCode == http.StatusTooManyRequests {
			return true
		}
		return ce.StatusCode >= 500
	}
	// 非 ClientError 即传输层错误（超时、DNS、连接拒绝等），默认可重试。
	return true
}

// RetryAfterOf 从错误里取出服务端要求的退避时长（没有则为 0）。
func RetryAfterOf(err error) time.Duration {
	var ce *ClientError
	if errors.As(err, &ce) {
		return ce.RetryAfter
	}
	return 0
}

type gistFileResponse struct {
	Filename  string `json:"filename"`
	Content   string `json:"content"`
	Truncated bool   `json:"truncated"`
	RawURL    string `json:"raw_url"`
	Size      int    `json:"size"`
}

type gistResponse struct {
	ID      string                      `json:"id"`
	Files   map[string]gistFileResponse `json:"files"`
	History []struct {
		Version string `json:"version"`
	} `json:"history"`
}

func (r *gistResponse) commitSHA() string {
	if len(r.History) > 0 {
		return r.History[0].Version
	}
	return ""
}

func (c *Client) do(ctx context.Context, method, url string, body any) (*http.Response, error) {
	if strings.TrimSpace(c.Token) == "" {
		return nil, errors.New("未设置 Gist PAT，无法调用 gist API")
	}
	var reader io.Reader
	if body != nil {
		payload, err := common.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("构造 gist 请求失败：%w", err)
		}
		reader = strings.NewReader(string(payload))
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return nil, fmt.Errorf("构造 gist 请求失败：%w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		return nil, parseClientError(resp)
	}
	return resp, nil
}

func parseClientError(resp *http.Response) error {
	ce := &ClientError{StatusCode: resp.StatusCode}
	ce.RetryAfter = parseRetryAfter(resp.Header.Get("Retry-After"))
	// 只取 GitHub 返回的 message 字段并截断，不回显请求体（密文绝不进错误）。
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var payload struct {
		Message string `json:"message"`
	}
	if err := common.Unmarshal(body, &payload); err == nil && payload.Message != "" {
		ce.Message = payload.Message
		if len(ce.Message) > 200 {
			ce.Message = ce.Message[:200]
		}
	}
	return ce
}

// parseRetryAfter 解析 Retry-After 头：秒数或 HTTP 日期；非法值返回 0。
func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds <= 0 {
			return 0
		}
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil {
		delay := time.Until(when)
		if delay < 0 {
			return 0
		}
		return delay
	}
	return 0
}

// CreateGist 创建一个 secret gist（public 恒为 false，永不 public），
// 返回 gist id 与首个 commit 的 sha。
func (c *Client) CreateGist(ctx context.Context, filename, content string) (string, string, error) {
	body := map[string]any{
		// 描述去标识化：不写用途、主机名、环境。
		"description": "",
		// secret gist 的关键开关：反复确认，永不 public。
		"public": false,
		"files": map[string]any{
			filename: map[string]any{"content": content},
		},
	}
	resp, err := c.do(ctx, http.MethodPost, c.baseURL()+"/gists", body)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	var result gistResponse
	if err := common.DecodeJson(resp.Body, &result); err != nil {
		return "", "", fmt.Errorf("解析创建 gist 响应失败：%w", err)
	}
	if result.ID == "" {
		return "", "", errors.New("创建 gist 成功但响应里没有 gist id")
	}
	return result.ID, result.commitSHA(), nil
}

// UpdateGist 全量覆盖更新 gist 里的单个文件，返回新 commit 的 sha。
// 未在 files 里提到的文件保持不变（本方案单 gist 单文件，等价于全量替换），
// 只有一个例外：文件名改名过渡期，更新新名文件时同一次 PATCH 里把旧名
// 文件置 null 删掉，否则一个 gist 里新旧两个文件并存。
func (c *Client) UpdateGist(ctx context.Context, gistID, filename, content string) (string, error) {
	if strings.TrimSpace(gistID) == "" {
		return "", errors.New("更新 gist 需要 gist id")
	}
	files := map[string]any{
		filename: map[string]any{"content": content},
	}
	// 过渡：filename 本身就是旧名时不加，避免自删。
	if filename != LegacyBackupFileName {
		files[LegacyBackupFileName] = nil
	}
	body := map[string]any{
		"files": files,
	}
	resp, err := c.do(ctx, http.MethodPatch, c.baseURL()+"/gists/"+gistID, body)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var result gistResponse
	if err := common.DecodeJson(resp.Body, &result); err != nil {
		return "", fmt.Errorf("解析更新 gist 响应失败：%w", err)
	}
	return result.commitSHA(), nil
}

// GetGistFile 读取 gist 里的单个文件，返回完整内容与最新 commit sha。
// truncated 时走 raw_url 取完整内容；文件超过 10MB 时明确报错，
// 绝不静默取不全（须走 git clone 的情形不在本客户端覆盖范围）。
func (c *Client) GetGistFile(ctx context.Context, gistID, filename string) (string, string, error) {
	if strings.TrimSpace(gistID) == "" {
		return "", "", errors.New("读取 gist 需要 gist id")
	}
	resp, err := c.do(ctx, http.MethodGet, c.baseURL()+"/gists/"+gistID, nil)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	var result gistResponse
	if err := common.DecodeJson(resp.Body, &result); err != nil {
		return "", "", fmt.Errorf("解析读取 gist 响应失败：%w", err)
	}
	file, ok := result.Files[filename]
	if !ok {
		return "", "", fmt.Errorf("%w：%s", ErrGistFileNotFound, filename)
	}
	if !file.Truncated {
		return file.Content, result.commitSHA(), nil
	}
	// 超过 1MB 被截断：走 raw_url；但超过 10MB 连 raw_url 也不够，
	// 明确报错而不是返回不完整内容。
	if file.Size > gistRawMaxBytes {
		return "", "", fmt.Errorf("gist 文件 %s 大小 %d 字节，超过 10MB 上限，需用 git clone 取回", filename, file.Size)
	}
	content, err := c.getRawURL(ctx, file.RawURL)
	if err != nil {
		return "", "", err
	}
	if len(content) > gistRawMaxBytes {
		return "", "", fmt.Errorf("gist 文件 %s 超过 10MB 上限，需用 git clone 取回", filename)
	}
	return content, result.commitSHA(), nil
}

func (c *Client) getRawURL(ctx context.Context, rawURL string) (string, error) {
	if strings.TrimSpace(rawURL) == "" {
		return "", errors.New("gist 文件没有 raw_url，无法取回完整内容")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", fmt.Errorf("构造 raw_url 请求失败：%w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", parseClientError(resp)
	}
	// 限流读取：服务端谎报大小时也不至于把超大内容读进内存。
	body, err := io.ReadAll(io.LimitReader(resp.Body, gistRawMaxBytes+1))
	if err != nil {
		return "", fmt.Errorf("读取 raw_url 响应失败：%w", err)
	}
	return string(body), nil
}
