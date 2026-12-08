package cloud

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/anytty/anytty/access/engine/endpoint"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
)

// AccountBootstrapRequest is the one-shot same-account first connection.
// The Controller attestation is only used to admit Edge signaling; the
// persistent credential is the daemon-issued Grant returned by AccountOpen.
type AccountBootstrapRequest struct {
	EndpointID         endpoint.EndpointID
	DaemonIdentity     endpoint.DaemonIdentity
	Route              endpoint.AccessRoute // managed WebRTC route
	Locator            *cloudv1.EdgeLocator
	Attestation        *cloudv1.AccountDeviceAttestation
	AttestationProduct cloudv1.ClientProduct
	Identity           remoteauth.ClientAccessIdentity
	Signer             cloudclient.Signer
	ClientLabel        string
}

// openAccountCloudPeer is a test seam for the full signaling/WebRTC bootstrap.
// Production always uses the normal Cloud peer exchange path.
var openAccountCloudPeer = openResolvedCloudPeer

// BootstrapAccountPeer opens one Edge signaling/WebRTC attempt and runs
// AccountOpen over the resulting DataChannel. It reuses the normal Cloud peer
// and exchange path; it never downgrades to CapabilityOpen or bearer access.
// The bootstrap peer is always released before returning.
func BootstrapAccountPeer(ctx context.Context, peers PeerFactory, cloud *cloudclient.Client, request AccountBootstrapRequest) (remoteauth.ClientAccountResult, error) {
	if ctx == nil || peers == nil || cloud == nil || request.Signer == nil {
		return remoteauth.ClientAccountResult{}, errors.New("account bootstrap dependencies are incomplete")
	}
	if strings.TrimSpace(string(request.EndpointID)) == "" || request.DaemonIdentity.Validate(true) != nil ||
		request.Locator == nil || request.Attestation == nil || request.Identity.ValidatePublic() != nil ||
		request.AttestationProduct < cloudv1.ClientProduct_CLIENT_PRODUCT_TUI || request.AttestationProduct > cloudv1.ClientProduct_CLIENT_PRODUCT_DESKTOP_GUI {
		return remoteauth.ClientAccountResult{}, errors.New("account bootstrap request is incomplete")
	}
	route := request.Route
	if route.Kind != endpoint.RouteManagedWebRTC {
		return remoteauth.ClientAccountResult{}, errors.New("account bootstrap requires a managed WebRTC route")
	}
	if route.ID == "" {
		route.ID = endpoint.RouteID("cloud")
	}
	if route.TargetDeviceID != request.DaemonIdentity.DeviceID {
		return remoteauth.ClientAccountResult{}, errors.New("account bootstrap route targets another daemon")
	}
	target := endpoint.Endpoint{
		ID: request.EndpointID, Label: string(request.EndpointID), LabelSource: endpoint.SourceCloud,
		DaemonIdentity: request.DaemonIdentity, ConnectMode: endpoint.ConnectOnDemand, Enabled: true,
		Routes: map[endpoint.RouteID]endpoint.AccessRoute{route.ID: route},
	}
	attempt, err := clientruntime.NewAttemptRequest(target, route.ID, 1, clientruntime.ConnectIntentBackground)
	if err != nil {
		return remoteauth.ClientAccountResult{}, fmt.Errorf("account bootstrap attempt: %w", err)
	}
	resolved, err := cloudclient.NewAccountRoute(request.Locator, request.Attestation)
	if err != nil {
		return remoteauth.ClientAccountResult{}, err
	}
	var (
		accountResultMu sync.Mutex
		accountResult   remoteauth.ClientAccountResult
	)
	verify := func(ctx context.Context, opened *openedCloudPeer) error {
		var binding remoteauth.ChannelBinding
		if peerBinding := opened.TransportBinding(); peerBinding.Kind != "" {
			var bindErr error
			binding, bindErr = remoteauth.ChannelBindingFromTransport(peerBinding)
			if bindErr != nil {
				return fmt.Errorf("bind account bootstrap transport channel: %w", bindErr)
			}
		} else {
			fingerprint, err := opened.RemoteCertificateFingerprint()
			if err != nil {
				return fmt.Errorf("read account bootstrap DTLS fingerprint: %w", err)
			}
			binding, err = remoteauth.DTLSChannelBinding(fingerprint)
			if err != nil {
				return fmt.Errorf("bind account bootstrap DTLS channel: %w", err)
			}
		}
		handshakeTransport, err := opened.handshakeTransport()
		if err != nil {
			return fmt.Errorf("bind account bootstrap transport session: %w", err)
		}
		result, err := (remoteauth.ClientAccountHandshake{}).Join(ctx, handshakeTransport, remoteauth.ClientAccountRequest{
			ExpectedDeviceID: request.DaemonIdentity.DeviceID, ExpectedDeviceFingerprint: request.DaemonIdentity.DeviceFingerprint,
			Attestation: request.Attestation, ClientLabel: request.ClientLabel, Product: request.AttestationProduct,
			Identity: request.Identity, Signer: request.Signer, ChannelBinding: binding,
		})
		if err != nil {
			return fmt.Errorf("account bootstrap AccountOpen: %w", err)
		}
		accountResultMu.Lock()
		accountResult = result
		accountResultMu.Unlock()
		return nil
	}
	opened, err := openAccountCloudPeer(ctx, attempt, peers, cloud, resolved, request.Identity, request.Signer, request.AttestationProduct, nil, verify)
	accountResultMu.Lock()
	finalResult := accountResult
	accountResultMu.Unlock()
	if opened != nil {
		closeErr := opened.Close()
		if err != nil {
			return finalResult, err
		}
		if closeErr != nil {
			return finalResult, fmt.Errorf("close account bootstrap peer: %w", closeErr)
		}
	}
	if err != nil {
		return finalResult, err
	}
	return finalResult, nil
}
