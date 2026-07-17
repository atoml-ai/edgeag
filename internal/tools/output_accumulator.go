package tools

import (
	"bytes"
	"sync"
)

// OutputAccumulator 输出累积器
type OutputAccumulator struct {
	mu      sync.Mutex
	stdout  bytes.Buffer
	stderr  bytes.Buffer
	maxSize int
}

// NewOutputAccumulator 创建输出累积器
func NewOutputAccumulator(maxSize int) *OutputAccumulator {
	if maxSize <= 0 {
		maxSize = 1024 * 1024 // 默认 1MB
	}
	return &OutputAccumulator{
		maxSize: maxSize,
	}
}

// WriteStdout 写入标准输出
func (a *OutputAccumulator) WriteStdout(data []byte) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.stdout.Len()+len(data) > a.maxSize {
		return
	}
	a.stdout.Write(data)
}

// WriteStderr 写入标准错误
func (a *OutputAccumulator) WriteStderr(data []byte) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.stderr.Len()+len(data) > a.maxSize {
		return
	}
	a.stderr.Write(data)
}

// StdoutString 获取标准输出
func (a *OutputAccumulator) StdoutString() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stdout.String()
}

// StderrString 获取标准错误
func (a *OutputAccumulator) StderrString() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stderr.String()
}

// String 获取完整输出
func (a *OutputAccumulator) String() string {
	a.mu.Lock()
	defer a.mu.Unlock()

	var buf bytes.Buffer
	if a.stdout.Len() > 0 {
		buf.WriteString(a.stdout.String())
	}
	if a.stderr.Len() > 0 {
		if buf.Len() > 0 {
			buf.WriteString("\n")
		}
		buf.WriteString(a.stderr.String())
	}
	return buf.String()
}

// Len 获取输出长度
func (a *OutputAccumulator) Len() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stdout.Len() + a.stderr.Len()
}

// IsTruncated 检查是否已截断
func (a *OutputAccumulator) IsTruncated() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stdout.Len() >= a.maxSize || a.stderr.Len() >= a.maxSize
}

// Reset 重置
func (a *OutputAccumulator) Reset() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.stdout.Reset()
	a.stderr.Reset()
}
