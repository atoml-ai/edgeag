package tools

import (
	"edgeag/internal/codingagent"
)

// NewToolRegistry 创建包含所有PC Agent工具的注册表
func NewToolRegistry(workspace string) codingagent.ToolRegistry {
	reg := codingagent.NewToolRegistry()

	// 只读工具
	reg.Register(NewReadFileTool(workspace))
	reg.Register(NewListDirTool(workspace))
	reg.Register(NewGlobTool(workspace))
	reg.Register(NewGrepTool(workspace))

	// 写入工具
	reg.Register(NewWriteFileTool(workspace))
	reg.Register(NewEditFileTool(workspace))

	// Bash工具
	reg.Register(NewBashTool(workspace))

	return reg
}
