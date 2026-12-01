package sub2api

import (
	"github.com/55gY/new-api-lite/relay/channel/newapi"
)

// Adaptor 与 newapi 相同，仅渠道名与模型列表不同。
type Adaptor struct {
	newapi.Adaptor
}

func (a *Adaptor) GetModelList() []string {
	return ModelList
}

func (a *Adaptor) GetChannelName() string {
	return ChannelName
}
