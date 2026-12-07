package endpoint

import (
	"bytes"
	"crypto/ed25519"
	"testing"

	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"google.golang.org/protobuf/proto"
)

func TestAccountRoutesFromProjectionConvertsPublicRoutes(t *testing.T) {
	publicKey := ed25519.PublicKey(bytes.Repeat([]byte{0x41}, ed25519.PublicKeySize))
	identity := DaemonIdentity{DeviceID: "daemon-account-route", DeviceFingerprint: daemonPublicKeyFingerprint(publicKey)}
	projection := &remoteauthpb.AccountRouteProjection{
		Identity: &remoteauthpb.EndpointDaemonIdentity{DeviceId: identity.DeviceID, DevicePublicKey: publicKey, DeviceFingerprint: identity.DeviceFingerprint},
		Routes: []*remoteauthpb.EndpointRouteConfigV1{
			{
				SchemaVersion: 1, RouteId: "cloud", Enabled: true,
				Route: &remoteauthpb.EndpointRouteConfigV1_ManagedWebrtc{ManagedWebrtc: &remoteauthpb.ManagedWebRTCRouteConfig{TargetDeviceId: identity.DeviceID, RelayMode: remoteauthpb.ManagedWebRTCRelayMode_MANAGED_WEBRTC_RELAY_MODE_AUTO}},
			},
			{
				SchemaVersion: 1, RouteId: "direct", Enabled: true,
				Route: &remoteauthpb.EndpointRouteConfigV1_DirectWebrtcTcp{DirectWebrtcTcp: &remoteauthpb.DirectWebRTCTCPRouteConfig{SignalingAddresses: []string{"192.0.2.10:41120"}, IceTcpAddresses: []string{"192.0.2.10:41121"}}},
			},
		},
	}
	gotIdentity, routes, err := AccountRoutesFromProjection(projection)
	if err != nil {
		t.Fatal(err)
	}
	if gotIdentity != identity || len(routes) != 2 {
		t.Fatalf("account identity=%+v routes=%+v", gotIdentity, routes)
	}
	for _, route := range routes {
		if route.Source != SourceCloud || route.PolicySource != SourceCloud {
			t.Fatalf("account route source = %+v", route)
		}
	}
}

func TestAccountRoutesFromProjectionRejectsUnsafeRoutes(t *testing.T) {
	publicKey := ed25519.PublicKey(bytes.Repeat([]byte{0x42}, ed25519.PublicKeySize))
	identity := DaemonIdentity{DeviceID: "daemon-account-route", DeviceFingerprint: daemonPublicKeyFingerprint(publicKey)}
	base := func() *remoteauthpb.AccountRouteProjection {
		return &remoteauthpb.AccountRouteProjection{
			Identity: &remoteauthpb.EndpointDaemonIdentity{DeviceId: identity.DeviceID, DevicePublicKey: publicKey, DeviceFingerprint: identity.DeviceFingerprint},
		}
	}
	direct := &remoteauthpb.EndpointRouteConfigV1{
		SchemaVersion: 1, RouteId: "direct", Enabled: true,
		Route: &remoteauthpb.EndpointRouteConfigV1_DirectWebrtcTcp{DirectWebrtcTcp: &remoteauthpb.DirectWebRTCTCPRouteConfig{SignalingAddresses: []string{"192.0.2.10:41120"}, IceTcpAddresses: []string{"192.0.2.10:41121"}}},
	}
	tests := []struct {
		name       string
		projection *remoteauthpb.AccountRouteProjection
	}{
		{name: "nil"},
		{name: "missing identity", projection: &remoteauthpb.AccountRouteProjection{}},
		{name: "local unix", projection: func() *remoteauthpb.AccountRouteProjection {
			value := base()
			value.Routes = []*remoteauthpb.EndpointRouteConfigV1{{SchemaVersion: 1, RouteId: "local", Enabled: true, Route: &remoteauthpb.EndpointRouteConfigV1_LocalUnix{LocalUnix: &remoteauthpb.LocalUnixRouteConfig{Socket: "auto"}}}}
			return value
		}()},
		{name: "credential ref", projection: func() *remoteauthpb.AccountRouteProjection {
			value := base()
			route := proto.Clone(direct).(*remoteauthpb.EndpointRouteConfigV1)
			route.CredentialRef = "managed-ref"
			value.Routes = []*remoteauthpb.EndpointRouteConfigV1{route}
			return value
		}()},
		{name: "duplicate route", projection: func() *remoteauthpb.AccountRouteProjection {
			value := base()
			value.Routes = []*remoteauthpb.EndpointRouteConfigV1{direct, direct}
			return value
		}()},
		{name: "public key mismatch", projection: func() *remoteauthpb.AccountRouteProjection {
			value := base()
			value.Identity.DevicePublicKey = bytes.Repeat([]byte{0x43}, ed25519.PublicKeySize)
			value.Routes = []*remoteauthpb.EndpointRouteConfigV1{direct}
			return value
		}()},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, _, err := AccountRoutesFromProjection(test.projection); err == nil {
				t.Fatal("unsafe account projection was accepted")
			}
		})
	}
}
