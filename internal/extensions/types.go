package extensions

import (
	"time"
)

// Extension 扩展接口
type Extension interface {
	// Name 扩展名称
	Name() string

	// Description 扩展描述
	Description() string

	// Version 版本号
	Version() string

	// Init 初始化扩展
	Init(config map[string]interface{}) error

	// GetTools 获取扩展提供的工具
	GetTools() []ToolInfo

	// GetCommands 获取扩展提供的命令
	GetCommands() []CommandInfo

	// OnEvent 事件处理
	OnEvent(event AgentEvent) error

	// Cleanup 清理资源
	Cleanup() error
}

// ToolInfo 工具信息
type ToolInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Parameters  string `json:"parameters,omitempty"`
}

// CommandInfo 命令信息
type CommandInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Usage       string `json:"usage,omitempty"`
}

// AgentEvent Agent 事件
type AgentEvent struct {
	Type      string      `json:"type"`
	Data      interface{} `json:"data,omitempty"`
	Timestamp time.Time   `json:"timestamp"`
}

// Event types
const (
	EventAgentStart    = "agent_start"
	EventAgentEnd      = "agent_end"
	EventTurnStart     = "turn_start"
	EventTurnEnd       = "turn_end"
	EventMessageStart  = "message_start"
	EventMessageUpdate = "message_update"
	EventMessageEnd    = "message_end"
	EventToolStart     = "tool_start"
	EventToolEnd       = "tool_end"
)
