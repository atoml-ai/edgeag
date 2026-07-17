package toolExecutor

import (
	"context"
)

// ToolExecutor 工具执行器接口
// 负责执行Agent客户端的本地工具
type ToolExecutor interface {
	// Execute 执行工具
	Execute(ctx context.Context, toolCall ToolCallRequest) (*ToolResult, error)

	// GetPermissionManager 获取权限管理器
	GetPermissionManager() PermissionManager

	// ListTools 列出可用工具
	ListTools() []ToolDefinition

	// RegisterTool 注册新工具
	RegisterTool(tool ToolDefinition) error
}

// PermissionManager 权限管理器接口
// 负责工具执行权限的确认和管理
type PermissionManager interface {
	// RequestPermission 请求权限确认
	// 返回true表示允许执行，false表示拒绝
	RequestPermission(ctx context.Context, toolCall ToolCallRequest) (bool, error)

	// IsTrusted 检查工具是否已信任
	IsTrusted(toolName string) bool

	// TrustTool 信任工具（会话内）
	TrustTool(toolName string)

	// ResetTrust 重置信任列表
	ResetTrust()
}

// ToolCallRequest 工具调用请求
type ToolCallRequest struct {
	// ToolCallID 工具调用ID
	ToolCallID string `json:"tool_call_id"`

	// ToolName 工具名称
	ToolName string `json:"tool_name"`

	// Arguments 参数（JSON字符串）
	Arguments string `json:"arguments"`

	// IsReadOnly 是否只读操作
	IsReadOnly bool `json:"is_read_only,omitempty"`
}

// ToolResult 工具执行结果
type ToolResult struct {
	// ToolCallID 工具调用ID
	ToolCallID string `json:"tool_call_id"`

	// Content 执行结果内容
	Content string `json:"content"`

	// IsError 是否执行错误
	IsError bool `json:"is_error,omitempty"`

	// DurationMs 执行耗时（毫秒）
	DurationMs int64 `json:"duration_ms,omitempty"`
}

// ToolDefinition 工具定义
type ToolDefinition struct {
	// Name 工具名称
	Name string `json:"name"`

	// Description 工具描述
	Description string `json:"description"`

	// Parameters 参数schema（JSON Schema格式）
	Parameters map[string]interface{} `json:"parameters"`

	// IsReadOnly 是否只读工具
	IsReadOnly bool `json:"is_read_only,omitempty"`

	// RequiresConfirmation 是否需要用户确认
	RequiresConfirmation bool `json:"requires_confirmation,omitempty"`
}