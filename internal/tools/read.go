package tools

import (
	"context"
	"fmt"
	"os"
	"strings"

	"edgeag/internal/codingagent"
)

type ReadFileTool struct {
	workspace string
}

func NewReadFileTool(workspace string) codingagent.Tool {
	return &ReadFileTool{workspace: workspace}
}

func (t *ReadFileTool) Name() string        { return "read_file" }
func (t *ReadFileTool) Description() string { return "Read the contents of a file at the given path" }
func (t *ReadFileTool) IsReadOnly() bool    { return true }

func (t *ReadFileTool) ParamSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "The path to the file to read",
			},
		},
		"required": []string{"path"},
	}
}

func (t *ReadFileTool) Execute(_ context.Context, params map[string]any) (*codingagent.ToolResult, error) {
	rawPath, ok := params["path"]
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "missing 'path' parameter"}, nil
	}
	path, ok := rawPath.(string)
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "'path' must be a string"}, nil
	}

	path = normalizePath(t.workspace, path)

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &codingagent.ToolResult{IsError: true, Content: fmt.Sprintf("file not found: %s", path)}, nil
		}
		return &codingagent.ToolResult{IsError: true, Content: err.Error()}, nil
	}

	return &codingagent.ToolResult{Content: string(data)}, nil
}

type ListDirTool struct {
	workspace string
}

func NewListDirTool(workspace string) codingagent.Tool {
	return &ListDirTool{workspace: workspace}
}

func (t *ListDirTool) Name() string        { return "list_dir" }
func (t *ListDirTool) Description() string { return "List entries in a directory at the given path" }
func (t *ListDirTool) IsReadOnly() bool    { return true }

func (t *ListDirTool) ParamSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "The path to the directory to list",
			},
		},
		"required": []string{"path"},
	}
}

func (t *ListDirTool) Execute(_ context.Context, params map[string]any) (*codingagent.ToolResult, error) {
	rawPath, ok := params["path"]
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "missing 'path' parameter"}, nil
	}
	path, ok := rawPath.(string)
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "'path' must be a string"}, nil
	}

	path = normalizePath(t.workspace, path)

	entries, err := os.ReadDir(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &codingagent.ToolResult{IsError: true, Content: fmt.Sprintf("directory not found: %s", path)}, nil
		}
		return &codingagent.ToolResult{IsError: true, Content: err.Error()}, nil
	}

	var names []string
	for _, e := range entries {
		suffix := ""
		if e.IsDir() {
			suffix = "/"
		}
		names = append(names, e.Name()+suffix)
	}

	return &codingagent.ToolResult{Content: strings.Join(names, "\n"), Details: names}, nil
}
