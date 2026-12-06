package auth

import (
	"strings"

	internalconfig "github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/thinking"
)

// CodexAPIKeyModelMaxInputModelTurns returns the per-model upstream input
// history guard. Zero means the guard is disabled.
//
// The configured-model resolution below intentionally mirrors the matching
// loop in CodexAPIKeyModelIsCompat instead of refactoring it: keeping this
// file self-contained means upstream changes to api_key_model_capabilities.go
// cannot conflict with the private turn-guard patch.
func CodexAPIKeyModelMaxInputModelTurns(cfg *internalconfig.Config, auth *Auth, model string) int {
	if cfg == nil || auth == nil || !strings.EqualFold(strings.TrimSpace(auth.Provider), "codex") {
		return 0
	}
	configured := resolveCodexInputGuardConfiguredModel(resolveCodexAPIKeyConfig(cfg, auth), model)
	if configured == nil {
		return 0
	}
	return configured.MaxInputModelTurns
}

func resolveCodexInputGuardConfiguredModel(entry *internalconfig.CodexKey, model string) *internalconfig.CodexModel {
	if entry == nil || len(entry.Models) == 0 {
		return nil
	}
	requested := strings.TrimSpace(model)
	if prefix := strings.TrimSpace(entry.Prefix); prefix != "" {
		prefixSlash := prefix + "/"
		if len(requested) > len(prefixSlash) && strings.EqualFold(requested[:len(prefixSlash)], prefixSlash) {
			requested = strings.TrimSpace(requested[len(prefixSlash):])
		}
	}
	if requested == "" {
		return nil
	}
	baseModel := strings.TrimSpace(thinking.ParseSuffix(requested).ModelName)
	if baseModel == "" {
		baseModel = requested
	}
	var firstMatch *internalconfig.CodexModel
	matchedUpstreamName := ""
	for i := range entry.Models {
		name := strings.TrimSpace(entry.Models[i].Name)
		alias := strings.TrimSpace(entry.Models[i].Alias)
		if name == "" {
			name = alias
		}
		if alias == "" {
			alias = name
		}
		if name == "" {
			continue
		}
		if strings.EqualFold(name, requested) || strings.EqualFold(name, baseModel) ||
			strings.EqualFold(alias, requested) || strings.EqualFold(alias, baseModel) {
			if entry.Models[i].MaxInputModelTurns > 0 {
				return &entry.Models[i]
			}
			if firstMatch == nil {
				firstMatch = &entry.Models[i]
				matchedUpstreamName = name
			}
		}
	}
	if matchedUpstreamName != "" {
		for i := range entry.Models {
			name := strings.TrimSpace(entry.Models[i].Name)
			if name == "" {
				name = strings.TrimSpace(entry.Models[i].Alias)
			}
			if strings.EqualFold(name, matchedUpstreamName) && entry.Models[i].MaxInputModelTurns > 0 {
				return &entry.Models[i]
			}
		}
	}
	return firstMatch
}
