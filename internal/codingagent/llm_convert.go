package codingagent

// toolsToLLMDefs 将工具列表转换为LLM工具定义
func toolsToLLMDefs(tools []Tool) []LLMToolDef {
	defs := make([]LLMToolDef, 0, len(tools))
	for _, t := range tools {
		defs = append(defs, LLMToolDef{
			Type: "function",
			Function: LLMFunctionDef{
				Name:        t.Name(),
				Description: t.Description(),
				Parameters:  t.ParamSchema(),
			},
		})
	}
	return defs
}

// convertToLLMMessages 将AgentMessage转换为LLM消息
func convertToLLMMessages(msgs []*AgentMessage) []LLMChatMessage {
	var result []LLMChatMessage
	for _, m := range msgs {
		if m.IsUI {
			continue
		}
		content := m.Content
		switch m.Role {
		case RoleTool:
			if content == "" {
				content = "(no output)"
			}
		case RoleAssistant:
			if content == "" && len(m.ToolCalls) > 0 {
				content = ""
			}
		}
		msg := LLMChatMessage{
			Role:             string(m.Role),
			Content:          content,
			ToolCallID:       m.ToolCallID,
			ReasoningContent: m.ReasoningContent,
		}
		for _, tc := range m.ToolCalls {
			toolType := tc.Type
			if toolType == "" {
				toolType = "function"
			}
			msg.ToolCalls = append(msg.ToolCalls, ToolCall{
				Index: tc.Index,
				ID:    tc.ID,
				Type:  toolType,
				Function: FunctionCall{
					Name:      tc.Function.Name,
					Arguments: tc.Function.Arguments,
				},
			})
		}
		result = append(result, msg)
	}
	return result
}
