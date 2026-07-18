package codingagent

import (
	"sort"
	"sync"
)

// PermissionPolicy 权限策略
type PermissionPolicy struct {
	requireConfirm map[string]bool
	mu             sync.RWMutex
}

// 配置别名：方案中 write/bash 对应实际工具名 write_file/bash
var permissionToolAliases = map[string]string{
	"write": "write_file",
	"edit":  "edit_file",
}

// NewPermissionPolicy 创建权限策略
func NewPermissionPolicy(requireConfirm []string) *PermissionPolicy {
	p := &PermissionPolicy{
		requireConfirm: make(map[string]bool),
	}
	for _, name := range requireConfirm {
		p.requireConfirm[name] = true
		if alias, ok := permissionToolAliases[name]; ok {
			p.requireConfirm[alias] = true
		}
	}
	return p
}

// RequiresConfirm 检查工具是否需要确认
func (p *PermissionPolicy) RequiresConfirm(toolName string) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.requireConfirm[toolName]
}

// IsReadOnly 检查工具是否为只读
func (p *PermissionPolicy) IsReadOnly(toolName string) bool {
	return readOnlyTools[toolName]
}

// ToolCallDecision 工具调用决策
type ToolCallDecision struct {
	Block  bool
	Reason string
}

// PermissionHook 权限钩子
type PermissionHook struct {
	policy         *PermissionPolicy
	confirmCh      chan ConfirmRequest
	resultCh       chan ConfirmResult
	sessionTrusted map[string]bool
	autoDeny       bool // 远程模式：需要确认的工具自动拒绝，不阻塞等待
	mu             sync.Mutex
}

// ConfirmRequest 确认请求
type ConfirmRequest struct {
	ToolName string
	Input    string
	ID       string
	Turn     int
}

// ConfirmResult 确认结果
type ConfirmResult struct {
	ID        string
	Approved  bool
	Reason    string
	TrustTool bool // 本次任务内同类工具自动通过
}

// NewPermissionHook 创建权限钩子
func NewPermissionHook(policy *PermissionPolicy) *PermissionHook {
	return &PermissionHook{
		policy:         policy,
		confirmCh:      make(chan ConfirmRequest, 16),
		resultCh:       make(chan ConfirmResult, 16),
		sessionTrusted: make(map[string]bool),
	}
}

// SetAutoDeny 设置自动拒绝模式
func (h *PermissionHook) SetAutoDeny(autoDeny bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.autoDeny = autoDeny
}

// ConfirmChannel 返回确认请求通道
func (h *PermissionHook) ConfirmChannel() <-chan ConfirmRequest {
	return h.confirmCh
}

// ResultChannel 返回确认结果通道
func (h *PermissionHook) ResultChannel() chan<- ConfirmResult {
	return h.resultCh
}

// SubmitConfirmResult 提交确认结果
func (h *PermissionHook) SubmitConfirmResult(result ConfirmResult) {
	h.resultCh <- result
}

// ResetSessionTrust 重置会话信任
func (h *PermissionHook) ResetSessionTrust() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sessionTrusted = make(map[string]bool)
}

// TrustedTools 返回受信任的工具列表
func (h *PermissionHook) TrustedTools() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]string, 0, len(h.sessionTrusted))
	for name := range h.sessionTrusted {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func (h *PermissionHook) isTrusted(toolName string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.sessionTrusted[toolName]
}

func (h *PermissionHook) trustTool(toolName string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sessionTrusted[toolName] = true
}

// trustAllTools 信任所有需要确认的工具
func (h *PermissionHook) trustAllTools() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for toolName := range h.policy.requireConfirm {
		h.sessionTrusted[toolName] = true
	}
}

// BeforeToolCall 工具调用前检查
func (h *PermissionHook) BeforeToolCall(info ToolCallInfo) *ToolCallDecision {
	if !h.policy.RequiresConfirm(info.ToolName) {
		return &ToolCallDecision{Block: false}
	}

	if h.isTrusted(info.ToolName) {
		return &ToolCallDecision{Block: false}
	}

	h.mu.Lock()
	autoDeny := h.autoDeny
	h.mu.Unlock()
	if autoDeny {
		return &ToolCallDecision{
			Block:  true,
			Reason: "远程模式下写工具默认拒绝，可通过 server.allow_write_tools 配置放开",
		}
	}

	h.confirmCh <- ConfirmRequest{
		ID:       info.ID,
		ToolName: info.ToolName,
		Input:    info.Input,
		Turn:     info.Turn,
	}

	var result ConfirmResult
	for {
		result = <-h.resultCh
		if result.ID == info.ID {
			break
		}
	}
	if !result.Approved {
		return &ToolCallDecision{
			Block:  true,
			Reason: result.Reason,
		}
	}

	if result.TrustTool {
		h.trustAllTools()
	}

	return &ToolCallDecision{Block: false}
}

// readOnlyTools 只读工具列表
var readOnlyTools = map[string]bool{
	"list_dir":  true,
	"read_file": true,
	"glob":      true,
	"grep":      true,
}
