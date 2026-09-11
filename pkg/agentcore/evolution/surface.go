package evolution

import "context"

// Surface 宿主工具面（观测/操作/learning）。宿主系统最小义务即实现本接口 +
// ConfirmSurface；引擎对宿主零感知——不出现任何宿主专属逻辑。
type Surface interface {
	// Call 按工具名执行宿主工具。
	Call(ctx context.Context, name string, params map[string]any) (any, error)
	// Has 报告宿主是否暴露该工具。
	Has(name string) bool
}

// ConfirmSurface 人工确认面：写/应用动作强制的宿主 confirm 闭环。
type ConfirmSurface interface {
	// Confirm 请宿主人工裁决提案；返回 false 表示否决。
	Confirm(ctx context.Context, p Proposal) (approved bool, err error)
}
