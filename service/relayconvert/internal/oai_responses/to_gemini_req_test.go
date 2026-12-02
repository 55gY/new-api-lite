package oairesponses

import (
	"encoding/json" // 仅作 json.RawMessage 类型引用，编解码走 common
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	"github.com/55gY/new-api-lite/setting/model_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func geminiInfo(model string) *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: model}}
}

func enableGeminiThinkingAdapter(t *testing.T) {
	t.Helper()
	settings := model_setting.GetGeminiSettings()
	originalEnabled := settings.ThinkingAdapterEnabled
	originalPercentage := settings.ThinkingAdapterBudgetTokensPercentage
	settings.ThinkingAdapterEnabled = true
	settings.ThinkingAdapterBudgetTokensPercentage = 0.6
	t.Cleanup(func() {
		settings.ThinkingAdapterEnabled = originalEnabled
		settings.ThinkingAdapterBudgetTokensPercentage = originalPercentage
	})
}

func TestResponsesRequestToGeminiBasic(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model:        "gemini-2.5-flash",
		Instructions: json.RawMessage(`"Be concise"`),
		Input:        json.RawMessage(`"hello"`),
		Temperature:  common.GetPointer(0.7),
	}
	got, err := ResponsesRequestToGeminiChat(nil, req, nil)
	require.NoError(t, err)
	require.NotNil(t, got.SystemInstructions)
	require.Len(t, got.SystemInstructions.Parts, 1)
	assert.Equal(t, "Be concise", got.SystemInstructions.Parts[0].Text)
	require.Len(t, got.Contents, 1)
	assert.Equal(t, "user", got.Contents[0].Role)
	require.Len(t, got.Contents[0].Parts, 1)
	assert.Equal(t, "hello", got.Contents[0].Parts[0].Text)
	assert.InDelta(t, 0.7, *got.GenerationConfig.Temperature, 0.001)
	// 安全设置沿用 lite 的 chat→gemini 做法：全部类别都发。
	assert.Len(t, got.SafetySettings, 4)
	for _, setting := range got.SafetySettings {
		assert.Equal(t, "OFF", setting.Threshold)
	}
	assert.Nil(t, got.GenerationConfig.ThinkingConfig)
}

func TestResponsesRequestToGeminiReasoningBudget(t *testing.T) {
	// 2.5 系 effort→budget：high 80%、medium 50%、low 20%、minimal 5%
	//（上限 24576），与 lite 的 chat→gemini 共用同一张表。
	cases := []struct {
		effort string
		budget int
	}{
		{"high", 19660},
		{"medium", 12288},
		{"low", 4915},
		{"minimal", 1228},
	}
	for _, tc := range cases {
		req := &dto.OpenAIResponsesRequest{
			Model:     "gemini-2.5-flash",
			Input:     json.RawMessage(`"hi"`),
			Reasoning: &dto.Reasoning{Effort: tc.effort},
		}
		got, err := ResponsesRequestToGeminiChat(nil, req, nil)
		require.NoError(t, err, "effort %s", tc.effort)
		require.NotNil(t, got.GenerationConfig.ThinkingConfig, "effort %s", tc.effort)
		require.NotNil(t, got.GenerationConfig.ThinkingConfig.ThinkingBudget, "effort %s", tc.effort)
		assert.Equal(t, tc.budget, *got.GenerationConfig.ThinkingConfig.ThinkingBudget, "effort %s", tc.effort)
	}
}

func TestResponsesRequestToGeminiReasoningLevel(t *testing.T) {
	// 3 系 effort→level：原样映射，xhigh/max 钳制到 high，none 用 minimal。
	cases := []struct {
		effort string
		level  string
	}{
		{"high", "high"},
		{"medium", "medium"},
		{"low", "low"},
		{"minimal", "minimal"},
		{"xhigh", "high"},
		{"max", "high"},
		{"none", "minimal"},
	}
	for _, tc := range cases {
		req := &dto.OpenAIResponsesRequest{
			Model:     "gemini-3-pro-preview",
			Input:     json.RawMessage(`"hi"`),
			Reasoning: &dto.Reasoning{Effort: tc.effort},
		}
		got, err := ResponsesRequestToGeminiChat(nil, req, nil)
		require.NoError(t, err, "effort %s", tc.effort)
		require.NotNil(t, got.GenerationConfig.ThinkingConfig, "effort %s", tc.effort)
		assert.Equal(t, tc.level, got.GenerationConfig.ThinkingConfig.ThinkingLevel, "effort %s", tc.effort)
		assert.Nil(t, got.GenerationConfig.ThinkingConfig.ThinkingBudget, "effort %s", tc.effort)
	}
}

func TestResponsesRequestToGeminiReasoningNoneAndSummary(t *testing.T) {
	// none：2.5-flash 用 budget 0 关掉；2.5-pro 关不掉，不合成配置。
	req := &dto.OpenAIResponsesRequest{
		Model:     "gemini-2.5-flash",
		Input:     json.RawMessage(`"hi"`),
		Reasoning: &dto.Reasoning{Effort: "none"},
	}
	got, err := ResponsesRequestToGeminiChat(nil, req, nil)
	require.NoError(t, err)
	require.NotNil(t, got.GenerationConfig.ThinkingConfig)
	require.NotNil(t, got.GenerationConfig.ThinkingConfig.ThinkingBudget)
	assert.Equal(t, 0, *got.GenerationConfig.ThinkingConfig.ThinkingBudget)

	req = &dto.OpenAIResponsesRequest{
		Model:     "gemini-2.5-pro",
		Input:     json.RawMessage(`"hi"`),
		Reasoning: &dto.Reasoning{Effort: "none"},
	}
	got, err = ResponsesRequestToGeminiChat(nil, req, nil)
	require.NoError(t, err)
	assert.Nil(t, got.GenerationConfig.ThinkingConfig)

	// Summary 非空 → IncludeThoughts=true（budget 正常时）。
	req = &dto.OpenAIResponsesRequest{
		Model:     "gemini-2.5-flash",
		Input:     json.RawMessage(`"hi"`),
		Reasoning: &dto.Reasoning{Effort: "medium", Summary: "auto"},
	}
	got, err = ResponsesRequestToGeminiChat(nil, req, nil)
	require.NoError(t, err)
	require.NotNil(t, got.GenerationConfig.ThinkingConfig)
	assert.Equal(t, 12288, *got.GenerationConfig.ThinkingConfig.ThinkingBudget)
	assert.True(t, got.GenerationConfig.ThinkingConfig.IncludeThoughts)

	// Summary 非空但思考被关掉（budget 0）时不加 IncludeThoughts。
	req = &dto.OpenAIResponsesRequest{
		Model:     "gemini-2.5-flash",
		Input:     json.RawMessage(`"hi"`),
		Reasoning: &dto.Reasoning{Effort: "none", Summary: "auto"},
	}
	got, err = ResponsesRequestToGeminiChat(nil, req, nil)
	require.NoError(t, err)
	require.NotNil(t, got.GenerationConfig.ThinkingConfig)
	assert.Equal(t, 0, *got.GenerationConfig.ThinkingConfig.ThinkingBudget)
	assert.False(t, got.GenerationConfig.ThinkingConfig.IncludeThoughts)
}

func TestResponsesRequestToGeminiReasoningUnknownModelAndEffort(t *testing.T) {
	// 未知模型不合成强度，只应用 Summary 对应的 IncludeThoughts。
	req := &dto.OpenAIResponsesRequest{
		Model:     "gemini-unknown-x",
		Input:     json.RawMessage(`"hi"`),
		Reasoning: &dto.Reasoning{Effort: "medium", Summary: "auto"},
	}
	got, err := ResponsesRequestToGeminiChat(nil, req, nil)
	require.NoError(t, err)
	require.NotNil(t, got.GenerationConfig.ThinkingConfig)
	assert.Nil(t, got.GenerationConfig.ThinkingConfig.ThinkingBudget)
	assert.Equal(t, "", got.GenerationConfig.ThinkingConfig.ThinkingLevel)
	assert.True(t, got.GenerationConfig.ThinkingConfig.IncludeThoughts)

	// 未知 effort 报错。
	req = &dto.OpenAIResponsesRequest{
		Model:     "gemini-2.5-flash",
		Input:     json.RawMessage(`"hi"`),
		Reasoning: &dto.Reasoning{Effort: "ultra"},
	}
	_, err = ResponsesRequestToGeminiChat(nil, req, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported reasoning effort")
}

func TestResponsesRequestToGeminiThinkingAdapterPath(t *testing.T) {
	// adapter 开启时 ApplyThinkingConfig 先生效（模型后缀 -thinking 触发），
	// effort 合成不再覆盖：budget = 0.6 × MaxOutputTokens（24576 → 14745）。
	enableGeminiThinkingAdapter(t)
	maxOutputTokens := uint(24576)
	req := &dto.OpenAIResponsesRequest{
		Model:           "gemini-2.5-flash-thinking",
		Input:           json.RawMessage(`"hi"`),
		MaxOutputTokens: &maxOutputTokens,
		Reasoning:       &dto.Reasoning{Effort: "medium"},
	}
	got, err := ResponsesRequestToGeminiChat(nil, req, geminiInfo("gemini-2.5-flash-thinking"))
	require.NoError(t, err)
	require.NotNil(t, got.GenerationConfig.ThinkingConfig)
	require.NotNil(t, got.GenerationConfig.ThinkingConfig.ThinkingBudget)
	assert.Equal(t, 14745, *got.GenerationConfig.ThinkingConfig.ThinkingBudget)
	assert.True(t, got.GenerationConfig.ThinkingConfig.IncludeThoughts)
}

func TestResponsesRequestToGeminiToolsAndToolChoice(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model:      "gemini-2.5-flash",
		Input:      json.RawMessage(`"hi"`),
		Tools:      json.RawMessage(`[{"type":"function","name":"get_weather","description":"weather","parameters":{"type":"object","properties":{"city":{"type":"string"}}}}]`),
		ToolChoice: json.RawMessage(`"auto"`),
	}
	got, err := ResponsesRequestToGeminiChat(nil, req, nil)
	require.NoError(t, err)
	var tools []dto.GeminiChatTool
	require.NoError(t, common.Unmarshal(got.Tools, &tools))
	require.Len(t, tools, 1)
	declBytes, err := common.Marshal(tools[0].FunctionDeclarations)
	require.NoError(t, err)
	var fns []dto.FunctionRequest
	require.NoError(t, common.Unmarshal(declBytes, &fns))
	require.Len(t, fns, 1)
	fn := fns[0]
	assert.Equal(t, "get_weather", fn.Name)
	assert.Equal(t, "weather", fn.Description)
	require.NotNil(t, got.ToolConfig)
	require.NotNil(t, got.ToolConfig.FunctionCallingConfig)
	assert.Equal(t, dto.FunctionCallingConfigMode("AUTO"), got.ToolConfig.FunctionCallingConfig.Mode)
}

func TestResponsesRequestToGeminiFunctionCallRoundTrip(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model: "gemini-2.5-flash",
		Input: json.RawMessage(`[
			{"type":"function_call","call_id":"call_1","name":"get_weather","arguments":"{\"city\":\"Paris\"}"},
			{"type":"function_call_output","call_id":"call_1","output":"sunny, 21C"}
		]`),
	}
	got, err := ResponsesRequestToGeminiChat(nil, req, nil)
	require.NoError(t, err)
	require.Len(t, got.Contents, 2)
	assert.Equal(t, "model", got.Contents[0].Role)
	require.Len(t, got.Contents[0].Parts, 1)
	require.NotNil(t, got.Contents[0].Parts[0].FunctionCall)
	assert.Equal(t, "get_weather", got.Contents[0].Parts[0].FunctionCall.FunctionName)
	assert.Equal(t, "call_1", got.Contents[0].Parts[0].FunctionCall.ID)
	assert.Equal(t, "user", got.Contents[1].Role)
	require.Len(t, got.Contents[1].Parts, 1)
	require.NotNil(t, got.Contents[1].Parts[0].FunctionResponse)
	assert.Equal(t, "get_weather", got.Contents[1].Parts[0].FunctionResponse.Name)
	assert.Equal(t, map[string]any{"content": "sunny, 21C"}, got.Contents[1].Parts[0].FunctionResponse.Response)
	assert.Equal(t, json.RawMessage(`"call_1"`), got.Contents[1].Parts[0].FunctionResponse.ID)
}

func TestResponsesRequestToGeminiTextFormat(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model: "gemini-2.5-flash",
		Input: json.RawMessage(`"hi"`),
		Text:  json.RawMessage(`{"format":{"type":"json_schema","name":"answer","schema":{"type":"object","properties":{"city":{"type":"string"}}}}}`),
	}
	got, err := ResponsesRequestToGeminiChat(nil, req, nil)
	require.NoError(t, err)
	assert.Equal(t, "application/json", got.GenerationConfig.ResponseMimeType)
	require.NotNil(t, got.GenerationConfig.ResponseSchema)
}

func TestResponsesRequestToGeminiInvalid(t *testing.T) {
	_, err := ResponsesRequestToGeminiChat(nil, nil, nil)
	require.Error(t, err)

	_, err = ResponsesRequestToGeminiChat(nil, &dto.OpenAIResponsesRequest{Input: json.RawMessage(`"hi"`)}, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "model is required")

	_, err = ResponsesRequestToGeminiChat(nil, &dto.OpenAIResponsesRequest{
		Model:              "gemini-2.5-flash",
		Input:              json.RawMessage(`"hi"`),
		PreviousResponseID: "resp_123",
	}, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "previous_response_id")
}
