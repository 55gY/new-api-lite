package ollama

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/55gY/new-api-lite/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFetchOllamaModelsTLSInsecureSkipVerify 回归：渠道设置开启
// TLSInsecureSkipVerify 时，自签证书上游必须能拉到模型；未开启时失败。
// 修前：FetchOllamaModels 内部用 &http.Client{}，无 setting 入口，
// 自签上游固定报 x509: certificate signed by unknown authority。
func TestFetchOllamaModelsTLSInsecureSkipVerify(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"name":"llama3"}]}`))
	}))
	defer server.Close()

	models, err := FetchOllamaModels(server.URL, "", dto.ChannelSettings{TLSInsecureSkipVerify: true})
	require.NoError(t, err)
	require.Len(t, models, 1)
	assert.Equal(t, "llama3", models[0].Name)

	_, err = FetchOllamaModels(server.URL, "", dto.ChannelSettings{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "certificate")
}

// TestFetchOllamaVersionTLSInsecureSkipVerify 回归：版本接口同样走渠道设置。
func TestFetchOllamaVersionTLSInsecureSkipVerify(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"0.1.0"}`))
	}))
	defer server.Close()

	version, err := FetchOllamaVersion(server.URL, "", dto.ChannelSettings{TLSInsecureSkipVerify: true})
	require.NoError(t, err)
	assert.Equal(t, "0.1.0", version)

	_, err = FetchOllamaVersion(server.URL, "", dto.ChannelSettings{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "certificate")
}
