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

	"github.com/atoml-ai/edgeag/internal/config"
)

func TestConfigHandler_GetConfig(t *testing.T) {
	// 创建临时目录
	tmpDir, err := os.MkdirTemp("", "config-handler-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configPath := filepath.Join(tmpDir, "config.yaml")
	manager := config.NewManager(configPath)
	if err := manager.Load(); err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	handler := NewConfigHandler(manager)

	// 测试获取配置
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/api/v1/pc-agent/config", nil)

	handler.GetConfig(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}
}

func TestConfigHandler_UpdateConfig(t *testing.T) {
	// 创建临时目录
	tmpDir, err := os.MkdirTemp("", "config-handler-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configPath := filepath.Join(tmpDir, "config.yaml")
	manager := config.NewManager(configPath)
	if err := manager.Load(); err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	handler := NewConfigHandler(manager)

	// 测试更新配置
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"proxyclaw":{"url":"http://localhost:8080"}}`
	c.Request, _ = http.NewRequest("PUT", "/api/v1/pc-agent/config", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Body = io.NopCloser(strings.NewReader(body))

	handler.UpdateConfig(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
		t.Errorf("response: %s", w.Body.String())
	}
}

func TestConfigHandler_ResetConfig(t *testing.T) {
	// 创建临时目录
	tmpDir, err := os.MkdirTemp("", "config-handler-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configPath := filepath.Join(tmpDir, "config.yaml")
	manager := config.NewManager(configPath)
	if err := manager.Load(); err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	handler := NewConfigHandler(manager)

	// 测试重置配置
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("POST", "/api/v1/pc-agent/config/reset", nil)

	handler.ResetConfig(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}
}
