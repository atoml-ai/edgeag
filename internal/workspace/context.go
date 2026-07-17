package workspace

import (
	"fmt"
	"strings"
)

// WorkspaceContext 工作目录上下文
type WorkspaceContext struct {
	Workspace *WorkspaceConfig
	Files     []string
	GitInfo   *GitInfo
}

// Loader 上下文加载器
type Loader struct {
	scanner *Scanner
}

// NewLoader 创建加载器
func NewLoader() *Loader {
	return &Loader{
		scanner: NewScanner(),
	}
}

// Load 加载工作目录上下文
func (l *Loader) Load(config *WorkspaceConfig) (*WorkspaceContext, error) {
	if config == nil {
		return nil, nil
	}

	ctx := &WorkspaceContext{
		Workspace: config,
	}

	// 扫描文件列表
	files, err := l.scanner.Scan(config.Path)
	if err != nil {
		return nil, fmt.Errorf("scan workspace: %w", err)
	}
	ctx.Files = files

	// 获取 Git 信息
	gitInfo, err := GetGitInfo(config.Path)
	if err != nil {
		// Git 信息获取失败不是致命错误
		gitInfo = nil
	}
	ctx.GitInfo = gitInfo

	return ctx, nil
}

// PromptBuilder Prompt 构建器
type PromptBuilder struct{}

// NewPromptBuilder 创建 Prompt 构建器
func NewPromptBuilder() *PromptBuilder {
	return &PromptBuilder{}
}

// Build 构建包含工作目录信息的 System Prompt
func (b *PromptBuilder) Build(basePrompt string, ctx *WorkspaceContext) string {
	if ctx == nil {
		return basePrompt
	}

	var sb strings.Builder
	sb.WriteString(basePrompt)

	// 添加工作目录信息
	sb.WriteString("\n\n## 工作目录\n\n")
	sb.WriteString(fmt.Sprintf("当前工作目录: %s\n", ctx.Workspace.Path))
	if ctx.Workspace.Name != "" {
		sb.WriteString(fmt.Sprintf("工作目录名称: %s\n", ctx.Workspace.Name))
	}
	if ctx.Workspace.Description != "" {
		sb.WriteString(fmt.Sprintf("描述: %s\n", ctx.Workspace.Description))
	}

	// 添加 Git 信息
	if ctx.GitInfo != nil {
		sb.WriteString("\n### Git 信息\n\n")
		if ctx.GitInfo.Branch != "" {
			sb.WriteString(fmt.Sprintf("当前分支: %s\n", ctx.GitInfo.Branch))
		}
		if ctx.GitInfo.IsDirty {
			sb.WriteString("工作区状态: 有未提交的更改\n")
		}
		if ctx.GitInfo.RemoteURL != "" {
			sb.WriteString(fmt.Sprintf("远程仓库: %s\n", ctx.GitInfo.RemoteURL))
		}
	}

	// 添加文件列表（只显示前 50 个文件）
	if len(ctx.Files) > 0 {
		sb.WriteString("\n### 文件列表\n\n")
		maxFiles := 50
		if len(ctx.Files) < maxFiles {
			maxFiles = len(ctx.Files)
		}
		for i := 0; i < maxFiles; i++ {
			sb.WriteString(fmt.Sprintf("- %s\n", ctx.Files[i]))
		}
		if len(ctx.Files) > 50 {
			sb.WriteString(fmt.Sprintf("... 等共 %d 个文件\n", len(ctx.Files)))
		}
	}

	return sb.String()
}
