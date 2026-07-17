package workspace

import (
	"os"
	"path/filepath"
	"strings"
)

// Scanner 文件扫描器
type Scanner struct {
	excludePatterns []string
}

// NewScanner 创建扫描器
func NewScanner() *Scanner {
	return &Scanner{
		excludePatterns: []string{
			".git",
			"node_modules",
			"__pycache__",
			".venv",
			"vendor",
			"dist",
			"build",
		},
	}
}

// Scan 扫描目录
func (s *Scanner) Scan(rootPath string) ([]string, error) {
	var files []string

	err := filepath.Walk(rootPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// 跳过目录
		if info.IsDir() {
			if s.shouldExclude(info.Name()) {
				return filepath.SkipDir
			}
			return nil
		}

		// 相对路径
		relPath, err := filepath.Rel(rootPath, path)
		if err != nil {
			return err
		}

		files = append(files, relPath)
		return nil
	})

	if err != nil {
		return nil, err
	}

	return files, nil
}

// shouldExclude 检查是否应该排除
func (s *Scanner) shouldExclude(name string) bool {
	for _, pattern := range s.excludePatterns {
		if strings.EqualFold(name, pattern) {
			return true
		}
	}
	return false
}
