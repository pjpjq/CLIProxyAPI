package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

func TestCodexExecutorInputTurnGuardFoldsOverflowBeforeUpstream(t *testing.T) {
	var upstreamBody []byte
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_1\",\"status\":\"completed\",\"model\":\"gpt-test\",\"output\":[{\"type\":\"message\",\"id\":\"msg_1\",\"role\":\"assistant\",\"status\":\"completed\",\"content\":[{\"type\":\"output_text\",\"text\":\"ok\"}]}],\"usage\":{\"input_tokens\":5,\"output_tokens\":2,\"total_tokens\":7}}}\n\n"))
	}))
	defer upstream.Close()

	cfg := &config.Config{CodexKey: []config.CodexKey{{
		APIKey:  "codex-key",
		BaseURL: upstream.URL + "/v1",
		Models:  []config.CodexModel{{Name: "gpt-test", MaxInputModelTurns: 6}},
	}}}
	executor := NewCodexExecutor(cfg)
	auth := &cliproxyauth.Auth{
		Provider: "codex",
		Attributes: map[string]string{
			cliproxyauth.AttributeAuthKind: cliproxyauth.AuthKindAPIKey,
			cliproxyauth.AttributeAPIKey:   "codex-key",
			"base_url":                     upstream.URL + "/v1",
		},
	}
	items := []map[string]any{
		{"type": "message", "role": "user", "content": []any{map[string]string{"type": "input_text", "text": "start"}}},
	}
	for i := 1; i <= 7; i++ {
		items = append(items, map[string]any{
			"type":    "message",
			"role":    "assistant",
			"content": []any{map[string]string{"type": "output_text", "text": fmt.Sprintf("assistant-%d", i)}},
		})
		if i < 7 {
			items = append(items, map[string]any{
				"type":    "message",
				"role":    "user",
				"content": []any{map[string]string{"type": "input_text", "text": fmt.Sprintf("continue-%d", i)}},
			})
		}
	}
	payload, errMarshal := json.Marshal(map[string]any{"model": "gpt-test", "input": items})
	if errMarshal != nil {
		t.Fatalf("Marshal() error = %v", errMarshal)
	}
	_, err := executor.Execute(context.Background(), auth, cliproxyexecutor.Request{
		Model:   "gpt-test",
		Payload: payload,
	}, cliproxyexecutor.Options{SourceFormat: sdktranslator.FormatOpenAIResponse})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !strings.Contains(string(upstreamBody), "CPA input-turn guard") {
		t.Fatalf("upstream body missing folded transcript: %.300s", upstreamBody)
	}
	assistantMessages := 0
	for _, item := range ojson.GetBytes(upstreamBody, "input").Array() {
		if item.Get("type").String() == "message" && item.Get("role").String() == "assistant" {
			assistantMessages++
		}
	}
	if assistantMessages > 2 {
		t.Fatalf("upstream body has %d native assistant messages, want at most 2: %.400s", assistantMessages, upstreamBody)
	}
}
