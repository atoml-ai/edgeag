package storage

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestConfigStore(t *testing.T) {
	// 创建临时目录
	tmpDir, err := os.MkdirTemp("", "config-store-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "test.db")

	// 初始化数据库
	db, err := Init(dbPath)
	if err != nil {
		t.Fatalf("failed to init database: %v", err)
	}
	defer func() {
		if globalDB != nil {
			globalDB.Close()
			globalDB = nil
			globalOnce = sync.Once{}
		}
	}()

	// 执行迁移
	migrator := NewMigrator(db)
	if err := migrator.Migrate(); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}

	store := NewConfigStore(db)

	// 测试设置配置
	if err := store.Set("proxyclaw.url", "http://127.0.0.1:20060"); err != nil {
		t.Fatalf("failed to set config: %v", err)
	}

	// 测试获取配置
	value, err := store.Get("proxyclaw.url")
	if err != nil {
		t.Fatalf("failed to get config: %v", err)
	}

	if value != "http://127.0.0.1:20060" {
		t.Errorf("expected config value 'http://127.0.0.1:20060', got '%s'", value)
	}

	// 测试获取不存在的配置
	_, err = store.Get("nonexistent")
	if err == nil {
		t.Error("expected error when getting nonexistent config")
	}

	// 测试获取带默认值的配置
	value = store.GetWithDefault("nonexistent", "default")
	if value != "default" {
		t.Errorf("expected default value 'default', got '%s'", value)
	}

	// 测试更新配置
	if err := store.Set("proxyclaw.url", "http://127.0.0.1:20061"); err != nil {
		t.Fatalf("failed to update config: %v", err)
	}

	value, err = store.Get("proxyclaw.url")
	if err != nil {
		t.Fatalf("failed to get updated config: %v", err)
	}

	if value != "http://127.0.0.1:20061" {
		t.Errorf("expected updated config value 'http://127.0.0.1:20061', got '%s'", value)
	}

	// 测试列出所有配置
	if err := store.Set("agent.model", "gpt-4"); err != nil {
		t.Fatalf("failed to set config: %v", err)
	}

	configs, err := store.List()
	if err != nil {
		t.Fatalf("failed to list configs: %v", err)
	}

	if len(configs) != 2 {
		t.Errorf("expected 2 configs, got %d", len(configs))
	}

	// 测试删除配置
	if err := store.Delete("proxyclaw.url"); err != nil {
		t.Fatalf("failed to delete config: %v", err)
	}

	_, err = store.Get("proxyclaw.url")
	if err == nil {
		t.Error("expected error when getting deleted config")
	}

	// 测试清空所有配置
	if err := store.Clear(); err != nil {
		t.Fatalf("failed to clear configs: %v", err)
	}

	configs, err = store.List()
	if err != nil {
		t.Fatalf("failed to list configs after clear: %v", err)
	}

	if len(configs) != 0 {
		t.Errorf("expected 0 configs after clear, got %d", len(configs))
	}

	t.Log("ConfigStore test passed")
}
