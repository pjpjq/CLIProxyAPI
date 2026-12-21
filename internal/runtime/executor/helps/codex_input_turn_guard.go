package helps

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

const (
	codexInputTurnGuardItemMaxChars       = 1200
	codexInputTurnGuardTranscriptMaxChars = 24000
)

// shortcut: upstream compaction (executeCompact), token counting, and websocket steer
// paths do not thread auth into the payload finalizer, so the guard stays disabled
// there; upstreams like xingchi do not implement /responses/compact anyway. Upgrade
// by passing auth at those call sites if a upstream ever needs compaction folding.
func applyConfiguredCodexInputTurnGuardDoc(cfg *config.Config, auth *cliproxyauth.Auth, model string, doc *ojson.Doc) bool {
	if doc == nil {
		return false
	}
	limit := cliproxyauth.CodexAPIKeyModelMaxInputModelTurns(cfg, auth, model)
	if limit <= 0 {
		return false
	}
	return applyCodexInputTurnGuardDoc(doc, limit)
}

// applyConfiguredCodexInputTurnGuardBytes returns body unchanged unless the guard folds input.
func applyConfiguredCodexInputTurnGuardBytes(cfg *config.Config, auth *cliproxyauth.Auth, model string, body []byte) []byte {
	if len(body) == 0 || cliproxyauth.CodexAPIKeyModelMaxInputModelTurns(cfg, auth, model) <= 0 {
		return body
	}
	doc := ojson.NewDoc(body)
	if !applyConfiguredCodexInputTurnGuardDoc(cfg, auth, model, doc) {
		return body
	}
	return doc.Bytes()
}

func applyCodexInputTurnGuardDoc(doc *ojson.Doc, maxModelTurns int) bool {
	if doc == nil || maxModelTurns <= 0 {
		return false
	}
	input := doc.Get("input")
	if !input.IsArray() {
		return false
	}
	items := input.Array()
	modelTurns := len(codexInputGuardModelTurnStarts(items))
	if modelTurns <= maxModelTurns {
		return false
	}

	cut := codexInputGuardCutoff(items, maxModelTurns)
	cut = codexInputGuardCleanCut(items, cut)
	if cut < 0 {
		cut = 0
	}
	if cut > len(items) {
		cut = len(items)
	}
	preserved := make([]ojson.Result, 0)
	toFold := make([]ojson.Result, 0, cut)
	for i := 0; i < cut; i++ {
		if codexInputItemIsPreservedControl(items[i]) {
			preserved = append(preserved, items[i])
			continue
		}
		toFold = append(toFold, items[i])
	}
	if len(toFold) == 0 {
		return false
	}

	foldedRaw, err := codexInputGuardFoldedMessageJSON(toFold, len(toFold))
	if err != nil {
		return false
	}
	var out bytes.Buffer
	out.WriteByte('[')
	writeItem := func(raw string) {
		if out.Len() > 1 {
			out.WriteByte(',')
		}
		out.WriteString(raw)
	}
	for i := range preserved {
		writeItem(preserved[i].Raw)
	}
	writeItem(foldedRaw)
	for i := cut; i < len(items); i++ {
		writeItem(items[i].Raw)
	}
	out.WriteByte(']')
	return doc.SetRaw("input", out.String()) == nil
}

func codexInputItemIsPreservedControl(item ojson.Result) bool {
	typeName := strings.ToLower(strings.TrimSpace(item.Get("type").String()))
	switch typeName {
	case "additional_tools", "configuration_update":
		return true
	}
	role := strings.ToLower(strings.TrimSpace(item.Get("role").String()))
	return role == "system" || role == "developer"
}

func codexInputGuardCutoff(items []ojson.Result, maxModelTurns int) int {
	keepRecent := maxModelTurns / 3
	if keepRecent < 1 {
		keepRecent = 1
	}
	if keepRecent > maxModelTurns {
		keepRecent = maxModelTurns
	}
	starts := codexInputGuardModelTurnStarts(items)
	if len(starts) <= maxModelTurns {
		return len(items)
	}
	stride := maxModelTurns - keepRecent + 1
	chunks := (len(starts) - maxModelTurns + stride - 1) / stride
	foldTurns := chunks * stride
	if foldTurns >= len(starts) {
		return len(items)
	}
	return starts[foldTurns]
}

func codexInputGuardModelTurnStarts(items []ojson.Result) []int {
	starts := make([]int, 0)
	inModelTurn := false
	for i := range items {
		if codexInputItemIsModelOutput(items[i]) {
			if !inModelTurn {
				starts = append(starts, i)
				inModelTurn = true
			}
			continue
		}
		inModelTurn = false
	}
	return starts
}

func codexInputGuardCleanCut(items []ojson.Result, cut int) int {
	if cut < 0 {
		return 0
	}
	if cut > len(items) {
		return len(items)
	}
	for cut < len(items) {
		foldedCallIDs := make(map[string]struct{})
		for i := 0; i < cut; i++ {
			if !codexInputItemIsToolCall(items[i]) {
				continue
			}
			if callID := codexInputItemCallID(items[i]); callID != "" {
				foldedCallIDs[callID] = struct{}{}
			}
		}
		furthest := -1
		if len(foldedCallIDs) > 0 {
			for i := cut; i < len(items); i++ {
				if !codexInputItemIsToolOutput(items[i]) {
					continue
				}
				if _, ok := foldedCallIDs[codexInputItemCallID(items[i])]; ok {
					furthest = i
				}
			}
		}
		if furthest < cut {
			break
		}
		cut = furthest + 1
	}
	return cut
}

func codexInputItemIsModelOutput(item ojson.Result) bool {
	typeName := strings.ToLower(strings.TrimSpace(item.Get("type").String()))
	if typeName == "agent_message" || typeName == "compaction" {
		return false
	}
	role := strings.ToLower(strings.TrimSpace(item.Get("role").String()))
	if role == "assistant" {
		return true
	}
	switch typeName {
	case "reasoning", "function_call", "custom_tool_call", "local_shell_call", "shell_call", "computer_call", "apply_patch_call", "tool_search_call", "web_search_call", "image_generation_call", "mcp_call", "code_interpreter_call", "file_search_call":
		return true
	default:
		return false
	}
}

func codexInputItemIsToolCall(item ojson.Result) bool {
	switch strings.ToLower(strings.TrimSpace(item.Get("type").String())) {
	case "function_call", "custom_tool_call", "local_shell_call", "shell_call", "computer_call", "apply_patch_call", "tool_search_call":
		return true
	default:
		return false
	}
}

func codexInputItemIsToolOutput(item ojson.Result) bool {
	switch strings.ToLower(strings.TrimSpace(item.Get("type").String())) {
	case "function_call_output", "custom_tool_call_output", "local_shell_call_output", "shell_call_output", "computer_call_output", "apply_patch_call_output", "tool_search_output":
		return true
	default:
		return false
	}
}

func codexInputItemCallID(item ojson.Result) string {
	for _, key := range []string{"call_id", "id"} {
		if value := strings.TrimSpace(item.Get(key).String()); value != "" {
			return value
		}
	}
	return ""
}

func codexInputGuardFoldedMessageJSON(items []ojson.Result, foldedCount int) (string, error) {
	lines := make([]string, 0, len(items))
	for i := range items {
		if rendered := renderCodexInputGuardItem(items[i]); rendered != "" {
			lines = append(lines, rendered)
		}
	}
	body := strings.Join(lines, "\n\n")
	if body == "" {
		body = "(empty)"
	}
	body = clampCodexInputGuardMiddle(body, codexInputTurnGuardTranscriptMaxChars)
	text := fmt.Sprintf(
		"[CPA input-turn guard: %d earlier conversation items were compacted locally to stay within the upstream model-turn limit. This is a lossy transcript; encrypted reasoning and oversized tool output are omitted or truncated. Continue using this transcript together with the recent messages that follow.]\n\n%s",
		foldedCount,
		body,
	)
	folded := map[string]any{
		"type": "message",
		"role": "user",
		"content": []any{
			map[string]string{"type": "input_text", "text": text},
		},
	}
	encoded, err := json.Marshal(folded)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func renderCodexInputGuardItem(item ojson.Result) string {
	typeName := strings.ToLower(strings.TrimSpace(item.Get("type").String()))
	role := strings.ToLower(strings.TrimSpace(item.Get("role").String()))
	if codexInputItemIsToolCall(item) {
		name := strings.TrimSpace(item.Get("name").String())
		if namespace := strings.TrimSpace(item.Get("namespace").String()); namespace != "" && !strings.HasPrefix(name, namespace+".") {
			name = namespace + "." + name
		}
		arguments := strings.TrimSpace(item.Get("arguments").String())
		if arguments == "" {
			arguments = strings.TrimSpace(item.Get("input").String())
		}
		return fmt.Sprintf("[Assistant tool_call %s(%s)]", name, clampCodexInputGuardMiddle(arguments, codexInputTurnGuardItemMaxChars))
	}
	if codexInputItemIsToolOutput(item) {
		output := strings.TrimSpace(item.Get("output").String())
		if output == "" {
			output = strings.TrimSpace(item.Get("content").String())
		}
		return fmt.Sprintf("[Tool result (%s): %s]", codexInputItemCallID(item), clampCodexInputGuardMiddle(output, codexInputTurnGuardItemMaxChars))
	}
	if typeName == "reasoning" {
		texts := make([]string, 0)
		for _, part := range item.Get("summary").Array() {
			if text := strings.TrimSpace(part.Get("text").String()); text != "" {
				texts = append(texts, text)
			}
		}
		if len(texts) == 0 {
			return "[Reasoning omitted]"
		}
		return "[Reasoning]: " + clampCodexInputGuardMiddle(strings.Join(texts, "\n"), codexInputTurnGuardItemMaxChars)
	}
	if typeName == "agent_message" {
		author := strings.TrimSpace(item.Get("author").String())
		recipient := strings.TrimSpace(item.Get("recipient").String())
		header := "[Agent message"
		if author != "" || recipient != "" {
			header = fmt.Sprintf("[Agent message %s -> %s", author, recipient)
		}
		text := strings.TrimSpace(codexInputGuardContentText(item))
		if text == "" {
			return header + " omitted]"
		}
		return header + "]: " + clampCodexInputGuardMiddle(text, codexInputTurnGuardItemMaxChars)
	}
	if role != "" {
		label := role
		if label == "user" {
			label = "User"
		} else if label == "assistant" {
			label = "Assistant"
		} else {
			label = strings.ToUpper(label[:1]) + label[1:]
		}
		return fmt.Sprintf("[%s]: %s", label, clampCodexInputGuardMiddle(codexInputGuardContentText(item), codexInputTurnGuardItemMaxChars))
	}
	if typeName != "" {
		return "[" + typeName + " item omitted]"
	}
	return ""
}

func codexInputGuardContentText(item ojson.Result) string {
	content := item.Get("content")
	if content.Type == ojson.String {
		return content.String()
	}
	if content.IsArray() {
		parts := make([]string, 0)
		for _, part := range content.Array() {
			if text := part.Get("text").String(); text != "" {
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, "")
	}
	if text := content.Get("text").String(); text != "" {
		return text
	}
	return ""
}

func clampCodexInputGuardMiddle(value string, maxChars int) string {
	if maxChars <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= maxChars {
		return value
	}
	head := maxChars / 2
	tail := maxChars - head
	omitted := len(runes) - maxChars
	return string(runes[:head]) + fmt.Sprintf("\n... [truncated %d chars] ...\n", omitted) + string(runes[len(runes)-tail:])
}
