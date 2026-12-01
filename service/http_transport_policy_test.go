package service

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/55gY/new-api-lite/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeHTTPTransportPolicy(t *testing.T) {
	policy := NormalizeHTTPTransportPolicy(dto.ChannelSettings{})
	assert.Equal(t, dto.HTTPProtocolAuto, policy.Protocol)
	assert.Equal(t, 1, policy.Shards)
	assert.False(t, policy.TLSInsecureSkipVerify)

	policy = NormalizeHTTPTransportPolicy(dto.ChannelSettings{HTTPProtocol: "http1", HTTP2ConnectionShards: 4})
	assert.Equal(t, dto.HTTPProtocolHTTP1, policy.Protocol)
	assert.Equal(t, 1, policy.Shards)

	policy = NormalizeHTTPTransportPolicy(dto.ChannelSettings{HTTP2ConnectionShards: 4})
	assert.Equal(t, dto.HTTPProtocolAuto, policy.Protocol)
	assert.Equal(t, 4, policy.Shards)

	policy = NormalizeHTTPTransportPolicy(dto.ChannelSettings{HTTPProtocol: "bogus", HTTP2ConnectionShards: 99})
	assert.Equal(t, dto.HTTPProtocolAuto, policy.Protocol)
	assert.Equal(t, dto.MaxHTTP2ConnectionShards, policy.Shards)

	policy = NormalizeHTTPTransportPolicy(dto.ChannelSettings{HTTP2ConnectionShards: -2})
	assert.Equal(t, 1, policy.Shards)

	policy = NormalizeHTTPTransportPolicy(dto.ChannelSettings{TLSInsecureSkipVerify: true})
	assert.True(t, policy.TLSInsecureSkipVerify)
}

func TestApplyHTTPTransportPolicyHTTP1(t *testing.T) {
	transport := &http.Transport{}
	applyHTTPTransportPolicy(transport, HTTPTransportPolicy{Protocol: dto.HTTPProtocolHTTP1, Shards: 1})
	assert.False(t, transport.ForceAttemptHTTP2)
	assert.NotNil(t, transport.TLSNextProto)

	transport = &http.Transport{}
	applyHTTPTransportPolicy(transport, HTTPTransportPolicy{Protocol: dto.HTTPProtocolAuto, Shards: 1})
	assert.True(t, transport.ForceAttemptHTTP2)
}

func TestGetHttpClientForChannelCache(t *testing.T) {
	InitHttpClient()
	defaultClient, err := GetHttpClientForChannel(dto.ChannelSettings{})
	require.NoError(t, err)
	assert.Same(t, GetHttpClient(), defaultClient)

	sharded, err := GetHttpClientForChannel(dto.ChannelSettings{HTTP2ConnectionShards: 2})
	require.NoError(t, err)
	assert.NotSame(t, defaultClient, sharded)

	again, err := GetHttpClientForChannel(dto.ChannelSettings{HTTP2ConnectionShards: 2})
	require.NoError(t, err)
	assert.Same(t, sharded, again)

	http1Client, err := GetHttpClientForChannel(dto.ChannelSettings{HTTPProtocol: "http1"})
	require.NoError(t, err)
	assert.NotSame(t, defaultClient, http1Client)
	transport, ok := http1Client.Transport.(*http.Transport)
	require.True(t, ok)
	assert.NotNil(t, transport.TLSNextProto)
}

func TestShardedRoundTripperServes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	policy := HTTPTransportPolicy{Protocol: dto.HTTPProtocolAuto, Shards: 2}
	factory := func() *http.Transport {
		return &http.Transport{Proxy: nil}
	}
	client := newHTTPClientFromTransportFactory(policy, factory)
	resp, err := client.Get(server.URL)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "HTTP/1.1", resp.Proto)
}
