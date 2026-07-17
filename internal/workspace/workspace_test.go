package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspace(t *testing.T) {
	// 创建临时目录
	tmpDir, err := os.MkdirTemp("", "workspace-test-*")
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
	testFile := filepath.Join(testDir, "test.txt")
	if err := os.WriteFile(testFile, []byte("hello"), 0644); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	// 测试 Store
	storePath := filepath.Join(tmpDir, "workspaces.json")
	store := NewStore(storePath)

	// 测试创建
	config := &WorkspaceConfig{
		ID:   "test-1",
		Name: "Test Workspace",
		Path: testDir,
	}

	if err := store.Create(config); err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	// 测试获取
	retrieved, err := store.Get("test-1")
	if err != nil {
		t.Fatalf("failed to get workspace: %v", err)
	}

	if retrieved.Name != config.Name {
		t.Errorf("expected workspace name %s, got %s", config.Name, retrieved.Name)
	}

	// 测试列表
	workspaces := store.List()
	if len(workspaces) != 1 {
		t.Errorf("expected 1 workspace, got %d", len(workspaces))
	}

	// 测试保存和加载
	if err := store.Save(); err != nil {
		t.Fatalf("failed to save workspaces: %v", err)
	}

	store2 := NewStore(storePath)
	if err := store2.Load(); err != nil {
		t.Fatalf("failed to load workspaces: %v", err)
	}

	retrieved2, err := store2.Get("test-1")
	if err != nil {
		t.Fatalf("failed to get workspace after load: %v", err)
	}

	if retrieved2.Name != config.Name {
		t.Errorf("expected workspace name %s after load, got %s", config.Name, retrieved2.Name)
	}

	// 测试删除
	if err := store.Delete("test-1"); err != nil {
		t.Fatalf("failed to delete workspace: %v", err)
	}

	_, err = store.Get("test-1")
	if err == nil {
		t.Error("expected error when getting deleted workspace")
	}

	t.Log("Workspace test passed")
}

func TestScanner(t *testing.T) {
	// 创建临时目录
	tmpDir, err := os.MkdirTemp("", "scanner-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// 创建测试文件结构
	os.MkdirAll(filepath.Join(tmpDir, "src"), 0755)
	os.MkdirAll(filepath.Join(tmpDir, ".git"), 0755)
	os.MkdirAll(filepath.Join(tmpDir, "node_modules"), 0755)

	os.WriteFile(filepath.Join(tmpDir, "src", "main.go"), []byte("package main"), 0644)
	os.WriteFile(filepath.Join(tmpDir, "README.md"), []byte("# Test"), 0644)

	// 测试扫描
	scanner := NewScanner()
	files, err := scanner.Scan(tmpDir)
	if err != nil {
		t.Fatalf("failed to scan directory: %v", err)
	}

	// 应该排除 .git 和 node_modules
	for _, f := range files {
		if filepath.Base(f) == ".git" || filepath.Base(f) == "node_modules" {
			t.Errorf("should exclude %s", f)
		}
	}

	// 应该包含 src/main.go 和 README.md
	foundMain := false
	foundReadme := false
	for _, f := range files {
		if f == filepath.Join("src", "main.go") {
			foundMain = true
		}
		if f == "README.md" {
			foundReadme = true
		}
	}

	if !foundMain {
		t.Error("should include src/main.go")
	}
	if !foundReadme {
		t.Error("should include README.md")
	}

	t.Log("Scanner test passed")
}

func TestGitInfo(t *testing.T) {
	// 创建临时目录
	tmpDir, err := os.MkdirTemp("", "git-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// 初始化 Git 仓库
	if _, err := execCommand(tmpDir, "git", "init"); err != nil {
		t.Fatalf("failed to init git repo: %v", err)
	}

	// 创建初始提交
	testFile := filepath.Join(tmpDir, "test.txt")
	if err := os.WriteFile(testFile, []byte("hello"), 0644); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}
	if _, err := execCommand(tmpDir, "git", "add", "."); err != nil {
		t.Fatalf("failed to git add: %v", err)
	}
	if _, err := execCommand(tmpDir, "git", "-c", "user.name=test", "-c", "user.email=test@test.com", "commit", "-m", "initial"); err != nil {
		t.Fatalf("failed to git commit: %v", err)
	}

	// 测试获取 Git 信息
	info, err := GetGitInfo(tmpDir)
	if err != nil {
		t.Fatalf("failed to get git info: %v", err)
	}

	if info == nil {
		t.Fatal("expected git info, got nil")
	}

	// 应该有分支信息
	if info.Branch == "" {
		t.Error("expected branch info")
	}

	t.Log("GitInfo test passed")
}
