package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	assert.NotNil(t, cfg)
	assert.Equal(t, DefaultCentagURL, cfg.Centag.URL)
	assert.Equal(t, DefaultProxyMode, cfg.Centag.ProxyMode)
	assert.Equal(t, cfg.Centag.URL, cfg.ProxyClaw.URL)
	assert.Equal(t, DefaultModel, cfg.Agent.DefaultModel)
	assert.Equal(t, DefaultMaxTurns, cfg.Agent.MaxTurns)
	assert.Equal(t, DefaultAgentTimeout, cfg.Agent.Timeout)
}

func TestNewManager(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configPath := filepath.Join(tmpDir, "config.yaml")
	manager := NewManager(configPath)

	assert.NotNil(t, manager)
}

func TestManager_Load(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configPath := filepath.Join(tmpDir, "config.yaml")
	manager := NewManager(configPath)

	// 测试加载默认配置
	err = manager.Load()
	assert.NoError(t, err)

	cfg := manager.Get()
	assert.NotNil(t, cfg)
}

func TestManager_Update(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configPath := filepath.Join(tmpDir, "config.yaml")
	manager := NewManager(configPath)

	err = manager.Load()
	assert.NoError(t, err)

	// 测试更新配置
	cfg := manager.Get()
	cfg.Agent.DefaultModel = "gpt-4-turbo"
	err = manager.Update(cfg)
	assert.NoError(t, err)

	// 验证更新
	cfg2 := manager.Get()
	assert.Equal(t, "gpt-4-turbo", cfg2.Agent.DefaultModel)
}

func TestManager_SetProxyClawURL(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configPath := filepath.Join(tmpDir, "config.yaml")
	manager := NewManager(configPath)

	err = manager.Load()
	assert.NoError(t, err)

	// 测试设置 URL
	err = manager.SetProxyClawURL("http://localhost:8080")
	assert.NoError(t, err)

	cfg := manager.Get()
	assert.Equal(t, "http://localhost:8080", cfg.Centag.URL)
}

func TestManager_SetProxyClawAPIKey(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configPath := filepath.Join(tmpDir, "config.yaml")
	manager := NewManager(configPath)

	err = manager.Load()
	assert.NoError(t, err)

	// 测试设置 API Key
	err = manager.SetProxyClawAPIKey("test-key")
	assert.NoError(t, err)

	cfg := manager.Get()
	assert.Equal(t, "test-key", cfg.Centag.APIKey)
}

func TestManager_OnChange(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configPath := filepath.Join(tmpDir, "config.yaml")
	manager := NewManager(configPath)

	err = manager.Load()
	assert.NoError(t, err)

	// 测试回调
	callbackCalled := false
	manager.OnChange(func(cfg *Config) {
		callbackCalled = true
	})

	cfg := manager.Get()
	cfg.Agent.MaxTurns = 50
	err = manager.Update(cfg)
	assert.NoError(t, err)

	assert.True(t, callbackCalled)
}

func TestManager_GetProxyClaw(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configPath := filepath.Join(tmpDir, "config.yaml")
	manager := NewManager(configPath)

	err = manager.Load()
	assert.NoError(t, err)

	proxyclaw := manager.GetProxyClaw()
	assert.NotNil(t, proxyclaw)
	assert.Equal(t, DefaultCentagURL, proxyclaw.URL)
	assert.Equal(t, manager.GetCentag().URL, proxyclaw.URL)
}

func TestManager_GetAgent(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configPath := filepath.Join(tmpDir, "config.yaml")
	manager := NewManager(configPath)

	err = manager.Load()
	assert.NoError(t, err)

	agent := manager.GetAgent()
	assert.NotNil(t, agent)
	assert.Equal(t, DefaultModel, agent.DefaultModel)
}

func TestManager_GetTools(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configPath := filepath.Join(tmpDir, "config.yaml")
	manager := NewManager(configPath)

	err = manager.Load()
	assert.NoError(t, err)

	tools := manager.GetTools()
	assert.NotNil(t, tools)
	assert.Equal(t, DefaultToolExecutionMode, tools.ExecutionMode)
}

func TestManager_GetCompaction(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configPath := filepath.Join(tmpDir, "config.yaml")
	manager := NewManager(configPath)

	err = manager.Load()
	assert.NoError(t, err)

	compaction := manager.GetCompaction()
	assert.NotNil(t, compaction)
	assert.True(t, compaction.Enabled)
}

func TestManager_GetExtensions(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configPath := filepath.Join(tmpDir, "config.yaml")
	manager := NewManager(configPath)

	err = manager.Load()
	assert.NoError(t, err)

	extensions := manager.GetExtensions()
	assert.NotNil(t, extensions)
	assert.True(t, extensions.Enabled)
}

func TestConfigTypes(t *testing.T) {
	cfg := &Config{
		Centag: CentagConfig{
			URL:       "http://localhost:20060",
			APIKey:    "test-key",
			Timeout:   30 * time.Second,
			ProxyMode: "transparent",
		},
		Agent: AgentConfig{
			DefaultModel: DefaultModel,
			MaxTurns:     30,
			Timeout:      600 * time.Second,
		},
		Tools: ToolsConfig{
			ExecutionMode: "sequential",
			MaxParallel:   5,
			Timeout:       30 * time.Second,
		},
		Compaction: CompactionConfig{
			Enabled:        true,
			MaxTokens:      128000,
			Threshold:      0.8,
			PreserveRecent: 10,
		},
		Extensions: ExtensionsConfig{
			Enabled: true,
			Paths:   []string{"~/.edgeag/extensions/"},
		},
	}
	normalizeCentag(cfg)

	assert.Equal(t, "http://localhost:20060", cfg.Centag.URL)
	assert.Equal(t, "test-key", cfg.Centag.APIKey)
	assert.Equal(t, cfg.Centag.URL, cfg.ProxyClaw.URL)
	assert.Equal(t, DefaultModel, cfg.Agent.DefaultModel)
	assert.Equal(t, 30, cfg.Agent.MaxTurns)
	assert.Equal(t, "sequential", cfg.Tools.ExecutionMode)
	assert.True(t, cfg.Compaction.Enabled)
	assert.True(t, cfg.Extensions.Enabled)
}

func TestNormalizeCentag_ClampsShortTimeoutAndLegacyModel(t *testing.T) {
	cfg := &Config{
		Centag: CentagConfig{
			URL:     "http://127.0.0.1:20060",
			Timeout: 30 * time.Second,
		},
		Agent: AgentConfig{
			DefaultModel: "pipeline.direct-backend",
			Timeout:      DefaultAgentTimeout,
		},
	}
	normalizeCentag(cfg)
	assert.Equal(t, DefaultCentagTimeout, cfg.Centag.Timeout)
	assert.Equal(t, DefaultModel, cfg.Agent.DefaultModel)
	assert.Equal(t, DefaultProxyMode, cfg.Centag.ProxyMode)
}

func TestApplyEnvOverrides(t *testing.T) {
	t.Setenv("CENTAG_URL", "http://centag.example:20060")
	t.Setenv("CENTAG_PROXY_MODE", "transparent")
	t.Setenv("CENTAG_PIPELINE_ID", "coding-agent")
	t.Setenv("EDGEAG_MAX_TURNS", "12")
	t.Setenv("EDGEAG_AGENT_TIMEOUT", "120")
	t.Setenv("EDGEAG_LLM_MAX_RETRIES", "3")

	cfg := DefaultConfig()
	ApplyEnvOverrides(cfg)

	assert.Equal(t, "http://centag.example:20060", cfg.Centag.URL)
	assert.Equal(t, "transparent", cfg.Centag.ProxyMode)
	assert.Equal(t, "coding-agent", cfg.Centag.PipelineID)
	assert.Equal(t, 12, cfg.Agent.MaxTurns)
	assert.Equal(t, 120*time.Second, cfg.Agent.Timeout)
	assert.Equal(t, 3, cfg.Reliability.LLMMaxRetries)
}

func TestLoadLegacyProxyClawYAML(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "config.yaml")
	content := []byte("proxyclaw:\n  url: http://legacy:20060\n")
	if err := os.WriteFile(path, content, 0644); err != nil {
		t.Fatal(err)
	}

	loader := NewLoader(path)
	cfg, err := loader.Load()
	assert.NoError(t, err)
	assert.Equal(t, "http://legacy:20060", cfg.Centag.URL)
	assert.Equal(t, DefaultProxyMode, cfg.Centag.ProxyMode)
}
