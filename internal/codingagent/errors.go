package codingagent

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
)

// 稳定错误码（SSE / HTTP / 日志共用）
const (
	ErrCodeUpstreamUnavailable = "UPSTREAM_UNAVAILABLE"
	ErrCodeUpstreamTimeout     = "UPSTREAM_TIMEOUT"
	ErrCodeUpstreamAuth        = "UPSTREAM_AUTH"
	ErrCodeUpstreamBadRequest  = "UPSTREAM_BAD_REQUEST"
	ErrCodeStreamInterrupted   = "STREAM_INTERRUPTED"
	ErrCodeAgentCancelled      = "AGENT_CANCELLED"
	ErrCodeMaxTurns            = "MAX_TURNS"
	ErrCodeInternal            = "INTERNAL"
)

// AgentError 带错误码的可观察错误
type AgentError struct {
	Code      string
	Message   string
	Retryable bool
	Cause     error
}

func (e *AgentError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("[%s] %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

func (e *AgentError) Unwrap() error { return e.Cause }

// NewAgentError 构造错误
func NewAgentError(code, message string, retryable bool, cause error) *AgentError {
	return &AgentError{Code: code, Message: message, Retryable: retryable, Cause: cause}
}

// ClassifyHTTPError 根据 HTTP 状态分类上游错误
func ClassifyHTTPError(status int, body string) *AgentError {
	msg := strings.TrimSpace(body)
	if len(msg) > 500 {
		msg = msg[:500] + "..."
	}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return NewAgentError(ErrCodeUpstreamAuth, fmt.Sprintf("centag auth failed (status %d)", status), false, errors.New(msg))
	case status == http.StatusBadRequest:
		return NewAgentError(ErrCodeUpstreamBadRequest, fmt.Sprintf("centag bad request (status %d)", status), false, errors.New(msg))
	case status == http.StatusRequestTimeout || status == http.StatusGatewayTimeout:
		return NewAgentError(ErrCodeUpstreamTimeout, fmt.Sprintf("centag timeout (status %d)", status), true, errors.New(msg))
	case status >= 500:
		return NewAgentError(ErrCodeUpstreamUnavailable, fmt.Sprintf("centag unavailable (status %d)", status), true, errors.New(msg))
	default:
		return NewAgentError(ErrCodeInternal, fmt.Sprintf("centag api error (status %d)", status), false, errors.New(msg))
	}
}

// ClassifyTransportError 分类网络/传输错误
func ClassifyTransportError(err error) *AgentError {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return NewAgentError(ErrCodeUpstreamTimeout, "request deadline exceeded", true, err)
	}
	if errors.Is(err, context.Canceled) {
		return NewAgentError(ErrCodeAgentCancelled, "request cancelled", false, err)
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		if netErr.Timeout() {
			return NewAgentError(ErrCodeUpstreamTimeout, "network timeout talking to centag", true, err)
		}
		return NewAgentError(ErrCodeUpstreamUnavailable, "network error talking to centag", true, err)
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline exceeded") {
		return NewAgentError(ErrCodeUpstreamTimeout, "timeout talking to centag", true, err)
	}
	if strings.Contains(lower, "connection refused") ||
		strings.Contains(lower, "no such host") ||
		strings.Contains(lower, "connection reset") ||
		strings.Contains(lower, "eof") {
		return NewAgentError(ErrCodeUpstreamUnavailable, "centag unreachable", true, err)
	}
	return NewAgentError(ErrCodeUpstreamUnavailable, "failed to call centag", true, err)
}

// IsRetryable 判断错误是否可重试
func IsRetryable(err error) bool {
	var ae *AgentError
	if errors.As(err, &ae) {
		return ae.Retryable
	}
	return false
}
