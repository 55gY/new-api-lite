package relayconvert_test

import (
	"encoding/json" // 仅作 json.RawMessage 类型引用，编解码走 common
	"fmt"
	"strings"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	"github.com/55gY/new-api-lite/service"
	"github.com/55gY/new-api-lite/service/relayconvert"
	relaymedia "github.com/55gY/new-api-lite/service/relayconvert/internal/media"
	"github.com/55gY/new-api-lite/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 回归测试：media resolver 生产接线缺失（审计附录 C，第 35 项）。
//
// SetMediaResolver 生产零调用时，relayconvert 里 ResolveBase64Data /
// DecodeBase64FileData 的 7 处调用都会报 "resolver is not configured"，
// AdvancedCustom 转换中任何带图片/文件 part 的请求在生产恒失败。
// 接线后：service.InitMediaResolver 把 service.GetBase64Data /
// DecodeBase64FileData 接到 media 解析器上，7 处调用点全部打通。
// 本测试走 AdvancedCustom adaptor 同一条分发入口
// （relayconvert.ConvertRequestByID），用离线 data: URL 数据，不走网络。
//
// 注意：internal/media 只允许 service/relayconvert/ 树下的包 import，
// 所以本测试用外部测试包 relayconvert_test，放在 service/relayconvert/ 目录下。

// 1x1 PNG 与一段假 PDF 数据（离线测试用）。
const (
	mediaResolverTestPngBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
	mediaResolverTestPdfBase64 = "JVBERi1mYWtl" // "%PDF-fake"
)

func mediaResolverTestPngDataURL() string {
	return "data:image/png;base64," + mediaResolverTestPngBase64
}

func mediaResolverTestImageChatRequest(t *testing.T) dto.GeneralOpenAIRequest {
	t.Helper()
	// 经 JSON 构建，与生产请求一致：转换器会复制 Message（只拷 Content，
	// 不拷未导出的 parsedContent），直接 SetMediaContent 构造的请求在复制后
	// 会丢媒体内容，覆盖不到解析器调用点。
	raw := fmt.Sprintf(`{"model":"claude-test","messages":[{"role":"user","content":[`+
		`{"type":"text","text":"look"},`+
		`{"type":"image_url","image_url":{"url":"%s"}}]}]}`,
		mediaResolverTestPngDataURL())
	var req dto.GeneralOpenAIRequest
	require.NoError(t, common.Unmarshal([]byte(raw), &req))
	return req
}

func mediaResolverTestMarkdownImageChatRequest(t *testing.T) dto.GeneralOpenAIRequest {
	t.Helper()
	raw := fmt.Sprintf(`{"model":"gemini-test","messages":[{"role":"user","content":[`+
		`{"type":"text","text":"see ![img](%s)"}]}]}`,
		mediaResolverTestPngDataURL())
	var req dto.GeneralOpenAIRequest
	require.NoError(t, common.Unmarshal([]byte(raw), &req))
	return req
}

func mediaResolverTestResponsesRequest(model, input string) *dto.OpenAIResponsesRequest {
	return &dto.OpenAIResponsesRequest{
		Model: model,
		Input: json.RawMessage(input),
	}
}

func mediaResolverTestImageResponsesInput() string {
	return fmt.Sprintf(`[{"role":"user","content":[{"type":"input_text","text":"look"},`+
		`{"type":"input_image","image_url":"%s"}]}]`, mediaResolverTestPngDataURL())
}

func mediaResolverTestFileResponsesInput() string {
	return fmt.Sprintf(`[{"role":"user","content":[{"type":"input_file",`+
		`"file_data":"data:application/pdf;base64,%s","filename":"doc.pdf"}]}]`, mediaResolverTestPdfBase64)
}

func mediaResolverTestToolOutputResponsesInput() string {
	return fmt.Sprintf(`[{"type":"function_call","call_id":"call_1","name":"get_weather","arguments":"{}"},`+
		`{"type":"function_call_output","call_id":"call_1","output":[{"type":"input_image","image_url":"%s"}]}]`,
		mediaResolverTestPngDataURL())
}

func TestMediaResolverUnwiredReportsNotConfigured(t *testing.T) {
	// 接线前的生产状态：解析器未配置，两个入口都报未配置错误，
	// 带图片 part 的 AdvancedCustom 转换随之失败。
	relaymedia.SetMediaResolver(relaymedia.MediaResolver{})

	source := types.NewFileSourceFromData(mediaResolverTestPngDataURL(), "")
	_, _, err := relaymedia.ResolveBase64Data(nil, source)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "resolver is not configured")

	_, _, err = relaymedia.DecodeBase64FileData(mediaResolverTestPngDataURL())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "resolver is not configured")

	_, err = relayconvert.ConvertRequestByID(nil, nil,
		relayconvert.ConverterOpenAIChatToClaudeMessages, mediaResolverTestImageChatRequest(t))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "resolver is not configured")
}

func TestInitMediaResolverWiresRelayconvertMedia(t *testing.T) {
	// 从未接线状态开始，接线后 7 处调用点全部打通。
	relaymedia.SetMediaResolver(relaymedia.MediaResolver{})
	service.InitMediaResolver()

	t.Run("解析器已配置", func(t *testing.T) {
		source := types.NewFileSourceFromData(mediaResolverTestPngDataURL(), "")
		base64Data, mimeType, err := relaymedia.ResolveBase64Data(nil, source)
		require.NoError(t, err)
		assert.Equal(t, mediaResolverTestPngBase64, base64Data)
		assert.Equal(t, "image/png", mimeType)

		format, base64String, err := relaymedia.DecodeBase64FileData(mediaResolverTestPngDataURL())
		require.NoError(t, err)
		assert.Equal(t, "image/png", format)
		assert.Equal(t, mediaResolverTestPngBase64, base64String)
	})

	t.Run("chat转Claude带图片part", func(t *testing.T) {
		// 调用点 1：oai_chat/to_claude_messages_req.go ResolveBase64Data。
		result, err := relayconvert.ConvertRequestByID(nil, nil,
			relayconvert.ConverterOpenAIChatToClaudeMessages, mediaResolverTestImageChatRequest(t))
		require.NoError(t, err)
		claudeReq, ok := result.(*dto.ClaudeRequest)
		require.True(t, ok, "result type %T", result)
		require.Len(t, claudeReq.Messages, 1)
		raw, err := common.Marshal(claudeReq.Messages[0].Content)
		require.NoError(t, err)
		var parts []dto.ClaudeMediaMessage
		require.NoError(t, common.Unmarshal(raw, &parts))
		require.Len(t, parts, 2)
		assert.Equal(t, "text", parts[0].Type)
		assert.Equal(t, "image", parts[1].Type)
		require.NotNil(t, parts[1].Source)
		assert.Equal(t, "base64", parts[1].Source.Type)
		assert.Equal(t, "image/png", parts[1].Source.MediaType)
		assert.Equal(t, mediaResolverTestPngBase64, parts[1].Source.Data)
	})

	t.Run("chat转Gemini图片part", func(t *testing.T) {
		// 调用点 3：oai_chat/to_gemini_chat_req.go ResolveBase64Data。
		result, err := relayconvert.ConvertRequestByID(nil, nil,
			relayconvert.ConverterOpenAIChatToGeminiContent, mediaResolverTestImageChatRequest(t))
		require.NoError(t, err)
		geminiReq, ok := result.(*dto.GeminiChatRequest)
		require.True(t, ok, "result type %T", result)
		require.Len(t, geminiReq.Contents, 1)
		var found bool
		for _, part := range geminiReq.Contents[0].Parts {
			if part.InlineData != nil && part.InlineData.MimeType == "image/png" {
				assert.Equal(t, mediaResolverTestPngBase64, part.InlineData.Data)
				found = true
			}
		}
		assert.True(t, found, "Gemini 内容里没有 image/png inlineData part")
	})

	t.Run("chat转Gemini文本内markdown图片", func(t *testing.T) {
		// 调用点 2：oai_chat/to_gemini_chat_req.go DecodeBase64FileData。
		result, err := relayconvert.ConvertRequestByID(nil, nil,
			relayconvert.ConverterOpenAIChatToGeminiContent, mediaResolverTestMarkdownImageChatRequest(t))
		require.NoError(t, err)
		geminiReq, ok := result.(*dto.GeminiChatRequest)
		require.True(t, ok, "result type %T", result)
		require.Len(t, geminiReq.Contents, 1)
		var found bool
		for _, part := range geminiReq.Contents[0].Parts {
			if part.InlineData != nil && part.InlineData.MimeType == "image/png" {
				assert.Equal(t, mediaResolverTestPngBase64, part.InlineData.Data)
				found = true
			}
		}
		assert.True(t, found, "Gemini 内容里没有 markdown 图片转出的 inlineData part")
	})

	t.Run("responses转Claude带图片part", func(t *testing.T) {
		// 调用点 4：oai_responses/to_claude_req.go ResolveBase64Data。
		req := mediaResolverTestResponsesRequest("claude-sonnet-4-5", mediaResolverTestImageResponsesInput())
		result, err := relayconvert.ConvertRequestByID(nil, nil,
			relayconvert.ConverterOpenAIResponsesToClaudeMessages, req)
		require.NoError(t, err)
		claudeReq, ok := result.(*dto.ClaudeRequest)
		require.True(t, ok, "result type %T", result)
		require.Len(t, claudeReq.Messages, 1)
		raw, err := common.Marshal(claudeReq.Messages[0].Content)
		require.NoError(t, err)
		var parts []dto.ClaudeMediaMessage
		require.NoError(t, common.Unmarshal(raw, &parts))
		require.Len(t, parts, 2)
		assert.Equal(t, "image", parts[1].Type)
		require.NotNil(t, parts[1].Source)
		assert.Equal(t, mediaResolverTestPngBase64, parts[1].Source.Data)
	})

	t.Run("responses转Gemini带图片part", func(t *testing.T) {
		// 调用点 5：oai_responses/to_gemini_req.go ResolveBase64Data。
		req := mediaResolverTestResponsesRequest("gemini-2.5-flash", mediaResolverTestImageResponsesInput())
		result, err := relayconvert.ConvertRequestByID(nil, nil,
			relayconvert.ConverterOpenAIResponsesToGemini, req)
		require.NoError(t, err)
		geminiReq, ok := result.(*dto.GeminiChatRequest)
		require.True(t, ok, "result type %T", result)
		require.Len(t, geminiReq.Contents, 1)
		var found bool
		for _, part := range geminiReq.Contents[0].Parts {
			if part.InlineData != nil && part.InlineData.MimeType == "image/png" {
				assert.Equal(t, mediaResolverTestPngBase64, part.InlineData.Data)
				found = true
			}
		}
		assert.True(t, found, "Gemini 内容里没有 image/png inlineData part")
	})

	t.Run("responses转Gemini工具输出图片被携带", func(t *testing.T) {
		// 调用点 6：oai_responses/to_gemini_req.go 工具输出 ResolveBase64Data。
		// 该处报错会被吞掉（媒体静默丢弃），不断言错误，断言媒体被携带。
		req := mediaResolverTestResponsesRequest("gemini-1.5-flash", mediaResolverTestToolOutputResponsesInput())
		result, err := relayconvert.ConvertRequestByID(nil, nil,
			relayconvert.ConverterOpenAIResponsesToGemini, req)
		require.NoError(t, err)
		geminiReq, ok := result.(*dto.GeminiChatRequest)
		require.True(t, ok, "result type %T", result)
		var found bool
		for _, content := range geminiReq.Contents {
			for _, part := range content.Parts {
				if part.InlineData != nil && part.InlineData.MimeType == "image/png" {
					assert.Equal(t, mediaResolverTestPngBase64, part.InlineData.Data)
					found = true
				}
			}
		}
		assert.True(t, found, "工具输出里的图片没有被携带到 Gemini 内容")
	})

	t.Run("responses转chat带文件part", func(t *testing.T) {
		// 调用点 7：oai_responses/to_oai_chat_req.go ResolveBase64Data。
		req := mediaResolverTestResponsesRequest("gpt-test", mediaResolverTestFileResponsesInput())
		result, err := relayconvert.ConvertRequestByID(nil, nil,
			relayconvert.ConverterOpenAIResponsesToOpenAIChat, req)
		require.NoError(t, err)
		chatReq, ok := result.(*dto.GeneralOpenAIRequest)
		require.True(t, ok, "result type %T", result)
		raw, err := common.Marshal(chatReq)
		require.NoError(t, err)
		assert.Contains(t, string(raw),
			"data:application/pdf;base64,"+mediaResolverTestPdfBase64)
		assert.NotContains(t, strings.ToLower(string(raw)), "resolver is not configured")
	})
}
