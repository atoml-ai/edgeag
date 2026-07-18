package config

import (
	"time"
)

// Config 应用配置
type Config struct {
	// Centag 上游网关配置（首选 yaml 键：centag；兼容 proxyclaw）
	Centag     CentagConfig     `yaml:"centag" json:"centag"`
	Agent      AgentConfig      `yaml:"agent" json:"agent"`
	Tools      ToolsConfig      `yaml:"tools" json:"tools"`
	Compaction CompactionConfig `yaml:"compaction" json:"compaction"`
	Extensions ExtensionsConfig `yaml:"extensions" json:"extensions"`
	Reliability ReliabilityConfig `yaml:"reliability" json:"reliability"`

	// ProxyClaw 为历史字段名，仅用于兼容旧 YAML/API；运行时与 Centag 保持同步。
	ProxyClaw CentagConfig `yaml:"proxyclaw,omitempty" json:"proxyclaw,omitempty"`
}

// CentagConfig centag（LLM 网关）连接与策略配置
type CentagConfig struct {
	URL        string        `yaml:"url" json:"url"`
	APIKey     string        `yaml:"api_key,omitempty" json:"api_key,omitempty"`
	Timeout    time.Duration `yaml:"timeout" json:"timeout"`
	ProxyMode  string        `yaml:"proxy_mode,omitempty" json:"proxy_mode,omitempty"`   // 默认 transparent
	PipelineID string        `yaml:"pipeline_id,omitempty" json:"pipeline_id,omitempty"` // 可选强绑定流水线
}

// ProxyClawConfig 历史别名，等同 CentagConfig
type ProxyClawConfig = CentagConfig

// AgentConfig Agent 行为配置
type AgentConfig struct {
	DefaultModel string        `yaml:"default_model" json:"default_model"`
	MaxTurns     int           `yaml:"max_turns" json:"max_turns"`
	Timeout      time.Duration `yaml:"timeout" json:"timeout"`
	MaxTokens    int           `yaml:"max_tokens" json:"max_tokens"` // LLM 响应最大 token 数，0 表示不限制
}

// ToolsConfig 工具执行配置
type ToolsConfig struct {
	ExecutionMode string        `yaml:"execution_mode" json:"execution_mode"`
	MaxParallel   int           `yaml:"max_parallel" json:"max_parallel"`
	Timeout       time.Duration `yaml:"timeout" json:"timeout"`
}

// CompactionConfig 压缩配置
type CompactionConfig struct {
	Enabled        bool    `yaml:"enabled" json:"enabled"`
	MaxTokens      int     `yaml:"max_tokens" json:"max_tokens"`
	Threshold      float64 `yaml:"threshold" json:"threshold"`
	PreserveRecent int     `yaml:"preserve_recent" json:"preserve_recent"`
	Model          string  `yaml:"model" json:"model"`
}

// ExtensionsConfig 扩展配置
type ExtensionsConfig struct {
	Enabled bool     `yaml:"enabled" json:"enabled"`
	Paths   []string `yaml:"paths" json:"paths"`
}

// ReliabilityConfig 上游调用可靠性配置
type ReliabilityConfig struct {
	LLMMaxRetries   int           `yaml:"llm_max_retries" json:"llm_max_retries"`
	LLMRetryBackoff time.Duration `yaml:"llm_retry_backoff" json:"llm_retry_backoff"`
}
