package config

import "testing"

func TestCodexModelMaxInputModelTurnsV8Decoding(t *testing.T) {
	cfg, err := ParseConfigBytes([]byte(`api-keys:
  codex:
    - name: xingchi
      base-url: https://api.example/v1
      models:
        - name: gpt-test
          max-input-model-turns: 90
      keys:
        - api-key: test-key
`))
	if err != nil {
		t.Fatalf("ParseConfigBytes() error = %v", err)
	}
	if len(cfg.CodexKey) != 1 || len(cfg.CodexKey[0].Models) != 1 {
		t.Fatalf("unexpected codex config: %+v", cfg.CodexKey)
	}
	if got := cfg.CodexKey[0].Models[0].MaxInputModelTurns; got != 90 {
		t.Fatalf("MaxInputModelTurns = %d, want 90", got)
	}
}
