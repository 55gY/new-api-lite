package dto

import (
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/stretchr/testify/require"
)

func TestThinkingRoundTripPreservesBlockBindingAndUnknownFields(t *testing.T) {
	var thinking Thinking
	require.NoError(t, common.Unmarshal([]byte(`{"type":"enabled","budget_tokens":1024,"block_binding":{"prefix_mismatch_behavior":"drop_block"},"future_field":{"x":1}}`), &thinking))
	require.Equal(t, "enabled", thinking.Type)
	require.Equal(t, 1024, thinking.GetBudgetTokens())
	require.JSONEq(t, `{"prefix_mismatch_behavior":"drop_block"}`, string(thinking.BlockBinding))

	data, err := common.Marshal(&thinking)
	require.NoError(t, err)
	require.Contains(t, string(data), `"block_binding":{"prefix_mismatch_behavior":"drop_block"}`)
	require.Contains(t, string(data), `"future_field":{"x":1}`)

	// 未建模字段不影响已知字段；无额外字段时 marshal 结果与原来一致。
	empty, err := common.Marshal(&Thinking{Type: "disabled"})
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"disabled"}`, string(empty))
}
