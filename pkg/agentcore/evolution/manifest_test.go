package evolution

import (
	"strings"
	"testing"
)

func sampleManifest() []byte {
	return []byte(`kind: agent.evolution
diagnose_tools: [read_state, read_metrics, read_log, read_database]
proposal_targets: [pipeline_weight, retry_policy, cache_ttl, backend_switch]
effect_metrics: [error_rate, p95_latency, token_cost]
guardrails:
  dryrun_required: true
  human_confirm_required: false
`)
}

// TC-PARADIGM-001 附属：YAML manifest 解析 + 字段回读。
func TestParseManifest(t *testing.T) {
	m, err := ParseManifest(sampleManifest())
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	if m.Kind != Kind {
		t.Fatalf("kind = %q", m.Kind)
	}
	if len(m.DiagnoseTools) != 4 || m.DiagnoseTools[1] != "read_metrics" {
		t.Fatalf("diagnose_tools = %v", m.DiagnoseTools)
	}
	if len(m.ProposalTargets) != 4 || m.ProposalTargets[0] != "pipeline_weight" {
		t.Fatalf("proposal_targets = %v", m.ProposalTargets)
	}
	if len(m.EffectMetrics) != 3 || m.EffectMetrics[2] != "token_cost" {
		t.Fatalf("effect_metrics = %v", m.EffectMetrics)
	}
	if !m.Guardrails.Required() {
		t.Error("dryrun_required=true 未生效")
	}
	if m.Guardrails.RequireHumanConfirm() {
		t.Error("human_confirm_required=false 未生效")
	}
}

// 守卫缺省值：guardrails 未声明时双开。
func TestParseManifestGuardrailsDefaultOn(t *testing.T) {
	data := []byte(`kind: agent.evolution
diagnose_tools: [a]
proposal_targets: [b]
effect_metrics: [c]
`)
	m, err := ParseManifest(data)
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	if !m.Guardrails.Required() || !m.Guardrails.RequireHumanConfirm() {
		t.Error("守卫缺省应为启用")
	}
}

func TestParseManifestErrors(t *testing.T) {
	cases := []struct {
		name string
		data string
		want string
	}{
		{"wrong kind", "kind: agent.skill\ndiagnose_tools: [a]\nproposal_targets: [b]\neffect_metrics: [c]\n", "kind"},
		{"empty diagnose", "kind: agent.evolution\nproposal_targets: [b]\neffect_metrics: [c]\n", "diagnose_tools"},
		{"empty targets", "kind: agent.evolution\ndiagnose_tools: [a]\neffect_metrics: [c]\n", "proposal_targets"},
		{"empty metrics", "kind: agent.evolution\ndiagnose_tools: [a]\nproposal_targets: [b]\n", "effect_metrics"},
		{"dup diagnose", "kind: agent.evolution\ndiagnose_tools: [a, a]\nproposal_targets: [b]\neffect_metrics: [c]\n", "重复项"},
		{"blank entry", "kind: agent.evolution\ndiagnose_tools: [\" \"]\nproposal_targets: [b]\neffect_metrics: [c]\n", "空白项"},
		{"bad yaml", "kind: [unclosed\n", "parse"},
		{"unknown field", "kind: agent.evolution\ndiagnose_tools: [a]\nproposal_targets: [b]\neffect_metrics: [c]\nsurprise: 1\n", "field"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseManifest([]byte(tc.data)); err == nil {
				t.Fatal("期望报错，结果 nil")
			} else if !strings.Contains(err.Error(), tc.want) && tc.want != "parse" {
				t.Errorf("err = %v, want contains %q", err, tc.want)
			}
		})
	}
}

// 缺失 id / 缺失 target 的提案校验。
func TestProposalValidation(t *testing.T) {
	p := &Proposal{Target: "retry_policy"}
	if err := p.Validate([]string{"retry_policy"}); err == nil {
		t.Error("缺 id 应报错")
	}
	p.ID = "p-1"
	if err := p.Validate([]string{"retry_policy"}); err != nil {
		t.Errorf("合法提案: %v", err)
	}
	p.Target = ""
	if err := p.Validate([]string{"retry_policy"}); err == nil {
		t.Error("缺 target 应报错")
	}
}

// parseProposal 各形态回读。
func TestParseProposalForms(t *testing.T) {
	p0 := &Proposal{ID: "x", Target: "pipeline_weight"}

	a, err := parseProposal(p0)
	if err != nil || a.ID != "x" {
		t.Fatalf("struct: %v %+v", err, a)
	}
	c, err := parseProposal(map[string]any{"id": "x", "target": "pipeline_weight"})
	if err != nil || c.Target != "pipeline_weight" {
		t.Fatalf("map: %v %+v", err, c)
	}
	s, err := parseProposal(proposalJSON())
	if err != nil || s.RollbackPoint != "snapshot-42" {
		t.Fatalf("json string: %v %+v", err, s)
	}
	type odd struct {
		ID     string `json:"id"`
		Target string `json:"target"`
	}
	d, err := parseProposal(odd{ID: "x", Target: "pipeline_weight"})
	if err != nil || d.ID != "x" {
		t.Fatalf("struct typed: %v %+v", err, d)
	}
	if _, err := parseProposal(make(chan int)); err == nil {
		t.Fatal("不支持形态应报错")
	}
	if _, err := parseProposal("{invalid"); err == nil {
		t.Fatal("坏 JSON 应报错")
	}
}
