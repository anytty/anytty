package sessions

import "context"

type remoteSessionContextKey struct{}

// WithRemoteSessionInfo attaches the authenticated remote session metadata to a transport context.
func WithRemoteSessionInfo(ctx context.Context, info RemoteSessionInfo) context.Context {
	return context.WithValue(ctx, remoteSessionContextKey{}, info)
}

// RemoteSessionInfoFromContext reads authenticated remote session metadata.
func RemoteSessionInfoFromContext(ctx context.Context) (RemoteSessionInfo, bool) {
	info, ok := ctx.Value(remoteSessionContextKey{}).(RemoteSessionInfo)
	return info, ok
}
