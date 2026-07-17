package config

import (
	"errors"
	"fmt"
	"sync"
)

var ErrConfigNotLoaded = errors.New("config not loaded")

// Manager 配置管理器
type Manager struct {
	mu       sync.RWMutex
	config   *Config
	loader   *Loader
	onChange []func(*Config)
}

// NewManager 创建配置管理器
func NewManager(filePath string) *Manager {
	return &Manager{
		loader: NewLoader(filePath),
	}
}

// Load 加载配置
func (m *Manager) Load() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	config, err := m.loader.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	m.config = config
	return nil
}

// Get 获取配置
func (m *Manager) Get() *Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.config
}

// GetProxyClaw 获取 ProxyClaw 配置
func (m *Manager) GetProxyClaw() *ProxyClawConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.config == nil {
		return nil
	}
	return &m.config.ProxyClaw
}

// GetAgent 获取 Agent 配置
func (m *Manager) GetAgent() *AgentConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.config == nil {
		return nil
	}
	return &m.config.Agent
}

// GetTools 获取工具配置
func (m *Manager) GetTools() *ToolsConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.config == nil {
		return nil
	}
	return &m.config.Tools
}

// GetCompaction 获取压缩配置
func (m *Manager) GetCompaction() *CompactionConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.config == nil {
		return nil
	}
	return &m.config.Compaction
}

// GetExtensions 获取扩展配置
func (m *Manager) GetExtensions() *ExtensionsConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.config == nil {
		return nil
	}
	return &m.config.Extensions
}

// Update 更新配置
func (m *Manager) Update(config *Config) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.loader.Save(config); err != nil {
		return fmt.Errorf("save config: %w", err)
	}

	m.config = config

	// 通知所有监听者
	for _, fn := range m.onChange {
		fn(config)
	}

	return nil
}

// OnChange 注册配置变更回调
func (m *Manager) OnChange(fn func(*Config)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onChange = append(m.onChange, fn)
}

// SetProxyClawURL 设置 ProxyClaw URL
func (m *Manager) SetProxyClawURL(url string) error {
	m.mu.Lock()
	config := m.config
	m.mu.Unlock()

	if config == nil {
		return ErrConfigNotLoaded
	}

	config.ProxyClaw.URL = url
	return m.Update(config)
}

// SetProxyClawAPIKey 设置 ProxyClaw API Key
func (m *Manager) SetProxyClawAPIKey(apiKey string) error {
	m.mu.Lock()
	config := m.config
	m.mu.Unlock()

	if config == nil {
		return ErrConfigNotLoaded
	}

	config.ProxyClaw.APIKey = apiKey
	return m.Update(config)
}
