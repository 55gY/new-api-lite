package gemini

import (
	"net/http/httptest"
	"testing"

	"github.com/55gY/new-api-lite/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func geminiMultiPartResponse() dto.GeminiChatResponse {
	return dto.GeminiChatResponse{
		Candidates: []dto.GeminiChatCandidate{
			{
				Content: dto.GeminiChatContent{
					Role: "model",
					Parts: []dto.GeminiPart{
						{Text: "Hello "},
						{Text: "world"},
						{Text: "!"},
					},
				},
			},
		},
	}
}

// R7（上游 rc.52 #8136）：Gemini 多个连续文本片段在 chat 响应里应原样拼接，
// 旧实现在每两个片段之间插一个换行，"Hello " + "world" 会变成 "Hello \nworld"。
func TestGeminiTextPartsConcatenatedVerbatim(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	resp := responseGeminiChat2OpenAI(c, &dto.GeminiChatResponse{
		Candidates: geminiMultiPartResponse().Candidates,
	})
	require.NotNil(t, resp)
	require.Len(t, resp.Choices, 1)
	require.Equal(t, "Hello world!", resp.Choices[0].Message.StringContent())

	streamResp, _ := streamResponseGeminiChat2OpenAI(&dto.GeminiChatResponse{
		Candidates: geminiMultiPartResponse().Candidates,
	})
	require.NotNil(t, streamResp)
	require.Len(t, streamResp.Choices, 1)
	require.Equal(t, "Hello world!", streamResp.Choices[0].Delta.GetContentString())
}

// 文本与非文本段之间仍保留换行分隔：图片前后的文本不粘连。
func TestGeminiTextPartsSeparatedFromMedia(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	response := dto.GeminiChatResponse{
		Candidates: []dto.GeminiChatCandidate{
			{
				Content: dto.GeminiChatContent{
					Role: "model",
					Parts: []dto.GeminiPart{
						{Text: "Hello"},
						{InlineData: &dto.GeminiInlineData{MimeType: "image/png", Data: "AAA"}},
						{Text: "world"},
					},
				},
			},
		},
	}
	resp := responseGeminiChat2OpenAI(c, &response)
	require.NotNil(t, resp)
	require.Equal(t, "Hello\n![image](data:image/png;base64,AAA)\nworld", resp.Choices[0].Message.StringContent())

	streamResp, _ := streamResponseGeminiChat2OpenAI(&response)
	require.NotNil(t, streamResp)
	require.Equal(t, "Hello\n![image](data:image/png;base64,AAA)\nworld", streamResp.Choices[0].Delta.GetContentString())
}
