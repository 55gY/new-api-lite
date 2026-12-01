package channel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/55gY/new-api-lite/dto"
	"github.com/55gY/new-api-lite/service"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNewWssDialerTLSInsecureSkipVerify 回归：仅当渠道传输策略
// 要求跳过校验时，wss dialer 才配 InsecureSkipVerify；否则保持默认。
func TestNewWssDialerTLSInsecureSkipVerify(t *testing.T) {
	insecure := newWssDialer(service.HTTPTransportPolicy{TLSInsecureSkipVerify: true})
	require.NotNil(t, insecure.TLSClientConfig)
	assert.True(t, insecure.TLSClientConfig.InsecureSkipVerify)

	secure := newWssDialer(service.HTTPTransportPolicy{})
	assert.Nil(t, secure.TLSClientConfig)
}

// TestNewWssDialerSkipsTLSForSelfSignedUpstream 回归：
// 用跳过校验的 dialer 能连上自签 wss 上游；默认 dialer 失败。
// 修前：DoWssRequest 直接用 websocket.DefaultDialer，自签上游固定报 x509 错误。
func TestNewWssDialerSkipsTLSForSelfSignedUpstream(t *testing.T) {
	upgrader := websocket.Upgrader{}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.WriteMessage(websocket.TextMessage, []byte("ok"))
	}))
	defer server.Close()

	wsURL := "wss://" + strings.TrimPrefix(server.URL, "https://")
	policy := service.NormalizeHTTPTransportPolicy(dto.ChannelSettings{TLSInsecureSkipVerify: true})

	conn, _, err := newWssDialer(policy).DialContext(context.Background(), wsURL, nil)
	require.NoError(t, err)
	require.NotNil(t, conn)
	_ = conn.Close()

	_, _, err = newWssDialer(service.HTTPTransportPolicy{}).DialContext(context.Background(), wsURL, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "certificate")
}
