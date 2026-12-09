//go:build js || wasm

package cloud

import (
	"context"
	"errors"

	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/transport"
)

func supportsQUICPunch() bool { return false }

type clientPunchOfferState struct {
	hasSrflx      bool
	allowLoopback bool
}

func (state *clientPunchOfferState) closeAll() {}

type clientRelayOfferState struct{}

func (state *clientRelayOfferState) closeAll() {}

func prepareClientPunchOffer(
	_ context.Context,
	_ *cloudclient.RouteResolution,
	_ *cloudv1.ClientReady,
) (*clientPunchOfferState, *cloudv1.CloudPunchOffer, error) {
	return nil, nil, errors.New("Cloud QUIC punch is not supported on js/wasm")
}

func completeClientPunchSession(
	_ context.Context,
	_ *clientPunchOfferState,
	_ *cloudclient.SignalSession,
	_ *directAttemptEvents,
) (*openedCloudPeer, error) {
	return nil, errors.New("Cloud QUIC punch is not supported on js/wasm")
}

func prepareClientRelayOffer(
	_ context.Context,
	_ *cloudclient.RouteResolution,
	_ *cloudv1.ClientReady,
) (*clientRelayOfferState, *cloudv1.CloudPunchOffer, error) {
	return nil, nil, errors.New("Cloud QUIC relay is not supported on js/wasm")
}

func completeClientRelaySession(
	_ context.Context,
	_ *clientRelayOfferState,
	_ *cloudclient.SignalSession,
) (*openedCloudPeer, error) {
	return nil, errors.New("Cloud QUIC relay is not supported on js/wasm")
}

func fillCloudQUICConnectionSnapshot(_ *clientruntime.ConnectionSnapshot, _ transport.Session) {}
