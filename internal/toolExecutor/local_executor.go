package toolExecutor

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// LocalToolExecutor 本地工具执行器
// 复用现有的工具实现
type LocalToolExecutor struct {
	permissionManager PermissionManager
	tools             map[string]ToolDefinition
	executors         map[string]ToolFunc
}

// ToolFunc 工具执行函数类型
type ToolFunc func(ctx context.Context, args map[string]interface{}) (string, error)

// NewLocalToolExecutor 创建本地工具执行器
func NewLocalToolExecutor(permissionManager PermissionManager) *LocalToolExecutor {
	return &LocalToolExecutor{
		permissionManager: permissionManager,
		tools:             make(map[string]ToolDefinition),
		executors:         make(map[string]ToolFunc),
	}
}

// Execute 执行工具
func (e *LocalToolExecutor) Execute(ctx context.Context, toolCall ToolCallRequest) (*ToolResult, error) {
	startTime := time.Now()

	// 检查工具是否存在
	toolDef, exists := e.tools[toolCall.ToolName]
	if !exists {
		return &ToolResult{
			ToolCallID: toolCall.ToolCallID,
			Content:    fmt.Sprintf("tool not found: %s", toolCall.ToolName),
			IsError:    true,
		}, nil
	}

	// 检查权限（如果需要）
	if toolDef.RequiresConfirmation && !toolDef.IsReadOnly {
		allowed, err := e.permissionManager.RequestPermission(ctx, toolCall)
		if err != nil {
			return &ToolResult{
				ToolCallID: toolCall.ToolCallID,
				Content:    fmt.Sprintf("permission check failed: %v", err),
				IsError:    true,
			}, nil
		}
		if !allowed {
			return &ToolResult{
				ToolCallID: toolCall.ToolCallID,
				Content:    "permission denied by user",
				IsError:    true,
			}, nil
		}
	}

	// 解析参数
	var args map[string]interface{}
	if toolCall.Arguments != "" {
		if err := json.Unmarshal([]byte(toolCall.Arguments), &args); err != nil {
			return &ToolResult{
				ToolCallID: toolCall.ToolCallID,
				Content:    fmt.Sprintf("invalid arguments: %v", err),
				IsError:    true,
			}, nil
		}
	}

	// 执行工具
	executor, exists := e.executors[toolCall.ToolName]
	if !exists {
		return &ToolResult{
			ToolCallID: toolCall.ToolCallID,
			Content:    fmt.Sprintf("executor not found for tool: %s", toolCall.ToolName),
			IsError:    true,
		}, nil
	}

	content, err := executor(ctx, args)
	durationMs := time.Since(startTime).Milliseconds()

	if err != nil {
		return &ToolResult{
			ToolCallID: toolCall.ToolCallID,
			Content:    fmt.Sprintf("execution error: %v", err),
			IsError:    true,
			DurationMs: durationMs,
		}, nil
	}

	return &ToolResult{
		ToolCallID: toolCall.ToolCallID,
		Content:    content,
		IsError:    false,
		DurationMs: durationMs,
	}, nil
}

// GetPermissionManager 获取权限管理器
func (e *LocalToolExecutor) GetPermissionManager() PermissionManager {
	return e.permissionManager
}

// ListTools 列出可用工具
func (e *LocalToolExecutor) ListTools() []ToolDefinition {
	tools := make([]ToolDefinition, 0, len(e.tools))
	for _, tool := range e.tools {
		tools = append(tools, tool)
	}
	return tools
}

// RegisterTool 注册新工具
func (e *LocalToolExecutor) RegisterTool(tool ToolDefinition) error {
	if tool.Name == "" {
		return fmt.Errorf("tool name cannot be empty")
	}
	e.tools[tool.Name] = tool
	return nil
}

// RegisterExecutor 注册工具执行函数
func (e *LocalToolExecutor) RegisterExecutor(toolName string, executor ToolFunc) error {
	if toolName == "" {
		return fmt.Errorf("tool name cannot be empty")
	}
	if executor == nil {
		return fmt.Errorf("executor cannot be nil")
	}
	e.executors[toolName] = executor
	return nil
}

// DefaultPermissionManager 默认权限管理器
type DefaultPermissionManager struct {
	trustedTools map[string]bool
}

// NewDefaultPermissionManager 创建默认权限管理器
func NewDefaultPermissionManager() *DefaultPermissionManager {
	return &DefaultPermissionManager{
		trustedTools: make(map[string]bool),
	}
}

// RequestPermission 请求权限确认
// 在实际实现中，这里应该与TUI/Web交互获取用户确认
func (m *DefaultPermissionManager) RequestPermission(ctx context.Context, toolCall ToolCallRequest) (bool, error) {
	// 检查是否已信任
	if m.IsTrusted(toolCall.ToolName) {
		return true, nil
	}

	return false, nil
}

// IsTrusted 检查工具是否已信任
func (m *DefaultPermissionManager) IsTrusted(toolName string) bool {
	return m.trustedTools[toolName]
}

// TrustTool 信任工具（会话内）
func (m *DefaultPermissionManager) TrustTool(toolName string) {
	m.trustedTools[toolName] = true
}

// ResetTrust 重置信任列表
func (m *DefaultPermissionManager) ResetTrust() {
	m.trustedTools = make(map[string]bool)
}