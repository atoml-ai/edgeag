package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"edgeag/internal/codingagent"
	"edgeag/internal/storage"
	"edgeag/internal/tools"
	"edgeag/internal/workspace"
)

// PCAgentHandler PC Agent HTTP 处理器。
//
// 设计意图：作为独立客户端，通过 OpenAI 协议（HTTP/SSE）调用 ProxyClaw
// 的 /v1/chat/completions 接口（默认 20060 端口），像访问普通大模型后端
// 一样获取服务。Agent 服务与 ProxyClaw 完全解耦：它不依赖 ProxyClaw 的
// 内部包，仅通过 20060 端口的 OpenAI 协议获取 LLM 能力。
//
// Agent Loop（多轮 LLM 推理 + 工具调用）由 internal/codingagent.Agent 实现：
//  1. 用户输入 → 构造 OpenAI 请求（含 tools 定义）→ 调用 /v1/chat/completions
//  2. 解析 LLM 返回的 tool_calls → 执行本地工具（bash/read_file/write_file...）
//  3. 工具结果回传给 LLM → 继续推理，直到无工具调用或达到 MaxTurns
//  4. 全程通过 SSE 事件流向前端推送进度（message/tool_start/tool_end/done）
type PCAgentHandler struct {
	sessions        sync.Map
	baseURL         string // ProxyClaw 服务地址，如 http://127.0.0.1:20060
	edition         string // personal 或 team，影响权限策略
	allowWriteTools bool   // 团队版：是否允许写工具（交互式确认）
	maxTokens       int    // LLM 响应最大 token 数，0 表示使用上游默认值
	sessionStore    *storage.SessionStore // 会话持久化存储（nil 时不启用）
}

// PCAgentSession PC Agent 会话
type PCAgentSession struct {
	ID          string
	Workspace   string
	Model       string
	MaxTurns    int
	bearerToken string // 当前用户的 JWT Bearer token（转发给内部 API）
	CreatedAt   time.Time
	LastActive  time.Time

	// Agent 实例（每个会话独立，保留多轮对话历史）
	agent   *codingagent.Agent
	backend *codingagent.HTTPBackend
	agentMu sync.Mutex

	// SSE 订阅者
	subscribers   []chan AgentEvent
	subscribersMu sync.RWMutex

	done chan struct{} // 会话结束信号，用于清理 goroutine
}

// AgentEvent SSE 事件（前端消费）
type AgentEvent struct {
	Type       string `json:"type"`
	Content    string `json:"content,omitempty"`
	Error      string `json:"error,omitempty"`
	ToolName   string `json:"tool_name,omitempty"`
	ToolInput  string `json:"tool_input,omitempty"`
	ToolResult string `json:"tool_result,omitempty"`
	ConfirmID  string `json:"confirm_id,omitempty"` // 权限确认请求 ID（前端确认后回传）
	Backend    string `json:"backend,omitempty"`    // LLM backend name
	Model      string `json:"model,omitempty"`      // LLM model name
	IsError    bool   `json:"is_error,omitempty"`   // Tool result is an error
}

// routeInfoSafe safely extracts fields from a possibly-nil RouteInfo pointer.
func routeInfoSafe(ri *codingagent.RouteInfo) struct{ Backend, Model string } {
	if ri == nil {
		return struct{ Backend, Model string }{}
	}
	return struct{ Backend, Model string }{ri.Backend, ri.Model}
}

// Subscribe 订阅事件
func (s *PCAgentSession) Subscribe() chan AgentEvent {
	ch := make(chan AgentEvent, 256)
	s.subscribersMu.Lock()
	s.subscribers = append(s.subscribers, ch)
	s.subscribersMu.Unlock()
	return ch
}

// Unsubscribe 取消订阅
func (s *PCAgentSession) Unsubscribe(ch chan AgentEvent) {
	s.subscribersMu.Lock()
	defer s.subscribersMu.Unlock()
	for i, sub := range s.subscribers {
		if sub == ch {
			s.subscribers = append(s.subscribers[:i], s.subscribers[i+1:]...)
			close(ch)
			return
		}
	}
}

// emit 发送事件给所有订阅者
func (s *PCAgentSession) emit(evt AgentEvent) {
	s.subscribersMu.RLock()
	defer s.subscribersMu.RUnlock()
	for _, ch := range s.subscribers {
		select {
		case ch <- evt:
		default:
		}
	}
}

const defaultProxyClawURL = "http://127.0.0.1:20060"

// NewPCAgentHandler 创建 PC Agent 处理器
func NewPCAgentHandler() *PCAgentHandler {
	return &PCAgentHandler{
		baseURL: defaultProxyClawURL,
	}
}

// SetBaseURL 设置 ProxyClaw 服务地址
func (h *PCAgentHandler) SetBaseURL(url string) {
	h.baseURL = strings.TrimRight(url, "/")
}

// SetEdition 设置产品版本（personal/team），影响权限策略
func (h *PCAgentHandler) SetEdition(ed string) {
	h.edition = ed
}

// SetAllowWriteTools 设置是否允许写工具（团队版可通过此配置放开 bash 等权限）
func (h *PCAgentHandler) SetAllowWriteTools(allow bool) {
	h.allowWriteTools = allow
}

// SetMaxTokens 设置 LLM 响应最大 token 数（0 表示不限制）
func (h *PCAgentHandler) SetMaxTokens(n int) {
	h.maxTokens = n
}

// SetSessionStore 设置会话持久化存储（调用方注入，nil 时不启用持久化）
func (h *PCAgentHandler) SetSessionStore(store *storage.SessionStore) {
	h.sessionStore = store
}

// CreateSessionRequest 创建会话请求
type CreateSessionRequest struct {
	Workspace string `json:"workspace"`
	Model     string `json:"model"`
	MaxTurns  int    `json:"max_turns"`
}

// PromptRequest 提示请求
type PromptRequest struct {
	SessionID string `json:"session_id"`
	Content   string `json:"content"`
}

// SessionResponse 会话响应
type SessionResponse struct {
	ID        string    `json:"id"`
	Workspace string    `json:"workspace"`
	Model     string    `json:"model,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// CreateSession 创建会话
// POST /api/v1/pc-agent/sessions
func (h *PCAgentHandler) CreateSession(c *gin.Context) {
	var req CreateSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Workspace == "" {
		req.Workspace = "."
	}
	if req.MaxTurns <= 0 {
		req.MaxTurns = 30
	}

	token := extractBearerToken(c)
	sessionID := fmt.Sprintf("pc_%d", time.Now().UnixNano())

	// 创建 HTTP LLM 后端（通过 OpenAI 协议访问 ProxyClaw 20060 端口）
	backend := codingagent.NewHTTPBackend(codingagent.HTTPBackendConfig{
		BaseURL: h.baseURL,
		Token:   token,
		Model:   req.Model,
	})

	// 创建工具注册表（沙箱限制在 workspace 内）
	registry := tools.NewToolRegistry(req.Workspace)

	// 权限策略：写入/bash 工具需要确认
	policy := codingagent.NewPermissionPolicy([]string{"write", "edit", "bash"})
	opts := codingagent.AgentOptions{
		MaxTurns:  req.MaxTurns,
		Model:     req.Model,
		MaxTokens: h.maxTokens,
	}
	agent := codingagent.NewAgent(backend, registry, opts, policy, &codingagent.RuntimeConfig{
		Timeout: 10 * time.Minute,
	})

	// 个人版（桌面版）：交互式确认，通过 SSE 推送确认请求给前端，用户选择后回传结果
	// 团队版：默认 autoDeny（安全策略）；若配置 server.allow_write_tools=true，则也走交互式确认
	isPersonal := h.edition == "personal"
	allowWriteTools := isPersonal || h.allowWriteTools
	GetLogger().Printf("[PC Agent] CreateSession: edition=%s isPersonal=%v allowWriteTools=%v", h.edition, isPersonal, allowWriteTools)
	if allowWriteTools {
		agent.SetAutoDeny(false)
		GetLogger().Printf("[PC Agent] CreateSession: SetAutoDeny(false)")
	} else {
		agent.SetAutoDeny(true)
		GetLogger().Printf("[PC Agent] CreateSession: SetAutoDeny(true) — tools will be auto-rejected without confirm dialog!")
	}

	session := &PCAgentSession{
		ID:          sessionID,
		Workspace:   req.Workspace,
		Model:       req.Model,
		MaxTurns:    req.MaxTurns,
		bearerToken: token,
		CreatedAt:   time.Now(),
		agent:       agent,
		backend:     backend,
		done:        make(chan struct{}),
	}

	// 设置工作目录上下文
	workspaceCtx := h.loadWorkspaceContext(req.Workspace)
	if workspaceCtx != nil {
		agent.SetWorkspaceContext(workspaceCtx)
	}

	// 允许写工具时：启动 goroutine 消费权限确认请求，转发为 SSE 事件
	if allowWriteTools {
		go session.forwardPermissionRequests()
	}

	h.sessions.Store(sessionID, session)

	GetLogger().Printf("[PC Agent] Session created: id=%s workspace=%s model=%s", sessionID, req.Workspace, req.Model)

	c.JSON(http.StatusOK, SessionResponse{
		ID:        sessionID,
		Workspace: req.Workspace,
		Model:     req.Model,
		CreatedAt: session.CreatedAt,
	})
}

// ListSessions 列出会话
// GET /api/v1/pc-agent/sessions
func (h *PCAgentHandler) ListSessions(c *gin.Context) {
	var sessions []SessionResponse

	h.sessions.Range(func(key, value interface{}) bool {
		session := value.(*PCAgentSession)
		sessions = append(sessions, SessionResponse{
			ID:        session.ID,
			Workspace: session.Workspace,
			Model:     session.Model,
			CreatedAt: session.CreatedAt,
		})
		return true
	})

	c.JSON(http.StatusOK, gin.H{"sessions": sessions})
}

// loadWorkspaceContext 加载工作目录上下文
func (h *PCAgentHandler) loadWorkspaceContext(workspacePath string) *codingagent.WorkspaceContext {
	if workspacePath == "" || workspacePath == "." {
		return nil
	}

	// 检查路径是否存在
	absPath, err := filepath.Abs(workspacePath)
	if err != nil {
		GetLogger().Printf("[PC Agent] loadWorkspaceContext: resolve path error: %v", err)
		return nil
	}

	info, err := os.Stat(absPath)
	if err != nil || !info.IsDir() {
		return nil
	}

	ctx := &codingagent.WorkspaceContext{
		Path: absPath,
		Name: filepath.Base(absPath),
	}

	// 扫描文件
	scanner := workspace.NewScanner()
	files, err := scanner.Scan(absPath)
	if err == nil {
		ctx.Files = files
	}

	// 获取 Git 信息
	gitInfo, err := workspace.GetGitInfo(absPath)
	if err == nil && gitInfo != nil {
		ctx.GitBranch = gitInfo.Branch
		ctx.GitDirty = gitInfo.IsDirty
	}

	return ctx
}

// DeleteSession 删除会话
// DELETE /api/v1/pc-agent/sessions/:id
func (h *PCAgentHandler) DeleteSession(c *gin.Context) {
	sessionID := c.Param("id")
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_id is required"})
		return
	}

	sessionVal, ok := h.sessions.Load(sessionID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	session := sessionVal.(*PCAgentSession)
	close(session.done)
	h.sessions.Delete(sessionID)
	c.JSON(http.StatusOK, gin.H{"message": "session deleted"})
}

// extractBearerToken 从 Authorization 头提取 Bearer token
func extractBearerToken(c *gin.Context) string {
	auth := c.GetHeader("Authorization")
	if auth == "" {
		return ""
	}
	if strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimPrefix(auth, "Bearer ")
	}
	return ""
}

// Prompt 发送提示
// POST /api/v1/pc-agent/prompt
func (h *PCAgentHandler) Prompt(c *gin.Context) {
	var req PromptRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.SessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_id is required"})
		return
	}

	if req.Content == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "content is required"})
		return
	}

	sessionVal, ok := h.sessions.Load(req.SessionID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	session := sessionVal.(*PCAgentSession)
	session.LastActive = time.Now()

	// 更新 token（用户可能重新登录），本地调试场景可为空
	token := extractBearerToken(c)
	if token != "" {
		session.bearerToken = token
		session.backend.SetToken(token)
	}

	GetLogger().Printf("[PC Agent] Prompt start: session=%s content_len=%d", req.SessionID, len(req.Content))

	// 异步执行 Agent Loop，通过 SSE 返回结果
	go h.runAgentLoop(session, req.Content)

	c.JSON(http.StatusOK, gin.H{
		"message":    "prompt accepted",
		"session_id": req.SessionID,
	})
}

// runAgentLoop 执行 Agent Loop 并通过 SSE 推送事件
func (h *PCAgentHandler) runAgentLoop(session *PCAgentSession, input string) {
	session.agentMu.Lock()
	agent := session.agent
	session.agentMu.Unlock()

	// 订阅 Agent 事件，转发为 SSE 事件
	agentSub := agent.Subscribe()
	defer agent.Unsubscribe(agentSub)

	// 转发 goroutine
	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		for evt := range agentSub {
			h.forwardAgentEvent(session, evt)
		}
	}()

	// 执行 Agent Loop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	session.emit(AgentEvent{Type: "agent_start"})

	if err := agent.Prompt(ctx, input); err != nil {
		GetLogger().Printf("[PC Agent] Prompt error: session=%s err=%v", session.ID, err)
		session.emit(AgentEvent{Type: "error", Error: err.Error()})
	}

	session.emit(AgentEvent{Type: "agent_end"})
	<-doneCh
}

// forwardAgentEvent 将 codingagent.AgentEvent 转换为前端 SSE 事件
func (h *PCAgentHandler) forwardAgentEvent(session *PCAgentSession, evt codingagent.AgentEvent) {
	switch evt.Type {
	case codingagent.EventAgentStart:
		session.emit(AgentEvent{
			Type:    "agent_start",
			Backend: routeInfoSafe(evt.RouteInfo).Backend,
			Model:   routeInfoSafe(evt.RouteInfo).Model,
		})

	case codingagent.EventMessageStart:
		session.emit(AgentEvent{Type: "message_start"})

	case codingagent.EventMessageUpdate:
		if evt.Message != nil && evt.Message.Content != "" {
			session.emit(AgentEvent{Type: "message_update", Content: evt.Message.Content})
		}

	case codingagent.EventMessageEnd:
		session.emit(AgentEvent{Type: "message_end"})

	case codingagent.EventToolExecutionStart:
		if evt.ToolCall != nil {
			session.emit(AgentEvent{
				Type:      "tool_start",
				ToolName:  evt.ToolCall.ToolName,
				ToolInput: evt.ToolCall.Input,
			})
		}

	case codingagent.EventToolExecutionEnd:
		if evt.ToolResult != nil {
			session.emit(AgentEvent{
				Type:       "tool_end",
				ToolName:   evt.ToolResult.ToolName,
				ToolResult: evt.ToolResult.Content,
				IsError:    evt.ToolResult.IsError,
			})
		}

	case codingagent.EventToolPermissionDenied:
		if evt.ToolCall != nil {
			session.emit(AgentEvent{
				Type:      "tool_denied",
				ToolName:  evt.ToolCall.ToolName,
				Error:     evt.Error,
			})
		}

	case codingagent.EventError:
		session.emit(AgentEvent{Type: "error", Error: evt.Error})

	case codingagent.EventTurnStart, codingagent.EventTurnEnd:
		// 轮次事件不转发，避免前端噪音
	}
}

// MessageResponse 消息响应
type MessageResponse struct {
	ID        int64     `json:"id"`
	Role      string    `json:"role"`
	Content   string    `json:"content,omitempty"`
	Timestamp string    `json:"timestamp"`
}

// GetSessionMessages 获取会话消息历史
// GET /api/v1/pc-agent/sessions/:id/messages
func (h *PCAgentHandler) GetSessionMessages(c *gin.Context) {
	sessionID := c.Param("id")
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_id is required"})
		return
	}

	if _, ok := h.sessions.Load(sessionID); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	if h.sessionStore == nil {
		c.JSON(http.StatusOK, gin.H{"messages": []MessageResponse{}})
		return
	}

	messages, err := h.sessionStore.GetMessages(sessionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("query messages: %v", err)})
		return
	}

	result := make([]MessageResponse, 0, len(messages))
	for _, msg := range messages {
		result = append(result, MessageResponse{
			ID:        msg.ID,
			Role:      msg.Role,
			Content:   msg.Content,
			Timestamp: msg.Timestamp.Format(time.RFC3339),
		})
	}
	c.JSON(http.StatusOK, gin.H{"messages": result})
}

// Events SSE 事件流
// GET /api/v1/pc-agent/events/:id
func (h *PCAgentHandler) Events(c *gin.Context) {
	sessionID := c.Param("id")
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_id is required"})
		return
	}

	sessionVal, ok := h.sessions.Load(sessionID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	session := sessionVal.(*PCAgentSession)

	GetLogger().Printf("[PC Agent] SSE connected: session=%s", sessionID)

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("Access-Control-Allow-Origin", "*")
	// 禁用代理缓冲，确保 SSE 实时推送
	c.Header("X-Accel-Buffering", "no")

	eventCh := session.Subscribe()
	defer session.Unsubscribe(eventCh)

	ctx := c.Request.Context()
	c.Writer.Flush()

	// 发送连接成功事件
	fmt.Fprintf(c.Writer, "data: %s\n\n", mustJSON(AgentEvent{Type: "connected"}))
	c.Writer.Flush()

	for {
		select {
		case <-ctx.Done():
			GetLogger().Printf("[PC Agent] SSE disconnected: session=%s", sessionID)
			return
		case evt, ok := <-eventCh:
			if !ok {
				return
			}
			fmt.Fprintf(c.Writer, "data: %s\n\n", mustJSON(evt))
			c.Writer.Flush()
		}
	}
}

// mustJSON 序列化为 JSON，失败时返回空对象
func mustJSON(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// forwardPermissionRequests 消费 Agent 的权限确认请求通道，转发为 SSE 事件。
// 个人版（桌面版）使用交互式确认：前端收到 tool_permission_request 事件后弹窗，
// 用户选择后调用 POST /api/v1/pc-agent/sessions/:id/confirm 回传结果。
func (s *PCAgentSession) forwardPermissionRequests() {
	confirmCh := s.agent.ConfirmChannel()
	if confirmCh == nil {
		return
	}
	for {
		select {
		case <-s.done:
			return
		case req, ok := <-confirmCh:
			if !ok {
				return
			}
			s.emit(AgentEvent{
				Type:      "tool_permission_request",
				ToolName:  req.ToolName,
				ToolInput: req.Input,
				ConfirmID: req.ID,
			})
		}
	}
}

// ConfirmToolRequest 确认工具权限请求
type ConfirmToolRequest struct {
	Approved  bool   `json:"approved"`
	Reason    string `json:"reason,omitempty"`
	TrustTool bool   `json:"trust_tool,omitempty"` // 本次会话内信任该工具
}

// ConfirmTool 确认工具权限（前端用户选择后调用）
// POST /api/v1/pc-agent/sessions/:id/confirm
func (h *PCAgentHandler) ConfirmTool(c *gin.Context) {
	sessionID := c.Param("id")
	confirmID := c.Query("confirm_id")
	if sessionID == "" || confirmID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_id and confirm_id are required"})
		return
	}

	sessionVal, ok := h.sessions.Load(sessionID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	session := sessionVal.(*PCAgentSession)

	var req ConfirmToolRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	GetLogger().Printf("[PC Agent] ConfirmTool: session=%s confirm_id=%s approved=%v trustTool=%v", sessionID, confirmID, req.Approved, req.TrustTool)
	session.agent.SubmitConfirmResult(codingagent.ConfirmResult{
		ID:        confirmID,
		Approved:  req.Approved,
		Reason:    req.Reason,
		TrustTool: req.TrustTool,
	})

	c.JSON(http.StatusOK, gin.H{"ok": true})
}
