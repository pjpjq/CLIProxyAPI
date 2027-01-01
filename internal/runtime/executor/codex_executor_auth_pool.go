package executor

import (
	"context"
	"fmt"
	"path/filepath"

	codexauth "github.com/router-for-me/CLIProxyAPI/v8/internal/auth/codex"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	sdkauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/auth"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func (e *CodexExecutor) refreshPooled(ctx context.Context, cfg *config.Config, auth *cliproxyauth.Auth, diskPath string, homeEnabled bool) (*cliproxyauth.Auth, error) {
	var outAuth *cliproxyauth.Auth
	// Serialize refresh and publication together without holding the pool
	// or vault write lock across the upstream OAuth request.
	refreshLockPath := filepath.Join(cfg.RuntimeAuthDir, filepath.Base(diskPath)+".refresh")
	errLock := codexauth.WithFileLock(refreshLockPath, func() error {
		var errInner error
		outAuth, errInner = e.refreshLocked(context.WithValue(ctx, codexRefreshSkipDiskPersistKey{}, true), auth, diskPath, homeEnabled)
		if errInner != nil || outAuth == nil || outAuth.CodexRefreshPatch == nil {
			return errInner
		}
		persisted := outAuth.Clone()
		saved, errSave := sdkauth.GetTokenStore().Save(ctx, persisted)
		if errSave != nil {
			return errSave
		}
		if saved == "" {
			return fmt.Errorf("codex executor: credential was removed during refresh")
		}
		outAuth.Metadata = persisted.Metadata
		return nil
	})
	return outAuth, errLock
}

// codexRefreshSkipDiskPersistKey marks pooled refreshes; the token store publishes them instead.
type codexRefreshSkipDiskPersistKey struct{}

func codexRefreshSkipsDiskPersist(ctx context.Context) bool {
	skip, _ := ctx.Value(codexRefreshSkipDiskPersistKey{}).(bool)
	return skip
}

// dailiAuthoritativeCodexAuthPath maps runtime projections to the vault file when pooling is enabled.
func dailiAuthoritativeCodexAuthPath(cfg *config.Config, candidate string) string {
	if cfg == nil || cfg.RuntimeAuthDir == "" {
		return candidate
	}
	if store, ok := sdkauth.GetTokenStore().(*sdkauth.FileTokenStore); ok {
		return store.AuthoritativeAuthPath(candidate)
	}
	return candidate
}
