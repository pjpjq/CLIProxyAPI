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
		outAuth, errInner = e.refreshLocked(ctx, auth, diskPath, homeEnabled, false)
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
