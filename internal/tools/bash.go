package tools

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"edgeag/internal/codingagent"
)

type BashTool struct {
	workspace string
}

func NewBashTool(workspace string) codingagent.Tool {
	return &BashTool{workspace: workspace}
}

func (t *BashTool) Name() string        { return "bash" }
func (t *BashTool) Description() string { return "Execute a bash command in the project directory" }
func (t *BashTool) IsReadOnly() bool    { return false }

func (t *BashTool) ParamSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"command": map[string]any{
				"type":        "string",
				"description": "The bash command to execute",
			},
		},
		"required": []string{"command"},
	}
}

func (t *BashTool) Execute(ctx context.Context, params map[string]any) (*codingagent.ToolResult, error) {
	rawCmd, ok := params["command"]
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "missing 'command' parameter"}, nil
	}
	cmdStr, ok := rawCmd.(string)
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "'command' must be a string"}, nil
	}

	absWorkDir, err := filepath.Abs(t.workspace)
	if err != nil {
		return &codingagent.ToolResult{IsError: true, Content: fmt.Sprintf("workdir error: %v", err)}, nil
	}

	execCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	cmd := exec.CommandContext(execCtx, "sh", "-c", cmdStr)
	cmd.Dir = absWorkDir

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if execCtx.Err() != nil {
			return &codingagent.ToolResult{IsError: true, Content: fmt.Sprintf("命令执行超时（60秒）：%s", cmdStr)}, nil
		}
		if _, ok := err.(*exec.ExitError); ok {
			return &codingagent.ToolResult{
				Content: fmt.Sprintf("exit code: %d\nstdout: %s\nstderr: %s", cmd.ProcessState.ExitCode(), strings.TrimSpace(stdout.String()), strings.TrimSpace(stderr.String())),
				IsError: true,
			}, nil
		}
		return &codingagent.ToolResult{IsError: true, Content: fmt.Sprintf("exec error: %v", err)}, nil
	}

	result := stdout.String()

	const maxOutputSize = 1024 * 1024
	if len(result) > maxOutputSize {
		result = result[:maxOutputSize] + "\n\n[输出已截断：原始大小超过 1MB，已截断到 1MB]"
	}

	return &codingagent.ToolResult{Content: result}, nil
}
