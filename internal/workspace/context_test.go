package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContext(t *testing.T) {
	// 创建临时目录
	tmpDir, err := os.MkdirTemp("", "context-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// 创建测试工作目录
	testDir := filepath.Join(tmpDir, "test-workspace")
	if err := os.MkdirAll(testDir, 0755); err != nil {
		t.Fatalf("failed to create test workspace: %v", err)
	}

	// 创建测试文件
	os.WriteFile(filepath.Join(testDir, "main.go"), []byte("package main"), 0644)
	os.WriteFile(filepath.Join(testDir, "README.md"), []byte("# Test"), 0644)

	// 初始化 Git 仓库
	if _, err := execCommand(testDir, "git", "init"); err != nil {
		t.Fatalf("failed to init git repo: %v", err)
	}

	// 创建初始提交
	if _, err := execCommand(testDir, "git", "add", "."); err != nil {
		t.Fatalf("failed to git add: %v", err)
	}
	if _, err := execCommand(testDir, "git", "-c", "user.name=test", "-c", "user.email=test@test.com", "commit", "-m", "initial"); err != nil {
		t.Fatalf("failed to git commit: %v", err)
	}

	// 测试 Loader
	loader := NewLoader()
	config := &WorkspaceConfig{
		ID:   "test-1",
		Name: "Test Workspace",
		Path: testDir,
	}

	ctx, err := loader.Load(config)
	if err != nil {
		t.Fatalf("failed to load context: %v", err)
	}

	if ctx == nil {
		t.Fatal("expected context, got nil")
	}

	if ctx.Workspace.ID != config.ID {
		t.Errorf("expected workspace ID %s, got %s", config.ID, ctx.Workspace.ID)
	}

	if len(ctx.Files) != 2 {
		t.Errorf("expected 2 files, got %d", len(ctx.Files))
	}

	if ctx.GitInfo == nil {
		t.Error("expected git info, got nil")
	}

	// 测试 PromptBuilder
	builder := NewPromptBuilder()
	basePrompt := "You are a helpful assistant."

	prompt := builder.Build(basePrompt, ctx)

	if !strings.Contains(prompt, basePrompt) {
		t.Error("prompt should contain base prompt")
	}

	if !strings.Contains(prompt, testDir) {
		t.Error("prompt should contain workspace path")
	}

	if !strings.Contains(prompt, "Test Workspace") {
		t.Error("prompt should contain workspace name")
	}

	// 测试 nil context
	prompt = builder.Build(basePrompt, nil)
	if prompt != basePrompt {
		t.Error("prompt should be same as base prompt for nil context")
	}

	t.Log("Context test passed")
}
