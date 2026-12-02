package oaichat

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 修前对照：Fail/StartHostedTool/CompleteHostedTool 在实现前不存在，
// 本文件编译失败即为 FAIL；实现后全部通过。

func streamEventTypes(events []ChatToResponsesStreamEvent) []string {
	types := make([]string, 0, len(events))
	for _, event := range events {
		types = append(types, event.Type)
	}
	return types
}

func textChunk(id, model, text string) *dto.ChatCompletionsStreamResponse {
	chunk := &dto.ChatCompletionsStreamResponse{
		Id:      id,
		Model:   model,
		Created: 1,
		Choices: []dto.ChatCompletionsStreamResponseChoice{
			{Index: 0},
		},
	}
	chunk.Choices[0].Delta.SetContentString(text)
	return chunk
}

func TestChatToResponsesStreamFailAfterText(t *testing.T) {
	state := NewChatToResponsesStreamState("resp_1", "gpt-4o")
	events, err := ChatCompletionsStreamChunkToResponsesEvents(textChunk("resp_1", "gpt-4o", "hi"), state)
	require.NoError(t, err)
	require.Contains(t, streamEventTypes(events), "response.output_text.delta")

	failed := state.Fail("server_error", "boom", "")
	require.NotEmpty(t, failed)
	types := streamEventTypes(failed)
	assert.Contains(t, types, "response.output_text.done")
	assert.Contains(t, types, "response.output_item.done")
	assert.Contains(t, types, "response.error")
	assert.Contains(t, types, "response.failed")

	var errorEvent, failedEvent *ChatToResponsesStreamEvent
	for i := range failed {
		switch failed[i].Type {
		case "response.error":
			errorEvent = &failed[i]
		case "response.failed":
			failedEvent = &failed[i]
		}
	}
	require.NotNil(t, errorEvent)
	assert.Equal(t, "server_error", errorEvent.Payload.Code)
	assert.Equal(t, "boom", errorEvent.Payload.Message)
	require.NotNil(t, failedEvent)
	require.NotNil(t, failedEvent.Payload.Response)
	assert.Contains(t, string(failedEvent.Payload.Response.Status), "failed")
	errMap, ok := failedEvent.Payload.Response.Error.(map[string]any)
	require.True(t, ok, "got %T", failedEvent.Payload.Response.Error)
	assert.Equal(t, "server_error", errMap["code"])
	assert.Equal(t, "boom", errMap["message"])

	// 已终结：再次 Fail 与 Finalize 均不再发事件。
	assert.Empty(t, state.Fail("server_error", "again", ""))
	assert.Empty(t, FinalizeChatCompletionsStreamToResponses(state))
}

func TestChatToResponsesStreamFailBeforeAnyChunk(t *testing.T) {
	state := NewChatToResponsesStreamState("resp_1", "gpt-4o")
	failed := state.Fail("", "", "")
	require.NotEmpty(t, failed)
	assert.Equal(t, "response.created", failed[0].Type)
	assert.Contains(t, streamEventTypes(failed), "response.failed")
}

func TestChatToResponsesStreamStartHostedToolWebSearch(t *testing.T) {
	state := NewChatToResponsesStreamState("resp_1", "gpt-4o")
	events, err := state.StartHostedTool(HostedToolStreamStart{
		Type:   "web_search_call",
		ID:     "ws_1",
		Action: []byte(`{"query":"Paris"}`),
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"response.created",
		"response.output_item.added",
		"response.web_search_call.in_progress",
		"response.web_search_call.searching",
	}, streamEventTypes(events))
	added := events[1].Payload.Item
	require.NotNil(t, added)
	assert.Equal(t, "web_search_call", added.Type)
	assert.Equal(t, "in_progress", added.Status)
	assert.JSONEq(t, `{"type":"search","query":"Paris"}`, string(added.Action))

	done, err := state.CompleteHostedTool(HostedToolStreamResult{Type: "web_search_call", ID: "ws_1"})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"response.web_search_call.completed",
		"response.output_item.done",
	}, streamEventTypes(done))
	assert.Equal(t, "completed", done[1].Payload.Item.Status)

	final := FinalizeChatCompletionsStreamToResponses(state)
	require.NotEmpty(t, final)
	assert.Equal(t, "response.completed", final[len(final)-1].Type)
	completed := final[len(final)-1].Payload.Response
	require.NotNil(t, completed)
	require.Len(t, completed.Output, 1)
	assert.Equal(t, "web_search_call", completed.Output[0].Type)
	assert.Equal(t, "completed", completed.Output[0].Status)
}

func TestChatToResponsesStreamStartHostedToolMCP(t *testing.T) {
	state := NewChatToResponsesStreamState("resp_1", "gpt-4o")
	events, err := state.StartHostedTool(HostedToolStreamStart{
		Type:        "mcp_call",
		ID:          "mcp_1",
		Name:        "get_weather",
		Action:      []byte(`{"city":"Paris"}`),
		ServerLabel: "weather",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"response.created",
		"response.output_item.added",
		"response.mcp_call.in_progress",
		"response.mcp_call_arguments.delta",
		"response.mcp_call_arguments.done",
	}, streamEventTypes(events))
	assert.Equal(t, `{"city":"Paris"}`, events[3].Payload.Delta)
	require.NotNil(t, events[4].Payload.Arguments)
	assert.Equal(t, `{"city":"Paris"}`, *events[4].Payload.Arguments)

	done, err := state.CompleteHostedTool(HostedToolStreamResult{Type: "mcp_call", ID: "mcp_1", Result: []byte(`"sunny"`)})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"response.mcp_call.completed",
		"response.output_item.done",
	}, streamEventTypes(done))
	assert.JSONEq(t, `"sunny"`, string(done[1].Payload.Item.Output))
}

func TestChatToResponsesStreamHostedToolErrors(t *testing.T) {
	state := NewChatToResponsesStreamState("resp_1", "gpt-4o")

	_, err := state.StartHostedTool(HostedToolStreamStart{Type: "web_search_call", Action: []byte(`{"query":"x"}`)})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing an id")

	_, err = state.StartHostedTool(HostedToolStreamStart{Type: "web_search_call", ID: "ws_1", Action: []byte(`{"query":"x"}`)})
	require.NoError(t, err)
	_, err = state.StartHostedTool(HostedToolStreamStart{Type: "web_search_call", ID: "ws_1", Action: []byte(`{"query":"y"}`)})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate")

	_, err = state.StartHostedTool(HostedToolStreamStart{Type: "web_search_call", ID: "ws_2", Action: []byte(`{"query":"x"}`), Caller: []byte(`{"id":"caller"}`)})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "caller provenance")

	_, err = state.StartHostedTool(HostedToolStreamStart{Type: "mcp_call", ID: "mcp_1", Name: "tool"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "server_label")

	_, err = state.CompleteHostedTool(HostedToolStreamResult{ID: "nope"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown call")

	_, err = state.CompleteHostedTool(HostedToolStreamResult{ID: "ws_1", Type: "mcp_call"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not match")
}

func TestChatToResponsesStreamFinalizeClosesUnfinishedHostedTool(t *testing.T) {
	state := NewChatToResponsesStreamState("resp_1", "gpt-4o")
	_, err := state.StartHostedTool(HostedToolStreamStart{
		Type:   "web_search_call",
		ID:     "ws_1",
		Action: []byte(`{"query":"Paris"}`),
	})
	require.NoError(t, err)

	final := FinalizeChatCompletionsStreamToResponses(state)
	types := streamEventTypes(final)
	assert.Contains(t, types, "response.output_item.done")
	assert.Equal(t, "response.incomplete", final[len(final)-1].Type)
	completed := final[len(final)-1].Payload.Response
	require.NotNil(t, completed)
	require.Len(t, completed.Output, 1)
	assert.Equal(t, "incomplete", completed.Output[0].Status)
}

func TestChatToResponsesStreamFailClosesUnfinishedHostedTool(t *testing.T) {
	state := NewChatToResponsesStreamState("resp_1", "gpt-4o")
	_, err := state.StartHostedTool(HostedToolStreamStart{
		Type:   "web_search_call",
		ID:     "ws_1",
		Action: []byte(`{"query":"Paris"}`),
	})
	require.NoError(t, err)

	failed := state.Fail("server_error", "cut", "")
	types := streamEventTypes(failed)
	assert.Contains(t, types, "response.output_item.done")
	assert.Contains(t, types, "response.failed")
	for _, event := range failed {
		if event.Type == "response.output_item.done" {
			assert.Equal(t, "failed", event.Payload.Item.Status)
		}
	}
}

func TestChatToResponsesStreamHostedOutputMarshalShape(t *testing.T) {
	state := NewChatToResponsesStreamState("resp_1", "gpt-4o")
	events, err := state.StartHostedTool(HostedToolStreamStart{
		Type:   "web_search_call",
		ID:     "ws_1",
		Action: []byte(`{"query":"Paris"}`),
	})
	require.NoError(t, err)
	raw, err := common.Marshal(events[1].Payload)
	require.NoError(t, err)
	// web_search_call item 不得泄漏 message/function 字段。
	assert.NotContains(t, string(raw), `"content"`)
	assert.NotContains(t, string(raw), `"quality"`)
	assert.Contains(t, string(raw), `"type":"web_search_call"`)
	assert.Contains(t, string(raw), `"action":{"type":"search","query":"Paris"}`)
}
