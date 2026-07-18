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
	filePath string
	onChange []func(*Config)
}

// NewManager 创建配置管理器
func NewManager(filePath string) *Manager {
	return &Manager{
		loader:   NewLoader(filePath),
		filePath: filePath,
	}
}

// FilePath 返回配置文件路径（可能尚未存在）
func (m *Manager) FilePath() string {
	return m.filePath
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

// GetCentag 获取 centag 配置
func (m *Manager) GetCentag() *CentagConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.config == nil {
		return nil
	}
	return &m.config.Centag
}

// GetProxyClaw 获取 ProxyClaw 配置（历史别名，等同 GetCentag）
func (m *Manager) GetProxyClaw() *ProxyClawConfig {
	return m.GetCentag()
}

// GetReliability 获取可靠性配置
func (m *Manager) GetReliability() *ReliabilityConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.config == nil {
		return nil
	}
	return &m.config.Reliability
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

	normalizeCentag(config)
	if err := m.loader.Save(config); err != nil {
		return fmt.Errorf("save config: %w", err)
	}

	m.config = config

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

// SetCentagURL 设置 centag URL
func (m *Manager) SetCentagURL(url string) error {
	m.mu.Lock()
	config := m.config
	m.mu.Unlock()

	if config == nil {
		return ErrConfigNotLoaded
	}

	config.Centag.URL = url
	return m.Update(config)
}

// SetProxyClawURL 历史别名
func (m *Manager) SetProxyClawURL(url string) error {
	return m.SetCentagURL(url)
}

// SetCentagAPIKey 设置 centag API Key
func (m *Manager) SetCentagAPIKey(apiKey string) error {
	m.mu.Lock()
	config := m.config
	m.mu.Unlock()

	if config == nil {
		return ErrConfigNotLoaded
	}

	config.Centag.APIKey = apiKey
	return m.Update(config)
}

// SetProxyClawAPIKey 历史别名
func (m *Manager) SetProxyClawAPIKey(apiKey string) error {
	return m.SetCentagAPIKey(apiKey)
}
