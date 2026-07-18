package codingagent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// extractErrorMessage 从可能格式错误的错误流中提取 message 字段。
// 上游错误消息中可能包含未转义的双引号，导致标准 JSON 解析失败，
// 因此这里用正则匹配 "message":"..." 的内容。
func extractErrorMessage(data string) string {
	// 尝试标准 JSON 解析
	var errChunk struct {
		Error *struct {
			Message string `json:"message"`
			Type    string `json:"type"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(data), &errChunk) == nil && errChunk.Error != nil {
		return errChunk.Error.Message
	}
	// 容错：用字符串查找 "message":"..."
	idx := strings.Index(data, `"message":"`)
	if idx < 0 {
		return ""
	}
	start := idx + len(`"message":"`)
	// 查找结束的 "（后面跟 , 或 }）
	end := start
	for end < len(data) {
		if data[end] == '"' {
			// 检查后面是否是 , 或 }
			after := strings.TrimLeft(data[end+1:], " \t")
			if strings.HasPrefix(after, ",") || strings.HasPrefix(after, "}") {
				break
			}
		}
		end++
	}
	if end > start {
		return data[start:end]
	}
	return ""
}

// HTTPBackendConfig HTTP LLM 后端配置
type HTTPBackendConfig struct {
	BaseURL string        // centag 服务地址，如 http://127.0.0.1:20060
	APIPath string        // OpenAI 兼容路径，如 /v1/chat/completions
	Token   string        // Bearer token（JWT）
	Model   string        // 默认模型（空则使用请求中的 model）
	Timeout time.Duration // HTTP 超时

	// 策略头（由 centag 解释；edgeag 只透传）
	ProxyMode  string // X-Proxy-Mode，默认 transparent
	PipelineID string // X-Pipeline-ID
	SessionID  string // X-Session-ID（与本地 session 对齐）
	BackendID  string // X-Backend-ID（可选运维覆盖）

	// 可靠性
	MaxRetries   int           // 可重试错误最大次数（不含首次）
	RetryBackoff time.Duration // 初始退避
}

// HTTPBackend 通过 OpenAI 协议（HTTP/SSE）访问 centag 的 LLM 后端。
// 与 centag 仅通过 /v1/chat/completions 解耦通信，支持 function calling 与流式响应。
type HTTPBackend struct {
	cfg     HTTPBackendConfig
	id      string
	name    string
	logFunc func(format string, args ...any)
}

// NewHTTPBackend 创建 HTTP LLM 后端
func NewHTTPBackend(cfg HTTPBackendConfig) *HTTPBackend {
	if cfg.APIPath == "" {
		trimmed := strings.TrimRight(cfg.BaseURL, "/")
		if strings.HasSuffix(trimmed, "/v1") {
			cfg.APIPath = "/chat/completions"
		} else {
			cfg.APIPath = "/v1/chat/completions"
		}
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 5 * time.Minute
	}
	if cfg.ProxyMode == "" {
		cfg.ProxyMode = "transparent"
	}
	if cfg.MaxRetries < 0 {
		cfg.MaxRetries = 0
	}
	if cfg.RetryBackoff <= 0 {
		cfg.RetryBackoff = 500 * time.Millisecond
	}
	return &HTTPBackend{
		cfg:  cfg,
		id:   "centag-http",
		name: "Centag HTTP Backend",
	}
}

// ID 返回后端 ID
func (b *HTTPBackend) ID() string { return b.id }

// Name 返回后端名称
func (b *HTTPBackend) Name() string { return b.name }

// SetToken 更新 Bearer token
func (b *HTTPBackend) SetToken(token string) {
	b.cfg.Token = token
}

// SetSessionID 设置透传给 centag 的会话 ID
func (b *HTTPBackend) SetSessionID(sessionID string) {
	b.cfg.SessionID = sessionID
}

// SetStrategy 设置 centag 策略头
func (b *HTTPBackend) SetStrategy(proxyMode, pipelineID string) {
	if proxyMode != "" {
		b.cfg.ProxyMode = proxyMode
	}
	b.cfg.PipelineID = pipelineID
}

// Strategy 返回当前策略配置副本
func (b *HTTPBackend) Strategy() (proxyMode, pipelineID, sessionID string) {
	return b.cfg.ProxyMode, b.cfg.PipelineID, b.cfg.SessionID
}

// SetLogFunc 设置日志回调
func (b *HTTPBackend) SetLogFunc(fn func(format string, args ...any)) {
	b.logFunc = fn
}

func (b *HTTPBackend) logf(format string, args ...any) {
	if b.logFunc != nil {
		b.logFunc(format, args...)
	}
}

// applyStrategyHeaders 透传 centag 策略相关请求头
func (b *HTTPBackend) applyStrategyHeaders(req *http.Request) {
	if b.cfg.ProxyMode != "" {
		req.Header.Set("X-Proxy-Mode", b.cfg.ProxyMode)
	}
	if b.cfg.PipelineID != "" {
		req.Header.Set("X-Pipeline-ID", b.cfg.PipelineID)
	}
	if b.cfg.SessionID != "" {
		req.Header.Set("X-Session-ID", b.cfg.SessionID)
	}
	if b.cfg.BackendID != "" {
		req.Header.Set("X-Backend-ID", b.cfg.BackendID)
	}
}

// Ping 探测 centag 是否可达（用于 healthz）
func (b *HTTPBackend) Ping(ctx context.Context) error {
	base := strings.TrimRight(b.cfg.BaseURL, "/")
	url := base + "/v1/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return ClassifyTransportError(err)
	}
	if b.cfg.Token != "" {
		req.Header.Set("Authorization", "Bearer "+b.cfg.Token)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return ClassifyTransportError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 500 {
		return ClassifyHTTPError(resp.StatusCode, "health probe failed")
	}
	return nil
}

func prefix(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// extractProxyMeta 从 ProxyClaw 响应头提取流水线执行元数据。
// 标准 LLM 后端不返回这些头，此时返回 nil。
func extractProxyMeta(header http.Header) *ProxyExecutionMeta {
	proxyMode := header.Get("X-Proxy-Mode")
	pipelineID := header.Get("X-Pipeline-ID")
	executed := header.Get("X-Pipeline-Executed")

	if proxyMode == "" && pipelineID == "" && executed == "" {
		return nil
	}

	bypass := header.Get("X-Pipeline-Bypass")
	meta := &ProxyExecutionMeta{
		Mode:             proxyMode,
		PipelineID:       pipelineID,
		PipelineExecuted: executed == "true",
		BackendID:        header.Get("X-Backend-ID"),
		ExecutorModel:    header.Get("X-Executor-Model"),
		AuditorModel:     header.Get("X-Auditor-Model"),
		OptimizerModel:   header.Get("X-Optimizer-Model"),
		Bypass:           bypass,
		BypassReason:     header.Get("X-Pipeline-Bypass-Reason"),
		Degraded:         bypass != "" && bypass != "false" && bypass != "none",
	}

	if v := header.Get("X-Pipeline-Duration-Ms"); v != "" {
		fmt.Sscanf(v, "%d", &meta.PipelineDurationMs)
	}
	if v := header.Get("X-Cache-Hit"); v != "" {
		meta.CacheHit = v == "true" || v == "HIT"
	}
	if v := header.Get("X-Audit-Passed"); v != "" {
		b := v == "true"
		meta.AuditPassed = &b
	}
	if v := header.Get("X-Audit-Score"); v != "" {
		var s float64
		if _, err := fmt.Sscanf(v, "%f", &s); err == nil {
			meta.AuditScore = &s
		}
	}

	return meta
}

// proxyClawMetaSSEEvent SSE 流中 ProxyClaw 元数据事件的 JSON 结构
type proxyClawMetaSSEEvent struct {
	ProxyClawMeta   bool    `json:"_proxy_claw_meta"`
	Mode            string  `json:"mode"`
	PipelineID      string  `json:"pipeline_id"`
	DurationMs      int64   `json:"duration_ms"`
	TotalTokens     int     `json:"total_tokens"`
	Success         bool    `json:"success"`
	ExecutorBackend string  `json:"executor_backend"`
	ExecutorModel   string  `json:"executor_model"`
	AuditorBackend  string  `json:"auditor_backend"`
	AuditorModel    string  `json:"auditor_model"`
	CacheHit        interface{} `json:"cache_hit"`
	SelectedRoute   string  `json:"selected_route"`
	RoutingStrategy string  `json:"routing_strategy"`
	Bypass          string  `json:"bypass"`
	BypassNode      string  `json:"bypass_node"`
	BypassReason    string  `json:"bypass_reason"`
	AuditPassed     *bool   `json:"audit_passed"`
	AuditScore      *float64 `json:"audit_score"`
	AuditFeedback   string  `json:"audit_feedback"`
	LastNode        string  `json:"last_node"`
	NodeResults     []nodeResultInfo `json:"node_results"`
}

// nodeResultInfo 单个流水线节点的执行摘要（来自 SSE 元数据事件）。
type nodeResultInfo struct {
	NodeID     string `json:"node_id"`
	NodeType   string `json:"type"`
	Model      string `json:"model"`
	Success    bool   `json:"success"`
	DurationMs int64  `json:"duration_ms"`
	Tokens     int    `json:"tokens"`
}

// tryParseProxyClawMetaEvent 尝试解析 SSE 数据行为 ProxyClaw 元数据事件。
// 返回 nil 表示不是元数据事件（应按普通 OpenAI chunk 处理）。
func tryParseProxyClawMetaEvent(data string) *ProxyExecutionMeta {
	trimmed := strings.TrimSpace(data)
	if !strings.HasPrefix(trimmed, `{`) || !strings.Contains(trimmed, `"_proxy_claw_meta"`) {
		return nil
	}

	var evt proxyClawMetaSSEEvent
	if err := json.Unmarshal([]byte(trimmed), &evt); err != nil || !evt.ProxyClawMeta {
		return nil
	}

	meta := &ProxyExecutionMeta{
		Mode:               evt.Mode,
		PipelineID:         evt.PipelineID,
		PipelineDurationMs: evt.DurationMs,
		BackendID:          evt.ExecutorBackend,
		ExecutorModel:      evt.ExecutorModel,
		AuditorModel:       evt.AuditorModel,
		Bypass:             evt.Bypass,
		BypassReason:       evt.BypassReason,
		Degraded:           evt.Bypass != "" && evt.Bypass != "false" && evt.Bypass != "none",
		AuditPassed:        evt.AuditPassed,
		AuditScore:         evt.AuditScore,
		SelectedRoute:      evt.SelectedRoute,
		RoutingStrategy:    evt.RoutingStrategy,
		LastNode:           evt.LastNode,
	}

	// 转换节点执行摘要
	if len(evt.NodeResults) > 0 {
		meta.NodeResults = make([]NodeResultInfo, len(evt.NodeResults))
		for i, nr := range evt.NodeResults {
			meta.NodeResults[i] = NodeResultInfo{
				NodeID:     nr.NodeID,
				NodeType:   nr.NodeType,
				Model:      nr.Model,
				Success:    nr.Success,
				DurationMs: nr.DurationMs,
				Tokens:     nr.Tokens,
			}
		}
	}

	// cache_hit 可能是 bool 或 string
	switch v := evt.CacheHit.(type) {
	case bool:
		meta.CacheHit = v
	case string:
		meta.CacheHit = v == "true" || v == "HIT"
	}

	return meta
}

// ChatCompletion 通过 OpenAI 协议调用 LLM，解析 SSE 流并转换为 LLMStreamEvent。
// 支持文本增量（text_delta）与工具调用增量（tool_call_delta）。
// 对连接失败 / 5xx / 超时等可重试错误，在流尚未开始前做有限次退避重试。
func (b *HTTPBackend) ChatCompletion(ctx context.Context, req *LLMChatRequest) (<-chan LLMStreamEvent, error) {
	model := req.Model
	if model == "" {
		model = b.cfg.Model
	}
	if model == "" {
		model = "default"
	}

	body := map[string]any{
		"model":    model,
		"messages": convertLLMMessagesToOpenAI(req.Messages),
		"stream":   true,
	}
	if req.MaxTokens > 0 {
		body["max_tokens"] = req.MaxTokens
	}
	if len(req.Tools) > 0 {
		tools := make([]map[string]any, 0, len(req.Tools))
		for _, t := range req.Tools {
			tools = append(tools, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        t.Function.Name,
					"description": t.Function.Description,
					"parameters":  t.Function.Parameters,
				},
			})
		}
		body["tools"] = tools
		if req.ToolChoice != nil {
			body["tool_choice"] = req.ToolChoice
		} else {
			body["tool_choice"] = "auto"
		}
	}

	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	url := strings.TrimRight(b.cfg.BaseURL, "/") + b.cfg.APIPath
	b.logf("request: url=%s model=%s proxy_mode=%s pipeline=%s session=%s tools=%d",
		url, model, b.cfg.ProxyMode, b.cfg.PipelineID, b.cfg.SessionID, len(req.Tools))
	b.logf("request body: %s", string(bodyBytes))

	var resp *http.Response
	backoff := b.cfg.RetryBackoff
	attempts := b.cfg.MaxRetries + 1
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			b.logf("retry attempt=%d/%d backoff=%s", attempt, b.cfg.MaxRetries, backoff)
			select {
			case <-ctx.Done():
				return nil, ClassifyTransportError(ctx.Err())
			case <-time.After(backoff):
			}
			backoff *= 2
		}

		httpReq, reqErr := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
		if reqErr != nil {
			return nil, fmt.Errorf("new request: %w", reqErr)
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Accept", "text/event-stream")
		if b.cfg.Token != "" {
			httpReq.Header.Set("Authorization", "Bearer "+b.cfg.Token)
		}
		b.applyStrategyHeaders(httpReq)

		client := &http.Client{Timeout: b.cfg.Timeout}
		resp, err = client.Do(httpReq)
		if err != nil {
			ae := ClassifyTransportError(err)
			b.logf("HTTP call failed: %v", ae)
			if attempt < b.cfg.MaxRetries && ae.Retryable {
				continue
			}
			return nil, ae
		}

		if resp.StatusCode != http.StatusOK {
			respBody, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			ae := ClassifyHTTPError(resp.StatusCode, string(respBody))
			b.logf("HTTP error: %v", ae)
			if attempt < b.cfg.MaxRetries && ae.Retryable {
				continue
			}
			return nil, ae
		}
		break
	}

	b.logf("HTTP streaming response started, status=%d", resp.StatusCode)
	b.logf("HTTP response headers: %v", resp.Header)

	eventCh := make(chan LLMStreamEvent, 256)

	proxyMeta := extractProxyMeta(resp.Header)
	if proxyMeta != nil {
		b.logf("centag meta: mode=%s pipeline=%s duration_ms=%d cache_hit=%v bypass=%s",
			proxyMeta.Mode, proxyMeta.PipelineID, proxyMeta.PipelineDurationMs, proxyMeta.CacheHit, proxyMeta.Bypass)
	}

	go func() {
		defer resp.Body.Close()
		defer close(eventCh)

		// 发送 ProxyClaw 元数据（如有）
		if proxyMeta != nil {
			select {
			case eventCh <- LLMStreamEvent{Type: StreamEventProxyMeta, ProxyMeta: proxyMeta}:
			case <-ctx.Done():
				return
			}
		}

		// 工具调用增量聚合：index -> {id, name, arguments}
		toolBuf := make(map[int]*toolCallAccum)
		var hasToolCall bool

		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 1024*1024), 1024*1024)

		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			data := strings.TrimPrefix(line, "data: ")
			if data == "[DONE]" {
				break
			}

			// 先尝试解析为 ProxyClaw 流水线元数据事件（{"_proxy_claw_meta":true,...}）
			if proxyMeta := tryParseProxyClawMetaEvent(data); proxyMeta != nil {
				b.logf("proxyclaw SSE meta: mode=%s pipeline=%s duration_ms=%d cache=%v",
					proxyMeta.Mode, proxyMeta.PipelineID, proxyMeta.PipelineDurationMs, proxyMeta.CacheHit)
				select {
				case eventCh <- LLMStreamEvent{Type: StreamEventProxyMeta, ProxyMeta: proxyMeta}:
				case <-ctx.Done():
					return
				}
				continue
			}

			// 先尝试解析为错误流（ProxyClaw 在流中返回错误时格式为 {"error":{...}}）
			// 仅匹配顶层 {"error":...} 结构，避免误匹配 tool_call 参数中的 "error" 字符串
			if strings.HasPrefix(strings.TrimSpace(data), `{"error"`) {
				var errChunk struct {
					Error *struct {
						Message string `json:"message"`
						Type    string `json:"type"`
					} `json:"error"`
				}
				if json.Unmarshal([]byte(data), &errChunk) == nil && errChunk.Error != nil {
					msg := errChunk.Error.Message
					if msg == "" {
						msg = "upstream stream error"
					}
					select {
					case eventCh <- LLMStreamEvent{Type: StreamEventError, Error: msg}:
					case <-ctx.Done():
						return
					}
					return
				}
			}

			var chunk openAIStreamChunk
			if err := json.Unmarshal([]byte(data), &chunk); err != nil {
				b.logf("SSE unmarshal error: %v, data=%s", err, data)
				continue
			}
			if len(chunk.Choices) == 0 {
				b.logf("SSE chunk with no choices: %s", data)
				continue
			}
			choice := chunk.Choices[0]
			b.logf("SSE choice: index=%d delta_content=%q delta_reasoning=%q tool_calls=%d finish_reason=%v",
				choice.Index, choice.Delta.Content, choice.Delta.ReasoningContent, 
				len(choice.Delta.ToolCalls), choice.FinishReason)

			// 推理内容增量（DeepSeek thinking 模式等）：累积后回传给后端，避免多轮 400
			if choice.Delta.ReasoningContent != "" {
				select {
				case eventCh <- LLMStreamEvent{Type: StreamEventText, ReasoningContent: choice.Delta.ReasoningContent}:
				case <-ctx.Done():
					return
				}
			}

			// 文本增量
			if choice.Delta.Content != "" {
				select {
				case eventCh <- LLMStreamEvent{Type: StreamEventText, Content: choice.Delta.Content}:
				case <-ctx.Done():
					return
				}
			}

			// 工具调用增量
			for _, tc := range choice.Delta.ToolCalls {
				hasToolCall = true
				acc, ok := toolBuf[tc.Index]
				if !ok {
					acc = &toolCallAccum{Index: tc.Index}
					toolBuf[tc.Index] = acc
				}
				// 本次的增量字段
				var deltaID, deltaType, deltaName, deltaArgs string
				if tc.ID != "" {
					acc.ID = tc.ID
					deltaID = tc.ID
				}
				if tc.Type != "" {
					acc.Type = tc.Type
					deltaType = tc.Type
				}
				if tc.Function.Name != "" {
					acc.Name = tc.Function.Name
					deltaName = tc.Function.Name
				}
				if tc.Function.Arguments != "" {
					acc.Arguments += tc.Function.Arguments
					deltaArgs = tc.Function.Arguments
				}
				// 推送增量（仅本次新增部分），与 mergeToolCallDelta 兼容
				select {
				case eventCh <- LLMStreamEvent{
					Type: StreamEventToolCall,
					ToolCall: &ToolCall{
						Index: acc.Index,
						ID:    deltaID,
						Type:  deltaType,
						Function: FunctionCall{
							Name:      deltaName,
							Arguments: deltaArgs,
						},
					},
				}:
				case <-ctx.Done():
					return
				}
			}

			// finish_reason=tool_calls 表示本轮工具调用完成
			if choice.FinishReason != nil {
				b.logf("SSE finish_reason=%s", *choice.FinishReason)
			}
		}

		if err := scanner.Err(); err != nil && err != io.EOF {
			b.logf("SSE scanner error: %v", err)
			select {
			case eventCh <- LLMStreamEvent{Type: StreamEventError, Error: err.Error()}:
			default:
			}
			return
		}

		b.logf("SSE stream done, hasToolCall=%v", hasToolCall)
		_ = hasToolCall
		select {
		case eventCh <- LLMStreamEvent{Type: StreamEventDone}:
		case <-ctx.Done():
		}
	}()

	return eventCh, nil
}

// toolCallAccum 工具调用增量累加器
type toolCallAccum struct {
	Index     int
	ID        string
	Type      string
	Name      string
	Arguments string
}

// openAIStreamChunk OpenAI 流式响应块
type openAIStreamChunk struct {
	Choices []struct {
		Index int `json:"index"`
		Delta struct {
			Role             string `json:"role"`
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
}

// convertLLMMessagesToOpenAI 将 LLMChatMessage 转换为 OpenAI 消息格式
func convertLLMMessagesToOpenAI(msgs []LLMChatMessage) []map[string]any {
	out := make([]map[string]any, 0, len(msgs))
	for _, m := range msgs {
		msg := map[string]any{
			"role":    m.Role,
			"content": m.Content,
		}
		// DeepSeek thinking 模式要求 assistant 消息回传 reasoning_content
		if m.ReasoningContent != "" {
			msg["reasoning_content"] = m.ReasoningContent
		}
		if len(m.ToolCalls) > 0 {
			tcs := make([]map[string]any, 0, len(m.ToolCalls))
			for _, tc := range m.ToolCalls {
				tcs = append(tcs, map[string]any{
					"id":   tc.ID,
					"type": "function",
					"function": map[string]any{
						"name":      tc.Function.Name,
						"arguments": tc.Function.Arguments,
					},
				})
			}
			msg["tool_calls"] = tcs
		}
		if m.ToolCallID != "" {
			msg["tool_call_id"] = m.ToolCallID
		}
		out = append(out, msg)
	}
	return out
}
