package codingagent

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"
)

type slowReadTool struct {
	name    string
	delay   time.Duration
	running *int32
	peak    *int32
}

func (t *slowReadTool) Name() string                 { return t.name }
func (t *slowReadTool) Description() string          { return "slow read-only" }
func (t *slowReadTool) IsReadOnly() bool             { return true }
func (t *slowReadTool) ParamSchema() map[string]any  { return map[string]any{} }
func (t *slowReadTool) Execute(ctx context.Context, params map[string]any) (*ToolResult, error) {
	cur := atomic.AddInt32(t.running, 1)
	for {
		p := atomic.LoadInt32(t.peak)
		if cur <= p || atomic.CompareAndSwapInt32(t.peak, p, cur) {
			break
		}
	}
	time.Sleep(t.delay)
	atomic.AddInt32(t.running, -1)
	return &ToolResult{Content: "ok:" + t.name}, nil
}

type multiToolBackend struct {
	calls []ToolCall
}

func (m *multiToolBackend) ID() string   { return "multi" }
func (m *multiToolBackend) Name() string { return "multi" }
func (m *multiToolBackend) ChatCompletion(ctx context.Context, req *LLMChatRequest) (<-chan LLMStreamEvent, error) {
	ch := make(chan LLMStreamEvent, 16)
	go func() {
		defer close(ch)
		for i, tc := range m.calls {
			tc := tc
			tc.Index = i
			ch <- LLMStreamEvent{Type: StreamEventToolCall, ToolCall: &tc}
		}
		ch <- LLMStreamEvent{Type: StreamEventDone}
	}()
	return ch, nil
}

func TestAgent_ParallelReadOnlyTools(t *testing.T) {
	var running, peak int32
	reg := NewToolRegistry()
	reg.Register(&slowReadTool{name: "list_dir", delay: 80 * time.Millisecond, running: &running, peak: &peak})
	reg.Register(&slowReadTool{name: "read_file", delay: 80 * time.Millisecond, running: &running, peak: &peak})
	reg.Register(&slowReadTool{name: "glob", delay: 80 * time.Millisecond, running: &running, peak: &peak})

	args, _ := json.Marshal(map[string]string{"path": "."})
	backend := &multiToolBackend{calls: []ToolCall{
		{ID: "1", Type: "function", Function: FunctionCall{Name: "list_dir", Arguments: string(args)}},
		{ID: "2", Type: "function", Function: FunctionCall{Name: "read_file", Arguments: string(args)}},
		{ID: "3", Type: "function", Function: FunctionCall{Name: "glob", Arguments: string(args)}},
	}}

	agent := NewAgent(backend, reg, AgentOptions{
		MaxTurns:      1,
		ToolExecution: "parallel",
		MaxParallel:   3,
	}, nil, &RuntimeConfig{Timeout: 10 * time.Second})

	start := time.Now()
	err := agent.Prompt(context.Background(), "scan")
	elapsed := time.Since(start)
	if err != nil {
		// MaxTurns=1 with tools may end after one tool round without final text — still ok if tools ran
		t.Logf("prompt err (may be max turns): %v", err)
	}
	if atomic.LoadInt32(&peak) < 2 {
		t.Fatalf("expected parallel peak concurrency >=2, got %d (elapsed=%s)", peak, elapsed)
	}
	if elapsed > 200*time.Millisecond {
		// 3*80ms sequential ~240ms; parallel should be closer to 80-160ms
		t.Logf("elapsed=%s peak=%d (informational)", elapsed, peak)
	}
}

func TestAgent_SequentialWhenMixedWrite(t *testing.T) {
	var running, peak int32
	reg := NewToolRegistry()
	reg.Register(&slowReadTool{name: "list_dir", delay: 40 * time.Millisecond, running: &running, peak: &peak})
	write := &MockTool{name: "write_file", description: "w"}
	// override IsReadOnly via wrapper
	reg.Register(&writeFileTool{delay: 40 * time.Millisecond, running: &running, peak: &peak})
	_ = write

	args, _ := json.Marshal(map[string]string{"path": "a"})
	backend := &multiToolBackend{calls: []ToolCall{
		{ID: "1", Type: "function", Function: FunctionCall{Name: "list_dir", Arguments: string(args)}},
		{ID: "2", Type: "function", Function: FunctionCall{Name: "write_file", Arguments: string(args)}},
	}}

	agent := NewAgent(backend, reg, AgentOptions{
		MaxTurns:      1,
		ToolExecution: "parallel",
		MaxParallel:   3,
	}, NewPermissionPolicy(nil), &RuntimeConfig{Timeout: 10 * time.Second})
	agent.SetAutoDeny(false)

	_ = agent.Prompt(context.Background(), "mix")
	if atomic.LoadInt32(&peak) > 1 {
		t.Fatalf("mixed write batch must stay sequential, peak=%d", peak)
	}
}

type writeFileTool struct {
	delay   time.Duration
	running *int32
	peak    *int32
}

func (t *writeFileTool) Name() string                { return "write_file" }
func (t *writeFileTool) Description() string         { return "write" }
func (t *writeFileTool) IsReadOnly() bool            { return false }
func (t *writeFileTool) ParamSchema() map[string]any { return map[string]any{} }
func (t *writeFileTool) Execute(ctx context.Context, params map[string]any) (*ToolResult, error) {
	cur := atomic.AddInt32(t.running, 1)
	for {
		p := atomic.LoadInt32(t.peak)
		if cur <= p || atomic.CompareAndSwapInt32(t.peak, p, cur) {
			break
		}
	}
	time.Sleep(t.delay)
	atomic.AddInt32(t.running, -1)
	return &ToolResult{Content: "written"}, nil
}
