package extensions

import (
	"fmt"
	"sync"
)

// Registry 扩展注册表
type Registry struct {
	mu         sync.RWMutex
	extensions map[string]Extension
}

// NewRegistry 创建注册表
func NewRegistry() *Registry {
	return &Registry{
		extensions: make(map[string]Extension),
	}
}

// Register 注册扩展
func (r *Registry) Register(ext Extension) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	name := ext.Name()
	if _, exists := r.extensions[name]; exists {
		return fmt.Errorf("extension %s already registered", name)
	}

	r.extensions[name] = ext
	return nil
}

// Unregister 注销扩展
func (r *Registry) Unregister(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.extensions[name]; !exists {
		return fmt.Errorf("extension %s not found", name)
	}

	delete(r.extensions, name)
	return nil
}

// Get 获取扩展
func (r *Registry) Get(name string) (Extension, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	ext, exists := r.extensions[name]
	if !exists {
		return nil, fmt.Errorf("extension %s not found", name)
	}
	return ext, nil
}

// List 列出所有扩展
func (r *Registry) List() []Extension {
	r.mu.RLock()
	defer r.mu.RUnlock()

	extensions := make([]Extension, 0, len(r.extensions))
	for _, ext := range r.extensions {
		extensions = append(extensions, ext)
	}
	return extensions
}

// EmitEvent 发送事件给所有扩展
func (r *Registry) EmitEvent(event AgentEvent) error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, ext := range r.extensions {
		if err := ext.OnEvent(event); err != nil {
			GetLogger().Printf("Extension %s failed to handle event: %v", ext.Name(), err)
		}
	}
	return nil
}

// Cleanup 清理所有扩展
func (r *Registry) Cleanup() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, ext := range r.extensions {
		if err := ext.Cleanup(); err != nil {
			GetLogger().Printf("Extension %s failed to cleanup: %v", ext.Name(), err)
		}
	}

	r.extensions = make(map[string]Extension)
	return nil
}
