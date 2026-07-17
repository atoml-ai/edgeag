package codingagent

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNewPermissionPolicy(t *testing.T) {
	policy := NewPermissionPolicy([]string{"write", "bash"})

	assert.True(t, policy.RequiresConfirm("write_file"))
	assert.True(t, policy.RequiresConfirm("bash"))
	assert.False(t, policy.RequiresConfirm("edit_file"))
	assert.False(t, policy.RequiresConfirm("read_file"))
	assert.False(t, policy.RequiresConfirm("list_dir"))
}

func TestPermissionPolicy_IsReadOnly(t *testing.T) {
	policy := NewPermissionPolicy([]string{})

	assert.True(t, policy.IsReadOnly("list_dir"))
	assert.True(t, policy.IsReadOnly("read_file"))
	assert.True(t, policy.IsReadOnly("glob"))
	assert.True(t, policy.IsReadOnly("grep"))
	assert.False(t, policy.IsReadOnly("write_file"))
	assert.False(t, policy.IsReadOnly("bash"))
}

func TestNewPermissionHook(t *testing.T) {
	policy := NewPermissionPolicy([]string{"write_file"})
	hook := NewPermissionHook(policy)

	assert.NotNil(t, hook)
	assert.NotNil(t, hook.confirmCh)
	assert.NotNil(t, hook.resultCh)
	assert.False(t, hook.autoDeny)
}

func TestPermissionHook_SetAutoDeny(t *testing.T) {
	policy := NewPermissionPolicy([]string{"write_file"})
	hook := NewPermissionHook(policy)

	hook.SetAutoDeny(true)
	assert.True(t, hook.autoDeny)

	hook.SetAutoDeny(false)
	assert.False(t, hook.autoDeny)
}

func TestPermissionHook_ConfirmChannel(t *testing.T) {
	policy := NewPermissionPolicy([]string{"write_file"})
	hook := NewPermissionHook(policy)

	ch := hook.ConfirmChannel()
	assert.NotNil(t, ch)
}

func TestPermissionHook_ResultChannel(t *testing.T) {
	policy := NewPermissionPolicy([]string{"write_file"})
	hook := NewPermissionHook(policy)

	ch := hook.ResultChannel()
	assert.NotNil(t, ch)
}

func TestPermissionHook_BeforeToolCall_AllowReadOnly(t *testing.T) {
	policy := NewPermissionPolicy([]string{"write_file"})
	hook := NewPermissionHook(policy)

	info := ToolCallInfo{
		ID:       "test-1",
		ToolName: "read_file",
		Input:    "{}",
	}

	decision := hook.BeforeToolCall(info)
	assert.False(t, decision.Block)
}

func TestPermissionHook_BeforeToolCall_AutoDeny(t *testing.T) {
	policy := NewPermissionPolicy([]string{"write_file"})
	hook := NewPermissionHook(policy)
	hook.SetAutoDeny(true)

	info := ToolCallInfo{
		ID:       "test-2",
		ToolName: "write_file",
		Input:    "{}",
	}

	decision := hook.BeforeToolCall(info)
	assert.True(t, decision.Block)
	assert.Contains(t, decision.Reason, "远程模式")
}

func TestPermissionHook_BeforeToolCall_WaitConfirm(t *testing.T) {
	policy := NewPermissionPolicy([]string{"write_file"})
	hook := NewPermissionHook(policy)

	info := ToolCallInfo{
		ID:       "test-3",
		ToolName: "write_file",
		Input:    "{}",
	}

	// 启动 goroutine 模拟用户确认
	go func() {
		time.Sleep(10 * time.Millisecond)
		hook.SubmitConfirmResult(ConfirmResult{
			ID:       "test-3",
			Approved: true,
		})
	}()

	decision := hook.BeforeToolCall(info)
	assert.False(t, decision.Block)
}

func TestPermissionHook_BeforeToolCall_Deny(t *testing.T) {
	policy := NewPermissionPolicy([]string{"write_file"})
	hook := NewPermissionHook(policy)

	info := ToolCallInfo{
		ID:       "test-4",
		ToolName: "write_file",
		Input:    "{}",
	}

	// 启动 goroutine 模拟用户拒绝
	go func() {
		time.Sleep(10 * time.Millisecond)
		hook.SubmitConfirmResult(ConfirmResult{
			ID:       "test-4",
			Approved: false,
			Reason:   "用户拒绝",
		})
	}()

	decision := hook.BeforeToolCall(info)
	assert.True(t, decision.Block)
	assert.Equal(t, "用户拒绝", decision.Reason)
}

func TestPermissionHook_BeforeToolCall_TrustTool(t *testing.T) {
	policy := NewPermissionPolicy([]string{"write_file"})
	hook := NewPermissionHook(policy)

	info := ToolCallInfo{
		ID:       "test-5",
		ToolName: "write_file",
		Input:    "{}",
	}

	// 启动 goroutine 模拟用户信任工具
	go func() {
		time.Sleep(10 * time.Millisecond)
		hook.SubmitConfirmResult(ConfirmResult{
			ID:        "test-5",
			Approved:  true,
			TrustTool: true,
		})
	}()

	decision := hook.BeforeToolCall(info)
	assert.False(t, decision.Block)
	assert.True(t, hook.isTrusted("write_file"))
}

func TestPermissionHook_ResetSessionTrust(t *testing.T) {
	policy := NewPermissionPolicy([]string{"write_file"})
	hook := NewPermissionHook(policy)

	hook.trustTool("write_file")
	assert.True(t, hook.isTrusted("write_file"))

	hook.ResetSessionTrust()
	assert.False(t, hook.isTrusted("write_file"))
}

func TestPermissionHook_TrustedTools(t *testing.T) {
	policy := NewPermissionPolicy([]string{"write_file", "bash"})
	hook := NewPermissionHook(policy)

	hook.trustTool("write_file")
	hook.trustTool("bash")

	trusted := hook.TrustedTools()
	assert.Len(t, trusted, 2)
	assert.Contains(t, trusted, "bash")
	assert.Contains(t, trusted, "write_file")
}
