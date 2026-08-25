package tools

import (
	"time"

	"github.com/atoml-ai/edgeag/pkg/agentcore"
)

// RegistryOptions 工具注册表选项
type RegistryOptions struct {
	ToolTimeout time.Duration
}

// NewToolRegistry 创建包含所有 PC Agent 工具的注册表
func NewToolRegistry(workspace string) agentcore.ToolRegistry {
	return NewToolRegistryWithOptions(workspace, RegistryOptions{})
}

// NewToolRegistryWithOptions 按选项创建工具注册表
func NewToolRegistryWithOptions(workspace string, opts RegistryOptions) agentcore.ToolRegistry {
	reg := agentcore.NewToolRegistry()

	reg.Register(NewReadFileTool(workspace))
	reg.Register(NewListDirTool(workspace))
	reg.Register(NewGlobTool(workspace))
	reg.Register(NewGrepTool(workspace))

	reg.Register(NewWriteFileTool(workspace))
	reg.Register(NewEditFileTool(workspace))

	if opts.ToolTimeout > 0 {
		reg.Register(NewBashToolWithTimeout(workspace, opts.ToolTimeout))
	} else {
		reg.Register(NewBashTool(workspace))
	}

	return reg
}
