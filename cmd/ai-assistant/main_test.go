package main

import (
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSetupRouter_RegistersWorkspaceEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)

	r := setupRouter("http://127.0.0.1:20060", "")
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
