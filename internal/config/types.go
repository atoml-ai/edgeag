package config

import (
	"time"
)

// Config 应用配置
type Config struct {
	ProxyClaw ProxyClawConfig `yaml:"proxyclaw"`
	Agent     AgentConfig     `yaml:"agent"`
	Tools     ToolsConfig     `yaml:"tools"`
	Compaction CompactionConfig `yaml:"compaction"`
	Extensions ExtensionsConfig `yaml:"extensions"`
}

// ProxyClawConfig ProxyClaw 配置
type ProxyClawConfig struct {
	URL     string        `yaml:"url"`
	APIKey  string        `yaml:"api_key,omitempty"`
	Timeout time.Duration `yaml:"timeout"`
}

// AgentConfig Agent 配置
type AgentConfig struct {
	DefaultModel string        `yaml:"default_model"`
	MaxTurns     int           `yaml:"max_turns"`
	Timeout      time.Duration `yaml:"timeout"`
	MaxTokens    int           `yaml:"max_tokens"` // LLM 响应最大 token 数，0 表示不限制（需上游支持）
}

// ToolsConfig 工具配置
type ToolsConfig struct {
	ExecutionMode string `yaml:"execution_mode"`
	MaxParallel   int    `yaml:"max_parallel"`
	Timeout       time.Duration `yaml:"timeout"`
}

// CompactionConfig 压缩配置
type CompactionConfig struct {
	Enabled        bool    `yaml:"enabled"`
	MaxTokens      int     `yaml:"max_tokens"`
	Threshold      float64 `yaml:"threshold"`
	PreserveRecent int     `yaml:"preserve_recent"`
	Model          string  `yaml:"model"`
}

// ExtensionsConfig 扩展配置
type ExtensionsConfig struct {
	Enabled bool     `yaml:"enabled"`
	Paths   []string `yaml:"paths"`
}
