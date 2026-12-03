package auth

import (
	"maps"
	"strings"
)

// ListModelRefreshCandidates returns detached model-registration inputs for enabled
// auths of one provider. It omits execution state (quota, model states and runtime);
// use List or GetByID when a complete auth snapshot is required.
func (m *Manager) ListModelRefreshCandidates(provider string) []*Auth {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	var candidates []*Auth
	for _, a := range m.auths {
		if a == nil || a.Disabled || !strings.EqualFold(a.Provider, provider) {
			continue
		}
		candidates = append(candidates, &Auth{
			ID: a.ID, RegistrationEpoch: a.RegistrationEpoch, Generation: a.Generation,
			Provider: a.Provider, Prefix: a.Prefix, Status: a.Status, StatusMessage: a.StatusMessage,
			ProxyURL:   a.ProxyURL,
			Attributes: maps.Clone(a.Attributes), Metadata: maps.Clone(a.Metadata),
			antigravityEnumRegistration:   a.antigravityEnumRegistration,
			antigravityEnumRegistrationID: a.antigravityEnumRegistrationID,
			antigravitySuppressionOwner:   a.antigravitySuppressionOwner,
			// Probe-skip inputs read by shouldSkipAntigravityModelProbe.
			Unavailable: a.Unavailable, NextRefreshAfter: a.NextRefreshAfter, NextRetryAfter: a.NextRetryAfter,
			RejectedAccessToken: a.RejectedAccessToken, RejectedSIWCAccessToken: a.RejectedSIWCAccessToken,
			RejectedRefreshToken: a.RejectedRefreshToken, RequiresSignIn: a.RequiresSignIn,
		})
		if a.LastError != nil {
			candidates[len(candidates)-1].LastError = a.LastError.Clone()
		}
	}
	return candidates
}
