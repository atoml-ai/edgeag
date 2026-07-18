package codingagent

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// 仅匹配明确标注为 bash/sh/shell 的代码块（不再匹配无语言标记的 ```）
var bashCodeBlockRE = regexp.MustCompile("(?s)```(?:bash|sh|shell)\\s*\n(.*?)```")

var shellLineRE = regexp.MustCompile(`(?m)^(?:sudo\s+)?(?:mkdir|cd|go|echo|cat|ls|cp|mv|rm|npm|npx|pnpm|yarn|python3?|pip|bash|sh|curl|wget|touch|chmod|grep|rg|find|make|docker|git|sed|awk|tee|export|source|\./)(?:\s|$)`)

// inferToolCallsFromText 当模型未返回 tool_call 但在正文中输出可执行 shell 时，推断为 bash。
// 刻意收紧：架构图、箭头调用链、中文说明性正文不得触发；仅信任 ```bash 块或纯命令文本。
func inferToolCallsFromText(content string, turn int) []ToolCall {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil
	}

	cmd, ok := extractBashCommand(content)
	if !ok {
		return nil
	}

	args, err := json.Marshal(map[string]string{"command": cmd})
	if err != nil {
		return nil
	}

	return []ToolCall{{
		Index: 0,
		ID:    fmt.Sprintf("fallback_bash_%d", turn),
		Type:  "function",
		Function: FunctionCall{
			Name:      "bash",
			Arguments: string(args),
		},
	}}
}

func extractBashCommand(content string) (string, bool) {
	// 1) 显式 ```bash / ```sh / ```shell：只检查块内是否可执行
	if m := bashCodeBlockRE.FindStringSubmatch(content); len(m) == 2 {
		cmd := strings.TrimSpace(m[1])
		if isExecutableShell(cmd) {
			return cmd, true
		}
	}

	// 其余路径：全文若像图表/重散文则拒绝
	if looksLikeDiagramOrProseHeavy(content) {
		return "", false
	}

	lines := strings.Split(content, "\n")

	// 2) 独立行 "bash" 后跟命令
	if len(lines) >= 2 && strings.EqualFold(strings.TrimSpace(lines[0]), "bash") {
		cmd := strings.TrimSpace(strings.Join(lines[1:], "\n"))
		if isExecutableShell(cmd) {
			return cmd, true
		}
	}

	// 3) 文末 "bash" 行开启命令块（前文不能是图表）
	for i := len(lines) - 1; i >= 1; i-- {
		if !strings.EqualFold(strings.TrimSpace(lines[i-1]), "bash") {
			continue
		}
		prefix := strings.Join(lines[:i-1], "\n")
		if looksLikeDiagramOrProseHeavy(prefix) {
			continue
		}
		cmd := strings.TrimSpace(strings.Join(lines[i:], "\n"))
		if isExecutableShell(cmd) {
			return cmd, true
		}
	}

	// 4) 全文几乎只有 shell（无 CJK、无图表）
	if !hasCJK(content) && isExecutableShell(content) {
		return content, true
	}

	return "", false
}

func isExecutableShell(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 4000 {
		return false
	}
	if strings.Contains(text, "→") || strings.Contains(text, "->") {
		return false
	}
	if strings.ContainsAny(text, "└├│┌┐┘┴┬─") {
		return false
	}
	return shellLineRE.MatchString(text)
}

func looksLikeDiagramOrProseHeavy(text string) bool {
	if text == "" {
		return false
	}
	if strings.Contains(text, "→") || strings.Contains(text, "->") {
		return true
	}
	if strings.ContainsAny(text, "└├│┌┐┘┴┬─━━━") {
		return true
	}
	var cjk, total int
	for _, r := range text {
		if unicode.IsSpace(r) {
			continue
		}
		total++
		if r >= 0x4e00 && r <= 0x9fff {
			cjk++
		}
	}
	if total > 20 && float64(cjk)/float64(total) > 0.25 {
		return true
	}
	for _, m := range []string{"我将", "以下", "总结", "架构", "调用链", "用户请求", "流程图", "如图", "如下所示"} {
		if strings.Contains(text, m) {
			return true
		}
	}
	return false
}

func hasCJK(text string) bool {
	for _, r := range text {
		if r >= 0x4e00 && r <= 0x9fff {
			return true
		}
	}
	return false
}
