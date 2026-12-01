package service

import (
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/constant"
	"github.com/55gY/new-api-lite/model"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	"github.com/55gY/new-api-lite/setting/operation_setting"
	"github.com/55gY/new-api-lite/types"
	"github.com/gin-gonic/gin"
)

const requestPolicyContextKey = "request_policy_state"

type PolicyDecision struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
	Source string `json:"source"`
}

type PolicyEvent struct {
	Attempt     int            `json:"attempt"`
	ChannelID   int            `json:"channel_id,omitempty"`
	Group       string         `json:"group,omitempty"`
	Rule        string         `json:"rule,omitempty"`
	Status      int            `json:"status,omitempty"`
	ErrorCode   string         `json:"error_code,omitempty"`
	ErrorSource string         `json:"error_source,omitempty"`
	ElapsedMS   int64          `json:"elapsed_ms"`
	Decision    PolicyDecision `json:"decision"`
	Health      string         `json:"health,omitempty"`
}

// RequestPolicyState 记录一次请求是如何被路由的，供管理员在日志详情中
// 查看决策流程。渠道选择与重试决策仍在 relay 流程中；这里只记录它们。
type RequestPolicyState struct {
	FinalLogged       bool
	StartedAt         time.Time
	Attempts          int
	SelectedGroup     string
	SessionMode       string
	SessionModeSource string
	RuleName          string
	Successful        bool
	OutcomeRecorded   bool
	mu                sync.Mutex
	events            []PolicyEvent
}

func RequestPolicy(c *gin.Context) *RequestPolicyState {
	if c != nil {
		if value, ok := c.Get(requestPolicyContextKey); ok {
			return value.(*RequestPolicyState)
		}
	}
	state := &RequestPolicyState{StartedAt: time.Now()}
	if c != nil {
		c.Set(requestPolicyContextKey, state)
	}
	return state
}

func (s *RequestPolicyState) AddEvent(event PolicyEvent) {
	event.Attempt, event.ElapsedMS = s.Attempts, time.Since(s.StartedAt).Milliseconds()
	if event.Group == "" {
		event.Group = s.SelectedGroup
	}
	if event.Rule == "" {
		event.Rule = s.RuleName
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.events) < 512 {
		s.events = append(s.events, event)
	}
}

func (s *RequestPolicyState) Events() []PolicyEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.events)
}

func (s *RequestPolicyState) BeginAttempt(channel *model.Channel, group string) {
	s.Attempts++
	s.Successful = false
	s.OutcomeRecorded = false
	s.SelectedGroup = group
	s.AddEvent(PolicyEvent{ChannelID: channel.Id, Decision: PolicyDecision{Action: "attempt", Reason: "channel_selected", Source: "routing"}})
}

// RelayErrorSource 说明一次失败尝试错在哪里："channel" 是渠道自身的 key
// 或配置问题（channel:* 错误码），"transport" 是上游不可达，"local" 是
// 本网关在拿到上游应答前自己抛出的错误，"upstream" 是上游的错误响应。
// 适配器也会用网关错误值上报上游应答，因此响应码按 upstream 计；
// 包装了另一个 relay 错误的本地错误，取内层错误的来源。
func RelayErrorSource(err *types.NewAPIError) string {
	switch {
	case types.IsChannelError(err):
		return "channel"
	case err.GetErrorCode() == types.ErrorCodeDoRequestFailed:
		return "transport"
	case err.GetErrorType() != types.ErrorTypeNewAPIError:
		return "upstream"
	}
	switch err.GetErrorCode() {
	case types.ErrorCodeReadResponseBodyFailed, types.ErrorCodeBadResponseStatusCode, types.ErrorCodeBadResponse,
		types.ErrorCodeBadResponseBody, types.ErrorCodeEmptyResponse, types.ErrorCodeAwsInvokeError:
		return "upstream"
	}
	var inner *types.NewAPIError
	if errors.As(err.Unwrap(), &inner) && inner != err {
		return RelayErrorSource(inner)
	}
	return "local"
}

// RecordPolicyFailure 记录失败的尝试及其重试决策。健康状态一项与
// ProcessChannelError 内的检查保持一致，后者执行实际的禁用。
func RecordPolicyFailure(c *gin.Context, channelID int, err *types.NewAPIError, decision PolicyDecision) {
	if c == nil || err == nil {
		return
	}
	source := RelayErrorSource(err)
	state := RequestPolicy(c)
	event := PolicyEvent{ChannelID: channelID, Status: err.StatusCode, ErrorCode: string(err.GetErrorCode()), ErrorSource: source, Decision: PolicyDecision{Action: "failure", Reason: "upstream_failure", Source: source}}
	if source == "local" {
		event.Decision.Reason = "local_rejection"
	}
	state.AddEvent(event)
	event.Decision, event.Health = decision, "unchanged"
	if c.GetBool("auto_ban") && ShouldDisableChannel(err) {
		event.Health = "channel_disable_requested"
		if common.GetContextKeyBool(c, constant.ContextKeyChannelIsMultiKey) {
			event.Health = "key_disable_requested"
		}
	}
	state.AddEvent(event)
}

func MarkRequestPolicySuccess(c *gin.Context, stream *relaycommon.StreamStatus) {
	state := RequestPolicy(c)
	if state.OutcomeRecorded {
		return
	}
	state.OutcomeRecorded = true
	state.Successful = stream == nil || !stream.HasErrors() && (stream.ResponseOutcome() == "" || stream.ResponseOutcome() == "completed")
	decision := PolicyDecision{Action: "success", Reason: "request_completed", Source: "upstream"}
	if !state.Successful {
		decision = PolicyDecision{Action: "stop", Reason: "stream_not_successful", Source: "system"}
	}
	channelID := 0
	if c != nil {
		channelID = c.GetInt("channel_id")
	}
	state.AddEvent(PolicyEvent{ChannelID: channelID, Decision: decision})
}

// 规则显式继承全局默认值或覆盖它。未设模式的规则在管理员修改前保留
// 旧的重试行为。
func EffectiveSessionMode(setting *operation_setting.ChannelAffinitySetting, rule operation_setting.ChannelAffinityRule) (mode, source string) {
	if rule.SessionMode == "inherit" {
		if setting.SessionMode != "" {
			return setting.SessionMode, "global"
		}
		return "prefer", "global"
	}
	if rule.SessionMode != "" {
		return rule.SessionMode, "session_rule"
	}
	if rule.SkipRetryOnFailure {
		return "strict", "session_rule"
	}
	return "prefer", "session_rule"
}

// RecordRequestPolicyTermination 在路由停止后追加最终决策。它本身不写
// 日志行：ProcessChannelError 写的每渠道错误日志已携带决策记录，
// 这里再写一行会重复。调用方在错误日志行里附上决策轨迹。
func RecordRequestPolicyTermination(c *gin.Context, apiErr *types.NewAPIError) {
	if c == nil || apiErr == nil {
		return
	}
	state := RequestPolicy(c)
	if state.FinalLogged {
		return
	}
	state.FinalLogged = true
	events := state.Events()
	if len(events) == 0 || events[len(events)-1].Decision.Action != "stop" {
		state.AddEvent(PolicyEvent{ChannelID: c.GetInt("channel_id"), Status: apiErr.StatusCode, ErrorCode: string(apiErr.GetErrorCode()), Decision: PolicyDecision{Action: "stop", Reason: "request_failed", Source: "system"}, Health: "unchanged"})
	}
}

// FormatPolicyDecisionTrail 把决策事件轨迹压成一行日志后缀；无事件时为空。
func FormatPolicyDecisionTrail(c *gin.Context) string {
	if c == nil {
		return ""
	}
	state := RequestPolicy(c)
	events := state.Events()
	if len(events) == 0 {
		return ""
	}
	trail := ""
	for i, event := range events {
		if i > 0 {
			trail += " -> "
		}
		trail += event.Decision.Action
		if event.Decision.Reason != "" {
			trail += ":" + event.Decision.Reason
		}
		if event.ChannelID != 0 {
			trail += "#" + strconv.Itoa(event.ChannelID)
		}
		if event.Health != "" && event.Health != "unchanged" {
			trail += "(" + event.Health + ")"
		}
	}
	return trail
}
