package codingagent

import (
	"testing"
)

func TestDefaultSystemPrompt(t *testing.T) {
	got := DefaultSystemPrompt()
	if got != "" {
		t.Errorf("DefaultSystemPrompt() = %q, want empty string (system prompt is now provided by Pipeline)", got)
	}
}

func TestDefaultSystemPrompt_AlwaysEmpty(t *testing.T) {
	// 多次调用应始终返回空字符串
	for i := 0; i < 10; i++ {
		got := DefaultSystemPrompt()
		if got != "" {
			t.Errorf("DefaultSystemPrompt() call %d = %q, want empty string", i, got)
		}
	}
}
