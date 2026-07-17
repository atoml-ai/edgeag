package tools

import (
	"context"
	"fmt"
	"os"
	"strings"

	"edgeag/internal/codingagent"
)

type WriteFileTool struct {
	workspace string
}

func NewWriteFileTool(workspace string) codingagent.Tool {
	return &WriteFileTool{workspace: workspace}
}

func (t *WriteFileTool) Name() string        { return "write_file" }
func (t *WriteFileTool) Description() string { return "Write content to a file at the given path" }
func (t *WriteFileTool) IsReadOnly() bool    { return false }

func (t *WriteFileTool) ParamSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "The path to the file to write",
			},
			"content": map[string]any{
				"type":        "string",
				"description": "The content to write to the file",
			},
		},
		"required": []string{"path", "content"},
	}
}

func (t *WriteFileTool) Execute(_ context.Context, params map[string]any) (*codingagent.ToolResult, error) {
	rawPath, ok := params["path"]
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "missing 'path' parameter"}, nil
	}
	path, ok := rawPath.(string)
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "'path' must be a string"}, nil
	}

	path = normalizePath(t.workspace, path)

	rawContent, ok := params["content"]
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "missing 'content' parameter"}, nil
	}
	content, ok := rawContent.(string)
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "'content' must be a string"}, nil
	}

	if fi, err := os.Stat(path); err == nil && fi.IsDir() {
		return &codingagent.ToolResult{IsError: true, Content: fmt.Sprintf("路径 %s 是一个已存在的目录，无法写入文件。请使用其他文件名", path)}, nil
	}

	dir := path
	if idx := strings.LastIndex(path, "/"); idx >= 0 {
		dir = path[:idx]
	}
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return &codingagent.ToolResult{IsError: true, Content: fmt.Sprintf("创建目录失败: %v", err)}, nil
		}
	}

	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return &codingagent.ToolResult{IsError: true, Content: fmt.Sprintf("写入失败: %v", err)}, nil
	}

	return &codingagent.ToolResult{Content: fmt.Sprintf("成功写入 %d 字节到 %s", len(content), path)}, nil
}

type EditFileTool struct {
	workspace string
}

func NewEditFileTool(workspace string) codingagent.Tool {
	return &EditFileTool{workspace: workspace}
}

func (t *EditFileTool) Name() string        { return "edit_file" }
func (t *EditFileTool) Description() string { return "Replace 'old' string with 'new' string in a file" }
func (t *EditFileTool) IsReadOnly() bool    { return false }

func (t *EditFileTool) ParamSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "The path to the file to edit",
			},
			"old": map[string]any{
				"type":        "string",
				"description": "The old string to replace",
			},
			"new": map[string]any{
				"type":        "string",
				"description": "The new string to replace with",
			},
			"replace_all": map[string]any{
				"type":        "boolean",
				"description": "Replace all occurrences (default: false, replace first only)",
			},
		},
		"required": []string{"path", "old", "new"},
	}
}

func (t *EditFileTool) Execute(_ context.Context, params map[string]any) (*codingagent.ToolResult, error) {
	rawPath, ok := params["path"]
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "missing 'path' parameter"}, nil
	}
	path, ok := rawPath.(string)
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "'path' must be a string"}, nil
	}

	path = normalizePath(t.workspace, path)

	rawOld, ok := params["old"]
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "missing 'old' parameter"}, nil
	}
	oldStr, ok := rawOld.(string)
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "'old' must be a string"}, nil
	}

	rawNew, ok := params["new"]
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "missing 'new' parameter"}, nil
	}
	newStr, ok := rawNew.(string)
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "'new' must be a string"}, nil
	}

	replaceAll := false
	if rawReplaceAll, ok := params["replace_all"]; ok {
		if val, ok := rawReplaceAll.(bool); ok {
			replaceAll = val
		}
	}

	// Safety guard: reject replace_all on single-character or whitespace-only
	// patterns that would likely corrupt the entire file structure.
	if replaceAll && len(oldStr) <= 2 {
		return &codingagent.ToolResult{
			IsError: true,
			Content: fmt.Sprintf(
				"拒绝操作: replace_all + 极短匹配模式('%s')会破坏文件结构。请使用更具体的目标字符串，或设置 replace_all=false 只替换单个匹配项。",
				oldStr,
			),
		}, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return &codingagent.ToolResult{IsError: true, Content: fmt.Sprintf("read error: %v", err)}, nil
	}

	var newContent string
	var replaced int
	if replaceAll {
		newContent = strings.ReplaceAll(string(data), oldStr, newStr)
		replaced = strings.Count(string(data), oldStr)
		// Safety guard: warn if too many replacements
		if replaced > 50 {
			return &codingagent.ToolResult{
				IsError: true,
				Content: fmt.Sprintf(
					"拒绝操作: replace_all 会替换 %d 处匹配项，超过安全上限 50。请使用更具体的目标字符串来缩小替换范围，对文件只做精准修改。",
					replaced,
				),
			}, nil
		}
	} else {
		index := strings.Index(string(data), oldStr)
		if index == -1 {
			return &codingagent.ToolResult{IsError: true, Content: fmt.Sprintf("no occurrences of '%s' found in %s", oldStr, path)}, nil
		}
		newContent = string(data)[:index] + newStr + string(data)[index+len(oldStr):]
		replaced = 1
	}

	if replaced == 0 {
		return &codingagent.ToolResult{IsError: true, Content: fmt.Sprintf("no occurrences of '%s' found in %s", oldStr, path)}, nil
	}

	if err := os.WriteFile(path, []byte(newContent), 0644); err != nil {
		return &codingagent.ToolResult{IsError: true, Content: fmt.Sprintf("write error: %v", err)}, nil
	}

	if replaceAll {
		return &codingagent.ToolResult{Content: fmt.Sprintf("replaced %d occurrences of '%s' with '%s' in %s", replaced, oldStr, newStr, path)}, nil
	}
	return &codingagent.ToolResult{Content: fmt.Sprintf("replaced '%s' with '%s' in %s", oldStr, newStr, path)}, nil
}
