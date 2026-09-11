package evolution

import (
	"encoding/json"
	"fmt"
)

// Proposal 宿主操作面产出的结构化提案。
type Proposal struct {
	// ID 提案唯一标识（宿主生成）。
	ID string `json:"id"`
	// Target 提案目标，必须 ∈ manifest.ProposalTargets（工具名即契约的约束面）。
	Target string `json:"target"`
	// Params 提案参数（由宿主操作面做参数 schema 校验）。
	Params map[string]any `json:"params,omitempty"`
	// ExpectedEffect 预期效果描述。
	ExpectedEffect string `json:"expected_effect,omitempty"`
	// RollbackPoint 回滚点；非空时 apply 失败后必须按此点一级回滚。
	RollbackPoint string `json:"rollback_point,omitempty"`
}

// Validate 提案结构合法性。
func (p *Proposal) Validate(allowedTargets []string) error {
	if p.ID == "" {
		return fmt.Errorf("proposal: 缺少 id")
	}
	if p.Target == "" {
		return fmt.Errorf("proposal %s: 缺少 target", p.ID)
	}
	for _, t := range allowedTargets {
		if t == p.Target {
			return nil
		}
	}
	return fmt.Errorf("proposal %s: target %q 不在 manifest.proposal_targets 内", p.ID, p.Target)
}

// parseProposal 兼容宿主工具返回 map / JSON 字符串 / 结构体三种形态。
func parseProposal(raw any) (*Proposal, error) {
	switch v := raw.(type) {
	case *Proposal:
		return v, nil
	case Proposal:
		return &v, nil
	case map[string]any:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("decode proposal: %w", err)
		}
		var p Proposal
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, fmt.Errorf("decode proposal: %w", err)
		}
		return &p, nil
	case string:
		var p Proposal
		if err := json.Unmarshal([]byte(v), &p); err != nil {
			return nil, fmt.Errorf("decode proposal: %w", err)
		}
		return &p, nil
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("decode proposal: 不支持的返回类型 %T", v)
		}
		var p Proposal
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, fmt.Errorf("decode proposal: %w", err)
		}
		return &p, nil
	}
}
