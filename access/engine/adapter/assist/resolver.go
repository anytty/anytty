package assist

import (
	"context"
	"crypto/ed25519"
	"time"

	endpointdomain "github.com/anytty/anytty/access/engine/endpoint"
)

// ResolvedAssistTarget is the public daemon/route projection returned by Cloud or LAN discovery.
type ResolvedAssistTarget struct {
	DeviceID          string
	DevicePublicKey   ed25519.PublicKey
	DeviceFingerprint string
	Route             endpointdomain.AccessRoute
	ExpiresAt         time.Time
}

// CodeResolver resolves a 9-digit code without granting any permission.
type CodeResolver interface {
	Resolve(ctx context.Context, code string) (ResolvedAssistTarget, error)
}
