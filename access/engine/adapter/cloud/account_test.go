package cloud

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/anytty/anytty/access/engine/endpoint"
	"github.com/anytty/anytty/access/engine/port"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestBootstrapAccountPeerUsesAccountAdmissionAndAccountOpen(t *testing.T) {
	original := openAccountCloudPeer
	t.Cleanup(func() { openAccountCloudPeer = original })
	now := time.Now().UTC()
	daemonIdentity, err := remoteauth.NewIdentity("bootstrap-daemon", ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x21}, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	store, err := remoteauth.LoadAccessStore(t.TempDir(), daemonIdentity, remoteauth.AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	controllerPublic, controllerPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	clientIdentity, err := remoteauth.GenerateClientAccessIdentity("bootstrap-endpoint", nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := remoteauth.NewPrivateClientAccessSigner(clientIdentity)
	if err != nil {
		t.Fatal(err)
	}
	attestation := &cloudv1.AccountDeviceAttestation{
		AccountId: "bootstrap-account", DaemonId: "bootstrap-daemon-id", ClientPublicKey: clientIdentity.PublicKey,
		IssuedAt: timestamppb.New(now), ExpiresAt: timestamppb.New(now.Add(5 * time.Minute)),
	}
	if err := remoteauth.SignAccountDeviceAttestation(controllerPrivate, "controller-account-key", attestation); err != nil {
		t.Fatal(err)
	}
	fingerprint := "sha-256:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44"
	binding, err := remoteauth.DTLSChannelBinding(fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	verifier := bootstrapAccountVerifier{publicKey: controllerPublic, accountID: "bootstrap-account", daemonID: "bootstrap-daemon-id", now: now}
	sawAccountResolution := false
	openAccountCloudPeer = func(ctx context.Context, _ clientruntime.AttemptRequest, _ PeerFactory, _ *cloudclient.Client, resolved *cloudclient.RouteResolution, _ remoteauth.ClientAccessIdentity, _ cloudclient.Signer, _ cloudv1.ClientProduct, _ func(clientruntime.EndpointPhase), verify func(context.Context, *openedCloudPeer) error) (*openedCloudPeer, error) {
		if resolved == nil || resolved.AccountAttestation() == nil || resolved.Locator() == nil {
			return nil, errors.New("bootstrap did not use an account-only resolution")
		}
		sawAccountResolution = true
		clientSession, serverSession, err := memory.NewSessionPair()
		if err != nil {
			return nil, err
		}
		clientControl, err := clientSession.OpenStream(ctx, internalprotocol.ControlStreamSpec())
		if err != nil {
			_ = clientSession.Close()
			_ = serverSession.Close()
			return nil, err
		}
		serverDone := make(chan error, 1)
		go func() {
			control, acceptErr := serverSession.AcceptStream(ctx)
			if acceptErr != nil {
				serverDone <- acceptErr
				return
			}
			carrier, carrierErr := remoteauth.NewMessageStreamTransport(control, serverSession.Done())
			if carrierErr != nil {
				serverDone <- carrierErr
				return
			}
			_, acceptErr = (remoteauth.ServerHandshake{Identity: daemonIdentity, AccessStore: store, Account: verifier}).Accept(ctx, carrier, binding)
			serverDone <- acceptErr
		}()
		opened := &openedCloudPeer{peer: bootstrapAccountPeer{fingerprint: fingerprint}, session: clientSession, control: clientControl}
		if err := verify(ctx, opened); err != nil {
			_ = opened.Close()
			<-serverDone
			return nil, err
		}
		if err := <-serverDone; err != nil {
			_ = opened.Close()
			return nil, err
		}
		return opened, nil
	}
	request := AccountBootstrapRequest{
		EndpointID: "bootstrap-endpoint", DaemonIdentity: endpoint.DaemonIdentity{DeviceID: daemonIdentity.DeviceID, DeviceFingerprint: daemonIdentity.Fingerprint},
		Route: endpoint.AccessRoute{
			ID: "cloud", Kind: endpoint.RouteManagedWebRTC, Enabled: true, Source: endpoint.SourceCloud, PolicySource: endpoint.SourceCloud,
			TargetDeviceID: daemonIdentity.DeviceID, RelayMode: endpoint.RelayAuto,
		},
		Locator:     &cloudv1.EdgeLocator{EdgeId: "edge-bootstrap", PublicEndpoint: "edge.example:41102", ServerName: "edge.example", CaCertificatePem: []byte("ca")},
		Attestation: attestation, AttestationProduct: cloudv1.ClientProduct_CLIENT_PRODUCT_CLI,
		Identity: clientIdentity, Signer: signer, ClientLabel: "CLI",
	}
	result, err := BootstrapAccountPeer(context.Background(), bootstrapAccountPeerFactory{}, &cloudclient.Client{}, request)
	if err != nil {
		t.Fatal(err)
	}
	if !sawAccountResolution || result.Grant == "" || result.Policy.Origin != remoteauth.GrantOriginAccountAttested ||
		!bytes.Equal(result.DevicePublicKey, daemonIdentity.PublicKey) {
		t.Fatalf("bootstrap result = %+v", result)
	}
}

func TestBootstrapAccountPeerRejectsNonManagedRoute(t *testing.T) {
	_, err := BootstrapAccountPeer(context.Background(), bootstrapAccountPeerFactory{}, &cloudclient.Client{}, AccountBootstrapRequest{
		EndpointID: "endpoint", DaemonIdentity: endpoint.DaemonIdentity{DeviceID: "device", DeviceFingerprint: "ed25519-sha256:device"},
		Route: endpoint.AccessRoute{ID: "local", Kind: endpoint.RouteLocalUnix}, Identity: remoteauth.ClientAccessIdentity{}, Signer: nil,
	})
	if err == nil {
		t.Fatal("non-managed bootstrap route was accepted")
	}
}

type bootstrapAccountVerifier struct {
	publicKey ed25519.PublicKey
	accountID string
	daemonID  string
	now       time.Time
}

func (verifier bootstrapAccountVerifier) VerifyAccountDeviceAttestation(_ context.Context, attestation *cloudv1.AccountDeviceAttestation, clientPublicKey ed25519.PublicKey) (remoteauth.AccountAttestationClaims, error) {
	if err := remoteauth.VerifyAccountDeviceAttestation(attestation, verifier.publicKey, verifier.accountID, verifier.daemonID, verifier.now); err != nil {
		return remoteauth.AccountAttestationClaims{}, err
	}
	return remoteauth.AccountAttestationClaims{AccountID: verifier.accountID, DaemonID: verifier.daemonID, ClientPublicKey: clientPublicKey}, nil
}

type bootstrapAccountPeerFactory struct{}

func (bootstrapAccountPeerFactory) OpenCloudPeer(context.Context, port.WebRTCConfig) (port.WebRTCPeer, error) {
	return nil, errors.New("test peer factory is not used")
}

type bootstrapAccountPeer struct{ fingerprint string }

func (bootstrapAccountPeer) Channel() port.WebRTCMessageChannel { return nil }
func (bootstrapAccountPeer) CreateOffer(context.Context) (string, error) {
	return "", errors.New("unused")
}
func (bootstrapAccountPeer) ApplyAnswer(context.Context, string, []port.ICECandidate) error {
	return errors.New("unused")
}
func (bootstrapAccountPeer) WaitReady(context.Context) error { return nil }
func (peer bootstrapAccountPeer) RemoteCertificateFingerprint() (string, error) {
	return peer.fingerprint, nil
}
func (bootstrapAccountPeer) ObservedPath() endpoint.Path { return endpoint.PathDirect }
func (bootstrapAccountPeer) Snapshot(time.Time) (port.WebRTCPeerSnapshot, bool) {
	return port.WebRTCPeerSnapshot{}, false
}
func (bootstrapAccountPeer) Close() error { return nil }

var _ port.WebRTCPeer = bootstrapAccountPeer{}
var _ transport.Transport = (*memory.Transport)(nil)
