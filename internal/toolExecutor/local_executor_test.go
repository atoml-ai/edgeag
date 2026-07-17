package toolExecutor

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestLocalToolExecutor_Execute(t *testing.T) {
	t.Run("tool_not_found", func(t *testing.T) {
		pm := NewDefaultPermissionManager()
		exec := NewLocalToolExecutor(pm)

		result, err := exec.Execute(context.Background(), ToolCallRequest{
			ToolCallID: "call_1",
			ToolName:   "nonexistent",
			Arguments:  "{}",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.IsError {
			t.Error("expected error result")
		}
		if result.ToolCallID != "call_1" {
			t.Errorf("expected ToolCallID call_1, got %s", result.ToolCallID)
		}
	})

	t.Run("permission_denied", func(t *testing.T) {
		pm := NewDefaultPermissionManager()
		exec := NewLocalToolExecutor(pm)
		exec.RegisterTool(ToolDefinition{
			Name:                 "write_file",
			RequiresConfirmation: true,
		})

		result, err := exec.Execute(context.Background(), ToolCallRequest{
			ToolCallID: "call_2",
			ToolName:   "write_file",
			Arguments:  `{"path":"test.txt"}`,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.IsError {
			t.Error("expected error result for permission denied")
		}
		if result.Content != "permission denied by user" {
			t.Errorf("unexpected content: %s", result.Content)
		}
	})

	t.Run("permission_bypass_for_readonly", func(t *testing.T) {
		pm := NewDefaultPermissionManager()
		exec := NewLocalToolExecutor(pm)
		exec.RegisterTool(ToolDefinition{
			Name:                 "read_file",
			RequiresConfirmation: true,
			IsReadOnly:           true,
		})
		exec.RegisterExecutor("read_file", func(ctx context.Context, args map[string]interface{}) (string, error) {
			return "file content", nil
		})

		result, err := exec.Execute(context.Background(), ToolCallRequest{
			ToolCallID: "call_3",
			ToolName:   "read_file",
			Arguments:  `{"path":"test.txt"}`,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.IsError {
			t.Error("expected success for read-only tool")
		}
		if result.Content != "file content" {
			t.Errorf("unexpected content: %s", result.Content)
		}
	})

	t.Run("permission_granted_when_trusted", func(t *testing.T) {
		pm := NewDefaultPermissionManager()
		pm.TrustTool("write_file")
		exec := NewLocalToolExecutor(pm)
		exec.RegisterTool(ToolDefinition{
			Name:                 "write_file",
			RequiresConfirmation: true,
		})
		exec.RegisterExecutor("write_file", func(ctx context.Context, args map[string]interface{}) (string, error) {
			return "written", nil
		})

		result, err := exec.Execute(context.Background(), ToolCallRequest{
			ToolCallID: "call_4",
			ToolName:   "write_file",
			Arguments:  `{"path":"out.txt"}`,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.IsError {
			t.Error("expected success for trusted tool")
		}
	})

	t.Run("invalid_arguments_json", func(t *testing.T) {
		pm := NewDefaultPermissionManager()
		exec := NewLocalToolExecutor(pm)
		exec.RegisterTool(ToolDefinition{
			Name: "echo",
		})

		result, err := exec.Execute(context.Background(), ToolCallRequest{
			ToolCallID: "call_5",
			ToolName:   "echo",
			Arguments:  `not-json`,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.IsError {
			t.Error("expected error result for invalid JSON")
		}
	})

	t.Run("executor_not_found", func(t *testing.T) {
		pm := NewDefaultPermissionManager()
		exec := NewLocalToolExecutor(pm)
		exec.RegisterTool(ToolDefinition{
			Name: "echo",
		})

		result, err := exec.Execute(context.Background(), ToolCallRequest{
			ToolCallID: "call_6",
			ToolName:   "echo",
			Arguments:  "{}",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.IsError {
			t.Error("expected error result for missing executor")
		}
	})

	t.Run("successful_execution", func(t *testing.T) {
		pm := NewDefaultPermissionManager()
		exec := NewLocalToolExecutor(pm)
		exec.RegisterTool(ToolDefinition{Name: "add"})
		exec.RegisterExecutor("add", func(ctx context.Context, args map[string]interface{}) (string, error) {
			a := int(args["a"].(float64))
			b := int(args["b"].(float64))
			return fmt.Sprintf("%d", a+b), nil
		})

		result, err := exec.Execute(context.Background(), ToolCallRequest{
			ToolCallID: "call_7",
			ToolName:   "add",
			Arguments:  `{"a":1,"b":2}`,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.IsError {
			t.Error("expected success")
		}
		if result.ToolCallID != "call_7" {
			t.Errorf("expected ToolCallID call_7, got %s", result.ToolCallID)
		}
		if result.DurationMs < 0 {
			t.Errorf("expected non-negative duration, got %d", result.DurationMs)
		}
	})

	t.Run("executor_returns_error", func(t *testing.T) {
		pm := NewDefaultPermissionManager()
		exec := NewLocalToolExecutor(pm)
		exec.RegisterTool(ToolDefinition{Name: "failing_tool"})
		exec.RegisterExecutor("failing_tool", func(ctx context.Context, args map[string]interface{}) (string, error) {
			return "", errors.New("something went wrong")
		})

		result, err := exec.Execute(context.Background(), ToolCallRequest{
			ToolCallID: "call_8",
			ToolName:   "failing_tool",
			Arguments:  "{}",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.IsError {
			t.Error("expected error result")
		}
		if result.DurationMs < 0 {
			t.Errorf("expected non-negative duration, got %d", result.DurationMs)
		}
	})

	t.Run("empty_arguments", func(t *testing.T) {
		pm := NewDefaultPermissionManager()
		exec := NewLocalToolExecutor(pm)
		exec.RegisterTool(ToolDefinition{Name: "noop"})
		exec.RegisterExecutor("noop", func(ctx context.Context, args map[string]interface{}) (string, error) {
			return "done", nil
		})

		result, err := exec.Execute(context.Background(), ToolCallRequest{
			ToolCallID: "call_9",
			ToolName:   "noop",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.IsError {
			t.Error("expected success")
		}
	})
}

func TestLocalToolExecutor_RegisterTool(t *testing.T) {
	pm := NewDefaultPermissionManager()
	exec := NewLocalToolExecutor(pm)

	err := exec.RegisterTool(ToolDefinition{
		Name:        "my_tool",
		Description: "A test tool",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	err = exec.RegisterTool(ToolDefinition{})
	if err == nil {
		t.Error("expected error for empty tool name")
	}
}

func TestLocalToolExecutor_RegisterExecutor(t *testing.T) {
	pm := NewDefaultPermissionManager()
	exec := NewLocalToolExecutor(pm)

	err := exec.RegisterExecutor("my_tool", func(ctx context.Context, args map[string]interface{}) (string, error) {
		return "ok", nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	err = exec.RegisterExecutor("", nil)
	if err == nil {
		t.Error("expected error for empty name")
	}

	err = exec.RegisterExecutor("tool", nil)
	if err == nil {
		t.Error("expected error for nil executor")
	}
}

func TestLocalToolExecutor_ListTools(t *testing.T) {
	pm := NewDefaultPermissionManager()
	exec := NewLocalToolExecutor(pm)

	tools := exec.ListTools()
	if len(tools) != 0 {
		t.Errorf("expected 0 tools, got %d", len(tools))
	}

	exec.RegisterTool(ToolDefinition{Name: "a"})
	exec.RegisterTool(ToolDefinition{Name: "b"})

	tools = exec.ListTools()
	if len(tools) != 2 {
		t.Errorf("expected 2 tools, got %d", len(tools))
	}
}

func TestLocalToolExecutor_GetPermissionManager(t *testing.T) {
	pm := NewDefaultPermissionManager()
	exec := NewLocalToolExecutor(pm)

	got := exec.GetPermissionManager()
	if got == nil {
		t.Error("expected non-nil permission manager")
	}
}

func TestDefaultPermissionManager_RequestPermission(t *testing.T) {
	pm := NewDefaultPermissionManager()

	allowed, err := pm.RequestPermission(context.Background(), ToolCallRequest{
		ToolName: "unknown_tool",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if allowed {
		t.Error("expected permission denied for untrusted tool")
	}
}

func TestDefaultPermissionManager_TrustAndIsTrusted(t *testing.T) {
	pm := NewDefaultPermissionManager()

	if pm.IsTrusted("read_file") {
		t.Error("expected read_file not to be trusted initially")
	}

	pm.TrustTool("read_file")

	if !pm.IsTrusted("read_file") {
		t.Error("expected read_file to be trusted after TrustTool")
	}
}

func TestDefaultPermissionManager_ResetTrust(t *testing.T) {
	pm := NewDefaultPermissionManager()

	pm.TrustTool("tool_a")
	pm.TrustTool("tool_b")

	if !pm.IsTrusted("tool_a") {
		t.Error("expected tool_a to be trusted before reset")
	}

	pm.ResetTrust()

	if pm.IsTrusted("tool_a") {
		t.Error("expected tool_a not to be trusted after reset")
	}
	if pm.IsTrusted("tool_b") {
		t.Error("expected tool_b not to be trusted after reset")
	}

	allowed, _ := pm.RequestPermission(context.Background(), ToolCallRequest{ToolName: "tool_a"})
	if allowed {
		t.Error("expected permission denied after reset")
	}
}
