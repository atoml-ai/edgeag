package codingagent

// system_prompt.go — 注意：system prompt 已从 Go 代码迁移至 Pipeline YAML 配置。
// 身份定义、行为准则、工具使用规则均由对应流水线的 system_prompt 字段提供：
//   - 编程场景 → config/initdata/pipeline-templates/25-coding-agent.yaml
//   - 教育场景 → config/initdata/pipeline-templates/24-education-scene.yaml
//   - 通用场景 → config/initdata/pipeline-templates/03-direct-backend.yaml 等
// TUI 客户端不再注入 system role 消息，交由 ProxyClaw GeneratorNode 注入 Pipeline 配置的 system_prompt。
// 参见 docs/versions/v2.0.1/tui-pipeline-refactor/技术方案.md

// DefaultSystemPrompt 返回空字符串 — system prompt 由 Pipeline 提供，客户端不再注入
func DefaultSystemPrompt() string {
	return ""
}