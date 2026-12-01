package controller

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/model"
	"github.com/55gY/new-api-lite/setting"
	"github.com/55gY/new-api-lite/setting/console_setting"
	"github.com/55gY/new-api-lite/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

func GetOptions(c *gin.Context) {
	var options []*model.Option
	common.OptionMapRWMutex.Lock()
	for k, v := range common.OptionMap {
		value := common.Interface2String(v)
		isSensitiveKey := strings.HasSuffix(k, "Token") ||
			strings.HasSuffix(k, "Secret") ||
			strings.HasSuffix(k, "Key") ||
			strings.HasSuffix(k, "secret") ||
			strings.HasSuffix(k, "api_key")
		if isSensitiveKey {
			continue
		}
		options = append(options, &model.Option{
			Key:   k,
			Value: value,
		})
	}
	common.OptionMapRWMutex.Unlock()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    options,
	})
}

type OptionUpdateRequest struct {
	Key   string `json:"key"`
	Value any    `json:"value"`
}

func UpdateOption(c *gin.Context) {
	var option OptionUpdateRequest
	err := common.DecodeJson(c.Request.Body, &option)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "无效的参数",
		})
		return
	}
	switch option.Value.(type) {
	case bool:
		option.Value = common.Interface2String(option.Value.(bool))
	case float64:
		option.Value = common.Interface2String(option.Value.(float64))
	case int:
		option.Value = common.Interface2String(option.Value.(int))
	default:
		option.Value = fmt.Sprintf("%v", option.Value)
	}
	switch option.Key {
	case "GitHubOAuthEnabled", "discord.enabled", "oidc.enabled", "LinuxDOOAuthEnabled", "WeChatAuthEnabled", "TelegramOAuthEnabled":
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "用户 OAuth 登录已移除",
		})
		return
	case "EmailDomainRestrictionEnabled":
		if option.Value == "true" && len(common.EmailDomainWhitelist) == 0 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无法启用邮箱域名限制，请先填入限制的邮箱域名！",
			})
			return
		}
	case "TurnstileCheckEnabled":
		if option.Value == "true" && common.TurnstileSiteKey == "" {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无法启用 Turnstile 校验，请先填入 Turnstile 校验相关配置信息！",
			})

			return
		}
	case "theme.frontend":
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "当前版本仅支持 classic 经典前端，不支持主题切换",
		})
		return
	case "GlobalApiRateLimitNum", "GlobalWebRateLimitNum", "CriticalRateLimitNum", "SearchRateLimitNum", "UploadRateLimitNum", "DownloadRateLimitNum", "EmailVerificationMaxRequests":
		var value int
		value, err = strconv.Atoi(option.Value.(string))
		if err != nil || value < 1 || value > 100000000 {
			err = fmt.Errorf("限制次数必须是 1 到 100000000 之间的整数")
		}
	case "GlobalApiRateLimitDuration", "GlobalWebRateLimitDuration", "CriticalRateLimitDuration", "SearchRateLimitDuration", "UploadRateLimitDuration", "DownloadRateLimitDuration", "EmailVerificationDuration":
		var value int
		value, err = strconv.Atoi(option.Value.(string))
		if err != nil || value < 1 || value > 1200 {
			err = fmt.Errorf("限制周期必须是 1 到 1200 秒之间的整数（受 Redis 限流键过期窗口限制）")
		}
	case "StreamCacheQueueLength":
		var value int
		value, err = strconv.Atoi(option.Value.(string))
		if err != nil || value < 0 || value > 10000 {
			err = fmt.Errorf("流缓存队列长度必须是 0 到 10000 之间的整数")
		}
	case "UserUsableGroups":
		err = setting.CheckUserUsableGroups(option.Value.(string))
	case "ModelRequestRateLimitGroup":
		err = setting.CheckModelRequestRateLimitGroup(option.Value.(string))
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	case operation_setting.LogMaxRangeDaysOptionKey:
		err = operation_setting.ValidateLogMaxRangeDays(option.Value.(string))
	case "AutomaticDisableStatusCodes":
		_, err = operation_setting.ParseHTTPStatusCodeRanges(option.Value.(string))
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	case "AutomaticRetryStatusCodes":
		_, err = operation_setting.ParseHTTPStatusCodeRanges(option.Value.(string))
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	case "console_setting.api_info":
		err = console_setting.ValidateConsoleSettings(option.Value.(string), "ApiInfo")
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	case "console_setting.announcements":
		err = console_setting.ValidateConsoleSettings(option.Value.(string), "Announcements")
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	case "console_setting.faq":
		err = console_setting.ValidateConsoleSettings(option.Value.(string), "FAQ")
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	}
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	err = model.UpdateOption(option.Key, option.Value.(string))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "option.update", map[string]any{"key": option.Key})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}
