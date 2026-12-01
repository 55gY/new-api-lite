package gemini

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/constant"
	"github.com/55gY/new-api-lite/dto"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	relayconstant "github.com/55gY/new-api-lite/relay/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func geminiResponsesTestContext(t *testing.T) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	return c
}

func geminiResponsesTestInfo() *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		OriginModelName: "gemini-2.5-flash",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeGemini,
			UpstreamModelName: "gemini-2.5-flash",
		},
	}
}

// 回归：Responses API 经 Gemini 渠道在转换阶段即报 "not implemented"
// （adaptor.go ConvertOpenAIResponsesRequest 直接返回该错误）。
func TestGeminiResponsesRequestConversion(t *testing.T) {
	c := geminiResponsesTestContext(t)
	adaptor := &Adaptor{}

	converted, err := adaptor.ConvertOpenAIResponsesRequest(c, geminiResponsesTestInfo(), dto.OpenAIResponsesRequest{
		Model:           "gemini-2.5-flash",
		Input:           []byte(`"What is 2+2?"`),
		Instructions:    []byte(`"You are a helpful assistant."`),
		Temperature:     common.GetPointer(0.7),
		TopP:            common.GetPointer(0.9),
		MaxOutputTokens: common.GetPointer(uint(100)),
	})
	require.NoError(t, err)
	require.NotNil(t, converted)

	geminiReq, ok := converted.(*dto.GeminiChatRequest)
	require.True(t, ok, "expected *dto.GeminiChatRequest, got %T", converted)
	require.NotEmpty(t, geminiReq.Contents)
	require.Equal(t, "user", geminiReq.Contents[0].Role)
	require.Len(t, geminiReq.Contents[0].Parts, 1)
	require.Equal(t, "What is 2+2?", geminiReq.Contents[0].Parts[0].Text)
	require.NotNil(t, geminiReq.SystemInstructions)
	require.Len(t, geminiReq.SystemInstructions.Parts, 1)
	require.Equal(t, "You are a helpful assistant.", geminiReq.SystemInstructions.Parts[0].Text)
	require.NotNil(t, geminiReq.GenerationConfig.Temperature)
	require.Equal(t, 0.7, *geminiReq.GenerationConfig.Temperature)
	require.NotNil(t, geminiReq.GenerationConfig.TopP)
	require.Equal(t, 0.9, *geminiReq.GenerationConfig.TopP)
	require.NotNil(t, geminiReq.GenerationConfig.MaxOutputTokens)
	require.Equal(t, uint(100), *geminiReq.GenerationConfig.MaxOutputTokens)
}

// Responses input 为消息数组时，角色与多轮内容应保留，assistant 转为 Gemini 的 model。
func TestGeminiResponsesRequestMessageArray(t *testing.T) {
	c := geminiResponsesTestContext(t)
	adaptor := &Adaptor{}

	converted, err := adaptor.ConvertOpenAIResponsesRequest(c, geminiResponsesTestInfo(), dto.OpenAIResponsesRequest{
		Model: "gemini-2.5-flash",
		Input: []byte(`[
			{"type":"message","role":"user","content":[{"type":"input_text","text":"Hello"}]},
			{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Hi there"}]},
			{"type":"message","role":"user","content":"And then?"}
		]`),
	})
	require.NoError(t, err)
	geminiReq, ok := converted.(*dto.GeminiChatRequest)
	require.True(t, ok, "expected *dto.GeminiChatRequest, got %T", converted)
	require.Len(t, geminiReq.Contents, 3)
	require.Equal(t, "user", geminiReq.Contents[0].Role)
	require.Equal(t, "Hello", geminiReq.Contents[0].Parts[0].Text)
	require.Equal(t, "model", geminiReq.Contents[1].Role)
	require.Equal(t, "Hi there", geminiReq.Contents[1].Parts[0].Text)
	require.Equal(t, "user", geminiReq.Contents[2].Role)
	require.Equal(t, "And then?", geminiReq.Contents[2].Parts[0].Text)
}

// previous_response_id 需要服务端存取上一轮响应，Gemini generateContent 无此能力，应明确报错而非静默丢弃。
func TestGeminiResponsesRequestPreviousResponseIDRejected(t *testing.T) {
	c := geminiResponsesTestContext(t)
	adaptor := &Adaptor{}

	_, err := adaptor.ConvertOpenAIResponsesRequest(c, geminiResponsesTestInfo(), dto.OpenAIResponsesRequest{
		Model:              "gemini-2.5-flash",
		Input:              []byte(`"Hello"`),
		PreviousResponseID: "resp_123",
	})
	require.Error(t, err)
}

// function_call / function_call_output 应转为 Gemini 的 functionCall /
// functionResponse 往返；function 工具直转，web_search_preview 映射为
// CovertOpenAI2Gemini 识别的 googleSearch 伪工具。
func TestGeminiResponsesRequestFunctionCall(t *testing.T) {
	c := geminiResponsesTestContext(t)
	adaptor := &Adaptor{}

	converted, err := adaptor.ConvertOpenAIResponsesRequest(c, geminiResponsesTestInfo(), dto.OpenAIResponsesRequest{
		Model: "gemini-2.5-flash",
		Input: []byte(`[
			{"type":"function_call","call_id":"call_1","name":"get_weather","arguments":"{\"city\":\"Paris\"}"},
			{"type":"function_call_output","call_id":"call_1","output":"sunny"}
		]`),
		Tools: []byte(`[
			{"type":"function","name":"get_weather","description":"Get weather","parameters":{"type":"object","properties":{"city":{"type":"string"}}}},
			{"type":"web_search_preview"}
		]`),
	})
	require.NoError(t, err)
	geminiReq, ok := converted.(*dto.GeminiChatRequest)
	require.True(t, ok, "expected *dto.GeminiChatRequest, got %T", converted)
	require.Len(t, geminiReq.Contents, 2)
	require.Equal(t, "model", geminiReq.Contents[0].Role)
	require.NotNil(t, geminiReq.Contents[0].Parts[0].FunctionCall)
	require.Equal(t, "get_weather", geminiReq.Contents[0].Parts[0].FunctionCall.FunctionName)
	require.Equal(t, "user", geminiReq.Contents[1].Role)
	require.NotNil(t, geminiReq.Contents[1].Parts[0].FunctionResponse)
	require.Equal(t, "get_weather", geminiReq.Contents[1].Parts[0].FunctionResponse.Name)
	toolsJSON := string(geminiReq.Tools)
	require.Contains(t, toolsJSON, "get_weather")
	require.Contains(t, toolsJSON, "googleSearch")
}

func geminiResponsesTestHandlerInfo() *relaycommon.RelayInfo {
	info := geminiResponsesTestInfo()
	info.RelayMode = relayconstant.RelayModeResponses
	return info
}

func TestGeminiResponsesHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

	payload := dto.GeminiChatResponse{
		Candidates: []dto.GeminiChatCandidate{{
			Content: dto.GeminiChatContent{
				Role:  "model",
				Parts: []dto.GeminiPart{{Text: "Hi there"}},
			},
			FinishReason: common.GetPointer("STOP"),
		}},
		UsageMetadata: dto.GeminiUsageMetadata{
			PromptTokenCount:     10,
			CandidatesTokenCount: 5,
			TotalTokenCount:      15,
		},
	}
	body, err := common.Marshal(payload)
	require.NoError(t, err)
	resp := &http.Response{Body: io.NopCloser(bytes.NewReader(body))}

	usage, newAPIError := GeminiResponsesHandler(c, geminiResponsesTestHandlerInfo(), resp)
	require.Nil(t, newAPIError)
	require.NotNil(t, usage)
	require.Equal(t, 10, usage.PromptTokens)
	require.Equal(t, 5, usage.CompletionTokens)
	require.Equal(t, 15, usage.TotalTokens)

	var responsesResp dto.OpenAIResponsesResponse
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &responsesResp))
	require.Equal(t, "response", responsesResp.Object)
	require.Equal(t, "gemini-2.5-flash", responsesResp.Model)
	require.NotEmpty(t, responsesResp.ID)
	require.Len(t, responsesResp.Output, 1)
	require.Equal(t, "message", responsesResp.Output[0].Type)
	require.Len(t, responsesResp.Output[0].Content, 1)
	require.Equal(t, "Hi there", responsesResp.Output[0].Content[0].Text)
	require.NotNil(t, responsesResp.Usage)
	require.Equal(t, 10, responsesResp.Usage.InputTokens)
	require.Equal(t, 5, responsesResp.Usage.OutputTokens)
	require.Equal(t, 15, responsesResp.Usage.TotalTokens)
}

func TestGeminiResponsesHandlerBlocked(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

	payload := dto.GeminiChatResponse{
		PromptFeedback: &dto.GeminiChatPromptFeedback{
			BlockReason: common.GetPointer("SAFETY"),
		},
	}
	body, err := common.Marshal(payload)
	require.NoError(t, err)
	resp := &http.Response{Body: io.NopCloser(bytes.NewReader(body))}

	_, newAPIError := GeminiResponsesHandler(c, geminiResponsesTestHandlerInfo(), resp)
	require.NotNil(t, newAPIError)
}

func TestGeminiResponsesStreamHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

	oldStreamingTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 300
	t.Cleanup(func() { constant.StreamingTimeout = oldStreamingTimeout })

	chunk1 := dto.GeminiChatResponse{
		Candidates: []dto.GeminiChatCandidate{{
			Content: dto.GeminiChatContent{
				Role:  "model",
				Parts: []dto.GeminiPart{{Text: "Hello "}},
			},
		}},
	}
	chunk2 := dto.GeminiChatResponse{
		Candidates: []dto.GeminiChatCandidate{{
			Content: dto.GeminiChatContent{
				Role:  "model",
				Parts: []dto.GeminiPart{{Text: "world"}},
			},
			FinishReason: common.GetPointer("STOP"),
		}},
		UsageMetadata: dto.GeminiUsageMetadata{
			PromptTokenCount:     10,
			CandidatesTokenCount: 5,
			TotalTokenCount:      15,
		},
	}
	chunkData1, err := common.Marshal(chunk1)
	require.NoError(t, err)
	chunkData2, err := common.Marshal(chunk2)
	require.NoError(t, err)
	streamBody := []byte("data: " + string(chunkData1) + "\n" + "data: " + string(chunkData2) + "\n" + "data: [DONE]\n")
	resp := &http.Response{Body: io.NopCloser(bytes.NewReader(streamBody))}

	info := geminiResponsesTestHandlerInfo()
	info.IsStream = true
	usage, newAPIError := GeminiResponsesStreamHandler(c, info, resp)
	require.Nil(t, newAPIError)
	require.NotNil(t, usage)
	require.Equal(t, 10, usage.PromptTokens)
	require.Equal(t, 5, usage.CompletionTokens)
	require.Equal(t, 15, usage.TotalTokens)

	output := recorder.Body.String()
	require.Contains(t, output, "response.created")
	require.Contains(t, output, "response.output_text.delta")
	require.Contains(t, output, "Hello ")
	require.Contains(t, output, "world")
	require.Contains(t, output, "response.completed")
	require.True(t, strings.Contains(output, "Hello world") || strings.Contains(output, "Hello "), "streamed text should be present: %s", output)
}
