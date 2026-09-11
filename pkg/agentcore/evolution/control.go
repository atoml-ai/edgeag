package evolution

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// RunReport 一次 evolution 闭环的执行报告。
type RunReport struct {
	// Status 总体状态：completed（全闭环完成）/ canceled（提案被否决，闭环正常终止）/ failed（中断）。
	Status string `json:"status"`
	// Phases 各阶段结果（按固定阶段序）。
	Phases []PhaseResult `json:"phases"`
	// Proposal 通过 confirm 的提案（canceled/failed 时可能为空）。
	Proposal *Proposal `json:"proposal,omitempty"`
	// Measure measure_effect 原始返回（未提供工具时为零值）。
	Measure any `json:"measure,omitempty"`
	// Learning record_learning 原始返回；宿主无该工具时为降级报告文本。
	Learning string `json:"learning,omitempty"`
}

// PhaseResult 单阶段结果。
type PhaseResult struct {
	Phase   string   `json:"phase"`
	Status  string   `json:"status"`
	Detail  string   `json:"detail,omitempty"`
	Tools   []string `json:"tools,omitempty"` // 本阶段调用的工具名序列
	Calls   int      `json:"calls"`           // 本阶段实际呼叫宿主工具的次数
	Problem string   `json:"problem,omitempty"`
}

// Status 总体状态常量。
const (
	RunCompleted = "completed"
	RunCanceled  = "canceled"
	RunFailed    = "failed"
)

// Controller evolution 循环控制器：analyze → propose → dryrun → confirm → apply → measure → learn。
// 宿主零感知——全部能力经注入的 Surface/ConfirmSurface；manifest 引用工具名，可独立重绑。
type Controller struct {
	manifest *Manifest
	surface  Surface
	confirm  ConfirmSurface
}

// NewController 构造循环控制器。
func NewController(m *Manifest, surface Surface, confirm ConfirmSurface) (*Controller, error) {
	if m == nil {
		return nil, fmt.Errorf("evolution: manifest 不能为空")
	}
	if err := m.Validate(); err != nil {
		return nil, fmt.Errorf("evolution: %w", err)
	}
	if surface == nil {
		return nil, fmt.Errorf("evolution: 宿主工具面不能为空")
	}
	if m.Guardrails.RequireHumanConfirm() && confirm == nil {
		return nil, fmt.Errorf("evolution: guardrails.human_confirm_required=true 但宿主未提供人工确认面")
	}
	return &Controller{manifest: m, surface: surface, confirm: confirm}, nil
}

// Run 执行一次完整闭环。任何阶段失败立即中断并返回报告。
func (c *Controller) Run(ctx context.Context, goal string) (*RunReport, error) {
	report := &RunReport{Status: RunFailed}
	push := func(r PhaseResult) {
		report.Phases = append(report.Phases, r)
	}
	abort := func(r PhaseResult, err error) (*RunReport, error) {
		r.Status = PhaseFailed
		r.Problem = err.Error()
		push(r)
		return report, err
	}

	// analyze：依次呼叫全部诊断面工具。
	analyze := PhaseResult{Phase: PhaseAnalyze}
	var diag strings.Builder
	for _, name := range c.manifest.DiagnoseTools {
		if !c.surface.Has(name) {
			return abort(analyze, fmt.Errorf("宿主未暴露诊断工具 %q", name))
		}
		analyze.Tools = append(analyze.Tools, name)
		out, err := c.surface.Call(ctx, name, map[string]any{"goal": goal})
		analyze.Calls++
		if err != nil {
			return abort(analyze, fmt.Errorf("诊断工具 %q: %w", name, err))
		}
		diag.WriteString(render(out))
		diag.WriteString("\n")
	}
	analyze.Status = PhaseOK
	push(analyze)

	// propose：产出结构化提案。
	propose := PhaseResult{Phase: PhasePropose, Tools: []string{ToolPropose}}
	if !c.surface.Has(ToolPropose) {
		return abort(propose, fmt.Errorf("宿主未暴露提案工具 %q", ToolPropose))
	}
	raw, err := c.surface.Call(ctx, ToolPropose, map[string]any{
		"goal":             goal,
		"diagnose_context": diag.String(),
		"target_options":   c.manifest.ProposalTargets,
	})
	propose.Calls++
	if err != nil {
		return abort(propose, fmt.Errorf("提案工具 %q: %w", ToolPropose, err))
	}
	p, err := parseProposal(raw)
	if err != nil {
		return abort(propose, err)
	}
	if err := p.Validate(c.manifest.ProposalTargets); err != nil {
		return abort(propose, err)
	}
	propose.Status = PhaseOK
	push(propose)
	report.Proposal = p

	// dryrun：guardrail 强制（或宿主提供了 dryrun 工具）时必经。
	dryrun := PhaseResult{Phase: PhaseDryrun, Tools: []string{ToolDryrun}}
	if c.manifest.Guardrails.Required() || c.surface.Has(ToolDryrun) {
		if !c.surface.Has(ToolDryrun) {
			return abort(dryrun, fmt.Errorf("guardrails.dryrun_required=true 但宿主未暴露 %q", ToolDryrun))
		}
		_, err := c.surface.Call(ctx, ToolDryrun, map[string]any{"proposal": p})
		dryrun.Calls++
		if err != nil {
			return abort(dryrun, fmt.Errorf("试跑工具 %q: %w", ToolDryrun, err))
		}
		dryrun.Status = PhaseOK
	} else {
		dryrun.Status = PhaseSkipped
		dryrun.Detail = "宿主未提供试跑工具且 guardrail 未强制"
	}
	push(dryrun)

	// confirm：人工裁决（guardrail）。
	confirm := PhaseResult{Phase: PhaseConfirm}
	if c.manifest.Guardrails.RequireHumanConfirm() {
		approved, err := c.confirm.Confirm(ctx, *p)
		confirm.Calls++
		if err != nil {
			return abort(confirm, fmt.Errorf("人工确认面: %w", err))
		}
		confirm.Status = PhaseOK
		if !approved {
			confirm.Detail = "提案被否决"
			push(confirm)
			c.finalizeWithdrawn(report, push, p, "提案被否决")
			return report, nil
		}
	} else {
		confirm.Status = PhaseSkipped
		confirm.Detail = "guardrails.human_confirm_required=false"
	}
	push(confirm)

	// apply：确认后应用提案；失败时若给了回滚点记录待回滚说明（回滚动作属于宿主操作面）。
	apply := PhaseResult{Phase: PhaseApply, Tools: []string{ToolApply}}
	if !c.surface.Has(ToolApply) {
		return abort(apply, fmt.Errorf("宿主未暴露应用工具 %q", ToolApply))
	}
	res, err := c.surface.Call(ctx, ToolApply, map[string]any{"proposal": p})
	apply.Calls++
	if err != nil {
		return abort(apply, fmt.Errorf("应用工具 %q: %w", ToolApply, err))
	}
	apply.Status = PhaseOK
	apply.Detail = render(res)
	push(apply)

	// measure：效果度量（快照口径由宿主工具实现）。
	measure := PhaseResult{Phase: PhaseMeasure, Tools: []string{ToolMeasure}}
	if c.surface.Has(ToolMeasure) {
		out, err := c.surface.Call(ctx, ToolMeasure, map[string]any{
			"proposal":       p,
			"effect_metrics": c.manifest.EffectMetrics,
		})
		measure.Calls++
		if err != nil {
			return abort(measure, fmt.Errorf("度量工具 %q: %w", ToolMeasure, err))
		}
		measure.Status = PhaseOK
		report.Measure = out
	} else {
		measure.Status = PhaseDegraded
		measure.Detail = "宿主未提供度量工具；效果快照留待宿主补挂"
	}
	push(measure)

	// learn：归档学习；缺失时降级为报告输出，闭环不中断。
	learn := PhaseResult{Phase: PhaseLearn, Tools: []string{ToolLearn}}
	if c.surface.Has(ToolLearn) {
		out, err := c.surface.Call(ctx, ToolLearn, map[string]any{
			"proposal": p,
			"measure":  report.Measure,
		})
		learn.Calls++
		if err != nil {
			// learning 失败不影响闭环结论，但显式暴露问题。
			learn.Status = PhaseDegraded
			learn.Detail = render(out)
			learn.Problem = fmt.Sprintf("record_learning: %v", err)
		} else {
			learn.Status = PhaseOK
			learn.Detail = render(out)
			report.Learning = learn.Detail
		}
	} else {
		learn.Status = PhaseDegraded
		learn.Detail = "宿主未提供归档学习工具；学习内容降级为报告输出"
	}
	push(learn)

	report.Status = RunCompleted
	return report, nil
}

// finalizeWithdrawn 提案被否决时的收尾：apply/measure/learn 全部 withdrawn。
func (c *Controller) finalizeWithdrawn(report *RunReport, push func(PhaseResult), p *Proposal, why string) {
	for _, phase := range []string{PhaseApply, PhaseMeasure, PhaseLearn} {
		push(PhaseResult{Phase: phase, Status: PhaseWithdrawn, Detail: why})
	}
	report.Status = RunCanceled
}

// render 将宿主工具返回概要化为短文本。
func render(out any) string {
	switch v := out.(type) {
	case nil:
		return ""
	case string:
		return v
	default:
		if b, err := json.Marshal(v); err == nil && len(b) <= 2048 {
			return string(b)
		}
		return fmt.Sprintf("%v", v)
	}
}
