package tools

import (
	"fmt"
	"strings"
)

const (
	// DefaultMaxBytes 默认最大字节数
	DefaultMaxBytes = 1024 * 1024 // 1MB
	// DefaultMaxLines 默认最大行数
	DefaultMaxLines = 10000
)

// TruncationResult 截断结果
type TruncationResult struct {
	Content       string `json:"content"`
	Truncated     bool   `json:"truncated"`
	OriginalSize  int    `json:"original_size"`
	TruncatedSize int    `json:"truncated_size"`
	Reason        string `json:"reason,omitempty"`
}

// Truncate 截断内容
func Truncate(content string, maxBytes, maxLines int) TruncationResult {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	if maxLines <= 0 {
		maxLines = DefaultMaxLines
	}

	originalSize := len(content)
	lines := strings.Split(content, "\n")

	// 检查是否需要截断
	needTruncateByBytes := originalSize > maxBytes
	needTruncateByLines := len(lines) > maxLines

	if !needTruncateByBytes && !needTruncateByLines {
		return TruncationResult{
			Content:       content,
			Truncated:     false,
			OriginalSize:  originalSize,
			TruncatedSize: originalSize,
		}
	}

	// 按行数截断
	if needTruncateByLines {
		lines = lines[:maxLines]
	}

	// 按字节数截断（UTF-8 安全：回退到最后一个完整字符边界）
	result := strings.Join(lines, "\n")
	if len(result) > maxBytes {
		// 从 maxBytes 位置向前找到最后一个完整 UTF-8 字符的起始字节
		cut := maxBytes
		for cut > 0 && cut < len(result) && result[cut]&0xC0 == 0x80 {
			cut--
		}
		result = result[:cut]
	}

	truncatedSize := len(result)
	reason := ""
	if needTruncateByLines && needTruncateByBytes {
		reason = fmt.Sprintf("truncated to %d lines and %d bytes", maxLines, maxBytes)
	} else if needTruncateByLines {
		reason = fmt.Sprintf("truncated to %d lines", maxLines)
	} else {
		reason = fmt.Sprintf("truncated to %d bytes", maxBytes)
	}

	return TruncationResult{
		Content:       result,
		Truncated:     true,
		OriginalSize:  originalSize,
		TruncatedSize: truncatedSize,
		Reason:        reason,
	}
}

// FormatSize 格式化大小
func FormatSize(bytes int) string {
	const (
		KB = 1024
		MB = 1024 * KB
		GB = 1024 * MB
	)

	switch {
	case bytes >= GB:
		return fmt.Sprintf("%.2f GB", float64(bytes)/float64(GB))
	case bytes >= MB:
		return fmt.Sprintf("%.2f MB", float64(bytes)/float64(MB))
	case bytes >= KB:
		return fmt.Sprintf("%.2f KB", float64(bytes)/float64(KB))
	default:
		return fmt.Sprintf("%d bytes", bytes)
	}
}
