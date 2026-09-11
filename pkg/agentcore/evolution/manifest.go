package evolution

import (
	"bytes"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// Kind evolution skill manifest 的 kind 标识。
const Kind = "agent.evolution"

// Guardrails manifest 守卫项。缺省即为启用（显式 false 才可关闭）。
type Guardrails struct {
	// DryrunRequired 全量生效必经试跑。
	DryrunRequired *bool `yaml:"dryrun_required"`
	// HumanConfirmRequired 人工确认必经。
	HumanConfirmRequired *bool `yaml:"human_confirm_required"`
}

// Required 全量生效必经试跑。
func (g Guardrails) Required() bool { return g.DryrunRequired == nil || *g.DryrunRequired }

// RequireHumanConfirm 人工确认必经。
func (g Guardrails) RequireHumanConfirm() bool {
	return g.HumanConfirmRequired == nil || *g.HumanConfirmRequired
}

// Manifest evolution skill manifest（与 v0.3.4 skill 机制同源的 kind 扩展）。
type Manifest struct {
	Kind            string     `yaml:"kind"`
	DiagnoseTools   []string   `yaml:"diagnose_tools"`
	ProposalTargets []string   `yaml:"proposal_targets"`
	EffectMetrics   []string   `yaml:"effect_metrics"`
	Guardrails      Guardrails `yaml:"guardrails"`
}

// Disabled 显式禁用。
func Disabled() *bool { v := false; return &v }

// Enabled 显式启用。
func Enabled() *bool { v := true; return &v }

// ParseManifest 解析并校验 evolution skill manifest（YAML）。
func ParseManifest(data []byte) (*Manifest, error) {
	var m Manifest
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("parse evolution manifest: %w", err)
	}
	if err := m.Validate(); err != nil {
		return nil, fmt.Errorf("invalid evolution manifest: %w", err)
	}
	return &m, nil
}

// Validate 校验 manifest 合法性。
func (m *Manifest) Validate() error {
	if m.Kind != Kind {
		return fmt.Errorf("kind %q, want %q", m.Kind, Kind)
	}
	if err := validateToolList("diagnose_tools", m.DiagnoseTools); err != nil {
		return err
	}
	if err := validateToolList("proposal_targets", m.ProposalTargets); err != nil {
		return err
	}
	if err := validateToolList("effect_metrics", m.EffectMetrics); err != nil {
		return err
	}
	return nil
}

// validateToolList 列表非空且无重复/空白项。
func validateToolList(field string, list []string) error {
	if len(list) == 0 {
		return fmt.Errorf("%s: 至少声明一项", field)
	}
	seen := make(map[string]bool, len(list))
	for _, item := range list {
		if strings.TrimSpace(item) == "" {
			return fmt.Errorf("%s: 含空白项", field)
		}
		if seen[item] {
			return fmt.Errorf("%s: 重复项 %q", field, item)
		}
		seen[item] = true
	}
	return nil
}
