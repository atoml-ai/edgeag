package codingagent

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMustDeliverEvent(t *testing.T) {
	tests := []struct {
		event    EventType
		expected bool
	}{
		{EventAgentStart, true},
		{EventAgentEnd, true},
		{EventTurnStart, true},
		{EventTurnEnd, true},
		{EventToolExecutionStart, true},
		{EventToolExecutionEnd, true},
		{EventToolPermissionRequest, true},
		{EventToolPermissionDenied, true},
		{EventMessageStart, false},
		{EventMessageUpdate, false},
		{EventMessageEnd, false},
		{EventError, false},
	}

	for _, tt := range tests {
		t.Run(string(tt.event), func(t *testing.T) {
			result := MustDeliverEvent(tt.event)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestAgentEvent(t *testing.T) {
	evt := AgentEvent{
		Type:    EventAgentStart,
		Message: &AgentMessage{Role: "user", Content: "Hello"},
		ToolCall: &ToolCallInfo{
			ID:       "test-1",
			ToolName: "read_file",
			Input:    "{}",
		},
		ToolResult: &ToolResultInfo{
			ID:      "test-1",
			Content: "result",
			IsError: false,
		},
		RouteInfo: &RouteInfo{
			Backend: "openai",
			Model:   "gpt-4",
			Mode:    "chat",
		},
	}

	assert.Equal(t, EventAgentStart, evt.Type)
	assert.NotNil(t, evt.Message)
	assert.NotNil(t, evt.ToolCall)
	assert.NotNil(t, evt.ToolResult)
	assert.NotNil(t, evt.RouteInfo)
}
