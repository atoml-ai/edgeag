package codingagent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Agent 代理结构体
type Agent struct {
	provider           LLMBackend
	providerID         string
	providerName       string
	registry           ToolRegistry
	messages           []*AgentMessage
	options            AgentOptions
	hook               *PermissionHook
	runtime            *RuntimeConfig
	systemPromptInited bool
	workspaceContext   *WorkspaceContext

	// proxyMeta 缓存 ProxyClaw 管线元数据（SSE stream 中接收后存储）
	// 非 ProxyClaw 后端（标准 LLM）时为 nil
	proxyMeta *ProxyExecutionMeta

	mu       sync.RWMutex
	promptMu sync.Mutex
	subs     []chan AgentEvent
	subsMu   sync.RWMutex
}

// WorkspaceContext 工作目录上下文
type WorkspaceContext struct {
	Path        string
	Name        string
	Description string
	Files       []string
	GitBranch   string
	GitDirty    bool
}

// RuntimeConfig 运行时配置
type RuntimeConfig struct {
	Timeout time.Duration
}

// NewAgent 创建代理
func NewAgent(provider LLMBackend, registry ToolRegistry, opts AgentOptions, policy *PermissionPolicy, runtime *RuntimeConfig) *Agent {
	if opts.MaxTurns == 0 {
		opts.MaxTurns = 50
	}
	a := &Agent{
		provider:     provider,
		providerID:   provider.ID(),
		providerName: provider.Name(),
		registry:     registry,
		options:      opts,
		runtime:      runtime,
	}
	if policy != nil {
		a.hook = NewPermissionHook(policy)
	}
	return a
}

// SetWorkspaceContext 设置工作目录上下文
func (a *Agent) SetWorkspaceContext(ctx *WorkspaceContext) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.workspaceContext = ctx
}

// ConfirmChannel 返回确认请求通道
func (a *Agent) ConfirmChannel() <-chan ConfirmRequest {
	if a.hook == nil {
		return nil
	}
	return a.hook.ConfirmChannel()
}

// ResultChannel 返回确认结果通道
func (a *Agent) ResultChannel() chan<- ConfirmResult {
	if a.hook == nil {
		return nil
	}
	return a.hook.ResultChannel()
}

// SetAutoDeny 设置权限自动拒绝模式（远程模式使用）
func (a *Agent) SetAutoDeny(autoDeny bool) {
	if a.hook != nil {
		a.hook.SetAutoDeny(autoDeny)
	}
}

// SubmitConfirmResult 提交权限确认结果（外部消费者调用，如 HTTP handler 收到用户确认后回传）
func (a *Agent) SubmitConfirmResult(result ConfirmResult) {
	if a.hook != nil {
		a.hook.SubmitConfirmResult(result)
	}
}

// Subscribe 订阅事件
func (a *Agent) Subscribe() chan AgentEvent {
	ch := make(chan AgentEvent, 256)
	a.subsMu.Lock()
	a.subs = append(a.subs, ch)
	a.subsMu.Unlock()
	return ch
}

// Unsubscribe 取消订阅
func (a *Agent) Unsubscribe(ch chan AgentEvent) {
	a.subsMu.Lock()
	defer a.subsMu.Unlock()
	for i, s := range a.subs {
		if s == ch {
			a.subs = append(a.subs[:i], a.subs[i+1:]...)
			close(ch)
			return
		}
	}
}

// emit 发送事件
func (a *Agent) emit(evt AgentEvent) {
	a.subsMu.RLock()
	defer a.subsMu.RUnlock()
	for _, ch := range a.subs {
		if MustDeliverEvent(evt.Type) {
			select {
			case ch <- evt:
			default:
				select {
				case <-ch:
				default:
				}
				select {
				case ch <- evt:
				default:
				}
			}
			continue
		}
		select {
		case ch <- evt:
		default:
		}
	}
}

// emitLog 发送日志事件到订阅者
func (a *Agent) emitLog(format string, args ...any) {
	a.emit(AgentEvent{
		Type:    EventLog,
		Message: &AgentMessage{Content: fmt.Sprintf(format, args...)},
	})
}
func (a *Agent) Prompt(ctx context.Context, input string) error {
	a.promptMu.Lock()
	a.mu.Lock()
	if !a.systemPromptInited {
		// 只注入事实性工作目录信息，不包含行为指令
		// system_prompt 完全由 Pipeline 的 GeneratorNode 提供
		if a.workspaceContext != nil {
			a.messages = append(a.messages, &AgentMessage{
				Role:    RoleSystem,
				Content: a.buildWorkspaceContextInfo(a.workspaceContext),
			})
		}
		// 如果没有 workspace 上下文，则不注入任何 system 消息
		a.systemPromptInited = true
	}
	a.messages = append(a.messages, &AgentMessage{
		Role:    RoleUser,
		Content: input,
	})
	modelName := a.options.Model
	if modelName == "" {
		modelName = "default"
	}
	a.emit(AgentEvent{
		Type: EventAgentStart,
		RouteInfo: &RouteInfo{
			Backend: a.providerName,
			Model:   modelName,
		},
	})
	a.mu.Unlock()
	a.promptMu.Unlock()

	defer func() {
		a.mu.Lock()
		a.emit(AgentEvent{Type: EventAgentEnd})
		a.mu.Unlock()
	}()

	turn := 0
	emptyResponseCount := 0 // 连续空响应计数（无文本、无工具调用）
	a.proxyMeta = nil       // 每次新任务重置 ProxyClaw 管线元数据
	for turn = 0; turn < a.options.MaxTurns; turn++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		promptCtx, cancel := a.promptContext(ctx)

		a.mu.Lock()
		compressed := a.TransformContext(a.messages)
		llmMsgs := convertToLLMMessages(compressed)
		modelName := a.options.Model
		if modelName == "" {
			modelName = "default"
		}

		turnStartEvt := AgentEvent{
			Type: EventTurnStart,
			RouteInfo: &RouteInfo{
				Backend: a.providerName,
				Model:   modelName,
			},
		}
		a.emit(turnStartEvt)

		req := &LLMChatRequest{
			Model:     modelName,
			Messages:  llmMsgs,
			Tools:     toolsToLLMDefs(a.registry.ListTools()),
			Stream:    true,
			MaxTokens: a.options.MaxTokens,
		}
		if len(req.Tools) > 0 {
			req.ToolChoice = "auto"
		}
	a.mu.Unlock()

	a.emitLog("turn %d: LLM request model=%s messages=%d tools=%d", turn, modelName, len(llmMsgs), len(req.Tools))
	events, err := a.provider.ChatCompletion(promptCtx, req)
	if err != nil {
		cancel()
		errMsg := err.Error()
		a.emitLog("turn %d: LLM error: %s", turn, errMsg)
		a.mu.Lock()
		a.emit(AgentEvent{Type: EventError, Error: fmt.Sprintf("LLM 调用失败: %s (后端=%s, 模型=%s)", errMsg, a.providerName, modelName)})
		a.mu.Unlock()
		return fmt.Errorf("chat completion: %w", err)
	}

	var assistantMsg *AgentMessage
	var toolCalls []ToolCall

	for evt := range events {
		select {
		case <-ctx.Done():
			cancel()
			return ctx.Err()
		default:
		}
		switch evt.Type {
		case StreamEventText:
			a.emitLog("stream: text delta, content_len=%d", len(evt.Content))
			emptyResponseCount = 0 // 收到文本内容，重置空响应计数
			if assistantMsg == nil {
				assistantMsg = &AgentMessage{Role: RoleAssistant}
				a.emit(AgentEvent{Type: EventMessageStart, Message: assistantMsg})
			}
			// reasoning_content 与 content 都累积到 assistantMsg，供下一轮回传给 DeepSeek
			if evt.ReasoningContent != "" {
				assistantMsg.ReasoningContent += evt.ReasoningContent
			}
			if evt.Content != "" {
				assistantMsg.Content += evt.Content
				a.emit(AgentEvent{Type: EventMessageUpdate, Message: &AgentMessage{Role: RoleAssistant, Content: evt.Content}})
			}

		case StreamEventProxyMeta:
			if evt.ProxyMeta != nil {
				// 缓存 ProxyClaw 管线元数据：后续无 tool_calls 判定时用此判断是否跳过重试
				a.proxyMeta = evt.ProxyMeta
				a.emit(AgentEvent{Type: EventProxyMeta, ProxyMeta: evt.ProxyMeta})
			}

		case StreamEventToolCall:
			if evt.ToolCall != nil {
				a.emitLog("stream: tool call delta, name=%s", evt.ToolCall.Function.Name)
				emptyResponseCount = 0 // 收到工具调用，重置空响应计数
				toolCalls = mergeToolCallDelta(toolCalls, *evt.ToolCall)
			}

		case StreamEventDone:
			a.emitLog("stream: done, assistantMsg=%v toolCalls=%d", assistantMsg != nil, len(toolCalls))
			if assistantMsg != nil {
				a.emit(AgentEvent{Type: EventMessageEnd, Message: assistantMsg})
			}

		case StreamEventError:
			a.emitLog("stream: error=%s", evt.Error)
			cancel()
			a.emit(AgentEvent{Type: EventMessageEnd, Message: &AgentMessage{Role: RoleAssistant, Content: evt.Error}})
			a.emit(AgentEvent{Type: EventError, Error: fmt.Sprintf("后端返回错误: %s", evt.Error)})
			return fmt.Errorf("stream error: %s", evt.Error)
		}
	}

	a.mu.Lock()
	if len(toolCalls) == 0 && assistantMsg != nil {
		if inferred := inferToolCallsFromText(assistantMsg.Content, turn); len(inferred) > 0 {
			toolCalls = inferred
			a.emit(AgentEvent{
				Type: EventMessageUpdate,
				Message: &AgentMessage{
					Role:    RoleAssistant,
					Content: "\n[系统] 检测到 shell 命令文本，转为 bash 工具调用（需权限确认）",
				},
			})
		}
	}

		if assistantMsg != nil {
			assistantMsg.ToolCalls = toolCalls
			a.messages = append(a.messages, assistantMsg)
		} else if len(toolCalls) > 0 {
			a.messages = append(a.messages, &AgentMessage{
				Role:      RoleAssistant,
				ToolCalls: toolCalls,
			})
		}

		if len(toolCalls) == 0 {
			a.emitLog("turn %d: no tool calls (assistantMsg=%v, proxyPipeline=%s)", turn, assistantMsg != nil,
				func() string {
					if a.proxyMeta != nil {
						return a.proxyMeta.PipelineID
					}
					return ""
				}())

			// ProxyClaw 管线：管线已在服务端完成所有节点执行，输出内容为最终答案。
			// 管线不会返回 tool_calls（工具调用在服务端内部完成），不应注入系统提示并重试。
			if a.proxyMeta != nil && a.proxyMeta.PipelineID != "" && assistantMsg != nil && assistantMsg.Content != "" {
				a.emitLog("turn %d: ProxyClaw pipeline response (no tool calls expected), accepting as final answer", turn)
				a.emit(AgentEvent{Type: EventTurnEnd})
				a.mu.Unlock()
				cancel()
				break
			}

			// 检测 LLM 返回完全空内容（无文本、无工具调用）
			if assistantMsg == nil || (assistantMsg != nil && assistantMsg.Content == "" && len(assistantMsg.ToolCalls) == 0) {
				emptyResponseCount++
				a.emitLog("turn %d: empty response count=%d", turn, emptyResponseCount)
			}

			// 连续 3 轮空响应，说明 LLM 无法正常工作（可能是 API 配置错误、认证失败等）
			if emptyResponseCount >= 3 {
				errMsg := "LLM 连续返回空内容（无文本、无工具调用），请检查：\n1. API 地址是否正确（当前 URL 可能存在路径问题）\n2. API Key 是否有效\n3. 模型是否支持 function calling"
				a.emit(AgentEvent{Type: EventError, Error: errMsg})
				a.emit(AgentEvent{Type: EventTurnEnd})
				a.mu.Unlock()
				cancel()
				return fmt.Errorf("LLM 返回空内容: %s", errMsg)
			}

			a.emit(AgentEvent{Type: EventTurnEnd})
			a.mu.Unlock()
			cancel()
			break
		}

		a.emitLog("turn %d: %d tool calls to execute", turn, len(toolCalls))
		for _, tc := range toolCalls {
			tcInfo := &ToolCallInfo{
				ID:       tc.ID,
				ToolName: tc.Function.Name,
				Input:    tc.Function.Arguments,
			}

			if a.hook != nil {
				a.mu.Unlock()
				decision := a.hook.BeforeToolCall(*tcInfo)
				a.mu.Lock()
				if decision.Block {
					a.emit(AgentEvent{Type: EventToolPermissionDenied, ToolCall: tcInfo, Error: decision.Reason})
					a.messages = append(a.messages, &AgentMessage{
						Role:       RoleTool,
						ToolCallID: tc.ID,
						Content:    fmt.Sprintf("工具 %s 已被拒绝：%s", tc.Function.Name, decision.Reason),
					})
					continue
				}
			}

			a.emit(AgentEvent{Type: EventToolExecutionStart, ToolCall: tcInfo})
			a.mu.Unlock()

			result := a.executeTool(ctx, tc)
			resultInfo := &ToolResultInfo{
				ID:       tc.ID,
				ToolName: tc.Function.Name,
				Content:  result.Content,
				IsError:  result.IsError,
			}

			a.mu.Lock()
			a.emit(AgentEvent{Type: EventToolExecutionEnd, ToolResult: resultInfo})
			a.messages = append(a.messages, &AgentMessage{
				Role:       RoleTool,
				ToolCallID: tc.ID,
				Content:    result.Content,
			})
		}

		a.emitLog("turn %d: turn end, %d tool results appended", turn, len(toolCalls))
		a.emit(AgentEvent{Type: EventTurnEnd})
		a.mu.Unlock()
		cancel()
	}

	a.emitLog("agent loop finished, total turns=%d maxTurns=%d", turn, a.options.MaxTurns)
	if turn >= a.options.MaxTurns {
		a.mu.Lock()
		a.emit(AgentEvent{Type: EventError, Error: fmt.Sprintf("达到最大轮次限制 (%d)，循环终止", a.options.MaxTurns)})
		a.mu.Unlock()
		return fmt.Errorf("达到最大轮次限制 (%d)", a.options.MaxTurns)
	}

	return nil
}

// executeTool 执行工具
func (a *Agent) executeTool(ctx context.Context, tc ToolCall) *ToolResult {
	// 空工具名：流式传输未收到 name 字段
	if tc.Function.Name == "" {
		return &ToolResult{
			Content: "工具调用失败：未收到工具名称。可能是流式传输中断，请重试。",
			IsError: true,
		}
	}

	// 空参数：流式传输未收到 arguments 字段
	if tc.Function.Arguments == "" {
		return &ToolResult{
			Content: fmt.Sprintf("工具 %s 调用失败：参数为空。可能是流式传输中断，请重试。", tc.Function.Name),
			IsError: true,
		}
	}

	var params map[string]any
	if err := json.Unmarshal([]byte(tc.Function.Arguments), &params); err != nil {
		// 尝恢复：常见情形是 JSON 字符串值过长被截断（缺少结尾的 "}）
		repaired := tryRepairTruncatedJSON(tc.Function.Arguments)
		if repaired != "" {
			if err2 := json.Unmarshal([]byte(repaired), &params); err2 == nil {
				a.emitLog("tool %s: JSON was truncated, repaired successfully (len=%d→%d)",
					tc.Function.Name, len(tc.Function.Arguments), len(repaired))
			}
		}

		if params == nil {
			// 恢复失败：返回可操作的错误消息，引导 LLM 拆分内容
			argLen := len(tc.Function.Arguments)
			hint := ""
			switch {
			case argLen > 4096:
				hint = fmt.Sprintf("参数过长（%d 字节），JSON 在流式传输中被截断。请将大文件拆分为多次小调用：先用 write_file 写入骨架，再用 edit_file 追加内容。或者将代码拆成多个文件分别写入。", argLen)
			case argLen > 0:
				hint = fmt.Sprintf("参数 JSON 解析失败（%d 字节）：%v。请检查 JSON 格式是否正确，或尝试减少单次调用中的内容量。", argLen, err)
			default:
				hint = fmt.Sprintf("参数 JSON 解析失败：%v。请重试。", err)
			}
			return &ToolResult{Content: hint, IsError: true}
		}
	}

	tool := a.registry.GetTool(tc.Function.Name)
	if tool == nil {
		return &ToolResult{
			Content: fmt.Sprintf("未知工具: %s。可用工具: write_file, edit_file, bash, read_file, glob, grep。", tc.Function.Name),
			IsError: true,
		}
	}

	result, err := tool.Execute(ctx, params)
	if err != nil {
		return &ToolResult{
			Content: fmt.Sprintf("工具执行失败: %v", err),
			IsError: true,
		}
	}
	return result
}

// tryRepairTruncatedJSON 尝试修复被截断的 JSON。
// 常见截断模式：{"content":"...未闭合的字符串  或  {"path":"...","content":"...未闭合
// 策略：补全末尾的 "} 或 }
func tryRepairTruncatedJSON(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '{' {
		return ""
	}

	// 截断模式 1：字符串中途截断 → 补全结尾的 "}
	// {"path": "/path/to/file", "content": "unclosed string...
	if strings.Count(raw, `"`)%2 != 0 {
		return raw + `"}`
	}

	// 截断模式 2：大括号未闭合
	openBraces := strings.Count(raw, "{")
	closeBraces := strings.Count(raw, "}")
	if openBraces > closeBraces {
		return raw + strings.Repeat("}", openBraces-closeBraces)
	}

	// 截断模式 3：可能 JSON 结构本身完整但末尾多了不完整的 chunk
	// 尝试找最后一个完整的 JSON 对象
	return ""
}

// mergeToolCallDelta 合并工具调用增量
func mergeToolCallDelta(calls []ToolCall, delta ToolCall) []ToolCall {
	idx := delta.Index
	for len(calls) <= idx {
		calls = append(calls, ToolCall{Index: len(calls)})
	}
	tc := &calls[idx]
	if delta.ID != "" {
		tc.ID = delta.ID
	}
	if delta.Type != "" {
		tc.Type = delta.Type
	}
	if delta.Function.Name != "" {
		tc.Function.Name = delta.Function.Name
	}
	tc.Function.Arguments += delta.Function.Arguments
	return calls
}

// promptContext 创建提示上下文
func (a *Agent) promptContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if a.runtime == nil || a.runtime.Timeout <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, a.runtime.Timeout)
}

// truncate 截断字符串
func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

// Clear 清除对话历史
func (a *Agent) Clear() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.messages = nil
	a.systemPromptInited = false
	if a.hook != nil {
		a.hook.ResetSessionTrust()
	}
}

// LoadMessages 加载初始消息历史（覆盖现有消息）
// 设置systemPromptInited=true以跳过系统提示注入
func (a *Agent) LoadMessages(msgs []*AgentMessage) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.messages = make([]*AgentMessage, len(msgs))
	copy(a.messages, msgs)
	a.systemPromptInited = true
}

// SetModel 设置模型
func (a *Agent) SetModel(name string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.options.Model = name
}

// buildWorkspaceContextInfo 构建仅包含事实性工作目录信息的 system 消息
// 不包含任何行为指令或身份定义 — 这些由 Pipeline 的 system_prompt 提供
func (a *Agent) buildWorkspaceContextInfo(ctx *WorkspaceContext) string {
	if ctx == nil {
		return ""
	}

	var sb strings.Builder
	sb.WriteString("## 工作环境\n\n")
	sb.WriteString(fmt.Sprintf("- 当前工作目录: %s\n", ctx.Path))
	if ctx.Name != "" {
		sb.WriteString(fmt.Sprintf("- 目录名称: %s\n", ctx.Name))
	}
	if ctx.Description != "" {
		sb.WriteString(fmt.Sprintf("- 描述: %s\n", ctx.Description))
	}

	// 操作系统和 Shell 信息
	sb.WriteString(fmt.Sprintf("- 操作系统: %s\n", runtimeOS()))
	sb.WriteString(fmt.Sprintf("- Shell: %s\n", runtimeShell()))

	if ctx.GitBranch != "" {
		sb.WriteString(fmt.Sprintf("- Git 分支: %s", ctx.GitBranch))
		if ctx.GitDirty {
			sb.WriteString(" (有未提交的更改)")
		}
		sb.WriteString("\n")
	}

	if len(ctx.Files) > 0 {
		sb.WriteString("\n### 工作目录文件列表\n\n")
		maxFiles := 50
		if len(ctx.Files) < maxFiles {
			maxFiles = len(ctx.Files)
		}
		for i := 0; i < maxFiles; i++ {
			sb.WriteString(fmt.Sprintf("- %s\n", ctx.Files[i]))
		}
		if len(ctx.Files) > 50 {
			sb.WriteString(fmt.Sprintf("... 等共 %d 个文件\n", len(ctx.Files)))
		}
	}

	return sb.String()
}

// runtimeOS 返回当前操作系统信息
func runtimeOS() string {
	return runtime.GOOS
}

// runtimeShell 返回当前 Shell 信息
func runtimeShell() string {
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell
	}
	return "unknown"
}

// Model 获取当前模型
func (a *Agent) Model() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.options.Model
}

// MessageCount 获取消息数量
func (a *Agent) MessageCount() int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return len(a.messages)
}
