package service

import (
	"testing"

	"github.com/55gY/new-api-lite/model"
	"github.com/55gY/new-api-lite/setting/operation_setting"
	"github.com/55gY/new-api-lite/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEffectiveSessionMode(t *testing.T) {
	setting := &operation_setting.ChannelAffinitySetting{SessionMode: "strict"}
	mode, source := EffectiveSessionMode(setting, operation_setting.ChannelAffinityRule{SessionMode: "inherit"})
	assert.Equal(t, "strict", mode)
	assert.Equal(t, "global", source)

	mode, source = EffectiveSessionMode(setting, operation_setting.ChannelAffinityRule{SessionMode: "off"})
	assert.Equal(t, "off", mode)
	assert.Equal(t, "session_rule", source)

	mode, source = EffectiveSessionMode(setting, operation_setting.ChannelAffinityRule{SkipRetryOnFailure: true})
	assert.Equal(t, "strict", mode)
	assert.Equal(t, "session_rule", source)

	empty := &operation_setting.ChannelAffinitySetting{}
	mode, source = EffectiveSessionMode(empty, operation_setting.ChannelAffinityRule{SessionMode: "inherit"})
	assert.Equal(t, "prefer", mode)
	assert.Equal(t, "global", source)

	mode, _ = EffectiveSessionMode(empty, operation_setting.ChannelAffinityRule{})
	assert.Equal(t, "prefer", mode)
}

func TestRelayErrorSource(t *testing.T) {
	assert.Equal(t, "channel", RelayErrorSource(types.NewErrorWithStatusCode(assert.AnError, types.ErrorCodeChannelInvalidKey, 401)))
	assert.Equal(t, "transport", RelayErrorSource(types.NewError(assert.AnError, types.ErrorCodeDoRequestFailed)))
	assert.Equal(t, "upstream", RelayErrorSource(types.NewErrorWithStatusCode(assert.AnError, types.ErrorCodeBadResponseStatusCode, 502)))
	assert.Equal(t, "local", RelayErrorSource(types.NewError(assert.AnError, types.ErrorCodeInvalidRequest)))
}

func TestRequestPolicyStateEvents(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(nil)
	state := RequestPolicy(c)
	require.NotNil(t, state)
	require.Same(t, state, RequestPolicy(c))

	state.BeginAttempt(&model.Channel{Id: 7}, "default")
	state.AddEvent(PolicyEvent{Decision: PolicyDecision{Action: "failure", Reason: "upstream_failure", Source: "upstream"}})
	events := state.Events()
	require.Len(t, events, 2)
	assert.Equal(t, 1, events[0].Attempt)
	assert.Equal(t, "attempt", events[0].Decision.Action)
	assert.Equal(t, "default", events[1].Group)
	assert.GreaterOrEqual(t, events[1].ElapsedMS, int64(0))
}
