package codingagent

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestAgent_SetWorkspaceContext(t *testing.T) {
	backend := &MockLLMBackend{id: "test", name: "Test"}
	registry := NewToolRegistry()
	opts := AgentOptions{MaxTurns: 10}

	agent := NewAgent(backend, registry, opts, nil, nil)

	ctx := &WorkspaceContext{
		Path:      "/tmp/test",
		Name:      "test",
		GitBranch: "main",
	}

	agent.SetWorkspaceContext(ctx)
	assert.Equal(t, ctx, agent.workspaceContext)
}

func TestAgent_ConfirmChannel(t *testing.T) {
	backend := &MockLLMBackend{id: "test", name: "Test"}
	registry := NewToolRegistry()
	opts := AgentOptions{MaxTurns: 10}
	policy := NewPermissionPolicy([]string{"write_file"})

	agent := NewAgent(backend, registry, opts, policy, nil)

	ch := agent.ConfirmChannel()
	assert.NotNil(t, ch)
}

func TestAgent_ConfirmChannel_Nil(t *testing.T) {
	backend := &MockLLMBackend{id: "test", name: "Test"}
	registry := NewToolRegistry()
	opts := AgentOptions{MaxTurns: 10}

	agent := NewAgent(backend, registry, opts, nil, nil)

	ch := agent.ConfirmChannel()
	assert.Nil(t, ch)
}

func TestAgent_ResultChannel(t *testing.T) {
	backend := &MockLLMBackend{id: "test", name: "Test"}
	registry := NewToolRegistry()
	opts := AgentOptions{MaxTurns: 10}
	policy := NewPermissionPolicy([]string{"write_file"})

	agent := NewAgent(backend, registry, opts, policy, nil)

	ch := agent.ResultChannel()
	assert.NotNil(t, ch)
}

func TestAgent_ResultChannel_Nil(t *testing.T) {
	backend := &MockLLMBackend{id: "test", name: "Test"}
	registry := NewToolRegistry()
	opts := AgentOptions{MaxTurns: 10}

	agent := NewAgent(backend, registry, opts, nil, nil)

	ch := agent.ResultChannel()
	assert.Nil(t, ch)
}

func TestAgent_SubmitConfirmResult(t *testing.T) {
	backend := &MockLLMBackend{id: "test", name: "Test"}
	registry := NewToolRegistry()
	opts := AgentOptions{MaxTurns: 10}
	policy := NewPermissionPolicy([]string{"write_file"})

	agent := NewAgent(backend, registry, opts, policy, nil)

	// 先发送确认请求
	go func() {
		info := ToolCallInfo{
			ID:       "test-1",
			ToolName: "write_file",
			Input:    "{}",
		}
		agent.hook.BeforeToolCall(info)
	}()

	// 等待请求发送
	time.Sleep(20 * time.Millisecond)

	result := ConfirmResult{
		ID:       "test-1",
		Approved: true,
	}

	// 发送结果
	agent.SubmitConfirmResult(result)

	// 等待处理
	time.Sleep(20 * time.Millisecond)
}

func TestAgent_SubmitConfirmResult_Nil(t *testing.T) {
	backend := &MockLLMBackend{id: "test", name: "Test"}
	registry := NewToolRegistry()
	opts := AgentOptions{MaxTurns: 10}

	agent := NewAgent(backend, registry, opts, nil, nil)

	result := ConfirmResult{
		ID:       "test-1",
		Approved: true,
	}

	// 不应该 panic
	agent.SubmitConfirmResult(result)
}

func TestAgent_MessageCount(t *testing.T) {
	backend := &MockLLMBackend{id: "test", name: "Test"}
	registry := NewToolRegistry()
	opts := AgentOptions{MaxTurns: 10}

	agent := NewAgent(backend, registry, opts, nil, nil)

	assert.Equal(t, 0, agent.MessageCount())

	// 添加消息
	agent.messages = append(agent.messages, &AgentMessage{Role: RoleUser, Content: "Hello"})
	assert.Equal(t, 1, agent.MessageCount())

	agent.messages = append(agent.messages, &AgentMessage{Role: RoleAssistant, Content: "Hi"})
	assert.Equal(t, 2, agent.MessageCount())
}

func TestAgent_BuildWorkspaceContextInfo(t *testing.T) {
	backend := &MockLLMBackend{id: "test", name: "Test"}
	registry := NewToolRegistry()
	opts := AgentOptions{MaxTurns: 10}

	agent := NewAgent(backend, registry, opts, nil, nil)

	// 测试没有工作目录上下文
	info := agent.buildWorkspaceContextInfo(nil)
	assert.Equal(t, "", info)

	// 测试有工作目录上下文
	ctx := &WorkspaceContext{
		Path:      "/tmp/test",
		Name:      "test",
		GitBranch: "main",
		Files:     []string{"file1.txt", "file2.txt"},
	}

	info = agent.buildWorkspaceContextInfo(ctx)
	assert.Contains(t, info, "test")
	assert.Contains(t, info, "main")
}

func TestAgent_TransformContext(t *testing.T) {
	backend := &MockLLMBackend{id: "test", name: "Test"}
	registry := NewToolRegistry()
	opts := AgentOptions{MaxTurns: 10}

	agent := NewAgent(backend, registry, opts, nil, nil)

	messages := []*AgentMessage{
		{Role: RoleUser, Content: "Hello"},
		{Role: RoleAssistant, Content: "Hi there!"},
		{Role: RoleUser, Content: "How are you?"},
		{Role: RoleAssistant, Content: "I'm doing well, thanks!"},
	}

	result := agent.TransformContext(messages)
	assert.NotNil(t, result)
	assert.GreaterOrEqual(t, len(result), 2)
}

func TestContextCompression_EstimateTokens(t *testing.T) {
	// 测试空字符串
	tokens := EstimateTokens("")
	assert.Equal(t, 0, tokens)

	// 测试普通文本
	tokens = EstimateTokens("Hello, world!")
	assert.Greater(t, tokens, 0)
}

func TestContextCompression_SplitIntoRounds(t *testing.T) {
	messages := []*AgentMessage{
		{Role: RoleUser, Content: "Hello"},
		{Role: RoleAssistant, Content: "Hi there!"},
		{Role: RoleUser, Content: "How are you?"},
		{Role: RoleAssistant, Content: "I'm doing well, thanks!"},
	}

	rounds := splitIntoRounds(messages)
	assert.Greater(t, len(rounds), 0)
}

func TestWorkspaceContext(t *testing.T) {
	ctx := &WorkspaceContext{
		Path:        "/tmp/test",
		Name:        "test",
		Description: "Test workspace",
		Files:       []string{"file1.txt", "file2.txt"},
		GitBranch:   "main",
		GitDirty:    true,
	}

	assert.Equal(t, "/tmp/test", ctx.Path)
	assert.Equal(t, "test", ctx.Name)
	assert.Equal(t, "Test workspace", ctx.Description)
	assert.Len(t, ctx.Files, 2)
	assert.Equal(t, "main", ctx.GitBranch)
	assert.True(t, ctx.GitDirty)
}
