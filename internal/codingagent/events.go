package codingagent

// EventType 事件类型
type EventType string

const (
	EventAgentStart           EventType = "agent_start"
	EventAgentEnd             EventType = "agent_end"
	EventTurnStart            EventType = "turn_start"
	EventTurnEnd              EventType = "turn_end"
	EventMessageStart         EventType = "message_start"
	EventMessageUpdate        EventType = "message_update"
	EventMessageEnd           EventType = "message_end"
	EventToolExecutionStart   EventType = "tool_execution_start"
	EventToolExecutionEnd     EventType = "tool_execution_end"
	EventToolPermissionRequest EventType = "tool_permission_request"
	EventToolPermissionDenied EventType = "tool_permission_denied"
	EventError                EventType = "error"
	EventLog                  EventType = "log"
	EventProxyMeta            EventType = "proxy_meta"
)

// AgentEvent 代理事件
type AgentEvent struct {
	Type       EventType           `json:"type"`
	Message    *AgentMessage       `json:"message,omitempty"`
	ToolCall   *ToolCallInfo       `json:"tool_call,omitempty"`
	ToolResult *ToolResultInfo     `json:"tool_result,omitempty"`
	Error      string              `json:"error,omitempty"`
	RouteInfo  *RouteInfo          `json:"route_info,omitempty"`
	ProxyMeta  *ProxyExecutionMeta `json:"proxy_meta,omitempty"`
}

// ProxyExecutionMeta ProxyClaw 流水线执行元数据
// 从 ProxyClaw 响应头/SSE 元数据事件提取，标准 LLM 后端不填充此字段。
type ProxyExecutionMeta struct {
	Mode              string   `json:"mode,omitempty"`
	PipelineID        string   `json:"pipeline_id,omitempty"`
	PipelineExecuted  bool     `json:"pipeline_executed"`
	PipelineDurationMs int64  `json:"pipeline_duration_ms,omitempty"`
	BackendID         string   `json:"backend_id,omitempty"`
	ExecutorModel     string   `json:"executor_model,omitempty"`
	AuditorModel      string   `json:"auditor_model,omitempty"`
	OptimizerModel    string   `json:"optimizer_model,omitempty"`
	CacheHit          bool     `json:"cache_hit"`
	Bypass            string   `json:"bypass,omitempty"`
	BypassReason      string   `json:"bypass_reason,omitempty"`
	AuditPassed       *bool    `json:"audit_passed,omitempty"`
	AuditScore        *float64 `json:"audit_score,omitempty"`
	SelectedRoute     string   `json:"selected_route,omitempty"`
	RoutingStrategy   string   `json:"routing_strategy,omitempty"`
	LastNode          string            `json:"last_node,omitempty"`
	NodeResults       []NodeResultInfo  `json:"node_results,omitempty"`
}

// NodeResultInfo 流水线单个节点的执行摘要信息
type NodeResultInfo struct {
	NodeID     string `json:"node_id"`
	NodeType   string `json:"type"`
	Model      string `json:"model,omitempty"`
	Success    bool   `json:"success"`
	DurationMs int64  `json:"duration_ms"`
	Tokens     int    `json:"tokens,omitempty"`
}

// RouteInfo 路由信息
type RouteInfo struct {
	Backend  string `json:"backend"`
	Model    string `json:"model"`
	Mode     string `json:"mode"`
	Category string `json:"category"`
	Reason   string `json:"reason"`
}

// ToolCallInfo 工具调用信息
type ToolCallInfo struct {
	ID       string `json:"id"`
	ToolName string `json:"tool_name"`
	Input    string `json:"input"`
}

// ToolResultInfo 工具结果信息
type ToolResultInfo struct {
	ID       string `json:"id"`
	ToolName string `json:"tool_name"`
	Content  string `json:"content"`
	IsError  bool   `json:"is_error"`
}

// MustDeliverEvent 判断事件是否必须投递
func MustDeliverEvent(t EventType) bool {
	switch t {
	case EventAgentStart, EventAgentEnd,
		EventTurnStart, EventTurnEnd,
		EventToolExecutionStart, EventToolExecutionEnd,
		EventToolPermissionRequest, EventToolPermissionDenied,
		EventProxyMeta:
		return true
	default:
		return false
	}
}