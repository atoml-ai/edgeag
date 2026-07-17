package config

import (
	"time"
)

const (
	// DefaultProxyClawURL 默认 ProxyClaw 地址
	DefaultProxyClawURL = "http://127.0.0.1:20060"
	// DefaultProxyClawTimeout 默认 ProxyClaw 超时
	DefaultProxyClawTimeout = 30 * time.Second
	// DefaultModel 默认模型（Pipeline 直连模式虚拟模型）
	DefaultModel = "pipeline.direct-backend"
	// DefaultMaxTurns 默认最大轮次
	DefaultMaxTurns = 30
	// DefaultAgentTimeout 默认 Agent 超时
	DefaultAgentTimeout = 600 * time.Second
	// DefaultToolExecutionMode 默认工具执行模式
	DefaultToolExecutionMode = "sequential"
	// DefaultMaxParallel 默认最大并行数
	DefaultMaxParallel = 5
	// DefaultToolTimeout 默认工具超时
	DefaultToolTimeout = 30 * time.Second
	// DefaultMaxTokens 默认最大 Token 数
	DefaultMaxTokens = 128000
	// DefaultAgentMaxTokens Agent LLM 响应默认最大 token 数（设为 0 表示不限制，依赖上游默认值；
	// 若经常遇到大文件写入截断，建议设为 8192 或更大）
	DefaultAgentMaxTokens = 0
	// DefaultThreshold 默认压缩阈值
	DefaultThreshold = 0.8
	// DefaultPreserveRecent 默认保留最近消息数
	DefaultPreserveRecent = 10
)

// DefaultConfig 返回默认配置
func DefaultConfig() *Config {
	return &Config{
		ProxyClaw: ProxyClawConfig{
			URL:     DefaultProxyClawURL,
			Timeout: DefaultProxyClawTimeout,
		},
		Agent: AgentConfig{
			DefaultModel: DefaultModel,
			MaxTurns:     DefaultMaxTurns,
			Timeout:      DefaultAgentTimeout,
			MaxTokens:    DefaultAgentMaxTokens,
		},
		Tools: ToolsConfig{
			ExecutionMode: DefaultToolExecutionMode,
			MaxParallel:   DefaultMaxParallel,
			Timeout:       DefaultToolTimeout,
		},
		Compaction: CompactionConfig{
			Enabled:        true,
			MaxTokens:      DefaultMaxTokens,
			Threshold:      DefaultThreshold,
			PreserveRecent: DefaultPreserveRecent,
		},
		Extensions: ExtensionsConfig{
			Enabled: true,
			Paths:   []string{"~/.edgeag/extensions/", ".edgeag/extensions/"},
		},
	}
}
