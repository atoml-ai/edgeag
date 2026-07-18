package codingagent

import "testing"

func TestInferToolCallsFromText_ExplicitBashFence(t *testing.T) {
	// 显式 bash fence：即使前后有中文说明也允许（块内是真命令）
	content := "先创建目录：\n```bash\nmkdir -p ratelimit\n```\n"
	got := inferToolCallsFromText(content, 1)
	if len(got) != 1 || got[0].Function.Name != "bash" {
		t.Fatalf("expected bash from fenced block, got %#v", got)
	}
}

func TestInferToolCallsFromText_RejectDiagram(t *testing.T) {
	diagram := `用户请求 → cmd/ai-assistant/main.go (Gin Router)
  → handler.Prompt()
  → codingagent.Agent`
	if got := inferToolCallsFromText(diagram, 3); got != nil {
		t.Fatalf("diagram must not become bash, got %#v", got)
	}
}

func TestInferToolCallsFromText_RejectArrowProse(t *testing.T) {
	content := "前端 → handler.Prompt() → Agent Loop"
	if got := inferToolCallsFromText(content, 1); got != nil {
		t.Fatalf("arrow prose must not become bash, got %#v", got)
	}
}

func TestInferToolCallsFromText_PlainShell(t *testing.T) {
	content := "go test ./ratelimit/ -count=1"
	got := inferToolCallsFromText(content, 1)
	if len(got) != 1 {
		t.Fatalf("expected bash inference, got %#v", got)
	}
}

func TestInferToolCallsFromText_RejectUnlabeledFenceDiagram(t *testing.T) {
	content := "```\n用户请求 → handler.Prompt()\n```"
	if got := inferToolCallsFromText(content, 1); got != nil {
		t.Fatalf("unlabeled fence diagram must not become bash, got %#v", got)
	}
}
