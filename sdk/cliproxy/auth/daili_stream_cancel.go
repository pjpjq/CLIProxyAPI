package auth

import (
	"context"
	"net/http"

	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

func isClassifiedBadGateway(err error) bool {
	return err != nil && statusCodeFromError(err) == http.StatusBadGateway && errorCodeFromError(err) == transientTransportErrorCode
}

// discardOrDrainCanceledStream drains a canceled stream asynchronously so a
// late classified 502 error is still accounted for without holding the client
// stream open. Returning the launcher lets the caller start the goroutine from
// a LIFO defer after all other deferred checks on local state finish.
func discardOrDrainCanceledStream(
	ctx context.Context,
	remaining <-chan cliproxyexecutor.StreamChunk,
	alreadyFailed bool,
	forward *bool,
	emit func(cliproxyexecutor.StreamChunk) bool,
) func() {
	if remaining == nil || alreadyFailed || ctx == nil || ctx.Err() == nil {
		discardStreamChunks(remaining)
		return nil
	}
	*forward = false
	return func() {
		go func() {
			recorded := false
			for chunk := range remaining {
				if !recorded && isClassifiedBadGateway(chunk.Err) {
					emit(chunk)
					recorded = true
				}
			}
		}()
	}
}
