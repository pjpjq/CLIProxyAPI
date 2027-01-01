package management

import (
	"context"

	sdkAuth "github.com/router-for-me/CLIProxyAPI/v8/sdk/auth"
	log "github.com/sirupsen/logrus"
)

func (h *Handler) writeManagedAuthFile(path string, create bool, write func(string) error) error {
	if store, ok := h.tokenStoreWithBaseDir().(interface {
		WriteManagedAuthFile(string, bool, func(string) error) error
	}); ok {
		return store.WriteManagedAuthFile(path, create, write)
	}
	return write(path)
}

func (h *Handler) observePooledPluginSave(ctx context.Context) (context.Context, *sdkAuth.PooledFileSave) {
	if h == nil {
		return ctx, nil
	}
	if store, ok := h.tokenStoreWithBaseDir().(*sdkAuth.FileTokenStore); ok {
		return store.ObservePooledFileSave(ctx)
	}
	return ctx, nil
}

func (rb *savedPluginRecordRollback) finalizePooledSave() {
	if rb != nil && !rb.poolSave.Captured() {
		rb.poolSave = nil
	}
}

func (rb savedPluginRecordRollback) rollbackPooledRecord() bool {
	restored, err := rb.poolSave.Rollback()
	if err != nil {
		log.WithError(err).WithField("path", rb.diskPath).Warn("failed to roll back pooled plugin auth token")
	}
	return restored && err == nil
}
