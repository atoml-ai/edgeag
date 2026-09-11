package evolution

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

// TC-PARADIGM-001 宿主面完全注入：fake 工具面喂 agentcore evolution，
// 闭环全程跑通且不感知宿主。
func TestRunFullLoopWithInjectedSurface(t *testing.T) {
	surface := newSurface()
	confirm := &fakeConfirm{approved: true}
	c, err := NewController(defaultManifest(), surface, confirm)
	if err != nil {
		t.Fatalf("NewController: %v", err)
	}
	report, err := c.Run(context.Background(), "降低请求错误率")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Status != RunCompleted {
		t.Fatalf("Status = %q, want %q", report.Status, RunCompleted)
	}
	wantPhases := []string{PhaseAnalyze, PhasePropose, PhaseDryrun, PhaseConfirm, PhaseApply, PhaseMeasure, PhaseLearn}
	if len(report.Phases) != len(wantPhases) {
		t.Fatalf("phases = %v, want %v", phaseNames(report.Phases), wantPhases)
	}
	for i, r := range report.Phases {
		if r.Phase != wantPhases[i] {
			t.Errorf("phase[%d] = %q, want %q", i, r.Phase, wantPhases[i])
		}
		if r.Status != PhaseOK {
			t.Errorf("phase %s status = %q (%s), want ok", r.Phase, r.Status, r.Problem)
		}
	}
	// analyze 呼叫了 manifest 声明的全部诊断工具。
	for _, name := range defaultManifest().DiagnoseTools {
		if !contains(surface.calls, name) {
			t.Errorf("analyze 未呼叫诊断工具 %q", name)
		}
	}
	// 操作序：propose → dryrun → apply / measure / learn。
	sawPropose := false
	for _, name := range surface.calls {
		switch name {
		case ToolDryrun, ToolApply, ToolMeasure, ToolLearn:
			if !sawPropose {
				t.Fatalf("工具 %q 在 propose 之前被呼叫", name)
			}
		case ToolPropose:
			sawPropose = true
		}
	}
	if report.Proposal == nil || report.Proposal.Target != "retry_policy" {
		t.Fatalf("Proposal = %+v", report.Proposal)
	}
	if len(confirm.proposals) != 1 || confirm.proposals[0].ID != "p-1" {
		t.Fatalf("confirm 收到的提案 = %v", confirm.proposals)
	}
}

// TC-PARADIGM-002 工具重绑免改码：同一 skill manifest 把 read_metrics 换成
// mock 工具名，行为不变。
func TestRunSurvivesToolRebinding(t *testing.T) {
	base := newSurface()
	c1, _ := NewController(defaultManifest(), base, &fakeConfirm{approved: true})
	r1, err := c1.Run(context.Background(), "g")
	if err != nil {
		t.Fatalf("Run(base): %v", err)
	}

	m2 := defaultManifest()
	for i, name := range m2.DiagnoseTools {
		if name == "read_metrics" {
			m2.DiagnoseTools[i] = "mock_metrics"
		}
	}
	s2 := newSurface()
	c2, _ := NewController(m2, s2, &fakeConfirm{approved: true})
	r2, err := c2.Run(context.Background(), "g")
	if err != nil {
		t.Fatalf("Run(rebound): %v", err)
	}

	if r1.Status != r2.Status || len(r1.Phases) != len(r2.Phases) {
		t.Fatalf("report 漂移: %+v vs %+v", r1, r2)
	}
	for i := range r2.Phases {
		if r2.Phases[i].Phase != r1.Phases[i].Phase || r2.Phases[i].Status != r1.Phases[i].Status {
			t.Errorf("phase[%d] 漂移: %+v vs %+v", i, r2.Phases[i], r1.Phases[i])
		}
	}
	if !reflect.DeepEqual(r1.Proposal, r2.Proposal) {
		t.Errorf("提案漂移: %+v vs %+v", r1.Proposal, r2.Proposal)
	}
	if !contains(s2.calls, "mock_metrics") {
		t.Errorf("重绑后未呼叫 mock_metrics: %v", s2.calls)
	}
}

// TC-PARADIGM-003 无 learning 工具降级：宿主不提供 record_learning，
// 报告输出并闭环不中断。
func TestRunDegradesWithoutLearningTool(t *testing.T) {
	surface := newSurface()
	surface.missing = map[string]bool{ToolLearn: true}
	c, err := NewController(defaultManifest(), surface, &fakeConfirm{approved: true})
	if err != nil {
		t.Fatalf("NewController: %v", err)
	}
	report, err := c.Run(context.Background(), "g")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Status != RunCompleted {
		t.Fatalf("Status = %q, want completed（闭环不中断）", report.Status)
	}
	learn := report.Phases[len(report.Phases)-1]
	if learn.Phase != PhaseLearn || learn.Status != PhaseDegraded {
		t.Fatalf("learn 阶段 = %s/%s, want learn/degraded", learn.Phase, learn.Status)
	}
	if learn.Detail == "" {
		t.Fatal("degraded learn 必须输出报告文本")
	}
	if contains(surface.calls, ToolLearn) {
		t.Errorf("缺失工具不应被呼叫: %v", surface.calls)
	}
}

// 守卫：无人工确认面时构造失败（guardrails.human_confirm_required 默认启用）。
func TestNewControllerRequiresConfirmSurface(t *testing.T) {
	if _, err := NewController(defaultManifest(), newSurface(), nil); err == nil {
		t.Fatal("期望人工确认面缺失时报错")
	}
}

// 守卫：提案 target 越出 proposal_targets 直接拒绝。
func TestRunRejectsInvalidProposalTarget(t *testing.T) {
	surface := newSurface()
	surface.canned[ToolPropose] = func(map[string]any) (any, error) {
		return proposalJSON(), nil
	}
	m := defaultManifest()
	m.ProposalTargets = []string{"pipeline_weight"}
	c, _ := NewController(m, surface, &fakeConfirm{approved: true})
	report, err := c.Run(context.Background(), "g")
	if err == nil {
		t.Fatal("期望目标越界报错")
	}
	if report.Status != RunFailed {
		t.Fatalf("Status = %q, want failed", report.Status)
	}
	// FakeSurface 未注册 dryrun 工具。
	if !contains(report.Phases[len(report.Phases)-1].Tools, ToolPropose) {
		t.Errorf("失败应发生在 propose 阶段: %+v", report.Phases[len(report.Phases)-1])
	}
}

// 守卫：否决路径 → canceled，apply/measure/learn withdrawn、不呼叫宿主。
func TestRunCanceledOnConfirmDenial(t *testing.T) {
	surface := newSurface()
	c, _ := NewController(defaultManifest(), surface, &fakeConfirm{approved: false})
	report, err := c.Run(context.Background(), "g")
	if err != nil {
		t.Fatalf("否决不应视为错误: %v", err)
	}
	if report.Status != RunCanceled {
		t.Fatalf("Status = %q, want canceled", report.Status)
	}
	if contains(surface.calls, ToolApply) {
		t.Errorf("否决后不应呼叫 apply: %v", surface.calls)
	}
	for _, p := range report.Phases {
		if p.Phase == PhaseApply && p.Status != PhaseWithdrawn {
			t.Errorf("apply status = %q, want withdrawn", p.Status)
		}
	}
}

// guardrails.dryrun_required=true 但宿主未提供 dryrun 工具 → 中断。
func TestRunRequiresDryrunTool(t *testing.T) {
	surface := newSurface()
	surface.missing = map[string]bool{ToolDryrun: true}
	c, _ := NewController(defaultManifest(), surface, &fakeConfirm{approved: true})
	report, err := c.Run(context.Background(), "g")
	if err == nil {
		t.Fatal("期望 dryrun 缺失报错")
	}
	if report.Status != RunFailed {
		t.Fatalf("Status = %q, want failed", report.Status)
	}
}

// manifest 校验。
func TestManifestValidate(t *testing.T) {
	m := defaultManifest()
	if err := m.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	bad := defaultManifest()
	bad.Kind = "agent.skill"
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "kind") {
		t.Fatalf("kind 错误应报 kind: %v", err)
	}
	empty := defaultManifest()
	empty.DiagnoseTools = nil
	if err := empty.Validate(); err == nil {
		t.Fatal("空 diagnose_tools 应报错")
	}
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func phaseNames(ps []PhaseResult) []string {
	names := make([]string, 0, len(ps))
	for _, p := range ps {
		names = append(names, p.Phase)
	}
	return names
}
