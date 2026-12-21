package auth

import (
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

func requestToFormatWithAuth(provider string, executor ProviderExecutor, auth *Auth, req cliproxyexecutor.Request, opts cliproxyexecutor.Options) sdktranslator.Format {
	if resolver, ok := executor.(interface {
		RequestToFormatWithAuth(*Auth, cliproxyexecutor.Request, cliproxyexecutor.Options) sdktranslator.Format
	}); ok {
		if format := resolver.RequestToFormatWithAuth(auth, req, opts); format != "" {
			return format
		}
	}
	return requestToFormat(provider, executor, req, opts)
}
