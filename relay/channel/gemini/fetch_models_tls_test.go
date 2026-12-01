package gemini

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/55gY/new-api-lite/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFetchGeminiModelsTLSInsecureSkipVerify 回归：渠道设置开启
// TLSInsecureSkipVerify 时，自签证书上游必须能拉到模型；未开启时失败。
// 修前：FetchGeminiModels 只有 proxyURL 参数，无 setting 入口，
// 自签上游固定报 x509: certificate signed by unknown authority。
func TestFetchGeminiModelsTLSInsecureSkipVerify(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"name":"models/gemini-1.5-flash"}]}`))
	}))
	defer server.Close()

	models, err := FetchGeminiModels(server.URL, "key", dto.ChannelSettings{TLSInsecureSkipVerify: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"gemini-1.5-flash"}, models)

	_, err = FetchGeminiModels(server.URL, "key", dto.ChannelSettings{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "certificate")
}
