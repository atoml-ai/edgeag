# Package evolution — 自进化范式层（agent.evolution）

宿主无关的「诊断 → 提案 → 试跑 → 确认 → 应用 → 度量 → 学习」闭环范式。
本包是范式载体：**任何宿主系统只须暴露工具面 + 人工确认面即可复用**，
本包内禁止出现任何宿主专属逻辑（守卫：`scripts/check-paradigm-hygiene.sh`）。

## 契约

1. **工具名即契约**（`ToolPropose` 等 6 个常量）：宿主按名暴露工具；
   manifest 经 `DiagnoseTools` 声明观测面工具名，可独立重绑（换观测实现零改控制器）。
2. **manifest 即 skill 类型**：`kind: agent.evolution` 的 YAML manifest
   （diagnose_tools / proposal_targets / effect_metrics / guardrails）。
3. **守卫缺省启用**：dryrun_required / human_confirm_required 默认 true；
   confirm 由宿主实现 `ConfirmSurface` 注入，非本包能替代。
4. **降级不中断**：宿主缺 `measure_effect` / `record_learning` 时闭环降级
   （报告标注 Problem/Detail），不会被静默吞掉。

## 运行序

analyze → propose → dryrun → confirm → apply → measure → learn

任何阶段失败 → Run 状态 failed；confirm 否决 → canceled（后续阶段 withdrawn）。
