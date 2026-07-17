package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Loader 配置加载器
type Loader struct {
	filePath string
}

// NewLoader 创建加载器
func NewLoader(filePath string) *Loader {
	return &Loader{filePath: filePath}
}

// Load 加载配置
func (l *Loader) Load() (*Config, error) {
	// 先加载默认配置
	config := DefaultConfig()

	// 如果配置文件不存在，返回默认配置
	if _, err := os.Stat(l.filePath); os.IsNotExist(err) {
		return config, nil
	}

	// 读取配置文件
	data, err := os.ReadFile(l.filePath)
	if err != nil {
		return nil, fmt.Errorf("read config file: %w", err)
	}

	// 解析 YAML
	if err := yaml.Unmarshal(data, config); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	return config, nil
}

// Save 保存配置
func (l *Loader) Save(config *Config) error {
	// 确保目录存在
	dir := filepath.Dir(l.filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	// 序列化为 YAML
	data, err := yaml.Marshal(config)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	// 写入文件
	if err := os.WriteFile(l.filePath, data, 0644); err != nil {
		return fmt.Errorf("write config file: %w", err)
	}

	return nil
}

// DefaultConfigPath 默认配置路径
func DefaultConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".edgeag/config.yaml"
	}
	return filepath.Join(home, ".ai-assistant", "config.yaml")
}
