package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ResolveInProject 解析路径并检查是否在项目根目录内
func ResolveInProject(root, path string) (string, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve path: %w", err)
	}

	resolvedPath, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		dir := filepath.Dir(absPath)
		resolvedDir, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return "", fmt.Errorf("resolve symlinks: %w", err)
		}
		resolvedPath = filepath.Join(resolvedDir, filepath.Base(absPath))
	}

	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve root: %w", err)
	}

	if !strings.HasPrefix(resolvedPath, rootAbs) {
		return "", fmt.Errorf("path %s is outside project root %s", resolvedPath, rootAbs)
	}

	return resolvedPath, nil
}

// IsPathSafe 检查路径是否安全
func IsPathSafe(root, path string) bool {
	_, err := ResolveInProject(root, path)
	return err == nil
}

// GetProjectRoot 获取项目根目录
func GetProjectRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return "."
}
