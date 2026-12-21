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

func TestCodexInputTurnGuardPreservesNonLeadingControlItems(t *testing.T) {
	items := []map[string]any{
		codexInputGuardTestMessage("user", `<codex_internal_context source="user_goal">goal</codex_internal_context>`),
		{
			"type": "additional_tools",
			"role": "developer",
			"tools": []any{
				map[string]any{
					"type": "namespace",
					"name": "functions",
					"tools": []any{
						map[string]any{"type": "custom", "name": "exec"},
					},
				},
			},
		},
		codexInputGuardTestMessage("developer", "base developer prompt"),
	}
	for i := 0; i < 91; i++ {
		if i == 10 {
			items = append(items,
				map[string]any{"type": "configuration_update", "reasoning": map[string]string{"effort": "low"}},
				codexInputGuardTestMessage("developer", "<skills_instructions>mid</skills_instructions>"),
			)
		}
		if i == 80 {
			items = append(items, codexInputGuardTestMessage("developer", "recent developer hint"))
		}
		items = append(items,
			map[string]any{"type": "custom_tool_call", "call_id": fmt.Sprintf("call_%d", i), "name": "exec", "input": fmt.Sprintf("step(%d)", i)},
			map[string]any{"type": "custom_tool_call_output", "call_id": fmt.Sprintf("call_%d", i), "output": fmt.Sprintf("ok_%d", i)},
		)
	}
	items = append(items, codexInputGuardTestMessage("user", "final question"))

	doc := ojson.NewDoc(codexInputGuardTestPayload(t, items))
	if !applyCodexInputTurnGuardDoc(doc, 90) {
		t.Fatal("guard did not fold overflowing input")
	}
	got := doc.Get("input").Array()
	if len(got) < 6 {
		t.Fatalf("unexpectedly short input length: %d", len(got))
	}
	if got[0].Get("type").String() != "additional_tools" {
		t.Fatalf("got[0].type = %q, want additional_tools", got[0].Get("type").String())
	}
	if got[1].Get("role").String() != "developer" || got[1].Get("content.0.text").String() != "base developer prompt" {
		t.Fatalf("got[1] = %s, want base developer prompt", got[1].Raw)
	}
	if got[2].Get("type").String() != "configuration_update" {
		t.Fatalf("got[2].type = %q, want configuration_update", got[2].Get("type").String())
	}
	if got[3].Get("role").String() != "developer" || got[3].Get("content.0.text").String() != "<skills_instructions>mid</skills_instructions>" {
		t.Fatalf("got[3] = %s, want mid skills_instructions developer item", got[3].Raw)
	}
	folded := got[4]
	if folded.Get("role").String() != "user" {
		t.Fatalf("got[4].role = %q, want user", folded.Get("role").String())
	}
	foldedText := folded.Get("content.0.text").String()
	if !strings.Contains(foldedText, "CPA input-turn guard") {
		t.Fatalf("folded message missing guard marker: %.200s", foldedText)
	}
	for _, forbidden := range []string{"[additional_tools item omitted]", "[configuration_update item omitted]", "base developer prompt", "skills_instructions"} {
		if strings.Contains(foldedText, forbidden) {
			t.Fatalf("folded transcript unexpectedly absorbed control item %q: %.300s", forbidden, foldedText)
		}
	}
	recentDevCount := 0
	for i := 5; i < len(got); i++ {
		if got[i].Get("role").String() == "developer" && got[i].Get("content.0.text").String() == "recent developer hint" {
			recentDevCount++
		}
	}
	if recentDevCount != 1 {
		t.Fatalf("recent developer hint count after folded item = %d, want 1", recentDevCount)
	}
	if turns := codexInputGuardModelTurnCount(t, doc); turns != 30 {
		t.Fatalf("remaining model turns = %d, want 30", turns)
	}
	if got[len(got)-1].Get("content.0.text").String() != "final question" {
		t.Fatalf("last text = %q, want final question", got[len(got)-1].Get("content.0.text").String())
	}
}

func TestCodexInputTurnGuardKeepsStableFoldedPrefixAcrossStride(t *testing.T) {
	buildDoc := func(turns int) *ojson.Doc {
		items := []map[string]any{codexInputGuardTestMessage("user", "start")}
		for i := 1; i <= turns; i++ {
			items = append(items,
				codexInputGuardTestMessage("assistant", fmt.Sprintf("assistant-%02d", i)),
				codexInputGuardTestMessage("user", fmt.Sprintf("user-%02d", i)),
			)
		}
		return ojson.NewDoc(codexInputGuardTestPayload(t, items))
	}

	wantRemaining := map[int]int{7: 2, 8: 3, 11: 6}
	var baselineFolded string
	for _, turns := range []int{7, 8, 11} {
		doc := buildDoc(turns)
		if !applyCodexInputTurnGuardDoc(doc, 6) {
			t.Fatalf("turns=%d: expected guard to fold", turns)
		}
		got := doc.Get("input").Array()
		if len(got) == 0 {
			t.Fatalf("turns=%d: empty input", turns)
		}
		foldedRaw := got[0].Raw
		if baselineFolded == "" {
			baselineFolded = foldedRaw
		} else if foldedRaw != baselineFolded {
			t.Fatalf("turns=%d: folded prefix drifted inside stride window\ngot:  %s\nwant: %s", turns, foldedRaw, baselineFolded)
		}
		if rem := codexInputGuardModelTurnCount(t, doc); rem != wantRemaining[turns] {
			t.Fatalf("turns=%d: remaining model turns = %d, want %d", turns, rem, wantRemaining[turns])
		}
	}

	doc12 := buildDoc(12)
	if !applyCodexInputTurnGuardDoc(doc12, 6) {
		t.Fatal("turns=12: expected guard to fold")
	}
	if got12 := doc12.Get("input").Array()[0].Raw; got12 == baselineFolded {
		t.Fatal("turns=12: expected next stride chunk to advance folded prefix")
	}
	if rem12 := codexInputGuardModelTurnCount(t, doc12); rem12 != 2 {
		t.Fatalf("turns=12: remaining model turns = %d, want 2", rem12)
	}
}

func TestCodexInputTurnGuardKeepsExtendedToolCallOutputPairs(t *testing.T) {
	items := []map[string]any{
		codexInputGuardTestMessage("user", "start"),
		codexInputGuardTestMessage("assistant", "old-1"),
		codexInputGuardTestMessage("user", "run extended calls"),
		{"type": "local_shell_call", "call_id": "shell-1", "action": map[string]any{"type": "exec", "command": []string{"ls"}}},
		{"type": "computer_call", "call_id": "comp-1", "action": map[string]any{"type": "screenshot"}},
		codexInputGuardTestMessage("user", "interleave"),
		codexInputGuardTestMessage("assistant", "mid"),
		{"type": "local_shell_call_output", "call_id": "shell-1", "output": "shell done"},
		{"type": "computer_call_output", "call_id": "comp-1", "output": "screenshot done"},
		codexInputGuardTestMessage("assistant", "recent"),
		codexInputGuardTestMessage("user", "final"),
	}

	doc := ojson.NewDoc(codexInputGuardTestPayload(t, items))
	if !applyCodexInputTurnGuardDoc(doc, 2) {
		t.Fatal("guard did not fold overflowing input")
	}
	for index, item := range doc.Get("input").Array() {
		itemType := item.Get("type").String()
		if itemType == "local_shell_call_output" || itemType == "computer_call_output" {
			t.Fatalf("orphan %s survived at input[%d]: %s", itemType, index, doc.Bytes())
		}
	}
	foldedText := doc.Get("input.0.content.0.text").String()
	if !strings.Contains(foldedText, "Tool result (shell-1): shell done") {
		t.Fatalf("folded transcript missing local_shell_call_output: %.260s", foldedText)
	}
	if !strings.Contains(foldedText, "Tool result (comp-1): screenshot done") {
		t.Fatalf("folded transcript missing computer_call_output: %.260s", foldedText)
	}
}

func TestCodexInputTurnGuardTreatsAgentMessageAndCompactionAsTurnSeparators(t *testing.T) {
	items := []map[string]any{
		codexInputGuardTestMessage("user", `<codex_internal_context source="user_goal">goal</codex_internal_context>`),
		{
			"type": "additional_tools",
			"role": "developer",
			"tools": []any{
				map[string]any{
					"type": "namespace",
					"name": "functions",
					"tools": []any{
						map[string]any{"type": "custom", "name": "exec"},
					},
				},
			},
		},
		codexInputGuardTestMessage("developer", "base developer prompt"),
	}
	for i := 0; i < 55; i++ {
		items = append(items,
			codexInputGuardTestMessage("assistant", fmt.Sprintf("handled-%d", i)),
			map[string]any{
				"type":      "agent_message",
				"id":        fmt.Sprintf("amsg_%d", i),
				"author":    "/root/sub",
				"recipient": "/root",
				"content":   []any{map[string]string{"type": "input_text", "text": fmt.Sprintf("sub report %d", i)}},
			},
			map[string]any{
				"type":      "function_call",
				"call_id":   fmt.Sprintf("collab_%d", i),
				"namespace": "collaboration",
				"name":      "send_message",
				"arguments": fmt.Sprintf(`{"id":%d}`, i),
			},
			map[string]any{
				"type":    "function_call_output",
				"call_id": fmt.Sprintf("collab_%d", i),
				"output":  "sent",
			},
		)
	}
	items = append(items,
		map[string]any{"type": "compaction", "encrypted_content": "opaque"},
		codexInputGuardTestMessage("assistant", "after-compaction"),
		codexInputGuardTestMessage("user", "final question"),
	)

	doc := ojson.NewDoc(codexInputGuardTestPayload(t, items))
	if !applyCodexInputTurnGuardDoc(doc, 90) {
		t.Fatal("guard did not fold multi-agent / compaction conversation exceeding 90 real turns")
	}
	got := doc.Get("input").Array()
	if len(got) < 3 {
		t.Fatalf("unexpectedly short output: %d", len(got))
	}
	if got[0].Get("type").String() != "additional_tools" {
		t.Fatalf("got[0].type = %q, want additional_tools", got[0].Get("type").String())
	}
	if got[1].Get("role").String() != "developer" || got[1].Get("content.0.text").String() != "base developer prompt" {
		t.Fatalf("got[1] = %s, want base developer prompt", got[1].Raw)
	}
	foldedText := got[2].Get("content.0.text").String()
	if strings.Contains(foldedText, "[agent_message item omitted]") {
		t.Fatalf("folded transcript dropped agent_message text: %.300s", foldedText)
	}
	if !strings.Contains(foldedText, "[Agent message /root/sub -> /root]: sub report 0") {
		t.Fatalf("folded transcript missing preserved agent_message content: %.300s", foldedText)
	}
	if !strings.Contains(foldedText, "collaboration.send_message") {
		t.Fatalf("folded transcript missing namespaced tool call name: %.300s", foldedText)
	}
	if turns := codexInputGuardModelTurnCount(t, doc); turns > 90 {
		t.Fatalf("remaining model turns = %d, want <= 90", turns)
	}
	if got[len(got)-1].Get("content.0.text").String() != "final question" {
		t.Fatalf("last text = %q, want final question", got[len(got)-1].Get("content.0.text").String())
	}
}

func TestCodexInputTurnGuardSupportsMultiStageFoldingWithoutLosingTools(t *testing.T) {
	buildDoc := func(turns int) *ojson.Doc {
		items := []map[string]any{
			codexInputGuardTestMessage("user", `<codex_internal_context source="user_goal">goal</codex_internal_context>`),
			{
				"type": "additional_tools",
				"role": "developer",
				"tools": []any{
					map[string]any{
						"type": "namespace",
						"name": "functions",
						"tools": []any{
							map[string]any{"type": "custom", "name": "exec"},
						},
					},
				},
			},
			codexInputGuardTestMessage("developer", "base developer prompt"),
		}
		for i := 0; i < turns; i++ {
			items = append(items,
				codexInputGuardTestMessage("user", fmt.Sprintf("step-%d", i)),
				map[string]any{"type": "custom_tool_call", "call_id": fmt.Sprintf("c_%d", i), "name": "exec", "input": fmt.Sprintf("echo %d", i)},
				map[string]any{"type": "custom_tool_call_output", "call_id": fmt.Sprintf("c_%d", i), "output": fmt.Sprintf("ok-%d", i)},
			)
		}
		items = append(items, codexInputGuardTestMessage("user", "final"))
		return ojson.NewDoc(codexInputGuardTestPayload(t, items))
	}

	wantRemaining := map[int]int{91: 30, 151: 90, 152: 30, 165: 43}
	for _, turns := range []int{91, 151, 152, 165} {
		doc := buildDoc(turns)
		if !applyCodexInputTurnGuardDoc(doc, 90) {
			t.Fatalf("turns=%d: expected guard to fold", turns)
		}
		got := doc.Get("input").Array()
		if got[0].Get("type").String() != "additional_tools" {
			t.Fatalf("turns=%d: got[0].type = %q, want additional_tools", turns, got[0].Get("type").String())
		}
		if got[1].Get("role").String() != "developer" || got[1].Get("content.0.text").String() != "base developer prompt" {
			t.Fatalf("turns=%d: got[1] = %s, want developer", turns, got[1].Raw)
		}
		if rem := codexInputGuardModelTurnCount(t, doc); rem != wantRemaining[turns] {
			t.Fatalf("turns=%d: remaining model turns = %d, want %d", turns, rem, wantRemaining[turns])
		}
		if got[len(got)-1].Get("content.0.text").String() != "final" {
			t.Fatalf("turns=%d: last text = %q, want final", turns, got[len(got)-1].Get("content.0.text").String())
		}
	}
}
