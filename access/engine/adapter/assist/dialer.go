package assist

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
)

// PeerSession is the already-established secure channel for one AssistOpen attempt.
type PeerSession interface {
	Transport() transport.Transport
	RemoteCertificateFingerprint() (string, error)
	Close() error
}

// ConnectFunc opens a peer for a resolved target.
type ConnectFunc func(ctx context.Context, target ResolvedAssistTarget) (PeerSession, error)

// ConnectOptions controls one ephemeral assistance join.
type ConnectOptions struct {
	Code             string
	ClientLabel      string
	RequestedLevel   remoteauth.AccessLevel
	Identity         remoteauth.ClientAccessIdentity
	Signer           remoteauth.ClientAccessSigner
	OnWaitingConsent func(requestID string, deadline time.Time)
}

// Dialer resolves a code, opens a peer, and executes AssistOpen.
type Dialer struct {
	Resolver CodeResolver
	Connect  ConnectFunc
	Random   io.Reader
	Now      func() time.Time
}

// Join returns the accepted ephemeral grant ID and session policy.
func (dialer Dialer) Join(ctx context.Context, options ConnectOptions) (remoteauth.ClientAssistResult, error) {
	target, err := dialer.Resolver.Resolve(ctx, options.Code)
	if err != nil {
		return remoteauth.ClientAssistResult{}, err
	}
	peer, err := dialer.Connect(ctx, target)
	if err != nil {
		return remoteauth.ClientAssistResult{}, err
	}
	defer peer.Close()
	fingerprint, err := peer.RemoteCertificateFingerprint()
	if err != nil {
		return remoteauth.ClientAssistResult{}, err
	}
	binding, err := remoteauth.DTLSChannelBinding(strings.TrimSpace(fingerprint))
	if err != nil {
		return remoteauth.ClientAssistResult{}, err
	}
	return (remoteauth.ClientAssistHandshake{Random: dialer.Random, Now: dialer.Now}).Join(ctx, peer.Transport(), remoteauth.ClientAssistRequest{
		ExpectedDeviceID: target.DeviceID, ExpectedDeviceFingerprint: target.DeviceFingerprint,
		AssistCode: options.Code, ClientLabel: options.ClientLabel, RequestedLevel: options.RequestedLevel,
		Identity: options.Identity, Signer: options.Signer, ChannelBinding: binding,
		OnWaitingConsent: options.OnWaitingConsent,
	})
}
