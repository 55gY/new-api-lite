package controller

import (
	"net/http"
	"testing"

	"github.com/55gY/new-api-lite/setting"
	"github.com/55gY/new-api-lite/types"
	"github.com/stretchr/testify/assert"
)

// 敏感词检查默认关闭：新部署不启用，管理员可在设置页手动开启。
func TestSensitiveCheckDisabledByDefault(t *testing.T) {
	assert.False(t, setting.CheckSensitiveEnabled)
	assert.False(t, setting.CheckSensitiveOnPromptEnabled)
	assert.False(t, setting.ShouldCheckPromptSensitive())
}

// 命中敏感词时返回 400 request_rejected，不再是 500。
func TestSensitiveWordsErrorIsBadRequest(t *testing.T) {
	err := newSensitiveWordsError()
	assert.Equal(t, http.StatusBadRequest, err.StatusCode)
	assert.Equal(t, types.ErrorCodeRequestRejected, err.GetErrorCode())
	assert.Equal(t, "request_rejected", string(err.GetErrorCode()))
}
