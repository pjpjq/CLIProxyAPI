package helps

import (
	"strings"

	"github.com/MoeForge/moego/ojson"
)

// openAIStyleUsageNode also accepts providers that wrap OpenAI usage in data/result envelopes.
func openAIStyleUsageNode(root ojson.Result) ojson.Result {
	if usageNode := root.Get("usage"); hasOpenAIStyleUsageTokenFields(usageNode) {
		return usageNode
	}
	if usageNode := root.Get("response.usage"); hasOpenAIStyleUsageTokenFields(usageNode) {
		return usageNode
	}
	if usageNode := root.Get("data.usage"); hasOpenAIStyleUsageTokenFields(usageNode) {
		return usageNode
	}
	if usageNode := root.Get("result.usage"); hasOpenAIStyleUsageTokenFields(usageNode) {
		return usageNode
	}
	if usageNode := root.Get("usage"); usageNode.Exists() {
		return usageNode
	}
	return root.Get("response.usage")
}

// wrappedResponseServiceTier reads service_tier from data/result envelopes after upstream paths miss.
func wrappedResponseServiceTier(payload []byte) string {
	for _, path := range []string{"data.service_tier", "result.service_tier"} {
		if tier := strings.TrimSpace(ojson.GetBytesNoCopy(payload, path).String()); tier != "" {
			return strings.Clone(tier)
		}
	}
	return ""
}
