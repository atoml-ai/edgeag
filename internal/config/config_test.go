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
	assert.Equal(t, DefaultProxyClawURL, cfg.ProxyClaw.URL)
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
	assert.Equal(t, "http://localhost:8080", cfg.ProxyClaw.URL)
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
	assert.Equal(t, "test-key", cfg.ProxyClaw.APIKey)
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
	assert.Equal(t, DefaultProxyClawURL, proxyclaw.URL)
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
		ProxyClaw: ProxyClawConfig{
			URL:     "http://localhost:20060",
			APIKey:  "test-key",
			Timeout: 30 * time.Second,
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

	assert.Equal(t, "http://localhost:20060", cfg.ProxyClaw.URL)
	assert.Equal(t, "test-key", cfg.ProxyClaw.APIKey)
	assert.Equal(t, DefaultModel, cfg.Agent.DefaultModel)
	assert.Equal(t, 30, cfg.Agent.MaxTurns)
	assert.Equal(t, "sequential", cfg.Tools.ExecutionMode)
	assert.True(t, cfg.Compaction.Enabled)
	assert.True(t, cfg.Extensions.Enabled)
}
