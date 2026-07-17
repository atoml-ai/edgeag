package codingagent

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// MockLLMBackend 模拟LLM后端
type MockLLMBackend struct {
	id   string
	name string
}

func (m *MockLLMBackend) ID() string   { return m.id }
func (m *MockLLMBackend) Name() string { return m.name }

func (m *MockLLMBackend) ChatCompletion(ctx context.Context, req *LLMChatRequest) (<-chan LLMStreamEvent, error) {
	eventCh := make(chan LLMStreamEvent, 32)
	go func() {
		defer close(eventCh)
		eventCh <- LLMStreamEvent{
			Type:    StreamEventText,
			Content: "Hello, I'm PC Agent!",
		}
		eventCh <- LLMStreamEvent{
			Type: StreamEventDone,
		}
	}()
	return eventCh, nil
}

// MockTool 模拟工具
type MockTool struct {
	name        string
	description string
}

func (t *MockTool) Name() string        { return t.name }
func (t *MockTool) Description() string { return t.description }

func (t *MockTool) Execute(ctx context.Context, params map[string]any) (*ToolResult, error) {
	return &ToolResult{
		Content: "Tool executed successfully",
	}, nil
}

func (t *MockTool) IsReadOnly() bool    { return true }
func (t *MockTool) ParamSchema() map[string]any { return nil }

func TestNewAgent(t *testing.T) {
	backend := &MockLLMBackend{id: "test", name: "Test"}
	registry := NewToolRegistry()
	opts := AgentOptions{MaxTurns: 10}
	policy := NewPermissionPolicy([]string{"write_file", "bash"})
	runtime := &RuntimeConfig{Timeout: 30 * time.Second}

	agent := NewAgent(backend, registry, opts, policy, runtime)

	assert.NotNil(t, agent)
	assert.Equal(t, "test", agent.providerID)
	assert.Equal(t, "Test", agent.providerName)
	assert.Equal(t, 10, agent.options.MaxTurns)
	assert.NotNil(t, agent.hook)
	assert.NotNil(t, agent.runtime)
}

func TestAgent_Subscribe(t *testing.T) {
	backend := &MockLLMBackend{id: "test", name: "Test"}
	registry := NewToolRegistry()
	opts := AgentOptions{MaxTurns: 10}

	agent := NewAgent(backend, registry, opts, nil, nil)

	ch := agent.Subscribe()
	assert.NotNil(t, ch)

	go func() {
		agent.emit(AgentEvent{Type: EventAgentStart})
	}()

	select {
	case evt := <-ch:
		assert.Equal(t, EventAgentStart, evt.Type)
	case <-time.After(100 * time.Millisecond):
		t.Fatal("Timeout waiting for event")
	}

	agent.Unsubscribe(ch)
}

func TestAgent_SetAutoDeny(t *testing.T) {
	backend := &MockLLMBackend{id: "test", name: "Test"}
	registry := NewToolRegistry()
	opts := AgentOptions{MaxTurns: 10}
	policy := NewPermissionPolicy([]string{"write_file", "bash"})

	agent := NewAgent(backend, registry, opts, policy, nil)

	agent.SetAutoDeny(true)
	assert.True(t, agent.hook.autoDeny)

	agent.SetAutoDeny(false)
	assert.False(t, agent.hook.autoDeny)
}

func TestAgent_Prompt(t *testing.T) {
	backend := &MockLLMBackend{id: "test", name: "Test"}
	registry := NewToolRegistry()
	opts := AgentOptions{MaxTurns: 10}

	agent := NewAgent(backend, registry, opts, nil, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := agent.Prompt(ctx, "Hello")
	assert.NoError(t, err)
	assert.True(t, agent.systemPromptInited)
	assert.Greater(t, len(agent.messages), 0)
}

func TestAgent_Clear(t *testing.T) {
	backend := &MockLLMBackend{id: "test", name: "Test"}
	registry := NewToolRegistry()
	opts := AgentOptions{MaxTurns: 10}
	policy := NewPermissionPolicy([]string{"write_file"})

	agent := NewAgent(backend, registry, opts, policy, nil)

	ctx := context.Background()
	_ = agent.Prompt(ctx, "Hello")
	assert.Greater(t, len(agent.messages), 0)

	agent.Clear()
	assert.Equal(t, 0, len(agent.messages))
	assert.False(t, agent.systemPromptInited)
}

func TestAgent_SetModel(t *testing.T) {
	backend := &MockLLMBackend{id: "test", name: "Test"}
	registry := NewToolRegistry()
	opts := AgentOptions{MaxTurns: 10, Model: "gpt-4"}

	agent := NewAgent(backend, registry, opts, nil, nil)
	assert.Equal(t, "gpt-4", agent.Model())

	agent.SetModel("gpt-3.5")
	assert.Equal(t, "gpt-3.5", agent.Model())
}

func TestToolRegistry(t *testing.T) {
	reg := NewToolRegistry()
	tool := &MockTool{name: "test_tool", description: "A test tool"}
	reg.(*toolRegistry).Register(tool)

	assert.Equal(t, tool, reg.GetTool("test_tool"))
	assert.Equal(t, 1, len(reg.ListTools()))
	assert.True(t, reg.IsReadOnlyTool("test_tool"))
	assert.False(t, reg.IsReadOnlyTool("nonexistent"))
}
