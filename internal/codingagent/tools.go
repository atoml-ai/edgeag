package codingagent

import "context"

// Tool 定义工具接口
type Tool interface {
	// Name 返回工具名称
	Name() string
	// Description 返回工具描述
	Description() string
	// Execute 执行工具
	Execute(ctx context.Context, params map[string]any) (*ToolResult, error)
	// IsReadOnly 返回是否为只读工具
	IsReadOnly() bool
	// ParamSchema 返回参数模式
	ParamSchema() map[string]any
}

// ToolResult 工具执行结果
type ToolResult struct {
	Content  string `json:"content"`
	Details  any    `json:"details,omitempty"`
	IsError  bool   `json:"is_error,omitempty"`  // 工具基础设施失败（超时、参数错误等）
	ExitCode *int   `json:"exit_code,omitempty"` // 进程已执行时的退出码；非零≠工具故障
}

// ToolRegistry 工具注册表接口
type ToolRegistry interface {
	// Register 注册工具
	Register(tool Tool)
	// GetTool 根据名称获取工具
	GetTool(name string) Tool
	// ListTools 列出所有工具
	ListTools() []Tool
	// IsReadOnlyTool 检查工具是否为只读
	IsReadOnlyTool(name string) bool
}

// toolRegistry 工具注册表实现
type toolRegistry struct {
	tools map[string]Tool
}

// NewToolRegistry 创建工具注册表
func NewToolRegistry() ToolRegistry {
	return &toolRegistry{tools: make(map[string]Tool)}
}

// Register 注册工具
func (r *toolRegistry) Register(tool Tool) {
	r.tools[tool.Name()] = tool
}

// GetTool 根据名称获取工具
func (r *toolRegistry) GetTool(name string) Tool {
	return r.tools[name]
}

// ListTools 列出所有工具
func (r *toolRegistry) ListTools() []Tool {
	var list []Tool
	for _, t := range r.tools {
		list = append(list, t)
	}
	return list
}

// IsReadOnlyTool 检查工具是否为只读
func (r *toolRegistry) IsReadOnlyTool(name string) bool {
	t := r.tools[name]
	if t == nil {
		return false
	}
	return t.IsReadOnly()
}
