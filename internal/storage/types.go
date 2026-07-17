package storage

import (
	"time"
)

// Session 会话
type Session struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Model       string    `json:"model"`
	MaxTurns    int       `json:"max_turns"`
	Metadata    string    `json:"metadata,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Message 消息
type Message struct {
	ID              int64     `json:"id"`
	SessionID       string    `json:"session_id"`
	Role            string    `json:"role"`
	Content         string    `json:"content,omitempty"`
	ToolCalls       string    `json:"tool_calls,omitempty"`
	ReasoningContent string   `json:"reasoning_content,omitempty"`
	Timestamp       time.Time `json:"timestamp"`
}

// ToolConfig 工具配置
type ToolConfig struct {
	ID        int64     `json:"id"`
	SessionID string    `json:"session_id"`
	ToolName  string    `json:"tool_name"`
	Enabled   bool      `json:"enabled"`
	Config    string    `json:"config,omitempty"`
}

// AppConfig 应用配置
type AppConfig struct {
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}
