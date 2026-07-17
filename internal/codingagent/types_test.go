package codingagent

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRole(t *testing.T) {
	tests := []struct {
		role     Role
		expected string
	}{
		{RoleUser, "user"},
		{RoleAssistant, "assistant"},
		{RoleTool, "tool"},
		{RoleSystem, "system"},
	}

	for _, tt := range tests {
		t.Run(string(tt.role), func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.role))
		})
	}
}

func TestAgentMessage(t *testing.T) {
	msg := AgentMessage{
		Role:    RoleUser,
		Content: "Hello",
		ToolCalls: []ToolCall{
			{
				Index: 0,
				ID:    "call-1",
				Type:  "function",
				Function: FunctionCall{
					Name:      "read_file",
					Arguments: `{"path":"test.txt"}`,
				},
			},
		},
		ToolCallID:      "call-1",
		ReasoningContent: "thinking...",
		IsUI:            false,
	}

	assert.Equal(t, RoleUser, msg.Role)
	assert.Equal(t, "Hello", msg.Content)
	assert.Len(t, msg.ToolCalls, 1)
	assert.Equal(t, "call-1", msg.ToolCallID)
	assert.Equal(t, "thinking...", msg.ReasoningContent)
	assert.False(t, msg.IsUI)
}

func TestToolCall(t *testing.T) {
	call := ToolCall{
		Index: 0,
		ID:    "call-1",
		Type:  "function",
		Function: FunctionCall{
			Name:      "read_file",
			Arguments: `{"path":"test.txt"}`,
		},
	}

	assert.Equal(t, 0, call.Index)
	assert.Equal(t, "call-1", call.ID)
	assert.Equal(t, "function", call.Type)
	assert.Equal(t, "read_file", call.Function.Name)
	assert.Equal(t, `{"path":"test.txt"}`, call.Function.Arguments)
}

func TestAgentOptions(t *testing.T) {
	opts := AgentOptions{
		MaxTurns:      10,
		ToolExecution: "parallel",
		Model:         "gpt-4",
	}

	assert.Equal(t, 10, opts.MaxTurns)
	assert.Equal(t, "parallel", opts.ToolExecution)
	assert.Equal(t, "gpt-4", opts.Model)
}
