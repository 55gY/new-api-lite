package claudemessages

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	oaichat "github.com/55gY/new-api-lite/service/relayconvert/internal/oai_chat"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 修前对照：ClaudeHostedStreamBridge 在实现前不存在，本文件编译失败
// 即为 FAIL；实现后全部通过。

func hostedBridgeEventTypes(events []oaichat.ChatToResponsesStreamEvent) []string {
	types := make([]string, 0, len(events))
	for _, event := range events {
		types = append(types, event.Type)
	}
	return types
}

func claudeStreamEvent(eventType string, index int, block *dto.ClaudeMediaMessage, delta *dto.ClaudeMediaMessage) *dto.ClaudeResponse {
	return &dto.ClaudeResponse{
		Type:         eventType,
		Index:        common.GetPointer(index),
		ContentBlock: block,
		Delta:        delta,
	}
}

func TestClaudeHostedStreamBridgeWebSearch(t *testing.T) {
	bridge := NewClaudeHostedStreamBridge()
	state := oaichat.NewChatToResponsesStreamState("resp_1", "claude-sonnet-4-5")

	events, skip, err := bridge.Convert(claudeStreamEvent("content_block_start", 1, &dto.ClaudeMediaMessage{
		Type: "server_tool_use",
		Id:   "srvtoolu_1",
		Name: "web_search",
	}, nil), state)
	require.NoError(t, err)
	assert.True(t, skip)
	assert.Empty(t, events)

	events, skip, err = bridge.Convert(claudeStreamEvent("content_block_delta", 1, nil, &dto.ClaudeMediaMessage{
		Type:        "input_json_delta",
		PartialJson: common.GetPointer(`{"query":"Paris"}`),
	}), state)
	require.NoError(t, err)
	assert.True(t, skip)
	assert.Empty(t, events)

	events, skip, err = bridge.Convert(claudeStreamEvent("content_block_stop", 1, nil, nil), state)
	require.NoError(t, err)
	assert.True(t, skip)
	assert.Equal(t, []string{
		"response.created",
		"response.output_item.added",
		"response.web_search_call.in_progress",
		"response.web_search_call.searching",
	}, hostedBridgeEventTypes(events))

	events, skip, err = bridge.Convert(claudeStreamEvent("content_block_start", 2, &dto.ClaudeMediaMessage{
		Type:      "web_search_tool_result",
		ToolUseId: "srvtoolu_1",
		Content:   []any{map[string]any{"type": "web_search_result", "title": "Paris"}},
	}, nil), state)
	require.NoError(t, err)
	assert.True(t, skip)
	assert.Equal(t, []string{
		"response.web_search_call.completed",
		"response.output_item.done",
	}, hostedBridgeEventTypes(events))
	assert.Equal(t, "completed", events[1].Payload.Item.Status)
}

func TestClaudeHostedStreamBridgeMCP(t *testing.T) {
	bridge := NewClaudeHostedStreamBridge()
	state := oaichat.NewChatToResponsesStreamState("resp_1", "claude-sonnet-4-5")

	_, _, err := bridge.Convert(claudeStreamEvent("content_block_start", 1, &dto.ClaudeMediaMessage{
		Type: "mcp_tool_use",
		Id:   "mcp_1",
		Name: "get_weather",
	}, nil), state)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "server_name")

	events, skip, err := bridge.Convert(claudeStreamEvent("content_block_start", 1, &dto.ClaudeMediaMessage{
		Type:       "mcp_tool_use",
		Id:         "mcp_1",
		Name:       "get_weather",
		ServerName: "weather",
	}, nil), state)
	require.NoError(t, err)
	assert.True(t, skip)
	assert.Empty(t, events)

	events, skip, err = bridge.Convert(claudeStreamEvent("content_block_delta", 1, nil, &dto.ClaudeMediaMessage{
		Type:        "input_json_delta",
		PartialJson: common.GetPointer(`{"city":"Paris"}`),
	}), state)
	require.NoError(t, err)
	assert.True(t, skip)

	events, skip, err = bridge.Convert(claudeStreamEvent("content_block_stop", 1, nil, nil), state)
	require.NoError(t, err)
	assert.True(t, skip)
	assert.Equal(t, []string{
		"response.created",
		"response.output_item.added",
		"response.mcp_call.in_progress",
		"response.mcp_call_arguments.delta",
		"response.mcp_call_arguments.done",
	}, hostedBridgeEventTypes(events))

	events, skip, err = bridge.Convert(claudeStreamEvent("content_block_start", 2, &dto.ClaudeMediaMessage{
		Type:      "mcp_tool_result",
		ToolUseId: "mcp_1",
		Content:   "sunny",
	}, nil), state)
	require.NoError(t, err)
	assert.True(t, skip)
	assert.Equal(t, []string{
		"response.mcp_call.completed",
		"response.output_item.done",
	}, hostedBridgeEventTypes(events))
	assert.JSONEq(t, `"sunny"`, string(events[1].Payload.Item.Output))
}

func TestClaudeHostedStreamBridgeErrors(t *testing.T) {
	bridge := NewClaudeHostedStreamBridge()
	state := oaichat.NewChatToResponsesStreamState("resp_1", "claude-sonnet-4-5")

	// 非 hosted 块不拦截。
	_, skip, err := bridge.Convert(claudeStreamEvent("content_block_start", 0, &dto.ClaudeMediaMessage{
		Type: "tool_use",
		Id:   "toolu_1",
		Name: "get_weather",
	}, nil), state)
	require.NoError(t, err)
	assert.False(t, skip)

	// 未知 server tool 无法映射，报错而非静默丢弃。
	_, _, err = bridge.Convert(claudeStreamEvent("content_block_start", 1, &dto.ClaudeMediaMessage{
		Type: "server_tool_use",
		Id:   "srvtoolu_1",
		Name: "web_fetch",
	}, nil), state)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "web_fetch")

	// code_execution 无 container_id，明确报错。
	_, _, err = bridge.Convert(claudeStreamEvent("content_block_start", 1, &dto.ClaudeMediaMessage{
		Type: "server_tool_use",
		Id:   "srvtoolu_1",
		Name: "code_execution",
	}, nil), state)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "container_id")

	// 同 index 重复开始报错。
	_, _, err = bridge.Convert(claudeStreamEvent("content_block_start", 1, &dto.ClaudeMediaMessage{
		Type: "server_tool_use",
		Id:   "srvtoolu_1",
		Name: "web_search",
	}, nil), state)
	require.NoError(t, err)
	_, _, err = bridge.Convert(claudeStreamEvent("content_block_start", 1, &dto.ClaudeMediaMessage{
		Type: "server_tool_use",
		Id:   "srvtoolu_2",
		Name: "web_search",
	}, nil), state)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate")

	// 指向未知调用的结果报错。
	_, _, err = bridge.Convert(claudeStreamEvent("content_block_start", 2, &dto.ClaudeMediaMessage{
		Type:      "web_search_tool_result",
		ToolUseId: "srvtoolu_missing",
	}, nil), state)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown call")
}
