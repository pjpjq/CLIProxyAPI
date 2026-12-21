package diff

import (
	"strings"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
)

func TestDiffOpenAICompatibility_WireAPIVisibleWithoutSecrets(t *testing.T) {
	oldList := []config.OpenAICompatibility{{
		Name:          "provider-a",
		APIKeyEntries: []config.OpenAICompatibilityAPIKey{{APIKey: "old-secret-key"}},
	}}
	newList := []config.OpenAICompatibility{{
		Name:          "provider-a",
		WireAPI:       "responses",
		APIKeyEntries: []config.OpenAICompatibilityAPIKey{{APIKey: "new-secret-key"}},
	}}

	changes := DiffOpenAICompatibility(oldList, newList)
	expectContains(t, changes, `provider updated: provider-a (wire-api "" -> "responses")`)
	for _, change := range changes {
		if strings.Contains(change, "old-secret-key") || strings.Contains(change, "new-secret-key") {
			t.Fatalf("diff leaked API key material: %s", change)
		}
	}
}
