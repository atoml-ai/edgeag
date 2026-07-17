package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"edgeag/internal/codingagent"
)

type GlobTool struct {
	workspace string
}

func NewGlobTool(workspace string) codingagent.Tool {
	return &GlobTool{workspace: workspace}
}

func (t *GlobTool) Name() string        { return "glob" }
func (t *GlobTool) Description() string { return "Find files matching a glob pattern" }
func (t *GlobTool) IsReadOnly() bool    { return true }

func (t *GlobTool) ParamSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"pattern": map[string]any{
				"type":        "string",
				"description": "The glob pattern to match",
			},
			"path": map[string]any{
				"type":        "string",
				"description": "The directory to search in (optional)",
			},
		},
		"required": []string{"pattern"},
	}
}

func (t *GlobTool) Execute(_ context.Context, params map[string]any) (*codingagent.ToolResult, error) {
	rawPattern, ok := params["pattern"]
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "missing 'pattern' parameter"}, nil
	}
	pattern, ok := rawPattern.(string)
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "'pattern' must be a string"}, nil
	}

	rawPath, _ := params["path"].(string)
	if rawPath == "" {
		rawPath = t.workspace
	} else {
		rawPath = normalizePath(t.workspace, rawPath)
	}

	matches, err := filepath.Glob(filepath.Join(rawPath, pattern))
	if err != nil {
		return &codingagent.ToolResult{IsError: true, Content: fmt.Sprintf("glob error: %v", err)}, nil
	}

	if len(matches) == 0 {
		return &codingagent.ToolResult{Content: "no matches found"}, nil
	}

	return &codingagent.ToolResult{Content: strings.Join(matches, "\n"), Details: matches}, nil
}

type GrepTool struct {
	workspace string
}

func NewGrepTool(workspace string) codingagent.Tool {
	return &GrepTool{workspace: workspace}
}

func (t *GrepTool) Name() string        { return "grep" }
func (t *GrepTool) Description() string { return "Search for a pattern in files" }
func (t *GrepTool) IsReadOnly() bool    { return true }

func (t *GrepTool) ParamSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"pattern": map[string]any{
				"type":        "string",
				"description": "The pattern to search for",
			},
			"path": map[string]any{
				"type":        "string",
				"description": "The directory to search in (optional)",
			},
		},
		"required": []string{"pattern"},
	}
}

func (t *GrepTool) Execute(_ context.Context, params map[string]any) (*codingagent.ToolResult, error) {
	rawPattern, ok := params["pattern"]
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "missing 'pattern' parameter"}, nil
	}
	pattern, ok := rawPattern.(string)
	if !ok {
		return &codingagent.ToolResult{IsError: true, Content: "'pattern' must be a string"}, nil
	}

	rawPath, _ := params["path"].(string)
	if rawPath == "" {
		rawPath = t.workspace
	} else {
		rawPath = normalizePath(t.workspace, rawPath)
	}

	var results []string
	err := filepath.WalkDir(rawPath, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			if strings.HasPrefix(d.Name(), ".") && d.Name() != "." {
				return filepath.SkipDir
			}
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return nil
		}
		if info.Size() > 1024*1024 {
			return nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			if strings.Contains(line, pattern) {
				results = append(results, fmt.Sprintf("%s:%d: %s", path, i+1, strings.TrimSpace(line)))
			}
		}
		return nil
	})
	if err != nil {
		return &codingagent.ToolResult{IsError: true, Content: fmt.Sprintf("grep error: %v", err)}, nil
	}

	if len(results) == 0 {
		return &codingagent.ToolResult{Content: "no matches found"}, nil
	}

	return &codingagent.ToolResult{Content: strings.Join(results, "\n"), Details: results}, nil
}
