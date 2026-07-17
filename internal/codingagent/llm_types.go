package codingagent

import (
	"context"
)

// LLMBackend LLM后端接口（对应pc-agent的llm.Backend）
type LLMBackend interface {
	ID() string
	Name() string
	ChatCompletion(ctx context.Context, req *LLMChatRequest) (<-chan LLMStreamEvent, error)
}

// LLMStreamEventType 流式事件类型
type LLMStreamEventType string

const (
	StreamEventText      LLMStreamEventType = "text_delta"
	StreamEventToolCall  LLMStreamEventType = "tool_call_delta"
	StreamEventDone      LLMStreamEventType = "done"
	StreamEventError     LLMStreamEventType = "error"
	StreamEventProxyMeta LLMStreamEventType = "proxy_meta"
)

// LLMStreamEvent 流式事件
type LLMStreamEvent struct {
	Type             LLMStreamEventType `json:"type"`
	Content          string             `json:"content,omitempty"`
	ReasoningContent string             `json:"reasoning_content,omitempty"`
	ToolCall         *ToolCall          `json:"tool_call,omitempty"`
	Error            string             `json:"error,omitempty"`
	ProxyMeta        *ProxyExecutionMeta `json:"proxy_meta,omitempty"`
}

// LLMChatRequest 对话请求
type LLMChatRequest struct {
	Model      string           `json:"model"`
	Messages   []LLMChatMessage `json:"messages"`
	Tools      []LLMToolDef     `json:"tools,omitempty"`
	ToolChoice any              `json:"tool_choice,omitempty"`
	Stream     bool             `json:"stream"`
	MaxTokens  int              `json:"max_tokens,omitempty"`
}

// LLMChatMessage 对话消息
type LLMChatMessage struct {
	Role             string     `json:"role"`
	Content          string     `json:"content"`
	ToolCalls        []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID       string     `json:"tool_call_id,omitempty"`
	ReasoningContent string     `json:"reasoning_content,omitempty"`
}

// LLMToolDef 工具定义
type LLMToolDef struct {
	Type     string            `json:"type"`
	Function LLMFunctionDef    `json:"function"`
}

// LLMFunctionDef 函数定义
type LLMFunctionDef struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Parameters  any    `json:"parameters"`
}
