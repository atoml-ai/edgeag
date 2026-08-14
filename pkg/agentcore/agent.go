package agentcore

import (
	"context"
	"encoding/json"
	"errors"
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
			return a.promptAbortedError(ctx.Err(), turn)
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
			Turn: turn,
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
			code, retryable := ErrCodeUpstreamUnavailable, false
			var ae *AgentError
			if errors.As(err, &ae) {
				code, retryable = ae.Code, ae.Retryable
			}
			a.mu.Lock()
			a.emit(AgentEvent{
				Type:      EventError,
				Turn:      turn,
				Error:     fmt.Sprintf("LLM 调用失败: %s (后端=%s, 模型=%s)。已保留本 session 历史，可再次 prompt 续跑。", errMsg, a.providerName, modelName),
				ErrorCode: code,
				Retryable: retryable,
				CanResume: true,
			})
			a.mu.Unlock()
			if ae != nil {
				return ae
			}
			return fmt.Errorf("chat completion: %w", err)
		}

		var assistantMsg *AgentMessage
		var toolCalls []ToolCall

		for evt := range events {
			select {
			case <-ctx.Done():
				cancel()
				return a.promptAbortedError(ctx.Err(), turn)
			default:
			}
			switch evt.Type {
			case StreamEventText:
				a.emitLog("stream: text delta, content_len=%d", len(evt.Content))
				emptyResponseCount = 0 // 收到文本内容，重置空响应计数
				if assistantMsg == nil {
					assistantMsg = &AgentMessage{Role: RoleAssistant}
					a.emit(AgentEvent{Type: EventMessageStart, Turn: turn, Message: assistantMsg})
				}
				// reasoning_content 与 content 都累积到 assistantMsg，供下一轮回传给 DeepSeek
				if evt.ReasoningContent != "" {
					assistantMsg.ReasoningContent += evt.ReasoningContent
					// 推理内容也以增量事件推送（DeepSeek 等模型可能只有 reasoning 无 content）
					a.emit(AgentEvent{Type: EventMessageUpdate, Turn: turn, Message: &AgentMessage{Role: RoleAssistant, ReasoningContent: evt.ReasoningContent}})
				}
				if evt.Content != "" {
					assistantMsg.Content += evt.Content
					a.emit(AgentEvent{Type: EventMessageUpdate, Turn: turn, Message: &AgentMessage{Role: RoleAssistant, Content: evt.Content}})
				}

			case StreamEventProxyMeta:
				if evt.ProxyMeta != nil {
					// 缓存 ProxyClaw 管线元数据：后续无 tool_calls 判定时用此判断是否跳过重试
					a.proxyMeta = evt.ProxyMeta
					a.emit(AgentEvent{Type: EventProxyMeta, Turn: turn, ProxyMeta: evt.ProxyMeta})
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
					a.emit(AgentEvent{Type: EventMessageEnd, Turn: turn, Message: assistantMsg})
				}

			case StreamEventError:
				a.emitLog("stream: error=%s", evt.Error)
				cancel()
				a.emit(AgentEvent{Type: EventMessageEnd, Turn: turn, Message: &AgentMessage{Role: RoleAssistant, Content: evt.Error}})
				a.emit(AgentEvent{
					Type:      EventError,
					Turn:      turn,
					Error:     fmt.Sprintf("后端返回错误: %s", evt.Error),
					ErrorCode: ErrCodeStreamInterrupted,
					Retryable: true,
				})
				return fmt.Errorf("stream error: %s", evt.Error)
			}
		}

		a.mu.Lock()
		if len(toolCalls) == 0 && assistantMsg != nil {
			if inferred := inferToolCallsFromText(assistantMsg.Content, turn); len(inferred) > 0 {
				toolCalls = inferred
				a.emit(AgentEvent{
					Type: EventMessageUpdate,
					Turn: turn,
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
				a.emit(AgentEvent{Type: EventTurnEnd, Turn: turn})
				a.mu.Unlock()
				cancel()
				break
			}

			// 完全空内容：注入短提示后继续，避免直接结束又空转耗轮次
			// 注意：DeepSeek 等推理模型可能只有 reasoning_content 而无 content，
			// 此时 ReasoningContent 非空即为有效输出，不应视为空响应。
			trulyEmpty := assistantMsg == nil || (assistantMsg.Content == "" && assistantMsg.ReasoningContent == "" && len(assistantMsg.ToolCalls) == 0)
			if trulyEmpty {
				emptyResponseCount++
				a.emitLog("turn %d: empty response count=%d", turn, emptyResponseCount)
				if emptyResponseCount >= 3 {
					errMsg := "LLM 连续返回空内容（无文本、无工具调用），请检查 API/模型/function calling 配置"
					a.emit(AgentEvent{Type: EventError, Turn: turn, Error: errMsg, ErrorCode: ErrCodeInternal})
					a.emit(AgentEvent{Type: EventTurnEnd, Turn: turn})
					a.mu.Unlock()
					cancel()
					return fmt.Errorf("LLM 返回空内容: %s", errMsg)
				}
				a.messages = append(a.messages, &AgentMessage{
					Role:    RoleSystem,
					Content: "上一轮未返回有效内容。请直接使用工具（优先 grep/read_file 定位）或给出最终答案，不要空回复。",
				})
				a.emit(AgentEvent{Type: EventTurnEnd, Turn: turn})
				a.mu.Unlock()
				cancel()
				continue
			}

			// 仅有推理内容、无正式 content：模型只思考未作答，注入提示要求输出结论。
			if assistantMsg.Content == "" && assistantMsg.ReasoningContent != "" {
				a.emitLog("turn %d: reasoning-only response, prompting for final answer", turn)
				a.messages = append(a.messages, &AgentMessage{
					Role:    RoleSystem,
					Content: "你已经完成了思考（reasoning），现在请直接输出最终结论给用户，不要重复思考过程，使用正常语言回答。",
				})
				a.emit(AgentEvent{Type: EventTurnEnd, Turn: turn})
				a.mu.Unlock()
				cancel()
				continue
			}

			// 有文本、无工具：视为最终回答
			a.emit(AgentEvent{Type: EventTurnEnd, Turn: turn})
			a.mu.Unlock()
			cancel()
			break
		}

		a.emitLog("turn %d: %d tool calls to execute", turn, len(toolCalls))
		a.runToolCalls(ctx, turn, toolCalls)

		a.emitLog("turn %d: turn end, %d tool results appended", turn, len(toolCalls))
		a.emit(AgentEvent{Type: EventTurnEnd, Turn: turn})
		a.mu.Unlock()
		cancel()
	}

	a.emitLog("agent loop finished, total turns=%d maxTurns=%d", turn, a.options.MaxTurns)
	if turn >= a.options.MaxTurns {
		a.mu.Lock()
		a.emit(AgentEvent{
			Type:      EventError,
			Error:     fmt.Sprintf("达到最大轮次限制 (%d)，循环终止", a.options.MaxTurns),
			ErrorCode: ErrCodeMaxTurns,
		})
		a.mu.Unlock()
		return fmt.Errorf("达到最大轮次限制 (%d)", a.options.MaxTurns)
	}

	return nil
}

// promptAbortedError 将取消/超时转为可续跑错误（历史消息已保留在 session）
func (a *Agent) promptAbortedError(err error, turn int) error {
	ae := ClassifyTransportError(err)
	if ae == nil {
		ae = NewAgentError(ErrCodeAgentCancelled, "prompt aborted", false, err)
	}
	ae.Retryable = true
	a.mu.Lock()
	a.emit(AgentEvent{
		Type:      EventError,
		Turn:      turn,
		Error:     fmt.Sprintf("%s。已保留本 session 历史，可再次 prompt 续跑。", ae.Message),
		ErrorCode: ae.Code,
		Retryable: true,
		CanResume: true,
	})
	a.mu.Unlock()
	return ae
}

// runToolCalls 执行本轮工具调用。
// 调用方须持有 a.mu。权限确认可能临时 Unlock。
// ToolExecution=parallel 且本批全部为只读工具时并行执行，结果仍按原始顺序回写。
func (a *Agent) runToolCalls(ctx context.Context, turn int, toolCalls []ToolCall) {
	type pending struct {
		tc     ToolCall
		info   *ToolCallInfo
		denied bool
		reason string
	}
	batch := make([]pending, 0, len(toolCalls))
	for _, tc := range toolCalls {
		info := &ToolCallInfo{
			ID:       tc.ID,
			ToolName: tc.Function.Name,
			Input:    tc.Function.Arguments,
			Turn:     turn,
		}
		p := pending{tc: tc, info: info}
		if a.hook != nil {
			a.mu.Unlock()
			decision := a.hook.BeforeToolCall(*info)
			a.mu.Lock()
			if decision.Block {
				p.denied = true
				p.reason = decision.Reason
				a.emit(AgentEvent{Type: EventToolPermissionDenied, Turn: turn, ToolCall: info, Error: decision.Reason})
				a.messages = append(a.messages, &AgentMessage{
					Role:       RoleTool,
					ToolCallID: tc.ID,
					Content:    fmt.Sprintf("工具 %s 已被拒绝：%s", tc.Function.Name, decision.Reason),
				})
			}
		}
		batch = append(batch, p)
	}

	executable := make([]pending, 0, len(batch))
	for _, p := range batch {
		if !p.denied {
			executable = append(executable, p)
		}
	}
	if len(executable) == 0 {
		return
	}

	allReadOnly := true
	for _, p := range executable {
		if !a.registry.IsReadOnlyTool(p.tc.Function.Name) {
			allReadOnly = false
			break
		}
	}
	useParallel := strings.EqualFold(a.options.ToolExecution, "parallel") && allReadOnly && len(executable) > 1
	if !useParallel {
		for _, p := range executable {
			a.emit(AgentEvent{Type: EventToolExecutionStart, Turn: turn, ToolCall: p.info})
			a.mu.Unlock()
			result := a.executeTool(ctx, p.tc)
			a.mu.Lock()
			a.emit(AgentEvent{Type: EventToolExecutionEnd, Turn: turn, ToolResult: &ToolResultInfo{
				ID: p.tc.ID, ToolName: p.tc.Function.Name, Content: result.Content, IsError: result.IsError, ExitCode: result.ExitCode,
			}})
			a.messages = append(a.messages, &AgentMessage{
				Role: RoleTool, ToolCallID: p.tc.ID, Content: result.Content,
			})
		}
		return
	}

	maxP := a.options.MaxParallel
	if maxP <= 0 {
		maxP = 5
	}
	a.emitLog("turn %d: parallel read-only tools=%d max_parallel=%d", turn, len(executable), maxP)
	for _, p := range executable {
		a.emit(AgentEvent{Type: EventToolExecutionStart, Turn: turn, ToolCall: p.info})
	}
	a.mu.Unlock()

	results := make([]*ToolResult, len(executable))
	exec := NewParallelExecutor(maxP)
	tasks := make([]func(context.Context) error, len(executable))
	for i := range executable {
		i, p := i, executable[i]
		tasks[i] = func(c context.Context) error {
			results[i] = a.executeTool(c, p.tc)
			return nil
		}
	}
	_ = exec.Execute(ctx, tasks)

	a.mu.Lock()
	for i, p := range executable {
		result := results[i]
		if result == nil {
			result = &ToolResult{Content: "工具执行无结果", IsError: true}
		}
		a.emit(AgentEvent{Type: EventToolExecutionEnd, Turn: turn, ToolResult: &ToolResultInfo{
			ID: p.tc.ID, ToolName: p.tc.Function.Name, Content: result.Content, IsError: result.IsError, ExitCode: result.ExitCode,
		}})
		a.messages = append(a.messages, &AgentMessage{
			Role: RoleTool, ToolCallID: p.tc.ID, Content: result.Content,
		})
	}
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

// buildWorkspaceContextInfo 构建工作目录事实信息 + 极短效率提示（透明模式下无服务端 system 时有用）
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

	// 抑制勘察空转：优先定位，避免重复广扫
	sb.WriteString("\n### 工具效率提示\n\n")
	sb.WriteString("- 先用 glob/grep/read_file 定位关键文件，再深入阅读；避免多轮重复 list_dir 全树扫描。\n")
	sb.WriteString("- 同一轮可并行发起多个只读工具（list_dir/read_file/glob/grep）。\n")
	sb.WriteString("- 信息足够时尽快给出结论，不要为了「再确认」空转耗尽轮次。\n")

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
