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

// fileOverlay 用指针区分「未出现」与「显式零值」
type fileOverlay struct {
	Centag      *CentagConfig      `yaml:"centag"`
	ProxyClaw   *CentagConfig      `yaml:"proxyclaw"`
	Agent       *AgentConfig       `yaml:"agent"`
	Tools       *ToolsConfig       `yaml:"tools"`
	Compaction  *CompactionConfig  `yaml:"compaction"`
	Extensions  *ExtensionsConfig  `yaml:"extensions"`
	Reliability *ReliabilityConfig `yaml:"reliability"`
}

// Load 加载配置：默认值 → YAML → 环境变量
func (l *Loader) Load() (*Config, error) {
	config := DefaultConfig()

	if _, err := os.Stat(l.filePath); os.IsNotExist(err) {
		ApplyEnvOverrides(config)
		return config, nil
	}

	data, err := os.ReadFile(l.filePath)
	if err != nil {
		return nil, fmt.Errorf("read config file: %w", err)
	}

	var overlay fileOverlay
	if err := yaml.Unmarshal(data, &overlay); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	applyFileOverlay(config, &overlay)
	normalizeCentag(config)
	ApplyEnvOverrides(config)
	return config, nil
}

func applyFileOverlay(cfg *Config, o *fileOverlay) {
	if o.Centag != nil {
		mergeCentag(&cfg.Centag, o.Centag)
	} else if o.ProxyClaw != nil {
		mergeCentag(&cfg.Centag, o.ProxyClaw)
	}
	if o.Agent != nil {
		mergeAgent(&cfg.Agent, o.Agent)
	}
	if o.Tools != nil {
		mergeTools(&cfg.Tools, o.Tools)
	}
	if o.Compaction != nil {
		cfg.Compaction = *o.Compaction
	}
	if o.Extensions != nil {
		cfg.Extensions = *o.Extensions
	}
	if o.Reliability != nil {
		mergeReliability(&cfg.Reliability, o.Reliability)
	}
}

func mergeCentag(dst, src *CentagConfig) {
	if src.URL != "" {
		dst.URL = src.URL
	}
	if src.APIKey != "" {
		dst.APIKey = src.APIKey
	}
	if src.Timeout > 0 {
		dst.Timeout = src.Timeout
	}
	if src.ProxyMode != "" {
		dst.ProxyMode = src.ProxyMode
	}
	if src.PipelineID != "" {
		dst.PipelineID = src.PipelineID
	}
}

func mergeAgent(dst, src *AgentConfig) {
	if src.DefaultModel != "" {
		dst.DefaultModel = src.DefaultModel
	}
	if src.MaxTurns > 0 {
		dst.MaxTurns = src.MaxTurns
	}
	if src.Timeout > 0 {
		dst.Timeout = src.Timeout
	}
	// MaxTokens 允许显式 0，仅当源文件提供了 agent 段时以源为准
	dst.MaxTokens = src.MaxTokens
}

func mergeTools(dst, src *ToolsConfig) {
	if src.ExecutionMode != "" {
		dst.ExecutionMode = src.ExecutionMode
	}
	if src.MaxParallel > 0 {
		dst.MaxParallel = src.MaxParallel
	}
	if src.Timeout > 0 {
		dst.Timeout = src.Timeout
	}
}

func mergeReliability(dst, src *ReliabilityConfig) {
	if src.LLMMaxRetries >= 0 {
		dst.LLMMaxRetries = src.LLMMaxRetries
	}
	if src.LLMRetryBackoff > 0 {
		dst.LLMRetryBackoff = src.LLMRetryBackoff
	}
}

// Save 保存配置（以 centag 键写出，清空冗余 proxyclaw）
func (l *Loader) Save(config *Config) error {
	dir := filepath.Dir(l.filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	normalizeCentag(config)
	toSave := *config
	toSave.ProxyClaw = CentagConfig{} // 避免双写

	data, err := yaml.Marshal(&toSave)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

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
	edgeagPath := filepath.Join(home, ".edgeag", "config.yaml")
	legacyPath := filepath.Join(home, ".ai-assistant", "config.yaml")
	if _, err := os.Stat(edgeagPath); err == nil {
		return edgeagPath
	}
	if _, err := os.Stat(legacyPath); err == nil {
		return legacyPath
	}
	return edgeagPath
}
