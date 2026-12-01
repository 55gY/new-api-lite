package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/55gY/new-api-lite/constant"
	"github.com/55gY/new-api-lite/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFetchCodexModels(t *testing.T) {
	var gotAuth, gotAccount, gotAgent, gotVersion string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotAccount = r.Header.Get("ChatGPT-Account-Id")
		gotAgent = r.Header.Get("User-Agent")
		gotVersion = r.URL.Query().Get("client_version")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"slug":"gpt-5"},{"slug":"gpt-5-codex"},{"slug":"gpt-5"}]}`))
	}))
	defer server.Close()

	key := &CodexOAuthKey{AccessToken: "tok-1", AccountID: "acc-1"}
	status, models, err := FetchCodexModels(context.Background(), server.Client(), server.URL, key, "1.2.3")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, []string{"gpt-5", "gpt-5-codex"}, models)
	assert.Equal(t, "Bearer tok-1", gotAuth)
	assert.Equal(t, "acc-1", gotAccount)
	assert.Equal(t, "codex-cli/1.2.3", gotAgent)
	assert.Equal(t, "1.2.3", gotVersion)
}

func TestFetchCodexModelsUnauthorized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	key := &CodexOAuthKey{AccessToken: "tok-1", AccountID: "acc-1"}
	status, models, err := FetchCodexModels(context.Background(), server.Client(), server.URL, key, "1.2.3")
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Nil(t, models)
}

func TestCodexClientVersionCache(t *testing.T) {
	var calls atomic.Int32
	var releaseBody atomic.Value
	releaseBody.Store(`{"name":"2.0.0","draft":false,"prerelease":false}`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(releaseBody.Load().(string)))
	}))
	defer server.Close()

	now := time.Now()
	cache := &codexClientVersionCache{}
	version, err := cache.get(context.Background(), server.Client(), server.URL, now)
	require.NoError(t, err)
	assert.Equal(t, "2.0.0", version)
	// TTL 内不再请求。
	version, err = cache.get(context.Background(), server.Client(), server.URL, now.Add(30*time.Minute))
	require.NoError(t, err)
	assert.Equal(t, "2.0.0", version)
	assert.Equal(t, int32(1), calls.Load())
	// 过期后重新请求。
	version, err = cache.get(context.Background(), server.Client(), server.URL, now.Add(2*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, "2.0.0", version)
	assert.Equal(t, int32(2), calls.Load())

	// 非稳定版拒绝，并保留旧缓存（延长 TTL 后返回旧版本）。
	releaseBody.Store(`{"name":"3.0.0-beta","draft":false,"prerelease":true}`)
	version, err = cache.get(context.Background(), server.Client(), server.URL, now.Add(3*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, "2.0.0", version)
}

func TestFetchCodexChannelModels(t *testing.T) {
	// 钉住全局客户端版本缓存，不去请求真实的 GitHub releases。
	oldVersion, oldExpires := latestCodexClientVersion.version, latestCodexClientVersion.expiresAt
	latestCodexClientVersion.version = "9.9.9-test"
	latestCodexClientVersion.expiresAt = time.Now().Add(time.Hour)
	t.Cleanup(func() {
		latestCodexClientVersion.version = oldVersion
		latestCodexClientVersion.expiresAt = oldExpires
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "9.9.9-test", r.URL.Query().Get("client_version"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"slug":"gpt-5-codex"}]}`))
	}))
	defer server.Close()

	baseURL := server.URL
	channel := &model.Channel{
		Type:    constant.ChannelTypeCodex,
		Key:     `{"access_token":"tok-1","account_id":"acc-1"}`,
		BaseURL: &baseURL,
	}
	models, err := FetchCodexChannelModels(channel)
	require.NoError(t, err)
	assert.Equal(t, []string{"gpt-5-codex"}, models)

	// 多 key 渠道不支持模型发现。
	channel.ChannelInfo.IsMultiKey = true
	_, err = FetchCodexChannelModels(channel)
	require.ErrorContains(t, err, "multi-key")

	// 非 Codex 渠道直接拒绝。
	channel.ChannelInfo.IsMultiKey = false
	channel.Type = constant.ChannelTypeOpenAI
	_, err = FetchCodexChannelModels(channel)
	require.ErrorContains(t, err, "not Codex")
}

func TestFetchCodexChannelModelsRequiresKey(t *testing.T) {
	oldVersion, oldExpires := latestCodexClientVersion.version, latestCodexClientVersion.expiresAt
	latestCodexClientVersion.version = "9.9.9-test"
	latestCodexClientVersion.expiresAt = time.Now().Add(time.Hour)
	t.Cleanup(func() {
		latestCodexClientVersion.version = oldVersion
		latestCodexClientVersion.expiresAt = oldExpires
	})

	channel := &model.Channel{
		Type: constant.ChannelTypeCodex,
		Key:  "",
	}
	_, err := FetchCodexChannelModels(channel)
	require.Error(t, err)
}
