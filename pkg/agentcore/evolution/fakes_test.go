package evolution

import (
	"context"
	"errors"
	"sync"
)

// fakeSurface 可编程的宿主工具面：按名回报 canned 结果，记录全部调用。
type fakeSurface struct {
	mu      sync.Mutex
	canned  map[string]func(params map[string]any) (any, error)
	missing map[string]bool // Has 报 false
	calls   []string
	goals   []string
}

func (f *fakeSurface) Call(_ context.Context, name string, params map[string]any) (any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, name)
	if name == "read_metrics" {
		if g, ok := params["goal"]; ok {
			f.goals = append(f.goals, g.(string))
		}
	}
	if fn, ok := f.canned[name]; ok {
		return fn(params)
	}
	return map[string]any{"tool": name}, nil
}

func (f *fakeSurface) Has(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.missing[name]
}

// fakeConfirm 可编程人工确认面。
type fakeConfirm struct {
	approved  bool
	err       error
	proposals []Proposal
}

func (f *fakeConfirm) Confirm(_ context.Context, p Proposal) (bool, error) {
	f.proposals = append(f.proposals, p)
	return f.approved, f.err
}

var errTool = errors.New("tool failure")

// DefaultManifest 默认 manifest：观测面 4 工具（与宿主无关的占位名）。
func defaultManifest() *Manifest {
	return &Manifest{
		Kind:            Kind,
		DiagnoseTools:   []string{"read_state", "read_metrics", "read_log", "read_database"},
		ProposalTargets: []string{"pipeline_weight", "retry_policy", "cache_ttl", "backend_switch"},
		EffectMetrics:   []string{"error_rate", "p95_latency", "token_cost"},
	}
}

// cannedProposal 返回固定合法提案的工具结果。
func proposalJSON() string {
	return `{"id":"p-1","target":"retry_policy","params":{"max_retries":3},` +
		`"expected_effect":"error_rate 下降","rollback_point":"snapshot-42"}`
}

// 新装宿主面（含提案/试跑/应用/度量/学习）。
func newSurface() *fakeSurface {
	return &fakeSurface{canned: map[string]func(map[string]any) (any, error){
		ToolPropose: func(map[string]any) (any, error) { return proposalJSON(), nil },
	}}
}
