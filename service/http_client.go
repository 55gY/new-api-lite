package service

import (
	"context"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	"github.com/55gY/new-api-lite/setting/system_setting"

	"golang.org/x/net/proxy"
)

// maxTimeoutSeconds is the largest number of seconds that still converts to a
// positive time.Duration without overflowing.
const maxTimeoutSeconds = int(math.MaxInt64 / int64(time.Second))

// applyResponseHeaderTimeout bounds the wait for upstream response headers on
// a relay transport. Without it, an upstream that accepts the connection but
// never responds (and never sends FIN/RST) parks the goroutine forever.
//
// This only covers the wait for the headers; streaming after the headers
// arrive is not affected. Set RELAY_RESPONSE_HEADER_TIMEOUT=0 to restore the
// old unbounded behaviour.
func applyResponseHeaderTimeout(transport *http.Transport) {
	if seconds := common.RelayResponseHeaderTimeout; seconds > 0 {
		// Clamp before converting: seconds beyond maxTimeoutSeconds overflow
		// time.Duration and can wrap into a tiny positive timeout, which would cut
		// every relay request instead of only the stuck ones.
		if seconds > maxTimeoutSeconds {
			seconds = maxTimeoutSeconds
		}
		transport.ResponseHeaderTimeout = time.Duration(seconds) * time.Second
	}
}

// applyHTTP2PingIdleTimeout 让上游 HTTP/2 连接在无入站帧超过
// RELAY_HTTP2_PING_IDLE_TIMEOUT 秒后发探测 ping，独立于下游 SSE 心跳。
// 默认 0，关闭探测。
func applyHTTP2PingIdleTimeout(transport *http.Transport) {
	seconds := common.RelayHTTP2PingIdleTimeout
	if seconds <= 0 {
		return
	}
	if seconds > maxTimeoutSeconds {
		seconds = maxTimeoutSeconds
	}
	if transport.HTTP2 == nil {
		transport.HTTP2 = &http.HTTP2Config{}
	}
	transport.HTTP2.SendPingTimeout = time.Duration(seconds) * time.Second
	transport.HTTP2.PingTimeout = time.Duration(seconds) * time.Second
}

var (
	httpClient      *http.Client
	proxyClientLock sync.Mutex
	proxyClients    = make(map[string]*http.Client)
)

func checkRedirect(req *http.Request, via []*http.Request) error {
	fetchSetting := system_setting.GetFetchSetting()
	urlStr := req.URL.String()
	if err := common.ValidateURLWithFetchSetting(urlStr, fetchSetting.EnableSSRFProtection, fetchSetting.AllowPrivateIp, fetchSetting.DomainFilterMode, fetchSetting.IpFilterMode, fetchSetting.DomainList, fetchSetting.IpList, fetchSetting.AllowedPorts, fetchSetting.ApplyIPFilterForDomain); err != nil {
		return fmt.Errorf("redirect to %s blocked: %v", urlStr, err)
	}
	if len(via) >= 10 {
		return fmt.Errorf("stopped after 10 redirects")
	}
	return nil
}

// newRelayTransport 建一条按渠道传输策略配置好的出站传输。
// proxyURL 非空时走该代理；socksDialer 非空时用它拨号（socks5）；
// 两者都空时走环境代理。TLS 是否跳过校验由策略（本渠道）或全局开关决定。
func newRelayTransport(policy HTTPTransportPolicy, proxyURL *url.URL, socksDialer proxy.Dialer) *http.Transport {
	transport := &http.Transport{
		MaxIdleConns:        common.RelayMaxIdleConns,
		MaxIdleConnsPerHost: common.RelayMaxIdleConnsPerHost,
		ForceAttemptHTTP2:   true,
	}
	if socksDialer != nil {
		transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			return socksDialer.Dial(network, addr)
		}
	} else if proxyURL != nil {
		transport.Proxy = http.ProxyURL(proxyURL)
	} else {
		transport.Proxy = http.ProxyFromEnvironment // Support HTTP_PROXY, HTTPS_PROXY, NO_PROXY env vars
	}
	if seconds := common.RelayIdleConnTimeout; seconds > 0 {
		if seconds > maxTimeoutSeconds {
			seconds = maxTimeoutSeconds
		}
		transport.IdleConnTimeout = time.Duration(seconds) * time.Second
	}
	applyHTTPTransportPolicy(transport, policy)
	applyResponseHeaderTimeout(transport)
	applyHTTP2PingIdleTimeout(transport)
	if policy.TLSInsecureSkipVerify || common.TLSInsecureSkipVerify {
		transport.TLSClientConfig = common.InsecureTLSConfig
	}
	return transport
}

func newRelayHTTPClient(rt http.RoundTripper) *http.Client {
	client := &http.Client{
		Transport:     rt,
		CheckRedirect: checkRedirect,
	}
	if common.RelayTimeout != 0 {
		client.Timeout = time.Duration(common.RelayTimeout) * time.Second
	}
	return client
}

// newHTTPClientFromTransportFactory 按策略建客户端：分片数 >1 且非 http1
// 时用分片 RoundTripper，否则用单条传输。
func newHTTPClientFromTransportFactory(policy HTTPTransportPolicy, factory func() *http.Transport) *http.Client {
	if policy.Shards < 1 {
		policy.Shards = 1
	}
	if policy.Protocol == dto.HTTPProtocolHTTP1 || policy.Shards == 1 {
		return newRelayHTTPClient(factory())
	}
	return newRelayHTTPClient(newShardedRoundTripper(policy, factory))
}

func clientCacheKey(proxyURL string, policy HTTPTransportPolicy) string {
	return proxyURL + "\x00" + policy.cacheKeyPart()
}

func getOrCreatePolicyClient(cacheKey string, factory func() (*http.Client, error)) (*http.Client, error) {
	proxyClientLock.Lock()
	defer proxyClientLock.Unlock()
	if client, ok := proxyClients[cacheKey]; ok {
		return client, nil
	}
	client, err := factory()
	if err != nil {
		return nil, err
	}
	proxyClients[cacheKey] = client
	return client, nil
}

func InitHttpClient() {
	httpClient = newRelayHTTPClient(newRelayTransport(defaultHTTPTransportPolicy(), nil, nil))
}

func GetHttpClient() *http.Client {
	return httpClient
}

// GetHttpClientWithProxy returns the default client or a proxy-enabled one when proxyURL is provided.
func GetHttpClientWithProxy(proxyURL string) (*http.Client, error) {
	return GetHttpClientWithProxySettings(proxyURL, dto.ChannelSettings{})
}

// GetHttpClientWithProxySettings 返回按代理 URL 与渠道传输设置缓存的
// HTTP 客户端。默认 auto + 1 分片与无代理直连共享同一客户端池。
func GetHttpClientWithProxySettings(proxyURL string, settings dto.ChannelSettings) (*http.Client, error) {
	policy := NormalizeHTTPTransportPolicy(settings)
	trimmedProxyURL := strings.TrimSpace(proxyURL)
	if trimmedProxyURL == "" {
		return getOrCreateDirectClient(policy)
	}
	return getOrCreatePolicyClient(clientCacheKey(trimmedProxyURL, policy), func() (*http.Client, error) {
		return newProxyClientWithPolicy(trimmedProxyURL, policy)
	})
}

// GetHttpClientWithProxySettingsTimeout 返回按代理 URL 与渠道传输设置缓存的
// 客户端的浅拷贝，仅覆盖 Timeout；Transport 仍共享缓存的传输。
// timeout <= 0 时直接返回缓存的客户端。
func GetHttpClientWithProxySettingsTimeout(proxyURL string, settings dto.ChannelSettings, timeout time.Duration) (*http.Client, error) {
	client, err := GetHttpClientWithProxySettings(proxyURL, settings)
	if err != nil {
		return nil, err
	}
	if timeout <= 0 {
		return client, nil
	}
	clientCopy := *client
	clientCopy.Timeout = timeout
	return &clientCopy, nil
}

// GetHttpClientForChannel 返回按渠道传输设置缓存的直连客户端
// （无代理）。默认策略返回全局客户端。
func GetHttpClientForChannel(settings dto.ChannelSettings) (*http.Client, error) {
	return getOrCreateDirectClient(NormalizeHTTPTransportPolicy(settings))
}

func getOrCreateDirectClient(policy HTTPTransportPolicy) (*http.Client, error) {
	defaultPolicy := defaultHTTPTransportPolicy()
	if policy == defaultPolicy {
		if client := GetHttpClient(); client != nil {
			return client, nil
		}
		// Compatibility with pre-init callers: never assign httpClient outside InitHttpClient.
		return http.DefaultClient, nil
	}
	return getOrCreatePolicyClient(clientCacheKey("", policy), func() (*http.Client, error) {
		return newHTTPClientFromTransportFactory(policy, func() *http.Transport {
			return newRelayTransport(policy, nil, nil)
		}), nil
	})
}

// ResetProxyClientCache 清空代理与非默认策略客户端缓存，确保下次使用时重新初始化
func ResetProxyClientCache() {
	proxyClientLock.Lock()
	defer proxyClientLock.Unlock()
	for _, client := range proxyClients {
		closeIdleConnections(client.Transport)
	}
	if httpClient != nil {
		closeIdleConnections(httpClient.Transport)
	}
	proxyClients = make(map[string]*http.Client)
}

// NewProxyHttpClient 创建支持代理的 HTTP 客户端
func NewProxyHttpClient(proxyURL string) (*http.Client, error) {
	return GetHttpClientWithProxySettings(proxyURL, dto.ChannelSettings{})
}

// newProxyClientWithPolicy 按代理 URL 与传输策略建一个（未缓存的）客户端。
func newProxyClientWithPolicy(proxyURL string, policy HTTPTransportPolicy) (*http.Client, error) {
	if proxyURL == "" {
		if client := GetHttpClient(); client != nil {
			return client, nil
		}
		return http.DefaultClient, nil
	}

	parsedURL, err := url.Parse(proxyURL)
	if err != nil {
		return nil, err
	}

	switch parsedURL.Scheme {
	case "http", "https":
		return newHTTPClientFromTransportFactory(policy, func() *http.Transport {
			return newRelayTransport(policy, parsedURL, nil)
		}), nil

	case "socks5", "socks5h":
		// 获取认证信息
		var auth *proxy.Auth
		if parsedURL.User != nil {
			auth = &proxy.Auth{
				User:     parsedURL.User.Username(),
				Password: "",
			}
			if password, ok := parsedURL.User.Password(); ok {
				auth.Password = password
			}
		}

		// 创建 SOCKS5 代理拨号器
		// proxy.SOCKS5 使用 tcp 参数，所有 TCP 连接包括 DNS 查询都将通过代理进行。行为与 socks5h 相同
		dialer, err := proxy.SOCKS5("tcp", parsedURL.Host, auth, proxy.Direct)
		if err != nil {
			return nil, err
		}

		return newHTTPClientFromTransportFactory(policy, func() *http.Transport {
			return newRelayTransport(policy, nil, dialer)
		}), nil

	default:
		return nil, fmt.Errorf("unsupported proxy scheme: %s, must be http, https, socks5 or socks5h", parsedURL.Scheme)
	}
}
