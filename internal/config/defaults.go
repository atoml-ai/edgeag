package config

import (
	"time"
)

const (
	// DefaultCentagURL 默认 centag 地址
	DefaultCentagURL = "http://127.0.0.1:20060"
	// DefaultProxyClawURL 历史别名
	DefaultProxyClawURL = DefaultCentagURL
	// DefaultCentagTimeout 默认单次 LLM HTTP 超时
	DefaultCentagTimeout = 5 * time.Minute
	// DefaultProxyClawTimeout 历史别名
	DefaultProxyClawTimeout = DefaultCentagTimeout
	// DefaultProxyMode 瘦客户端默认代理模式（不注入/替换客户端 system）
	DefaultProxyMode = "transparent"
	// DefaultModel 默认模型名。
	// 使用中性名 "default"，由 centag 按 X-Proxy-Mode / 默认流水线解析到真实后端，
	// 避免写死 pipeline.direct-backend 把透明模式覆盖成直连模板。
	DefaultModel = "default"
	// DefaultMaxTurns 默认最大轮次
	DefaultMaxTurns = 30
	// DefaultAgentTimeout 默认 Agent 超时
	DefaultAgentTimeout = 600 * time.Second
	// DefaultToolExecutionMode 默认工具执行模式。
	// parallel：仅当同一轮工具全部为只读时并行；含 write/bash 时自动退回顺序。
	DefaultToolExecutionMode = "parallel"
	// DefaultMaxParallel 默认最大并行数
	DefaultMaxParallel = 5
	// DefaultToolTimeout 默认工具超时
	DefaultToolTimeout = 60 * time.Second
	// DefaultMaxTokens 默认最大 Token 数（上下文压缩）
	DefaultMaxTokens = 128000
	// DefaultAgentMaxTokens Agent LLM 响应默认最大 token 数
	DefaultAgentMaxTokens = 0
	// DefaultThreshold 默认压缩阈值
	DefaultThreshold = 0.8
	// DefaultPreserveRecent 默认保留最近消息数
	DefaultPreserveRecent = 10
	// DefaultLLMMaxRetries LLM 可重试错误最大次数
	DefaultLLMMaxRetries = 2
	// DefaultLLMRetryBackoff 重试初始退避
	DefaultLLMRetryBackoff = 500 * time.Millisecond
)

// DefaultConfig 返回默认配置
func DefaultConfig() *Config {
	centag := CentagConfig{
		URL:       DefaultCentagURL,
		Timeout:   DefaultCentagTimeout,
		ProxyMode: DefaultProxyMode,
	}
	return &Config{
		Centag:    centag,
		ProxyClaw: centag,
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
		Reliability: ReliabilityConfig{
			LLMMaxRetries:   DefaultLLMMaxRetries,
			LLMRetryBackoff: DefaultLLMRetryBackoff,
		},
	}
}
