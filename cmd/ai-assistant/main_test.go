package main

import (
	"testing"

	"github.com/atoml-ai/edgeag/internal/config"

	"github.com/gin-gonic/gin"
)

func TestSetupRouter_RegistersWorkspaceEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cfg := config.DefaultConfig()
	cfg.Centag.URL = "http://127.0.0.1:20060"
	manager := config.NewManager(t.TempDir() + "/config.yaml")
	if err := manager.Load(); err != nil {
		t.Fatalf("load config: %v", err)
	}
	_ = manager.Update(cfg)

	r := setupRouter(cfg, manager, gin.TestMode)
	if r == nil {
		t.Fatal("expected router, got nil")
	}

	testCases := []struct {
		method string
		path   string
	}{
		{method: "GET", path: "/healthz"},
		{method: "GET", path: "/api/v1/pc-agent/workspaces"},
		{method: "GET", path: "/api/v1/pc-agent/workspaces/:id"},
		{method: "POST", path: "/api/v1/pc-agent/workspaces"},
		{method: "PUT", path: "/api/v1/pc-agent/workspaces/:id"},
		{method: "DELETE", path: "/api/v1/pc-agent/workspaces/:id"},
		{method: "GET", path: "/api/v1/pc-agent/workspaces/:id/files"},
		{method: "GET", path: "/api/v1/pc-agent/config"},
	}

	for _, tc := range testCases {
		found := false
		for _, route := range r.Routes() {
			if route.Method == tc.method && route.Path == tc.path {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected route %s %s to be registered", tc.method, tc.path)
		}
	}
}
