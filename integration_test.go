package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"edgeag/internal/codingagent"
	"edgeag/internal/config"
	"edgeag/internal/extensions"
	"edgeag/internal/skills"
	"edgeag/internal/storage"
	"edgeag/internal/tools"
	"edgeag/internal/workspace"
)

func TestIntegration(t *testing.T) {
	// 创建临时目录
	tmpDir, err := os.MkdirTemp("", "integration-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// 测试 SQLite 存储
	t.Run("Storage", func(t *testing.T) {
		dbPath := filepath.Join(tmpDir, "test.db")
		db, err := storage.Init(dbPath)
		if err != nil {
			t.Fatalf("failed to init database: %v", err)
		}
		defer func() {
			if storage.GetDB() != nil {
				storage.GetDB().Close()
			}
		}()

		migrator := storage.NewMigrator(db)
		if err := migrator.Migrate(); err != nil {
			t.Fatalf("failed to migrate: %v", err)
		}

		// 测试会话存储
		sessionStore := storage.NewSessionStore(db)
		session := &storage.Session{
			ID:          "test-session",
			WorkspaceID: "workspace-1",
			Model:       "gpt-4",
			MaxTurns:    30,
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		}

		if err := sessionStore.Create(session); err != nil {
			t.Fatalf("failed to create session: %v", err)
		}

		retrieved, err := sessionStore.Get("test-session")
		if err != nil {
			t.Fatalf("failed to get session: %v", err)
		}

		if retrieved.ID != session.ID {
			t.Errorf("expected session ID %s, got %s", session.ID, retrieved.ID)
		}

		// 测试配置存储
		configStore := storage.NewConfigStore(db)
		if err := configStore.Set("test.key", "test.value"); err != nil {
			t.Fatalf("failed to set config: %v", err)
		}

		value, err := configStore.Get("test.key")
		if err != nil {
			t.Fatalf("failed to get config: %v", err)
		}

		if value != "test.value" {
			t.Errorf("expected config value 'test.value', got '%s'", value)
		}
	})

	// 测试工作目录
	t.Run("Workspace", func(t *testing.T) {
		// 创建测试工作目录
		workspaceDir := filepath.Join(tmpDir, "workspace")
		if err := os.MkdirAll(workspaceDir, 0755); err != nil {
			t.Fatalf("failed to create workspace dir: %v", err)
		}

		// 创建测试文件
		testFile := filepath.Join(workspaceDir, "test.txt")
		if err := os.WriteFile(testFile, []byte("hello"), 0644); err != nil {
			t.Fatalf("failed to create test file: %v", err)
		}

		// 测试扫描器
		scanner := workspace.NewScanner()
		files, err := scanner.Scan(workspaceDir)
		if err != nil {
			t.Fatalf("failed to scan workspace: %v", err)
		}

		if len(files) != 1 {
			t.Errorf("expected 1 file, got %d", len(files))
		}

		// 测试 Store
		storePath := filepath.Join(tmpDir, "workspaces.json")
		store := workspace.NewStore(storePath)
		config := &workspace.WorkspaceConfig{
			ID:   "test-workspace",
			Name: "Test Workspace",
			Path: workspaceDir,
		}

		if err := store.Create(config); err != nil {
			t.Fatalf("failed to create workspace: %v", err)
		}

		if err := store.Save(); err != nil {
			t.Fatalf("failed to save workspaces: %v", err)
		}

		// 测试加载
		store2 := workspace.NewStore(storePath)
		if err := store2.Load(); err != nil {
			t.Fatalf("failed to load workspaces: %v", err)
		}

		retrieved, err := store2.Get("test-workspace")
		if err != nil {
			t.Fatalf("failed to get workspace: %v", err)
		}

		if retrieved.Name != config.Name {
			t.Errorf("expected workspace name %s, got %s", config.Name, retrieved.Name)
		}
	})

	// 测试配置管理
	t.Run("Config", func(t *testing.T) {
		configPath := filepath.Join(tmpDir, "config.yaml")
		manager := config.NewManager(configPath)

		if err := manager.Load(); err != nil {
			t.Fatalf("failed to load config: %v", err)
		}

		cfg := manager.Get()
		if cfg == nil {
			t.Fatal("expected config, got nil")
		}

		if cfg.ProxyClaw.URL != config.DefaultProxyClawURL {
			t.Errorf("expected proxyclaw url %s, got %s", config.DefaultProxyClawURL, cfg.ProxyClaw.URL)
		}

		// 测试更新
		cfg.Agent.DefaultModel = "gpt-4-turbo"
		if err := manager.Update(cfg); err != nil {
			t.Fatalf("failed to update config: %v", err)
		}
	})

	// 测试扩展系统
	t.Run("Extensions", func(t *testing.T) {
		registry := extensions.NewRegistry()

		// 创建模拟扩展
		type MockExtension struct {
			name string
		}
		// 这里只是测试注册表的基本功能
		if registry == nil {
			t.Fatal("expected registry, got nil")
		}
	})

	// 测试 Skills 系统
	t.Run("Skills", func(t *testing.T) {
		skillsDir := filepath.Join(tmpDir, "skills")
		skillSubDir := filepath.Join(skillsDir, "test-skill")
		if err := os.MkdirAll(skillSubDir, 0755); err != nil {
			t.Fatalf("failed to create skills dir: %v", err)
		}

		// 创建 SKILL.md（需要在子目录中）
		skillContent := `---
name: test-skill
description: A test skill
version: 1.0.0
---

This is the test skill.
`
		skillFile := filepath.Join(skillSubDir, "SKILL.md")
		if err := os.WriteFile(skillFile, []byte(skillContent), 0644); err != nil {
			t.Fatalf("failed to write SKILL.md: %v", err)
		}

		loader := skills.NewLoader([]string{skillsDir})
		if err := loader.LoadAll(); err != nil {
			t.Fatalf("failed to load skills: %v", err)
		}

		skillList := loader.List()
		if len(skillList) != 1 {
			t.Errorf("expected 1 skill, got %d", len(skillList))
		}
	})

	// 测试工具
	t.Run("Tools", func(t *testing.T) {
		registry := tools.NewToolRegistry(tmpDir)

		// 测试获取工具
		bashTool := registry.GetTool("bash")
		if bashTool == nil {
			t.Error("expected bash tool, got nil")
		}

		readTool := registry.GetTool("read_file")
		if readTool == nil {
			t.Error("expected read_file tool, got nil")
		}

		// 测试列出工具
		toolList := registry.ListTools()
		if len(toolList) == 0 {
			t.Error("expected tools, got empty list")
		}
	})

	// 测试并行执行器
	t.Run("ParallelExecutor", func(t *testing.T) {
		executor := codingagent.NewParallelExecutor(3)

		// 测试顺序执行
		if err := executor.Execute(nil, nil); err != nil {
			t.Fatalf("failed to execute: %v", err)
		}
	})

	t.Log("Integration test passed")
}
