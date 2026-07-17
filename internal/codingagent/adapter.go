package codingagent

import (
	"context"
	"fmt"
	"time"
)

// AgentEngineAdapter Agent引擎适配器
// 将现有的codingagent.Agent适配为AgentEngine接口
type AgentEngineAdapter struct {
	agent *Agent
}

// NewAgentEngineAdapter 创建Agent引擎适配器
func NewAgentEngineAdapter(agent *Agent) *AgentEngineAdapter {
	return &AgentEngineAdapter{
		agent: agent,
	}
}

// AdapterAgentRequest Agent请求（适配器专用）
type AdapterAgentRequest struct {
	RequestID  string            `json:"request_id"`
	Messages   []AdapterMessage  `json:"messages"`
	Model      string            `json:"model,omitempty"`
	Tools      []AdapterToolDef  `json:"tools,omitempty"`
	ToolChoice string            `json:"tool_choice,omitempty"`
	PipelineID string            `json:"pipeline_id,omitempty"`
	Scene      string            `json:"scene,omitempty"`
	UserID     string            `json:"user_id,omitempty"`
	SessionID  string            `json:"session_id,omitempty"`
	MaxTurns   int               `json:"max_turns,omitempty"`
	Timeout    int               `json:"timeout,omitempty"`
}

// AdapterMessage 对话消息（适配器专用）
type AdapterMessage struct {
	Role      string            `json:"role"`
	Content   string            `json:"content,omitempty"`
	ToolCalls []AdapterToolCall `json:"tool_calls,omitempty"`
}

// AdapterToolCall 工具调用信息（适配器专用）
type AdapterToolCall struct {
	ID       string             `json:"id"`
	Type     string             `json:"type"`
	Function AdapterFunctionCall `json:"function"`
}

// AdapterFunctionCall 函数调用信息（适配器专用）
type AdapterFunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// AdapterToolDef 工具定义（适配器专用）
type AdapterToolDef struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
	IsReadOnly  bool                   `json:"is_read_only,omitempty"`
}

// AdapterAgentEvent Agent事件（适配器专用）
type AdapterAgentEvent struct {
	Type      string      `json:"type"`
	RequestID string      `json:"request_id"`
	Timestamp time.Time   `json:"timestamp"`
	Data      interface{} `json:"data"`
}

// AdapterEventData 事件数据（适配器专用）
type AdapterEventData struct {
	Message    *AgentMessage       `json:"message,omitempty"`
	ToolCall   *ToolCallInfo       `json:"tool_call,omitempty"`
	ToolResult *ToolResultInfo     `json:"tool_result,omitempty"`
	Error      string              `json:"error,omitempty"`
	RouteInfo  *RouteInfo          `json:"route_info,omitempty"`
	ProxyMeta  *ProxyExecutionMeta `json:"proxy_meta,omitempty"`
}

// Run 执行Agent循环
func (a *AgentEngineAdapter) Run(ctx context.Context, req *AdapterAgentRequest) (<-chan AdapterAgentEvent, error) {
	if req == nil {
		return nil, fmt.Errorf("request cannot be nil")
	}

	if a.agent == nil {
		return nil, fmt.Errorf("agent is nil")
	}

	eventChan := make(chan AdapterAgentEvent, 256)

	if req.Model != "" {
		a.agent.SetModel(req.Model)
	}

	if req.MaxTurns > 0 {
		a.agent.mu.Lock()
		a.agent.options.MaxTurns = req.MaxTurns
		a.agent.mu.Unlock()
	}

	history := convertAdapterMessages(req.Messages)
	input := extractUserInput(req.Messages)
	a.agent.LoadMessages(history)

	agentEvents := a.agent.Subscribe()

	go func() {
		defer close(eventChan)
		defer a.agent.Unsubscribe(agentEvents)

		eventChan <- AdapterAgentEvent{
			Type:      string(EventAgentStart),
			RequestID: req.RequestID,
			Timestamp: time.Now(),
		}

		done := make(chan error, 1)
		go func() {
			done <- a.agent.Prompt(ctx, input)
		}()

		for {
			select {
			case evt, ok := <-agentEvents:
				if !ok {
					return
				}
				adapterEvent := convertAgentEvent(evt, req.RequestID)
				select {
				case eventChan <- adapterEvent:
				default:
				}
				if evt.Type == EventAgentEnd {
					return
				}
			case err := <-done:
				if err != nil {
					eventChan <- AdapterAgentEvent{
						Type:      string(EventError),
						RequestID: req.RequestID,
						Timestamp: time.Now(),
						Data: AdapterEventData{
							Error: err.Error(),
						},
					}
				}
				eventChan <- AdapterAgentEvent{
					Type:      string(EventAgentEnd),
					RequestID: req.RequestID,
					Timestamp: time.Now(),
				}
				return
			}
		}
	}()

	return eventChan, nil
}

// Cancel 取消执行
func (a *AgentEngineAdapter) Cancel(requestID string) error {
	return nil
}

// GetTools 获取可用工具列表
func (a *AgentEngineAdapter) GetTools() []AdapterToolDef {
	return []AdapterToolDef{}
}

// RegisterTool 动态注册工具
func (a *AgentEngineAdapter) RegisterTool(tool AdapterToolDef) error {
	return nil
}

// UnregisterTool 注销工具
func (a *AgentEngineAdapter) UnregisterTool(toolName string) error {
	return nil
}

// convertAdapterMessages 转换适配器消息为Agent消息
func convertAdapterMessages(msgs []AdapterMessage) []*AgentMessage {
	if len(msgs) == 0 {
		return nil
	}

	result := make([]*AgentMessage, 0, len(msgs))
	for _, m := range msgs {
		agentMsg := &AgentMessage{
			Role:    Role(m.Role),
			Content: m.Content,
		}
		if len(m.ToolCalls) > 0 {
			agentMsg.ToolCalls = make([]ToolCall, len(m.ToolCalls))
			for i, tc := range m.ToolCalls {
				agentMsg.ToolCalls[i] = ToolCall{
					ID:   tc.ID,
					Type: tc.Type,
					Function: FunctionCall{
						Name:      tc.Function.Name,
						Arguments: tc.Function.Arguments,
					},
				}
			}
		}
		result = append(result, agentMsg)
	}
	return result
}

// extractUserInput 从消息中提取用户输入
func extractUserInput(msgs []AdapterMessage) string {
	var parts []string
	for _, m := range msgs {
		if m.Role == "user" && m.Content != "" {
			parts = append(parts, m.Content)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}

// convertAgentEvent 转换Agent事件为适配器事件
func convertAgentEvent(evt AgentEvent, requestID string) AdapterAgentEvent {
	return AdapterAgentEvent{
		Type:      string(evt.Type),
		RequestID: requestID,
		Timestamp: time.Now(),
		Data: AdapterEventData{
			Message:    evt.Message,
			ToolCall:   evt.ToolCall,
			ToolResult: evt.ToolResult,
			Error:      evt.Error,
			RouteInfo:  evt.RouteInfo,
			ProxyMeta:  evt.ProxyMeta,
		},
	}
}