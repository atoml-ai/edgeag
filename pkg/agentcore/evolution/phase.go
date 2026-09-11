package evolution

// 工具名即契约：宿主只需按名暴露这些工具，循环控制器按名呼叫；
// 后续统一 MCP 化时仅重绑传输层，工具名不变。
const (
	// ToolPropose 提案工具：宿主操作面（内置注册）。
	ToolPropose = "propose_change"
	// ToolDryrun 试算/试跑工具：对 proxy 的试点请求回放。
	ToolDryrun = "dryrun_request"
	// ToolApply 应用提案工具：必经宿主 confirm 闭环。
	ToolApply = "apply_change"
	// ToolRollback 回滚工具。
	ToolRollback = "rollback_change"
	// ToolMeasure 效果度量工具：应用前后同口径快照。
	ToolMeasure = "measure_effect"
	// ToolLearn 归档学习工具：宿主缺失时降级为报告输出。
	ToolLearn = "record_learning"
)

// Phase evolution 闭环的固定阶段序。
const (
	PhaseAnalyze = "analyze"
	PhasePropose = "propose"
	PhaseDryrun  = "dryrun"
	PhaseConfirm = "confirm"
	PhaseApply   = "apply"
	PhaseMeasure = "measure"
	PhaseLearn   = "learn"
)

// PhaseStatus 阶段结果状态。
const (
	PhaseOK        = "ok"        // 阶段按预期完成
	PhaseSkipped   = "skipped"   // 守卫/流程原因未执行
	PhaseDegraded  = "degraded"  // 工具缺失时降级（闭环不中断）
	PhaseFailed    = "failed"    // 阶段失败，闭环中断
	PhaseWithdrawn = "withdrawn" // 提案被否决/回滚
)
