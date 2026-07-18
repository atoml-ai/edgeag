package config

import (
	"os"
	"strconv"
	"time"
)

// ApplyEnvOverrides 用环境变量覆盖配置。
// 优先级：环境变量 > YAML > 默认值。
//
// 支持变量：
//
//	CENTAG_URL / PROXYCLAW_URL
//	CENTAG_API_KEY / PROXYCLAW_API_KEY
//	CENTAG_TIMEOUT / EDGEAG_CENTAG_TIMEOUT（秒）
//	CENTAG_PROXY_MODE / CENTAG_PIPELINE_ID
//	EDGEAG_AGENT_TIMEOUT / EDGEAG_TOOL_TIMEOUT（秒）
//	EDGEAG_MAX_TURNS / EDGEAG_MODEL / AI_ASSISTANT_MODEL
//	EDGEAG_LLM_MAX_RETRIES / EDGEAG_LLM_RETRY_BACKOFF_MS
func ApplyEnvOverrides(cfg *Config) {
	if cfg == nil {
		return
	}

	if v := firstEnv("CENTAG_URL", "PROXYCLAW_URL"); v != "" {
		cfg.Centag.URL = v
	}
	if v := firstEnv("CENTAG_API_KEY", "PROXYCLAW_API_KEY"); v != "" {
		cfg.Centag.APIKey = v
	}
	if v := firstEnv("CENTAG_PROXY_MODE"); v != "" {
		cfg.Centag.ProxyMode = v
	}
	if v := firstEnv("CENTAG_PIPELINE_ID"); v != "" {
		cfg.Centag.PipelineID = v
	}
	if sec, ok := envDurationSeconds("CENTAG_TIMEOUT", "EDGEAG_CENTAG_TIMEOUT"); ok {
		cfg.Centag.Timeout = sec
	}

	if v := firstEnv("EDGEAG_MODEL", "AI_ASSISTANT_MODEL"); v != "" {
		cfg.Agent.DefaultModel = v
	}
	if n, ok := envInt("EDGEAG_MAX_TURNS"); ok && n > 0 {
		cfg.Agent.MaxTurns = n
	}
	if sec, ok := envDurationSeconds("EDGEAG_AGENT_TIMEOUT"); ok {
		cfg.Agent.Timeout = sec
	}
	if sec, ok := envDurationSeconds("EDGEAG_TOOL_TIMEOUT"); ok {
		cfg.Tools.Timeout = sec
	}
	if n, ok := envInt("EDGEAG_LLM_MAX_RETRIES"); ok && n >= 0 {
		cfg.Reliability.LLMMaxRetries = n
	}
	if ms, ok := envInt("EDGEAG_LLM_RETRY_BACKOFF_MS"); ok && ms > 0 {
		cfg.Reliability.LLMRetryBackoff = time.Duration(ms) * time.Millisecond
	}

	normalizeCentag(cfg)
}

// MinCentagTimeout 多轮工具场景下过短的 LLM HTTP 超时极易误杀；低于此值会抬升到默认。
const MinCentagTimeout = 2 * time.Minute

func normalizeCentag(cfg *Config) {
	// 兼容旧 YAML：仅填了 proxyclaw 时回填到 centag
	if cfg.Centag.URL == "" && cfg.ProxyClaw.URL != "" {
		cfg.Centag = cfg.ProxyClaw
	}
	if cfg.Centag.URL == "" {
		cfg.Centag.URL = DefaultCentagURL
	}
	if cfg.Centag.Timeout <= 0 {
		cfg.Centag.Timeout = DefaultCentagTimeout
	}
	// 旧配置常见 timeout: 30s，不足以支撑「工具后再次 LLM」
	if cfg.Centag.Timeout < MinCentagTimeout {
		cfg.Centag.Timeout = DefaultCentagTimeout
	}
	if cfg.Centag.ProxyMode == "" {
		cfg.Centag.ProxyMode = DefaultProxyMode
	}
	if cfg.Agent.DefaultModel == "" || cfg.Agent.DefaultModel == "pipeline.direct-backend" {
		cfg.Agent.DefaultModel = DefaultModel
	}
	if cfg.Agent.Timeout <= 0 {
		cfg.Agent.Timeout = DefaultAgentTimeout
	}
	if cfg.Tools.Timeout <= 0 {
		cfg.Tools.Timeout = DefaultToolTimeout
	}
	if cfg.Reliability.LLMMaxRetries < 0 {
		cfg.Reliability.LLMMaxRetries = DefaultLLMMaxRetries
	}
	if cfg.Reliability.LLMRetryBackoff <= 0 {
		cfg.Reliability.LLMRetryBackoff = DefaultLLMRetryBackoff
	}
	// 保持双字段同步，兼容旧 API GetProxyClaw
	cfg.ProxyClaw = cfg.Centag
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

func envInt(key string) (int, bool) {
	v := os.Getenv(key)
	if v == "" {
		return 0, false
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, false
	}
	return n, true
}

func envDurationSeconds(keys ...string) (time.Duration, bool) {
	v := firstEnv(keys...)
	if v == "" {
		return 0, false
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, false
	}
	return time.Duration(n) * time.Second, true
}
