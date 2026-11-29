package auth

import (
	"testing"

	internalconfig "github.com/router-for-me/CLIProxyAPI/v8/internal/config"
)

func TestCodexAPIKeyModelMaxInputModelTurns(t *testing.T) {
	cfg := &internalconfig.Config{CodexKey: []internalconfig.CodexKey{{
		APIKey:  "codex-key",
		BaseURL: "https://xingchi.example/v1",
		Models: []internalconfig.CodexModel{
			{Name: "gpt-test", Alias: "xingchi-alias", MaxInputModelTurns: 90},
			{Name: "native-model"},
		},
	}}}
	auth := &Auth{
		Provider: "codex",
		Attributes: map[string]string{
			AttributeAuthKind: AuthKindAPIKey,
			AttributeAPIKey:   "codex-key",
			"base_url":        "https://xingchi.example/v1",
		},
	}
	for _, model := range []string{"gpt-test", "xingchi-alias", "gpt-test(high)"} {
		if got := CodexAPIKeyModelMaxInputModelTurns(cfg, auth, model); got != 90 {
			t.Fatalf("MaxInputModelTurns(%q) = %d, want 90", model, got)
		}
	}
	if got := CodexAPIKeyModelMaxInputModelTurns(cfg, auth, "native-model"); got != 0 {
		t.Fatalf("native MaxInputModelTurns = %d, want 0", got)
	}
	if got := CodexAPIKeyModelMaxInputModelTurns(cfg, &Auth{Provider: "claude", Attributes: auth.Attributes}, "gpt-test"); got != 0 {
		t.Fatalf("non-codex MaxInputModelTurns = %d, want 0", got)
	}
}
