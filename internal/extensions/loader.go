package extensions

import (
	"fmt"
	"os"
	"path/filepath"
	"plugin"
	"sync"
)

// Loader 扩展加载器
type Loader struct {
	mu         sync.RWMutex
	extensions map[string]Extension
	paths      []string
}

// NewLoader 创建加载器
func NewLoader(paths []string) *Loader {
	return &Loader{
		extensions: make(map[string]Extension),
		paths:      paths,
	}
}

// LoadAll 加载所有扩展
func (l *Loader) LoadAll() error {
	for _, path := range l.paths {
		if err := l.loadFromPath(path); err != nil {
			GetLogger().Printf("Failed to load extensions from %s: %v", path, err)
			continue
		}
	}
	return nil
}

// loadFromPath 从路径加载扩展
func (l *Loader) loadFromPath(path string) error {
	// 展开 ~
	expandedPath, err := expandPath(path)
	if err != nil {
		return err
	}

	// 检查目录是否存在
	info, err := os.Stat(expandedPath)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("path is not a directory: %s", expandedPath)
	}

	// 扫描目录
	entries, err := os.ReadDir(expandedPath)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		extensionPath := filepath.Join(expandedPath, entry.Name())
		if err := l.loadExtension(extensionPath); err != nil {
			GetLogger().Printf("Failed to load extension %s: %v", entry.Name(), err)
			continue
		}
	}

	return nil
}

// loadExtension 加载单个扩展
func (l *Loader) loadExtension(path string) error {
	// 尝试加载 Go 插件
	pluginPath := filepath.Join(path, "*.so")
	matches, err := filepath.Glob(pluginPath)
	if err != nil {
		return err
	}

	if len(matches) == 0 {
		// 没有插件文件，跳过
		return nil
	}

	// 加载插件
	p, err := plugin.Open(matches[0])
	if err != nil {
		return fmt.Errorf("open plugin: %w", err)
	}

	// 查找扩展入口点
	sym, err := p.Lookup("Extension")
	if err != nil {
		return fmt.Errorf("lookup Extension: %w", err)
	}

	ext, ok := sym.(Extension)
	if !ok {
		return fmt.Errorf("Extension does not implement Extension interface")
	}

	// 注册扩展
	l.mu.Lock()
	l.extensions[ext.Name()] = ext
	l.mu.Unlock()

	return nil
}

// Get 获取扩展
func (l *Loader) Get(name string) (Extension, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	ext, exists := l.extensions[name]
	if !exists {
		return nil, fmt.Errorf("extension %s not found", name)
	}
	return ext, nil
}

// List 列出所有扩展
func (l *Loader) List() []Extension {
	l.mu.RLock()
	defer l.mu.RUnlock()

	extensions := make([]Extension, 0, len(l.extensions))
	for _, ext := range l.extensions {
		extensions = append(extensions, ext)
	}
	return extensions
}

// expandPath 展开路径
func expandPath(path string) (string, error) {
	if len(path) == 0 {
		return path, nil
	}

	if path[0] == '~' {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, path[1:]), nil
	}

	return path, nil
}
