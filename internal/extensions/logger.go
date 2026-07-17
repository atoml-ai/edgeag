package extensions

import (
	"io"
	"log"
	"os"
)

// Logger 日志接口
type Logger interface {
	Printf(format string, v ...interface{})
	Println(v ...interface{})
}

// DefaultLogger 默认日志实现
type DefaultLogger struct {
	logger *log.Logger
}

// NewDefaultLogger 创建默认日志器
func NewDefaultLogger() *DefaultLogger {
	return &DefaultLogger{
		logger: log.New(os.Stderr, "", log.LstdFlags),
	}
}

// Printf 格式化打印
func (l *DefaultLogger) Printf(format string, v ...interface{}) {
	l.logger.Printf(format, v...)
}

// Println 打印行
func (l *DefaultLogger) Println(v ...interface{}) {
	l.logger.Println(v...)
}

// SetOutput 设置输出目标
func (l *DefaultLogger) SetOutput(w io.Writer) {
	l.logger.SetOutput(w)
}

// 全局日志实例
var defaultLogger Logger = NewDefaultLogger()

// SetLogger 设置全局日志器
func SetLogger(logger Logger) {
	if logger != nil {
		defaultLogger = logger
	}
}

// GetLogger 获取全局日志器
func GetLogger() Logger {
	return defaultLogger
}
