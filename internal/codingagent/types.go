package codingagent

// Role 表示消息角色
type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
	RoleSystem    Role = "system"
)

// AgentMessage 表示代理消息
type AgentMessage struct {
	Role            Role       `json:"role"`
	Content         string     `json:"content,omitempty"`
	ToolCalls       []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID      string     `json:"tool_call_id,omitempty"`
	ReasoningContent string    `json:"reasoning_content,omitempty"`
	IsUI            bool       `json:"is_ui,omitempty"`
}

// ToolCall 表示工具调用
type ToolCall struct {
	Index    int          `json:"index"`
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

// FunctionCall 表示函数调用
type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// AgentOptions 代理选项
type AgentOptions struct {
	MaxTurns      int
	ToolExecution string // "sequential"（默认）或 "parallel"（仅只读工具批可并行）
	MaxParallel   int    // 并行上限，<=0 时默认 5
	Model         string
	MaxTokens     int // LLM 响应最大 token 数，0 表示使用默认值（建议设 8192 以上避免大文件截断）
}