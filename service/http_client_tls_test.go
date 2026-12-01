package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/55gY/new-api-lite/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestGetHttpClientWithProxySettingsTLSInsecureSkipVerify 回归：
// 渠道设置 TLSInsecureSkipVerify=true 时，自签证书上游必须能通；
// 未开启时必须按默认校验失败。
func TestGetHttpClientWithProxySettingsTLSInsecureSkipVerify(t *testing.T) {
	InitHttpClient()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	insecureClient, err := GetHttpClientWithProxySettings("", dto.ChannelSettings{TLSInsecureSkipVerify: true})
	require.NoError(t, err)
	resp, err := insecureClient.Get(server.URL)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	secureClient, err := GetHttpClientWithProxySettings("", dto.ChannelSettings{})
	require.NoError(t, err)
	_, err = secureClient.Get(server.URL)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "certificate")
}

// TestGetHttpClientWithProxySettingsTimeout 回归：超时覆盖只换 Timeout，
// Transport 仍共享缓存的传输；timeout <= 0 时直接返回缓存客户端。
func TestGetHttpClientWithProxySettingsTimeout(t *testing.T) {
	InitHttpClient()
	settings := dto.ChannelSettings{TLSInsecureSkipVerify: true}

	base, err := GetHttpClientWithProxySettings("", settings)
	require.NoError(t, err)

	overridden, err := GetHttpClientWithProxySettingsTimeout("", settings, 30*time.Minute)
	require.NoError(t, err)
	assert.Equal(t, 30*time.Minute, overridden.Timeout)
	assert.Same(t, base.Transport, overridden.Transport)
	assert.NotSame(t, base, overridden)

	same, err := GetHttpClientWithProxySettingsTimeout("", settings, 0)
	require.NoError(t, err)
	assert.Same(t, base, same)
}
