package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildRequestPolicyDefaults(t *testing.T) {
	snapshot, err := BuildRequestPolicy(nil)
	require.NoError(t, err)
	require.NotNil(t, snapshot)
	assert.GreaterOrEqual(t, snapshot.RetryTimes, 0)
	assert.NotEmpty(t, snapshot.RetryCodes)
	assert.NotEmpty(t, snapshot.DisableCodes)
	assert.Contains(t, snapshot.Options, "RetryTimes")
	assert.Contains(t, snapshot.Options, "channel_affinity_setting.enabled")
	assert.Contains(t, snapshot.Options, "monitor_setting.channel_test_mode")
}

func TestBuildRequestPolicyRejectsInvalidValues(t *testing.T) {
	cases := []struct {
		name    string
		options map[string]string
	}{
		{"negative retry times", map[string]string{"RetryTimes": "-1"}},
		{"non-integer retry times", map[string]string{"RetryTimes": "abc"}},
		{"bad retry codes", map[string]string{"AutomaticRetryStatusCodes": "999-100"}},
		{"bad disable codes", map[string]string{"AutomaticDisableStatusCodes": "xx"}},
		{"bad auto disable flag", map[string]string{"AutomaticDisableChannelEnabled": "yes"}},
		{"bad channel test mode", map[string]string{"monitor_setting.channel_test_mode": "bogus"}},
		{"bad channel test concurrency", map[string]string{"monitor_setting.channel_test_concurrency": "0"}},
		{"bad global session mode", map[string]string{"channel_affinity_setting.session_mode": "bogus"}},
		{"bad rule regex", map[string]string{"channel_affinity_setting.rules": `[{"name":"r","model_regex":["["]}]`}},
		{"unknown affinity option", map[string]string{"channel_affinity_setting.bogus": "1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := BuildRequestPolicy(tc.options)
			assert.Error(t, err)
		})
	}
}

func TestBuildRequestPolicyAcceptsSessionModes(t *testing.T) {
	snapshot, err := BuildRequestPolicy(map[string]string{
		"channel_affinity_setting.session_mode": "strict",
		"channel_affinity_setting.rules":        `[{"name":"r","model_regex":["gpt.*"],"session_mode":"inherit"}]`,
	})
	require.NoError(t, err)
	assert.Equal(t, "strict", snapshot.Affinity.SessionMode)
	require.Len(t, snapshot.Affinity.Rules, 1)
	assert.Equal(t, "inherit", snapshot.Affinity.Rules[0].SessionMode)
}

func TestIsRequestPolicyOption(t *testing.T) {
	assert.True(t, IsRequestPolicyOption("RetryTimes"))
	assert.True(t, IsRequestPolicyOption("AutomaticRetryStatusCodes"))
	assert.True(t, IsRequestPolicyOption("channel_affinity_setting.rules"))
	assert.True(t, IsRequestPolicyOption("monitor_setting.channel_test_concurrency"))
	assert.False(t, IsRequestPolicyOption("SystemName"))
	assert.False(t, IsRequestPolicyOption("channel_affinity_setting"))
}
