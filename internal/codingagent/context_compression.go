package codingagent

import (
	"fmt"
	"strings"
	"unicode"
)

// ContextCompressor 上下文压缩器配置
type ContextCompressor struct {
	MaxTokens    int  // 最大 token 数（估算）
	MaxMessages  int  // 最大消息数
	KeepRecent   int  // 保留最近 N 轮对话
	SummarizeOld bool // 是否压缩旧消息
}

// DefaultCompressor 默认压缩配置
func DefaultCompressor() *ContextCompressor {
	return &ContextCompressor{
		MaxTokens:    8000,
		MaxMessages:  50,
		KeepRecent:   5,
		SummarizeOld: true,
	}
}

// TokenEstimator Token 估算器
type TokenEstimator struct {
	avgCharsPerToken float64
}

// NewTokenEstimator 创建 Token 估算器
func NewTokenEstimator() *TokenEstimator {
	return &TokenEstimator{
		avgCharsPerToken: 4.0, // 平均每个 token 约 4 个字符
	}
}

// Estimate 估算文本的 token 数量
func (e *TokenEstimator) Estimate(text string) int {
	if text == "" {
		return 0
	}

	// 移除多余空白
	text = strings.TrimSpace(text)

	// 计算字符数
	charCount := len(text)

	// 估算 token 数量
	tokenCount := int(float64(charCount) / e.avgCharsPerToken)

	// 至少 1 个 token
	if tokenCount == 0 {
		tokenCount = 1
	}

	return tokenCount
}

// EstimateMessages 估算消息列表的 token 数量
func (e *TokenEstimator) EstimateMessages(messages []*AgentMessage) int {
	total := 0
	for _, msg := range messages {
		total += e.Estimate(msg.Content)
		// 每条消息额外开销
		total += 4
	}
	return total
}

// CountWords 统计单词数量
func CountWords(text string) int {
	words := strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r)
	})
	return len(words)
}

// CountLines 统计行数
func CountLines(text string) int {
	if text == "" {
		return 0
	}
	return strings.Count(text, "\n") + 1
}

// TransformContext 上下文压缩：裁剪历史、压缩旧消息
// 在 convertToLLM 之前调用
func (a *Agent) TransformContext(messages []*AgentMessage) []*AgentMessage {
	if len(messages) <= 2 {
		return messages
	}

	compressor := DefaultCompressor()

	// 1. 保留 system prompt（第一条）
	systemMsg := messages[0]
	userMessages := messages[1:]

	// 2. 按轮次分组（user + assistant + tool 结果为一轮）
	rounds := splitIntoRounds(userMessages)

	// 3. 如果消息数未超限，直接返回
	if len(rounds) <= compressor.MaxMessages/3 {
		return messages
	}

	// 4. 压缩旧轮次，保留最近 N 轮
	keepRounds := compressor.KeepRecent
	if keepRounds > len(rounds) {
		keepRounds = len(rounds)
	}

	oldRounds := rounds[:len(rounds)-keepRounds]
	newRounds := rounds[len(rounds)-keepRounds:]

	// 5. 将旧轮次压缩为摘要
	var compressed []*AgentMessage
	if compressor.SummarizeOld && len(oldRounds) > 0 {
		summary := summarizeRounds(oldRounds)
		compressed = append(compressed, &AgentMessage{
			Role:    RoleUser,
			Content: fmt.Sprintf("[系统提示] 以下是之前对话的摘要：\n%s", summary),
		})
		compressed = append(compressed, &AgentMessage{
			Role:    RoleAssistant,
			Content: "好的，我已了解之前的对话内容。请继续。",
		})
	}

	// 6. 组合最终消息
	result := []*AgentMessage{systemMsg}
	result = append(result, compressed...)
	for _, round := range newRounds {
		result = append(result, round...)
	}

	return result
}

// splitIntoRounds 将消息按对话轮次分组
func splitIntoRounds(messages []*AgentMessage) [][]*AgentMessage {
	var rounds [][]*AgentMessage
	var currentRound []*AgentMessage

	for _, msg := range messages {
		currentRound = append(currentRound, msg)
		// 当遇到 assistant 回复且没有工具调用时，结束当前轮次
		if msg.Role == RoleAssistant && len(msg.ToolCalls) == 0 {
			rounds = append(rounds, currentRound)
			currentRound = nil
		}
	}

	// 处理最后未完成的轮次
	if len(currentRound) > 0 {
		rounds = append(rounds, currentRound)
	}

	return rounds
}

// summarizeRounds 将多轮对话压缩为摘要
func summarizeRounds(rounds [][]*AgentMessage) string {
	var summaries []string

	for i, round := range rounds {
		var userMsg, assistantMsg string
		for _, msg := range round {
			switch msg.Role {
			case RoleUser:
				userMsg = truncate(msg.Content, 100)
			case RoleAssistant:
				if msg.Content != "" {
					assistantMsg = truncate(msg.Content, 100)
				}
			}
		}

		if userMsg != "" || assistantMsg != "" {
			summary := fmt.Sprintf("第%d轮: 用户提出「%s」，助手回复「%s」", i+1, userMsg, assistantMsg)
			summaries = append(summaries, summary)
		}
	}

	return strings.Join(summaries, "\n")
}

// EstimateTokens 估算 token 数（平均每个 token 约 4 个字符）
func EstimateTokens(text string) int {
	estimator := NewTokenEstimator()
	return estimator.Estimate(text)
}