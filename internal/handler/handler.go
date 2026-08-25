package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/atoml-ai/edgeag/pkg/agentcore"
	"github.com/atoml-ai/edgeag/internal/config"
	"github.com/atoml-ai/edgeag/internal/storage"
	"github.com/atoml-ai/edgeag/internal/tools"
	"github.com/atoml-ai/edgeag/internal/workspace"
)

// PCAgentHandler PC Agent HTTP 处理器。
//
// 设计意图：作为独立客户端，通过 OpenAI 协议（HTTP/SSE）调用 ProxyClaw
// 的 /v1/chat/completions 接口（默认 20060 端口），像访问普通大模型后端
// 一样获取服务。Agent 服务与 ProxyClaw 完全解耦：它不依赖 ProxyClaw 的
// 内部包，仅通过 20060 端口的 OpenAI 协议获取 LLM 能力。
//
// Agent Loop（多轮 LLM 推理 + 工具调用）由 internal/agentcore.Agent 实现：
//  1. 用户输入 → 构造 OpenAI 请求（含 tools 定义）→ 调用 /v1/chat/completions
//  2. 解析 LLM 返回的 tool_calls → 执行本地工具（bash/read_file/write_file...）
//  3. 工具结果回传给 LLM → 继续推理，直到无工具调用或达到 MaxTurns
//  4. 全程通过 SSE 事件流向前端推送进度（message/tool_start/tool_end/done）
type PCAgentHandler struct {
	sessions        sync.Map
	baseURL         string                // centag 服务地址，如 http://127.0.0.1:20060
	edition         string                // personal 或 team，影响权限策略
	allowWriteTools bool                  // 团队版：是否允许写工具（交互式确认）
	maxTokens       int                   // LLM 响应最大 token 数，0 表示使用上游默认值
	sessionStore    *storage.SessionStore // 会话持久化存储（nil 时不启用）

	// 运行时配置（由 SetConfig 注入；nil 时用内置默认）
	cfg *config.Config
}

// PCAgentSession PC Agent 会话
type PCAgentSession struct {
	ID          string
	Workspace   string
	Model       string
	MaxTurns    int
	ProxyMode   string
	PipelineID  string
	bearerToken string // 当前用户的 JWT Bearer token（转发给内部 API）
	CreatedAt   time.Time
	LastActive  time.Time

	agentTimeout time.Duration

	// Agent 实例（每个会话独立，保留多轮对话历史）
	agent   *agentcore.Agent
	backend *agentcore.HTTPBackend
	agentMu sync.Mutex

	// SSE 订阅者
	subscribers   []chan AgentEvent
	subscribersMu sync.RWMutex

	done chan struct{} // 会话结束信号，用于清理 goroutine
}

// AgentEvent SSE 事件（前端消费）
type AgentEvent struct {
	Type string `json:"type"`
	// Turn 用指针：turn=0 序列化为 0；未设置（如 connected）不带该字段。
	Turn         *int   `json:"turn,omitempty"`
	ExitCode     *int   `json:"exit_code,omitempty"`
	Content      string `json:"content,omitempty"`
	Error        string `json:"error,omitempty"`
	ErrorCode    string `json:"error_code,omitempty"`
	Retryable    bool   `json:"retryable,omitempty"`
	CanResume    bool   `json:"can_resume,omitempty"`
	ToolName     string `json:"tool_name,omitempty"`
	ToolInput    string `json:"tool_input,omitempty"`
	ToolResult   string `json:"tool_result,omitempty"`
	ConfirmID    string `json:"confirm_id,omitempty"`
	Backend      string `json:"backend,omitempty"`
	Model        string `json:"model,omitempty"`
	IsError      bool   `json:"is_error,omitempty"`
	Degraded     bool   `json:"degraded,omitempty"`
	ProxyMode    string `json:"proxy_mode,omitempty"`
	PipelineID   string `json:"pipeline_id,omitempty"`
	Bypass       string `json:"bypass,omitempty"`
	BypassReason string `json:"bypass_reason,omitempty"`
}

func turnPtr(n int) *int { return &n }

// routeInfoSafe safely extracts fields from a possibly-nil RouteInfo pointer.
func routeInfoSafe(ri *agentcore.RouteInfo) struct{ Backend, Model string } {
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

// SetConfig 注入运行时配置（超时、策略、重试等）
func (h *PCAgentHandler) SetConfig(cfg *config.Config) {
	h.cfg = cfg
	if cfg != nil && cfg.Centag.URL != "" {
		h.SetBaseURL(cfg.Centag.URL)
	}
	if cfg != nil && cfg.Agent.MaxTokens != 0 {
		h.maxTokens = cfg.Agent.MaxTokens
	}
}

func (h *PCAgentHandler) runtimeConfig() *config.Config {
	if h.cfg != nil {
		return h.cfg
	}
	return config.DefaultConfig()
}

// CreateSessionRequest 创建会话请求
type CreateSessionRequest struct {
	Workspace  string `json:"workspace"`
	Model      string `json:"model"`
	MaxTurns   int    `json:"max_turns"`
	ProxyMode  string `json:"proxy_mode"`  // 可选，覆盖全局 centag.proxy_mode
	PipelineID string `json:"pipeline_id"` // 可选，覆盖全局 centag.pipeline_id
}

// PromptRequest 提示请求
type PromptRequest struct {
	SessionID string `json:"session_id"`
	Content   string `json:"content"`
}

// SessionResponse 会话响应
type SessionResponse struct {
	ID         string    `json:"id"`
	Workspace  string    `json:"workspace"`
	Model      string    `json:"model,omitempty"`
	ProxyMode  string    `json:"proxy_mode,omitempty"`
	PipelineID string    `json:"pipeline_id,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// CreateSession 创建会话
// POST /api/v1/pc-agent/sessions
func (h *PCAgentHandler) CreateSession(c *gin.Context) {
	var req CreateSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	cfg := h.runtimeConfig()
	if req.Workspace == "" {
		req.Workspace = "."
	}
	if req.MaxTurns <= 0 {
		req.MaxTurns = cfg.Agent.MaxTurns
	}
	if req.Model == "" {
		req.Model = cfg.Agent.DefaultModel
	}
	proxyMode := req.ProxyMode
	if proxyMode == "" {
		proxyMode = cfg.Centag.ProxyMode
	}
	pipelineID := req.PipelineID
	if pipelineID == "" {
		pipelineID = cfg.Centag.PipelineID
	}
	// mode 优先：避免 pipeline.direct-backend 把透明模式盖成直连模板
	req.Model = resolveModelForMode(req.Model, proxyMode)

	token := extractBearerToken(c)
	if token == "" && cfg.Centag.APIKey != "" {
		token = cfg.Centag.APIKey
	}
	sessionID := fmt.Sprintf("pc_%d", time.Now().UnixNano())

	backend := agentcore.NewHTTPBackend(agentcore.HTTPBackendConfig{
		BaseURL:      h.baseURL,
		Token:        token,
		Model:        req.Model,
		Timeout:      cfg.Centag.Timeout,
		ProxyMode:    proxyMode,
		PipelineID:   pipelineID,
		SessionID:    sessionID,
		MaxRetries:   cfg.Reliability.LLMMaxRetries,
		RetryBackoff: cfg.Reliability.LLMRetryBackoff,
	})

	registry := tools.NewToolRegistryWithOptions(req.Workspace, tools.RegistryOptions{
		ToolTimeout: cfg.Tools.Timeout,
	})

	policy := agentcore.NewPermissionPolicy([]string{"write", "edit", "bash"})
	opts := agentcore.AgentOptions{
		MaxTurns:      req.MaxTurns,
		Model:         req.Model,
		MaxTokens:     h.maxTokens,
		ToolExecution: cfg.Tools.ExecutionMode,
		MaxParallel:   cfg.Tools.MaxParallel,
	}
	agentTimeout := cfg.Agent.Timeout
	agent := agentcore.NewAgent(backend, registry, opts, policy, &agentcore.RuntimeConfig{
		Timeout: agentTimeout,
	})

	isPersonal := h.edition == "personal"
	allowWriteTools := isPersonal || h.allowWriteTools
	GetLogger().Printf("[PC Agent] CreateSession: edition=%s allowWriteTools=%v proxy_mode=%s pipeline=%s",
		h.edition, allowWriteTools, proxyMode, pipelineID)
	if allowWriteTools {
		agent.SetAutoDeny(false)
	} else {
		agent.SetAutoDeny(true)
		GetLogger().Printf("[PC Agent] CreateSession: SetAutoDeny(true)")
	}

	session := &PCAgentSession{
		ID:           sessionID,
		Workspace:    req.Workspace,
		Model:        req.Model,
		MaxTurns:     req.MaxTurns,
		ProxyMode:    proxyMode,
		PipelineID:   pipelineID,
		bearerToken:  token,
		CreatedAt:    time.Now(),
		agentTimeout: agentTimeout,
		agent:        agent,
		backend:      backend,
		done:         make(chan struct{}),
	}

	workspaceCtx := h.loadWorkspaceContext(req.Workspace)
	if workspaceCtx != nil {
		agent.SetWorkspaceContext(workspaceCtx)
	}

	if allowWriteTools {
		go session.forwardPermissionRequests()
	}

	h.sessions.Store(sessionID, session)

	GetLogger().Printf("[PC Agent] Session created: id=%s workspace=%s model=%s mode=%s",
		sessionID, req.Workspace, req.Model, proxyMode)

	c.JSON(http.StatusOK, SessionResponse{
		ID:         sessionID,
		Workspace:  req.Workspace,
		Model:      req.Model,
		ProxyMode:  proxyMode,
		PipelineID: pipelineID,
		CreatedAt:  session.CreatedAt,
	})
}

// ListSessions 列出会话
// GET /api/v1/pc-agent/sessions
func (h *PCAgentHandler) ListSessions(c *gin.Context) {
	var sessions []SessionResponse

	h.sessions.Range(func(key, value interface{}) bool {
		session := value.(*PCAgentSession)
		sessions = append(sessions, SessionResponse{
			ID:         session.ID,
			Workspace:  session.Workspace,
			Model:      session.Model,
			ProxyMode:  session.ProxyMode,
			PipelineID: session.PipelineID,
			CreatedAt:  session.CreatedAt,
		})
		return true
	})

	c.JSON(http.StatusOK, gin.H{"sessions": sessions})
}

// loadWorkspaceContext 加载工作目录上下文
func (h *PCAgentHandler) loadWorkspaceContext(workspacePath string) *agentcore.WorkspaceContext {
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

	ctx := &agentcore.WorkspaceContext{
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

	timeout := session.agentTimeout
	if timeout <= 0 {
		timeout = h.runtimeConfig().Agent.Timeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// agent_start 仅由 codingagent 转发一次，避免重复

	if err := agent.Prompt(ctx, input); err != nil {
		GetLogger().Printf("[PC Agent] Prompt error: session=%s err=%v", session.ID, err)
		evt := AgentEvent{Type: "error", Error: err.Error(), CanResume: true}
		var ae *agentcore.AgentError
		if errors.As(err, &ae) {
			evt.ErrorCode = ae.Code
			evt.Retryable = ae.Retryable
			evt.CanResume = true
		} else if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			evt.ErrorCode = agentcore.ErrCodeUpstreamTimeout
			evt.Retryable = true
		}
		session.emit(evt)
	}

	session.emit(AgentEvent{Type: "agent_end"})
	<-doneCh
}

// forwardAgentEvent 将 agentcore.AgentEvent 转换为前端 SSE 事件
func (h *PCAgentHandler) forwardAgentEvent(session *PCAgentSession, evt agentcore.AgentEvent) {
	switch evt.Type {
	case agentcore.EventAgentStart:
		session.emit(AgentEvent{
			Type:       "agent_start",
			Backend:    routeInfoSafe(evt.RouteInfo).Backend,
			Model:      routeInfoSafe(evt.RouteInfo).Model,
			ProxyMode:  session.ProxyMode,
			PipelineID: session.PipelineID,
		})

	case agentcore.EventTurnStart:
		session.emit(AgentEvent{
			Type:    "turn_start",
			Turn:    turnPtr(evt.Turn),
			Backend: routeInfoSafe(evt.RouteInfo).Backend,
			Model:   routeInfoSafe(evt.RouteInfo).Model,
		})

	case agentcore.EventTurnEnd:
		session.emit(AgentEvent{Type: "turn_end", Turn: turnPtr(evt.Turn)})

	case agentcore.EventMessageStart:
		session.emit(AgentEvent{Type: "message_start", Turn: turnPtr(evt.Turn)})

	case agentcore.EventMessageUpdate:
		if evt.Message != nil && evt.Message.Content != "" {
			session.emit(AgentEvent{Type: "message_update", Turn: turnPtr(evt.Turn), Content: evt.Message.Content})
		}

	case agentcore.EventMessageEnd:
		session.emit(AgentEvent{Type: "message_end", Turn: turnPtr(evt.Turn)})

	case agentcore.EventToolExecutionStart:
		if evt.ToolCall != nil {
			session.emit(AgentEvent{
				Type:      "tool_start",
				Turn:      turnPtr(evt.Turn),
				ToolName:  evt.ToolCall.ToolName,
				ToolInput: evt.ToolCall.Input,
				ConfirmID: evt.ToolCall.ID,
			})
		}

	case agentcore.EventToolExecutionEnd:
		if evt.ToolResult != nil {
			session.emit(AgentEvent{
				Type:       "tool_end",
				Turn:       turnPtr(evt.Turn),
				ToolName:   evt.ToolResult.ToolName,
				ToolResult: evt.ToolResult.Content,
				IsError:    evt.ToolResult.IsError,
				ExitCode:   evt.ToolResult.ExitCode,
				ConfirmID:  evt.ToolResult.ID,
			})
		}

	case agentcore.EventToolPermissionDenied:
		if evt.ToolCall != nil {
			session.emit(AgentEvent{
				Type:     "tool_denied",
				Turn:     turnPtr(evt.Turn),
				ToolName: evt.ToolCall.ToolName,
				Error:    evt.Error,
			})
		}

	case agentcore.EventError:
		session.emit(AgentEvent{
			Type:      "error",
			Turn:      turnPtr(evt.Turn),
			Error:     evt.Error,
			ErrorCode: evt.ErrorCode,
			Retryable: evt.Retryable,
			CanResume: evt.CanResume,
		})

	case agentcore.EventProxyMeta:
		if evt.ProxyMeta != nil {
			session.emit(AgentEvent{
				Type:         "proxy_meta",
				Turn:         turnPtr(evt.Turn),
				ProxyMode:    evt.ProxyMeta.Mode,
				PipelineID:   evt.ProxyMeta.PipelineID,
				Degraded:     evt.ProxyMeta.Degraded,
				Bypass:       evt.ProxyMeta.Bypass,
				BypassReason: evt.ProxyMeta.BypassReason,
				Backend:      evt.ProxyMeta.BackendID,
				Model:        evt.ProxyMeta.ExecutorModel,
			})
		}
	}
}

// Healthz 健康检查：区分本机与 centag 可达性
// GET /healthz
func (h *PCAgentHandler) Healthz(c *gin.Context) {
	cfg := h.runtimeConfig()
	result := gin.H{
		"status": "ok",
		"centag": gin.H{
			"url":         h.baseURL,
			"proxy_mode":  cfg.Centag.ProxyMode,
			"pipeline_id": cfg.Centag.PipelineID,
			"reachable":   false,
		},
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	probe := agentcore.NewHTTPBackend(agentcore.HTTPBackendConfig{
		BaseURL: h.baseURL,
		Token:   cfg.Centag.APIKey,
		Timeout: 5 * time.Second,
	})
	if err := probe.Ping(ctx); err != nil {
		result["status"] = "degraded"
		result["centag"].(gin.H)["reachable"] = false
		result["centag"].(gin.H)["error"] = err.Error()
		c.JSON(http.StatusOK, result)
		return
	}

	result["centag"].(gin.H)["reachable"] = true
	c.JSON(http.StatusOK, result)
}

// MessageResponse 消息响应
type MessageResponse struct {
	ID        int64  `json:"id"`
	Role      string `json:"role"`
	Content   string `json:"content,omitempty"`
	Timestamp string `json:"timestamp"`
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
				Turn:      turnPtr(req.Turn),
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
	session.agent.SubmitConfirmResult(agentcore.ConfirmResult{
		ID:        confirmID,
		Approved:  req.Approved,
		Reason:    req.Reason,
		TrustTool: req.TrustTool,
	})

	c.JSON(http.StatusOK, gin.H{"ok": true})
}
