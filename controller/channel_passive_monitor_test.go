package controller

import (
	"sync/atomic"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/model"
	"github.com/55gY/new-api-lite/setting/operation_setting"
	"github.com/stretchr/testify/assert"
)

func TestSelectChannelsForAutomaticTest(t *testing.T) {
	channels := []*model.Channel{
		{Id: 1, Status: common.ChannelStatusEnabled},
		{Id: 2, Status: common.ChannelStatusAutoDisabled},
		{Id: 3, Status: common.ChannelStatusManuallyDisabled},
	}
	autoBan := 1
	channels[0].AutoBan = &autoBan

	all := selectChannelsForAutomaticTest(channels, operation_setting.ChannelTestModeScheduledAll)
	assert.Len(t, all, 2)

	passive := selectChannelsForAutomaticTest(channels, operation_setting.ChannelTestModePassiveRecovery)
	assert.Len(t, passive, 1)
	assert.Equal(t, 2, passive[0].Id)

	autoBanOnly := selectChannelsForAutomaticTest(channels, operation_setting.ChannelTestModeAutoBanOnly)
	assert.Len(t, autoBanOnly, 1)
	assert.Equal(t, 1, autoBanOnly[0].Id)
}

func TestRunChannelTestWorkersBoundedConcurrency(t *testing.T) {
	channels := []*model.Channel{
		{Id: 1, Status: common.ChannelStatusEnabled},
		{Id: 2, Status: common.ChannelStatusEnabled},
		{Id: 3, Status: common.ChannelStatusEnabled},
		{Id: 4, Status: common.ChannelStatusEnabled},
		{Id: 5, Status: common.ChannelStatusManuallyDisabled},
	}
	var running, peak int32
	summary := runChannelTestWorkers(channels, 2, func(channel *model.Channel) channelTestSummary {
		cur := atomic.AddInt32(&running, 1)
		for {
			old := atomic.LoadInt32(&peak)
			if cur <= old || atomic.CompareAndSwapInt32(&peak, old, cur) {
				break
			}
		}
		defer atomic.AddInt32(&running, -1)
		return channelTestSummary{Tested: 1, Succeeded: 1}
	})
	assert.Equal(t, 4, summary.Tested)
	assert.Equal(t, 4, summary.Succeeded)
	assert.LessOrEqual(t, int(peak), 2)
}

func TestRunChannelTestWorkersConcurrencyClamped(t *testing.T) {
	channels := []*model.Channel{{Id: 1, Status: common.ChannelStatusEnabled}}
	summary := runChannelTestWorkers(channels, 0, func(channel *model.Channel) channelTestSummary {
		return channelTestSummary{Tested: 1}
	})
	assert.Equal(t, 1, summary.Tested)

	summary = runChannelTestWorkers(nil, 4, func(channel *model.Channel) channelTestSummary {
		return channelTestSummary{Tested: 1}
	})
	assert.Equal(t, 0, summary.Tested)
}
