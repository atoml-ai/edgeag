package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Logger 分类日志写入器
type Logger struct {
	dir      string
	category string
	file     *os.File
	mu       sync.Mutex
	lastDS   string // 上次写入的日期字符串 (YYYY-MM-DD)
}

var (
	agentLog  *Logger
	toolLog   *Logger
	errorLog  *Logger
	debugLog  *Logger
)

func init() {
	logDir := filepath.Join(os.Getenv("HOME"), ".ai-assistant", "logs")
	os.MkdirAll(logDir, 0o755)

	agentLog = NewLogger(logDir, "agent")
	toolLog = NewLogger(logDir, "tool")
	errorLog = NewLogger(logDir, "error")
	debugLog = NewLogger(logDir, "debug")
}

// NewLogger 创建日志写入器
func NewLogger(dir, category string) *Logger {
	return &Logger{dir: dir, category: category}
}

func (l *Logger) write(category, level, msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	ds := now.Format("2006-01-02")

	// 按天切分文件
	if l.file == nil || l.lastDS != ds {
		if l.file != nil {
			l.file.Close()
		}
		logFile := filepath.Join(l.dir, fmt.Sprintf("%s-%s.log", l.category, ds))
		f, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return
		}
		l.file = f
		l.lastDS = ds
	}

	ts := now.Format("15:04:05.000")
	l.file.WriteString(fmt.Sprintf("[%s] [%s] %s\n", ts, level, msg))
}

// Logf 写入 agent 日志
func Agentf(format string, args ...any) {
	agentLog.write("agent", "INFO", fmt.Sprintf(format, args...))
}

// Logf 写入 tool 日志
func Logf(category, level, format string, args ...any) {
	switch category {
	case "tool":
		toolLog.write("tool", level, fmt.Sprintf(format, args...))
	case "error":
		errorLog.write("error", level, fmt.Sprintf(format, args...))
	case "debug":
		debugLog.write("debug", level, fmt.Sprintf(format, args...))
	default:
		agentLog.write(category, level, fmt.Sprintf(format, args...))
	}
}

// Close 关闭所有日志文件
func CloseLogs() {
	for _, l := range []*Logger{agentLog, toolLog, errorLog, debugLog} {
		if l != nil && l.file != nil {
			l.file.Close()
		}
	}
}
