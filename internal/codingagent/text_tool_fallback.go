package codingagent

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var bashCodeBlockRE = regexp.MustCompile("(?s)```(?:bash|sh|shell)?\\s*\n(.*?)```")

// inferToolCallsFromText 当模型未返回 tool_call 但在正文中输出 shell 命令时，推断为 bash 工具调用。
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
	if m := bashCodeBlockRE.FindStringSubmatch(content); len(m) == 2 {
		cmd := strings.TrimSpace(m[1])
		if cmd != "" {
			return cmd, true
		}
	}

	lines := strings.Split(content, "\n")

	// Case 1: First line is "bash" followed by shell commands
	if len(lines) >= 2 && strings.EqualFold(strings.TrimSpace(lines[0]), "bash") {
		cmd := strings.TrimSpace(strings.Join(lines[1:], "\n"))
		if cmd != "" && looksLikeShell(cmd) {
			return cmd, true
		}
	}

	// Case 2: Content ends with shell commands (e.g., LLM outputs Chinese text then bash commands)
	// Find the last line that starts a shell block: look for "bash" on its own line
	for i := len(lines) - 1; i >= 1; i-- {
		if strings.EqualFold(strings.TrimSpace(lines[i-1]), "bash") {
			cmd := strings.TrimSpace(strings.Join(lines[i:], "\n"))
			if cmd != "" && looksLikeShell(cmd) {
				return cmd, true
			}
		}
	}

	// Case 3: Entire content looks like shell (no prose)
	if looksLikeShell(content) && !looksLikeProse(content) {
		return content, true
	}

	return "", false
}

func looksLikeShell(text string) bool {
	keywords := []string{
		"mkdir ", "cd ", "go ", "echo ", "cat ", "ls ", "cp ", "mv ", "rm ",
		"npm ", "python ", "bash ", "sh ", "curl ", "wget ", "touch ", "chmod ",
		"./", "export ", "grep ", "find ", "make ", "docker ",
	}
	lower := strings.ToLower(text)
	for _, kw := range keywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func looksLikeProse(text string) bool {
	for _, r := range text {
		if r >= 0x4e00 && r <= 0x9fff {
			return true
		}
	}
	return strings.Contains(text, "我将") || strings.Contains(text, "以下")
}
