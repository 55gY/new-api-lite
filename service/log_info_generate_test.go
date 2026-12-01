package service

import (
	"errors"
	"testing"

	relaycommon "github.com/55gY/new-api-lite/relay/common"
	"github.com/stretchr/testify/require"
)

// appendStreamStatus 须把流式响应的协议级结果写进日志（D4，对照上游
// rc.23 #6558）：正常结束记 response_status=completed；协议失败时
// status 必须为 error 且带 response_status=failed——只看 EndReason
// 无法区分“流正常结束但响应失败”的情形。
func TestAppendStreamStatusResponseOutcome(t *testing.T) {
	// 正常完成。
	completed := relaycommon.NewStreamStatus()
	completed.SetEndReason(relaycommon.StreamEndReasonDone, nil)
	completed.MarkCompleted()
	other := map[string]interface{}{}
	appendStreamStatus(&relaycommon.RelayInfo{IsStream: true, StreamStatus: completed}, other)
	status, ok := other["stream_status"].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, "ok", status["status"])
	require.Equal(t, "completed", status["response_status"])

	// 协议失败：即使无软错误，status 也必须是 error。
	failed := relaycommon.NewStreamStatus()
	failed.SetEndReason(relaycommon.StreamEndReasonScannerErr, errors.New("upstream error"))
	failed.MarkFailed("internal_error", "server_error", 500)
	other = map[string]interface{}{}
	appendStreamStatus(&relaycommon.RelayInfo{IsStream: true, StreamStatus: failed}, other)
	status, ok = other["stream_status"].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, "error", status["status"])
	require.Equal(t, "failed", status["response_status"])

	// 非流式请求不写 stream_status。
	other = map[string]interface{}{}
	appendStreamStatus(&relaycommon.RelayInfo{IsStream: false, StreamStatus: completed}, other)
	_, ok = other["stream_status"]
	require.False(t, ok)
}
