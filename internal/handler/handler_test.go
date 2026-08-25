package handler

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/atoml-ai/edgeag/internal/workspace"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestWorkspaceHandler_ListWorkspaces(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "workspace-handler-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	storePath := filepath.Join(tmpDir, "workspaces.json")
	store := workspace.NewStore(storePath)
	handler := NewWorkspaceHandler(store)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/api/v1/pc-agent/workspaces", nil)

	handler.ListWorkspaces(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	if w.Body.String() != `{"workspaces":[]}` {
		t.Errorf("unexpected response: %s", w.Body.String())
	}
}

func TestWorkspaceHandler_CreateWorkspace(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "workspace-handler-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	workspaceDir := filepath.Join(tmpDir, "workspace")
	if err := os.MkdirAll(workspaceDir, 0755); err != nil {
		t.Fatalf("failed to create workspace dir: %v", err)
	}

	storePath := filepath.Join(tmpDir, "workspaces.json")
	store := workspace.NewStore(storePath)
	handler := NewWorkspaceHandler(store)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"name":"Test Workspace","path":"` + workspaceDir + `"}`
	c.Request, _ = http.NewRequest("POST", "/api/v1/pc-agent/workspaces", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Body = io.NopCloser(strings.NewReader(body))

	handler.CreateWorkspace(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
		t.Errorf("response: %s", w.Body.String())
	}
}

func TestWorkspaceHandler_CreateWorkspace_BadRequest(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "workspace-handler-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	storePath := filepath.Join(tmpDir, "workspaces.json")
	store := workspace.NewStore(storePath)
	handler := NewWorkspaceHandler(store)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"name":"Test Workspace"}`
	c.Request, _ = http.NewRequest("POST", "/api/v1/pc-agent/workspaces", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Body = io.NopCloser(strings.NewReader(body))

	handler.CreateWorkspace(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
}

func TestWorkspaceHandler_GetWorkspace_NotFound(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "workspace-handler-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	storePath := filepath.Join(tmpDir, "workspaces.json")
	store := workspace.NewStore(storePath)
	handler := NewWorkspaceHandler(store)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/api/v1/pc-agent/workspaces/nonexistent", nil)
	c.Params = []gin.Param{{Key: "id", Value: "nonexistent"}}

	handler.GetWorkspace(c)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", w.Code)
	}
}

func TestWorkspaceHandler_GetWorkspace_Success(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "workspace-handler-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	workspaceDir := filepath.Join(tmpDir, "workspace")
	if err := os.MkdirAll(workspaceDir, 0755); err != nil {
		t.Fatalf("failed to create workspace dir: %v", err)
	}

	storePath := filepath.Join(tmpDir, "workspaces.json")
	store := workspace.NewStore(storePath)
	handler := NewWorkspaceHandler(store)

	// 先创建工作目录
	config := &workspace.WorkspaceConfig{
		ID:   "test-workspace",
		Name: "Test Workspace",
		Path: workspaceDir,
	}
	if err := store.Create(config); err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/api/v1/pc-agent/workspaces/test-workspace", nil)
	c.Params = []gin.Param{{Key: "id", Value: "test-workspace"}}

	handler.GetWorkspace(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
		t.Errorf("response: %s", w.Body.String())
	}
}

func TestWorkspaceHandler_UpdateWorkspace(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "workspace-handler-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	workspaceDir := filepath.Join(tmpDir, "workspace")
	if err := os.MkdirAll(workspaceDir, 0755); err != nil {
		t.Fatalf("failed to create workspace dir: %v", err)
	}

	storePath := filepath.Join(tmpDir, "workspaces.json")
	store := workspace.NewStore(storePath)
	handler := NewWorkspaceHandler(store)

	// 先创建工作目录
	config := &workspace.WorkspaceConfig{
		ID:   "test-workspace",
		Name: "Test Workspace",
		Path: workspaceDir,
	}
	if err := store.Create(config); err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"name":"Updated Workspace"}`
	c.Request, _ = http.NewRequest("PUT", "/api/v1/pc-agent/workspaces/test-workspace", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Body = io.NopCloser(strings.NewReader(body))
	c.Params = []gin.Param{{Key: "id", Value: "test-workspace"}}

	handler.UpdateWorkspace(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
		t.Errorf("response: %s", w.Body.String())
	}
}

func TestWorkspaceHandler_UpdateWorkspace_NotFound(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "workspace-handler-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	storePath := filepath.Join(tmpDir, "workspaces.json")
	store := workspace.NewStore(storePath)
	handler := NewWorkspaceHandler(store)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"name":"Updated Workspace"}`
	c.Request, _ = http.NewRequest("PUT", "/api/v1/pc-agent/workspaces/nonexistent", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Body = io.NopCloser(strings.NewReader(body))
	c.Params = []gin.Param{{Key: "id", Value: "nonexistent"}}

	handler.UpdateWorkspace(c)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", w.Code)
	}
}

func TestWorkspaceHandler_DeleteWorkspace(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "workspace-handler-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	workspaceDir := filepath.Join(tmpDir, "workspace")
	if err := os.MkdirAll(workspaceDir, 0755); err != nil {
		t.Fatalf("failed to create workspace dir: %v", err)
	}

	storePath := filepath.Join(tmpDir, "workspaces.json")
	store := workspace.NewStore(storePath)
	handler := NewWorkspaceHandler(store)

	// 先创建工作目录
	config := &workspace.WorkspaceConfig{
		ID:   "test-workspace",
		Name: "Test Workspace",
		Path: workspaceDir,
	}
	if err := store.Create(config); err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("DELETE", "/api/v1/pc-agent/workspaces/test-workspace", nil)
	c.Params = []gin.Param{{Key: "id", Value: "test-workspace"}}

	handler.DeleteWorkspace(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
		t.Errorf("response: %s", w.Body.String())
	}
}

func TestWorkspaceHandler_DeleteWorkspace_NotFound(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "workspace-handler-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	storePath := filepath.Join(tmpDir, "workspaces.json")
	store := workspace.NewStore(storePath)
	handler := NewWorkspaceHandler(store)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("DELETE", "/api/v1/pc-agent/workspaces/nonexistent", nil)
	c.Params = []gin.Param{{Key: "id", Value: "nonexistent"}}

	handler.DeleteWorkspace(c)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", w.Code)
	}
}

func TestWorkspaceHandler_GetWorkspaceFiles(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "workspace-handler-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	workspaceDir := filepath.Join(tmpDir, "workspace")
	if err := os.MkdirAll(workspaceDir, 0755); err != nil {
		t.Fatalf("failed to create workspace dir: %v", err)
	}

	// 创建测试文件
	testFile := filepath.Join(workspaceDir, "test.txt")
	if err := os.WriteFile(testFile, []byte("hello"), 0644); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	storePath := filepath.Join(tmpDir, "workspaces.json")
	store := workspace.NewStore(storePath)
	handler := NewWorkspaceHandler(store)

	// 先创建工作目录
	config := &workspace.WorkspaceConfig{
		ID:   "test-workspace",
		Name: "Test Workspace",
		Path: workspaceDir,
	}
	if err := store.Create(config); err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/api/v1/pc-agent/workspaces/test-workspace/files", nil)
	c.Params = []gin.Param{{Key: "id", Value: "test-workspace"}}

	handler.GetWorkspaceFiles(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
		t.Errorf("response: %s", w.Body.String())
	}
}

func TestWorkspaceHandler_GetWorkspaceFiles_NotFound(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "workspace-handler-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	storePath := filepath.Join(tmpDir, "workspaces.json")
	store := workspace.NewStore(storePath)
	handler := NewWorkspaceHandler(store)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/api/v1/pc-agent/workspaces/nonexistent/files", nil)
	c.Params = []gin.Param{{Key: "id", Value: "nonexistent"}}

	handler.GetWorkspaceFiles(c)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", w.Code)
	}
}
