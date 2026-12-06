package agent

import (
	"strings"
	"testing"
)

func TestIsSubAgentEvent(t *testing.T) {
	sub := map[string]any{
		"payload": map[string]any{
			"payload": map[string]any{"session_id": "parent$$child"},
		},
	}
	if !isSubAgentEvent(sub) {
		t.Fatal("expected sub-agent event")
	}
	normal := map[string]any{
		"payload": map[string]any{
			"payload": map[string]any{"session_id": "normal"},
		},
	}
	if isSubAgentEvent(normal) {
		t.Fatal("normal event classified as sub-agent")
	}
}

func TestTruncateRunComplete(t *testing.T) {
	long := strings.Repeat("x", 200001)
	payload := map[string]any{
		"type": "run_complete",
		"payload": map[string]any{
			"payload": map[string]any{"text": long},
		},
	}
	out := truncateRunComplete(payload).(map[string]any)
	text := out["payload"].(map[string]any)["payload"].(map[string]any)["text"].(string)
	if !strings.HasPrefix(text, long[:200000]) || !strings.Contains(text, "正文过长已截断") {
		t.Fatalf("truncation failed: %d", len([]rune(text)))
	}
}
