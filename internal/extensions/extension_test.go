package extensions

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// MockExtension 模拟扩展
type MockExtension struct {
	name        string
	version     string
	initialized bool
	cleaned     bool
}

func NewMockExtension(name, version string) *MockExtension {
	return &MockExtension{
		name:    name,
		version: version,
	}
}

func (e *MockExtension) Name() string        { return e.name }
func (e *MockExtension) Description() string { return "Mock extension" }
func (e *MockExtension) Version() string     { return e.version }

func (e *MockExtension) Init(config map[string]interface{}) error {
	e.initialized = true
	return nil
}

func (e *MockExtension) GetTools() []ToolInfo {
	return []ToolInfo{
		{Name: "mock_tool", Description: "A mock tool"},
	}
}

func (e *MockExtension) GetCommands() []CommandInfo {
	return []CommandInfo{
		{Name: "mock_cmd", Description: "A mock command"},
	}
}

func (e *MockExtension) OnEvent(event AgentEvent) error {
	return nil
}

func (e *MockExtension) Cleanup() error {
	e.cleaned = true
	return nil
}

func TestExtension(t *testing.T) {
	ext := NewMockExtension("test-extension", "1.0.0")

	assert.Equal(t, "test-extension", ext.Name())
	assert.Equal(t, "1.0.0", ext.Version())
	assert.Equal(t, "Mock extension", ext.Description())

	err := ext.Init(nil)
	assert.NoError(t, err)
	assert.True(t, ext.initialized)

	tools := ext.GetTools()
	assert.Len(t, tools, 1)
	assert.Equal(t, "mock_tool", tools[0].Name)

	commands := ext.GetCommands()
	assert.Len(t, commands, 1)
	assert.Equal(t, "mock_cmd", commands[0].Name)

	event := AgentEvent{
		Type:      EventAgentStart,
		Timestamp: time.Now(),
	}
	err = ext.OnEvent(event)
	assert.NoError(t, err)

	err = ext.Cleanup()
	assert.NoError(t, err)
	assert.True(t, ext.cleaned)
}

func TestRegistry(t *testing.T) {
	registry := NewRegistry()

	ext1 := NewMockExtension("ext1", "1.0.0")
	ext2 := NewMockExtension("ext2", "2.0.0")

	err := registry.Register(ext1)
	assert.NoError(t, err)

	err = registry.Register(ext2)
	assert.NoError(t, err)

	// 测试重复注册
	err = registry.Register(ext1)
	assert.Error(t, err)

	// 测试获取
	retrieved, err := registry.Get("ext1")
	assert.NoError(t, err)
	assert.Equal(t, "ext1", retrieved.Name())

	// 测试获取不存在的扩展
	_, err = registry.Get("nonexistent")
	assert.Error(t, err)

	// 测试列出
	extensions := registry.List()
	assert.Len(t, extensions, 2)

	// 测试注销
	err = registry.Unregister("ext1")
	assert.NoError(t, err)

	extensions = registry.List()
	assert.Len(t, extensions, 1)

	// 测试注销不存在的扩展
	err = registry.Unregister("nonexistent")
	assert.Error(t, err)

	// 测试发送事件
	event := AgentEvent{
		Type:      EventAgentStart,
		Timestamp: time.Now(),
	}
	err = registry.EmitEvent(event)
	assert.NoError(t, err)

	// 测试清理
	err = registry.Cleanup()
	assert.NoError(t, err)

	extensions = registry.List()
	assert.Len(t, extensions, 0)
}

func TestLoader(t *testing.T) {
	loader := NewLoader([]string{"~/.edgeag/extensions/"})

	_, err := loader.Get("nonexistent")
	assert.Error(t, err)

	extensions := loader.List()
	assert.Len(t, extensions, 0)
}

func TestExtensionTypes(t *testing.T) {
	toolInfo := ToolInfo{
		Name:        "test_tool",
		Description: "A test tool",
		Parameters:  `{"param1": "value1"}`,
	}

	assert.Equal(t, "test_tool", toolInfo.Name)
	assert.Equal(t, "A test tool", toolInfo.Description)
	assert.Equal(t, `{"param1": "value1"}`, toolInfo.Parameters)

	cmdInfo := CommandInfo{
		Name:        "test_cmd",
		Description: "A test command",
		Usage:       "/test_cmd [args]",
	}

	assert.Equal(t, "test_cmd", cmdInfo.Name)
	assert.Equal(t, "A test command", cmdInfo.Description)
	assert.Equal(t, "/test_cmd [args]", cmdInfo.Usage)
}

func TestAgentEventTypes(t *testing.T) {
	tests := []struct {
		event    string
		expected string
	}{
		{EventAgentStart, "agent_start"},
		{EventAgentEnd, "agent_end"},
		{EventToolStart, "tool_start"},
		{EventToolEnd, "tool_end"},
	}

	for _, tt := range tests {
		t.Run(tt.event, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.event)
		})
	}
}

func TestRegistryConcurrent(t *testing.T) {
	registry := NewRegistry()

	// 并发注册
	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func(i int) {
			ext := NewMockExtension("ext"+string(rune('a'+i)), "1.0.0")
			_ = registry.Register(ext)
			done <- true
		}(i)
	}

	for i := 0; i < 10; i++ {
		<-done
	}

	// 验证注册
	extensions := registry.List()
	assert.GreaterOrEqual(t, len(extensions), 1)
}
