package helper

import (
	"net/http/httptest"
	"testing"

	"github.com/55gY/new-api-lite/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// R8（上游 rc.52 #8474）：Claude 流式数据帧去掉尾随换行。
// CustomEvent 的 writeData 会在 data 行后补 "\n\n" 作帧分隔，
// ClaudeChunkData 再在 data 里带一个 "\n"，每帧会多出一个空行
// （"data: {...}\n\n\n"），严格的 SSE 解析器会把它当成空帧。
func TestClaudeChunkDataHasNoTrailingNewline(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/v1/messages", nil)

	ClaudeChunkData(c, dto.ClaudeResponse{Type: "content_block_delta"}, `{"type":"content_block_delta"}`)

	require.Equal(t, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\"}\n\n", w.Body.String())
}
