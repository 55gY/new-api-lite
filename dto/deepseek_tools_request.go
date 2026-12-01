package dto

import (
	"encoding/json"

	"github.com/55gY/new-api-lite/types"
	"github.com/gin-gonic/gin"
)

// DeepSeekToolsRequest 是 DeepSeek Search 或 Fetch API 请求
// （/v1/tools/search、/v1/tools/fetch）。请求体不带 model；Model 只放
// 分发层按路径指派的路由模型名。RawBody 保留原始 JSON，转发时未知字段
// 不丢失。
type DeepSeekToolsRequest struct {
	Model   string          `json:"model,omitempty"`
	RawBody json.RawMessage `json:"-"`
}

func (r *DeepSeekToolsRequest) GetTokenCountMeta() *types.TokenCountMeta {
	return &types.TokenCountMeta{
		CombineText: string(r.RawBody),
		TokenType:   types.TokenTypeTokenizer,
	}
}

func (r *DeepSeekToolsRequest) IsStream(_ *gin.Context) bool {
	return false
}

func (r *DeepSeekToolsRequest) SetModelName(modelName string) {
	if modelName != "" {
		r.Model = modelName
	}
}
