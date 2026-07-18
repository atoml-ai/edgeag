package handler

import (
	"encoding/json"
	"testing"
)

func TestAgentEventTurnZeroNotOmitted(t *testing.T) {
	evt := AgentEvent{
		Type:     "turn_start",
		Turn:     turnPtr(0),
		ToolName: "read_file",
	}
	b, err := json.Marshal(evt)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	turn, ok := m["turn"]
	if !ok {
		t.Fatalf("turn field omitted from JSON: %s", b)
	}
	if turn.(float64) != 0 {
		t.Fatalf("expected turn=0, got %v", turn)
	}
}

func TestAgentEventTurnAbsentWhenUnset(t *testing.T) {
	evt := AgentEvent{Type: "connected"}
	b, err := json.Marshal(evt)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["turn"]; ok {
		t.Fatalf("turn should be omitted when unset: %s", b)
	}
}

func TestAgentEventExitCodeMarshaled(t *testing.T) {
	code := 1
	evt := AgentEvent{Type: "tool_end", Turn: turnPtr(1), ExitCode: &code, IsError: false}
	b, err := json.Marshal(evt)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["exit_code"].(float64) != 1 {
		t.Fatalf("expected exit_code=1, got %v (%s)", m["exit_code"], b)
	}
	if _, ok := m["is_error"]; ok {
		t.Fatalf("is_error should be omitted when false: %s", b)
	}
}
