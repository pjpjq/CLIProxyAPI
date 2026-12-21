package auth

import "net/http"

func isClassifiedBadGateway(err error) bool {
	return err != nil && statusCodeFromError(err) == http.StatusBadGateway && errorCodeFromError(err) == transientTransportErrorCode
}
