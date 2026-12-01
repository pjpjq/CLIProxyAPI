package helps

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

func codexInputGuardTestMessage(role, text string) map[string]any {
	contentType := "input_text"
	if role == "assistant" {
		contentType = "output_text"
	}
	return map[string]any{
		"type":    "message",
		"role":    role,
		"content": []any{map[string]string{"type": contentType, "text": text}},
	}
}

func codexInputGuardTestPayload(t *testing.T, items []map[string]any) []byte {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"input": items})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return payload
}

func codexInputGuardModelTurnCount(t *testing.T, doc *ojson.Doc) int {
	t.Helper()
	return len(codexInputGuardModelTurnStarts(doc.Get("input").Array()))
}

func TestCodexInputTurnGuardFoldsModelTurnOverflow(t *testing.T) {
	items := []map[string]any{
		codexInputGuardTestMessage("developer", "keep the developer instruction"),
		codexInputGuardTestMessage("user", "start"),
	}
	for i := 1; i <= 91; i++ {
		items = append(items, codexInputGuardTestMessage("assistant", fmt.Sprintf("assistant-%02d", i)))
		if i < 91 {
			items = append(items, codexInputGuardTestMessage("user", fmt.Sprintf("continue-%02d", i)))
		}
	}
	items = append(items, codexInputGuardTestMessage("user", "final question"))

	doc := ojson.NewDoc(codexInputGuardTestPayload(t, items))
	if !applyCodexInputTurnGuardDoc(doc, 90) {
		t.Fatal("guard did not fold overflowing input")
	}
	got := doc.Get("input").Array()
	if len(got) >= len(items) {
		t.Fatalf("input length = %d, want fewer than original %d", len(got), len(items))
	}
	if turns := codexInputGuardModelTurnCount(t, doc); turns != 30 {
		t.Fatalf("remaining model turns = %d, want 30", turns)
	}
	if role := got[0].Get("role").String(); role != "developer" {
		t.Fatalf("first role = %q, want preserved developer", role)
	}
	foldedText := got[1].Get("content.0.text").String()
	if !strings.Contains(foldedText, "CPA input-turn guard") || !strings.Contains(foldedText, "assistant-01") {
		t.Fatalf("folded transcript missing marker or old content: %.200s", foldedText)
	}
	last := got[len(got)-1]
	if text := last.Get("content.0.text").String(); text != "final question" {
		t.Fatalf("last text = %q, want final question", text)
	}
}

func TestCodexInputTurnGuardKeepsToolCallPairs(t *testing.T) {
	items := []map[string]any{codexInputGuardTestMessage("user", "start")}
	for i := 1; i <= 5; i++ {
		items = append(items, codexInputGuardTestMessage("assistant", fmt.Sprintf("old-%d", i)))
	}
	items = append(items, codexInputGuardTestMessage("user", "use tools"))
	items = append(items,
		map[string]any{"type": "function_call", "call_id": "call-1", "name": "exec", "arguments": "{}"},
		map[string]any{"type": "function_call", "call_id": "call-2", "name": "exec", "arguments": "{}"},
		map[string]any{"type": "function_call_output", "call_id": "call-1", "output": "done"},
		map[string]any{"type": "function_call_output", "call_id": "call-2", "output": "done"},
		codexInputGuardTestMessage("assistant", "recent"),
		codexInputGuardTestMessage("user", "final"),
	)

	doc := ojson.NewDoc(codexInputGuardTestPayload(t, items))
	if !applyCodexInputTurnGuardDoc(doc, 2) {
		t.Fatal("guard did not fold overflowing input")
	}
	for index, item := range doc.Get("input").Array() {
		if item.Get("type").String() == "function_call_output" && item.Get("call_id").String() == "call-1" {
			t.Fatalf("function_call_output survived without its folded call at input[%d]: %s", index, doc.Bytes())
		}
	}
	foldedText := doc.Get("input.0.content.0.text").String()
	if !strings.Contains(foldedText, "Tool result (call-1): done") {
		t.Fatalf("folded transcript did not retain the tool pair: %.240s", foldedText)
	}
	if !strings.Contains(foldedText, "Tool result (call-2): done") {
		t.Fatalf("folded transcript did not retain the second tool pair: %.240s", foldedText)
	}
}

func TestCodexInputTurnGuardLeavesLimitBoundaryUnchanged(t *testing.T) {
	items := []map[string]any{codexInputGuardTestMessage("user", "start")}
	for i := 1; i <= 6; i++ {
		items = append(items, codexInputGuardTestMessage("assistant", fmt.Sprintf("assistant-%d", i)))
		if i < 6 {
			items = append(items, codexInputGuardTestMessage("user", fmt.Sprintf("continue-%d", i)))
		}
	}
	payload := codexInputGuardTestPayload(t, items)
	doc := ojson.NewDoc(payload)
	if applyCodexInputTurnGuardDoc(doc, 6) {
		t.Fatal("guard folded input exactly at the configured boundary")
	}
	if string(doc.Bytes()) != string(payload) {
		t.Fatal("boundary payload changed")
	}
}

func TestCodexInputTurnGuardCountsContiguousModelOutputAsOneTurn(t *testing.T) {
	items := []map[string]any{codexInputGuardTestMessage("user", "start")}
	for i := 1; i <= 100; i++ {
		items = append(items, codexInputGuardTestMessage("assistant", fmt.Sprintf("assistant-%d", i)))
	}
	payload := codexInputGuardTestPayload(t, items)
	doc := ojson.NewDoc(payload)
	if applyCodexInputTurnGuardDoc(doc, 6) {
		t.Fatal("guard folded one contiguous model-output group as though it were 100 turns")
	}
	if string(doc.Bytes()) != string(payload) {
		t.Fatal("contiguous model-output payload changed")
	}
}

func TestPayloadFinalizerAppliesConfiguredCodexInputTurnGuard(t *testing.T) {
	cfg := &config.Config{CodexKey: []config.CodexKey{{
		APIKey:  "codex-key",
		BaseURL: "https://xingchi.example/v1",
		Models:  []config.CodexModel{{Name: "gpt-test", MaxInputModelTurns: 6}},
	}}}
	auth := &cliproxyauth.Auth{
		Provider: "codex",
		Attributes: map[string]string{
			cliproxyauth.AttributeAuthKind: cliproxyauth.AuthKindAPIKey,
			cliproxyauth.AttributeAPIKey:   "codex-key",
			"base_url":                     "https://xingchi.example/v1",
		},
	}
	items := []map[string]any{codexInputGuardTestMessage("user", "start")}
	for i := 1; i <= 7; i++ {
		items = append(items, codexInputGuardTestMessage("assistant", fmt.Sprintf("assistant-%d", i)))
		if i < 7 {
			items = append(items, codexInputGuardTestMessage("user", fmt.Sprintf("continue-%d", i)))
		}
	}
	payload := codexInputGuardTestPayload(t, items)
	req := cliproxyexecutor.Request{Model: "gpt-test", Payload: payload}
	finalize := NewPayloadFinalizer(cfg, "codex", "gpt-test", "codex", "", payload, req, cliproxyexecutor.Options{}, auth)
	out := finalize(payload)
	if !strings.Contains(string(out), "CPA input-turn guard") {
		t.Fatalf("finalizer did not insert folded transcript: %.300s", out)
	}
	outDoc := ojson.NewDoc(out)
	assistantMessages := 0
	for _, item := range outDoc.Get("input").Array() {
		if item.Get("type").String() == "message" && item.Get("role").String() == "assistant" {
			assistantMessages++
		}
	}
	if assistantMessages > 2 {
		t.Fatalf("finalizer left %d native assistant messages, want at most 2", assistantMessages)
	}
	doc := ojson.NewDoc(payload)
	FinalizePayloadDoc(WithPayloadFinalizer(t.Context(), finalize), doc)
	if turns := codexInputGuardModelTurnCount(t, doc); turns != 2 {
		t.Fatalf("tracked finalizer left %d model turns, want 2", turns)
	}
}
