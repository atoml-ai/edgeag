package tools

import (
	"os"
	"path/filepath"
	"strings"
)

// ExpandPath 展开 ~ 为用户主目录
func ExpandPath(path string) string {
	if strings.HasPrefix(path, "~/") || path == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		return filepath.Join(home, path[2:])
	}
	return path
}

// normalizePath 将路径统一解析到工作目录，自动修复 LLM 常见的路径错误
func normalizePath(workspace, rawPath string) string {
	// 去掉可能重复的 workspace 前缀
	if strings.HasPrefix(rawPath, workspace+"/") {
		rawPath = rawPath[len(workspace)+1:]
	}
	// 循环去掉可能重复的 "workspaces/" 前缀（LLM 常见错误）
	for strings.HasPrefix(rawPath, "workspaces/") {
		rawPath = rawPath[len("workspaces/"):]
	}
	if filepath.IsAbs(rawPath) {
		return rawPath
	}
	return filepath.Join(workspace, rawPath)
}
