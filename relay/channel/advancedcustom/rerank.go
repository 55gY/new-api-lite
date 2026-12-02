package advancedcustom

import (
	"errors"
	"net/http"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/dto"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	"github.com/55gY/new-api-lite/service"
	"github.com/55gY/new-api-lite/types"
	"github.com/gin-gonic/gin"
)

// doSGLangRerankResponse：SGLang v0.5.19 返回按分数排好序的数组，
// 不是 Jina 的 results 信封，需在此包成 Jina 式响应。
// https://github.com/sgl-project/sglang/blob/v0.5.19/python/sglang/srt/entrypoints/openai/serving_rerank.py
// 与上游 relay/channel/advancedcustom/rerank.go 同逻辑，仅 import 换成 lite。
func (a *Adaptor) doSGLangRerankResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (any, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)
	var results []struct {
		Index *int     `json:"index"`
		Score *float64 `json:"score"`
	}
	if err := common.DecodeJson(resp.Body, &results); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
	}
	if results == nil {
		return nil, types.NewOpenAIError(errors.New("invalid SGLang rerank response"), types.ErrorCodeBadResponseBody, http.StatusBadGateway)
	}
	var documents []any
	returnDocuments := false
	if info != nil && info.RerankerInfo != nil {
		documents = info.RerankerInfo.Documents
		returnDocuments = info.RerankerInfo.ReturnDocuments
	}
	response := dto.RerankResponse{Results: make([]dto.RerankResponseResult, 0, len(results))}
	for _, result := range results {
		if result.Index == nil || result.Score == nil || *result.Index < 0 || *result.Index >= len(documents) {
			return nil, types.NewOpenAIError(errors.New("invalid SGLang rerank result"), types.ErrorCodeBadResponseBody, http.StatusBadGateway)
		}
		item := dto.RerankResponseResult{Index: *result.Index, RelevanceScore: *result.Score}
		if returnDocuments {
			item.Document = dto.RerankDocument{Text: documents[*result.Index]}
		}
		response.Results = append(response.Results, item)
	}
	// top_n 可能省掉部分已评分文档，decoder reranker 也可能不带 meta_info；
	// 逐条计数算不出全量，故沿用既有的 prompt 估算值，与其他无用量
	// 的 rerank 渠道做法一致。
	response.Usage = dto.Usage{PromptTokens: info.GetEstimatePromptTokens(), TotalTokens: info.GetEstimatePromptTokens()}
	c.JSON(http.StatusOK, response)
	return &response.Usage, nil
}
