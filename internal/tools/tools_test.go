package tools

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func setupTestWorkspace(t *testing.T) (string, func()) {
	t.Helper()
	tmpDir, err := os.MkdirTemp("", "tools-test-*")
	if err != nil {
		t.Fatal(err)
	}
	return tmpDir, func() { os.RemoveAll(tmpDir) }
}

func TestReadFileTool(t *testing.T) {
	workspace, cleanup := setupTestWorkspace(t)
	defer cleanup()

	tool := NewReadFileTool(workspace)

	if tool.Name() != "read_file" {
		t.Errorf("expected name 'read_file', got %s", tool.Name())
	}
	if !tool.IsReadOnly() {
		t.Error("expected read-only tool")
	}

	// Create test file
	testFile := filepath.Join(workspace, "test.txt")
	expected := "hello world"
	if err := os.WriteFile(testFile, []byte(expected), 0644); err != nil {
		t.Fatal(err)
	}

	// Test successful read
	result, err := tool.Execute(context.Background(), map[string]any{"path": "test.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Error("expected no error")
	}
	if result.Content != expected {
		t.Errorf("expected %q, got %q", expected, result.Content)
	}

	// Test missing file
	result, err = tool.Execute(context.Background(), map[string]any{"path": "nonexistent.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Error("expected error for missing file")
	}

	// Test missing parameter
	result, err = tool.Execute(context.Background(), map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Error("expected error for missing parameter")
	}
}

func TestListDirTool(t *testing.T) {
	workspace, cleanup := setupTestWorkspace(t)
	defer cleanup()

	tool := NewListDirTool(workspace)

	// Create test files and directories
	os.MkdirAll(filepath.Join(workspace, "subdir"), 0755)
	os.WriteFile(filepath.Join(workspace, "file.txt"), []byte("test"), 0644)

	result, err := tool.Execute(context.Background(), map[string]any{"path": "."})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Error("expected no error")
	}
	if result.Content == "" {
		t.Error("expected non-empty content")
	}
}

func TestGlobTool(t *testing.T) {
	workspace, cleanup := setupTestWorkspace(t)
	defer cleanup()

	tool := NewGlobTool(workspace)

	// Create test files
	os.WriteFile(filepath.Join(workspace, "test1.txt"), []byte("test"), 0644)
	os.WriteFile(filepath.Join(workspace, "test2.txt"), []byte("test"), 0644)
	os.WriteFile(filepath.Join(workspace, "other.go"), []byte("test"), 0644)

	// Test glob pattern
	result, err := tool.Execute(context.Background(), map[string]any{"pattern": "*.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Error("expected no error")
	}
	if result.Content == "" {
		t.Error("expected non-empty content")
	}
}

func TestGrepTool(t *testing.T) {
	workspace, cleanup := setupTestWorkspace(t)
	defer cleanup()

	tool := NewGrepTool(workspace)

	// Create test file
	testContent := "line 1: hello\nline 2: world\nline 3: hello world"
	os.WriteFile(filepath.Join(workspace, "test.txt"), []byte(testContent), 0644)

	// Test grep
	result, err := tool.Execute(context.Background(), map[string]any{"pattern": "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Error("expected no error")
	}
	if result.Content == "" {
		t.Error("expected non-empty content")
	}
}

func TestWriteFileTool(t *testing.T) {
	workspace, cleanup := setupTestWorkspace(t)
	defer cleanup()

	tool := NewWriteFileTool(workspace)

	// Test write
	result, err := tool.Execute(context.Background(), map[string]any{
		"path":    "output.txt",
		"content": "hello world",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Error("expected no error")
	}

	// Verify file was written
	data, err := os.ReadFile(filepath.Join(workspace, "output.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello world" {
		t.Errorf("expected 'hello world', got %q", string(data))
	}

	// Test write to directory (should fail)
	os.MkdirAll(filepath.Join(workspace, "dir"), 0755)
	result, err = tool.Execute(context.Background(), map[string]any{
		"path":    "dir",
		"content": "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Error("expected error when writing to directory")
	}
}

func TestEditFileTool(t *testing.T) {
	workspace, cleanup := setupTestWorkspace(t)
	defer cleanup()

	tool := NewEditFileTool(workspace)

	// Create test file
	testFile := filepath.Join(workspace, "edit_test.txt")
	os.WriteFile(testFile, []byte("hello world"), 0644)

	// Test edit
	result, err := tool.Execute(context.Background(), map[string]any{
		"path": "edit_test.txt",
		"old":  "world",
		"new":  "go",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Error("expected no error")
	}

	// Verify edit
	data, err := os.ReadFile(testFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello go" {
		t.Errorf("expected 'hello go', got %q", string(data))
	}

	// Test replace_all with short pattern (should fail)
	result, err = tool.Execute(context.Background(), map[string]any{
		"path":        "edit_test.txt",
		"old":         "h",
		"new":         "x",
		"replace_all": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Error("expected error for short pattern with replace_all")
	}
}

func TestBashTool(t *testing.T) {
	workspace, cleanup := setupTestWorkspace(t)
	defer cleanup()

	tool := NewBashTool(workspace)

	// Test simple command
	result, err := tool.Execute(context.Background(), map[string]any{
		"command": "echo hello",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Error("expected no error")
	}
	if result.Content != "hello\n" {
		t.Errorf("expected 'hello\\n', got %q", result.Content)
	}

	// Test command with non-zero exit: process ran; not a tool infrastructure fault
	result, err = tool.Execute(context.Background(), map[string]any{
		"command": "exit 1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Error("non-zero exit should not set IsError (command executed)")
	}
	if result.ExitCode == nil || *result.ExitCode != 1 {
		t.Errorf("expected ExitCode=1, got %v", result.ExitCode)
	}
}

func TestOutputAccumulator(t *testing.T) {
	acc := NewOutputAccumulator(100)

	acc.WriteStdout([]byte("hello "))
	acc.WriteStderr([]byte("world"))

	if acc.StdoutString() != "hello " {
		t.Errorf("expected 'hello ', got %q", acc.StdoutString())
	}
	if acc.StderrString() != "world" {
		t.Errorf("expected 'world', got %q", acc.StderrString())
	}
	if acc.Len() != 11 {
		t.Errorf("expected length 11, got %d", acc.Len())
	}

	// Test max size - write enough to reach exactly the limit
	acc.WriteStdout(make([]byte, 94)) // 6 + 94 = 100 = maxSize
	if !acc.IsTruncated() {
		t.Error("expected truncated when at max size")
	}

	// Test reset
	acc.Reset()
	if acc.Len() != 0 {
		t.Error("expected empty after reset")
	}
}

func TestTruncate(t *testing.T) {
	// Test no truncation
	content := "hello world"
	result := Truncate(content, 1024, 10000)
	if result.Truncated {
		t.Error("expected no truncation")
	}

	// Test line truncation
	longContent := "line1\nline2\nline3\nline4\nline5"
	result = Truncate(longContent, 1024, 3)
	if !result.Truncated {
		t.Error("expected truncation")
	}
	if result.TruncatedSize > len("line1\nline2\nline3") {
		t.Error("truncated content too large")
	}

	// Test byte truncation
	longBytes := string(make([]byte, 2000))
	result = Truncate(longBytes, 100, 10000)
	if !result.Truncated {
		t.Error("expected truncation")
	}
}

func TestFormatSize(t *testing.T) {
	tests := []struct {
		bytes    int
		expected string
	}{
		{0, "0 bytes"},
		{500, "500 bytes"},
		{1024, "1.00 KB"},
		{1024 * 1024, "1.00 MB"},
		{1024 * 1024 * 1024, "1.00 GB"},
	}

	for _, tt := range tests {
		result := FormatSize(tt.bytes)
		if result != tt.expected {
			t.Errorf("FormatSize(%d) = %q, expected %q", tt.bytes, result, tt.expected)
		}
	}
}

func TestNormalizePath(t *testing.T) {
	workspace := "/workspace"

	tests := []struct {
		rawPath  string
		expected string
	}{
		{"file.txt", "/workspace/file.txt"},
		{"subdir/file.txt", "/workspace/subdir/file.txt"},
		{"/absolute/path", "/absolute/path"},
		{workspace + "/file.txt", "/workspace/file.txt"},
		{"workspaces/file.txt", "/workspace/file.txt"},
	}

	for _, tt := range tests {
		result := normalizePath(workspace, tt.rawPath)
		if result != tt.expected {
			t.Errorf("normalizePath(%q) = %q, expected %q", tt.rawPath, result, tt.expected)
		}
	}
}

func TestToolRegistry(t *testing.T) {
	workspace, cleanup := setupTestWorkspace(t)
	defer cleanup()

	registry := NewToolRegistry(workspace)

	expectedTools := []string{
		"read_file",
		"list_dir",
		"glob",
		"grep",
		"write_file",
		"edit_file",
		"bash",
	}

	for _, name := range expectedTools {
		tool := registry.GetTool(name)
		if tool == nil {
			t.Errorf("tool %q not found in registry", name)
			continue
		}
		if tool.Name() != name {
			t.Errorf("expected tool name %q, got %q", name, tool.Name())
		}
	}
}
