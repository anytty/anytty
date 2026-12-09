package direct_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	accessdirect "github.com/anytty/anytty/access/direct"
	"github.com/anytty/anytty/access/engine/adapter/direct"
	peeradapter "github.com/anytty/anytty/access/engine/adapter/peer"
	"github.com/anytty/anytty/access/engine/endpoint"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	remote "github.com/anytty/anytty/access/remote"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/shared/remoteauth"
)

type directQUICFixture struct {
	server           *accessdirect.Server
	identity         remoteauth.Identity
	credential       remoteauth.ClientAccessCredential
	now              time.Time
	signalingAddress string
	iceAddress       string
}

func startDirectQUICFixture(t *testing.T, disableQUIC bool) *directQUICFixture {
	t.Helper()
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := remoteauth.NewIdentity("device-direct-quic", privateKey)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	clientIdentity, err := remoteauth.GenerateClientAccessIdentity("direct-quic", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	store, err := remoteauth.LoadAccessStore(t.TempDir(), identity, remoteauth.AccessStoreOptions{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	bundle, _, err := store.IssuePairingBundle(remoteauth.PairingIssueOptions{
		Policy: remoteauth.DefaultPersistentPolicy(), TicketTTL: time.Hour, GrantLifetime: time.Hour, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := remoteauth.EncodePairingBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	exchanged, err := store.RedeemPairingBundle(payload, clientIdentity.PublicKey, "direct-quic-e2e", now)
	if err != nil {
		t.Fatal(err)
	}
	accessCore, stopAccessCore := startAccessCoreForRemoteTest(t, directCoreAccessService{store: store})
	t.Cleanup(stopAccessCore)

	acceptor := remote.SessionAcceptor{
		SessionCore: accessCore,
		Identity:    identity,
		AccessStore: store,
		Now:         func() time.Time { return now },
	}
	ctx, cancel := context.WithCancel(context.Background())
	srv, err := accessdirect.Start(ctx, accessdirect.Options{
		Identity:        identity,
		SessionHandler:  acceptor,
		SignalingListen: "127.0.0.1:0",
		ICETCPListen:    "127.0.0.1:0",
		DisableQUIC:     disableQUIC,
		Now:             func() time.Time { return now },
	})
	if err != nil {
		cancel()
		t.Fatalf("accessdirect.Start: %v", err)
	}
	t.Cleanup(func() {
		cancel()
		srv.Close()
	})
	sigAddr, iceAddr := srv.Addresses()
	return &directQUICFixture{
		server:   srv,
		identity: identity,
		credential: remoteauth.ClientAccessCredential{
			Version:         3,
			EndpointID:      "direct-quic",
			Identity:        clientIdentity,
			CapabilityGrant: exchanged.Grant,
			UpdatedAt:       now,
		},
		now:              now,
		signalingAddress: sigAddr,
		iceAddress:       iceAddr,
	}
}

func (f *directQUICFixture) attempt(t *testing.T, generation clientruntime.SessionGeneration, fingerprintOverride string) clientruntime.AttemptRequest {
	t.Helper()
	fp := f.identity.Fingerprint
	if fingerprintOverride != "" {
		fp = fingerprintOverride
	}
	target := endpoint.Endpoint{
		ID: "direct-quic",
		DaemonIdentity: endpoint.DaemonIdentity{
			DeviceID:          f.identity.DeviceID,
			DeviceFingerprint: fp,
		},
		Routes: map[endpoint.RouteID]endpoint.AccessRoute{
			"lan": {
				ID:                 "lan",
				Kind:               endpoint.RouteDirectWebRTCTCP,
				Enabled:            true,
				Source:             endpoint.SourceManual,
				PolicySource:       endpoint.SourceUser,
				CredentialRef:      "credential:direct-quic",
				SignalingAddresses: []string{f.signalingAddress},
				ICETCPAddresses:    []string{f.iceAddress},
			},
		},
	}
	req, err := clientruntime.NewAttemptRequest(target, "lan", generation, clientruntime.ConnectIntentInteractive)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestDirectQUICIsFirstDefaultAndFallsBackToTCPTLS(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// 1. Default Direct server (QUIC + TCP/TLS): default Dialer MUST choose QUIC first.
	t.Run("DefaultUsesQUIC", func(t *testing.T) {
		f := startDirectQUICFixture(t, false)
		if f.server.QUICAddress() == "" {
			t.Fatal("expected Direct server to bind QUIC listener")
		}
		dialer := &direct.Dialer{
			Authorization: peeradapter.CapabilityAuthorizer{
				Credentials: directCredentialSource{credential: f.credential},
				Now:         func() time.Time { return f.now },
			},
			Now: func() time.Time { return f.now },
		}
		ready, err := dialer.Connect(ctx, f.attempt(t, 1, ""))
		if err != nil {
			t.Fatalf("direct.Dialer.Connect (QUIC default): %v", err)
		}
		defer ready.Close()

		ds, ok := ready.(*direct.Session)
		if !ok || ds.TransportSession() == nil {
			t.Fatalf("unexpected session type %T", ready)
		}
		if got := ds.TransportSession().Capabilities().TransportKind; got != "quic" {
			t.Fatalf("TransportKind = %q, want quic", got)
		}
		if snap, ok := ds.ConnectionSnapshot(time.Now()); !ok || snap.LocalProtocol != "quic" || snap.RemoteProtocol != "quic" {
			t.Fatalf("ConnectionSnapshot = %+v (ok=%v), want quic", snap, ok)
		}
		res, err := ready.(clientruntime.ApplicationReadyPeerSession).ExecuteApplication(ctx, &apipb.CommandEnvelope{
			Command: &apipb.CommandEnvelope_TerminalList{TerminalList: &apipb.TerminalListCommand{}},
		})
		if err != nil || res.GetTerminalList() == nil {
			t.Fatalf("TerminalList over Direct QUIC: res=%#v err=%v", res, err)
		}
	})

	// 2. Auth mismatch over QUIC must fail closed (never silently fall back to TCP/TLS).
	t.Run("AuthRejectionFailsClosed", func(t *testing.T) {
		f := startDirectQUICFixture(t, false)
		dialer := &direct.Dialer{
			Authorization: peeradapter.CapabilityAuthorizer{
				Credentials: directCredentialSource{credential: f.credential},
				Now:         func() time.Time { return f.now },
			},
			Now: func() time.Time { return f.now },
		}
		if ready, err := dialer.Connect(ctx, f.attempt(t, 2, "0000000000000000000000000000000000000000000000000000000000000000")); err == nil {
			_ = ready.Close()
			t.Fatal("expected tampered fingerprint to be rejected")
		}
	})

	// 3. When host has no QUIC listener (DisableQUIC=true, simulating UDP-blocked
	// firewall), the exact same Dialer automatically falls back to Direct TCP/TLS
	// (streammux) and completes Proto RPC cleanly.
	t.Run("AutomaticFallbackToTCPTLSWhenQUICUnavailable", func(t *testing.T) {
		f := startDirectQUICFixture(t, true)
		dialer := &direct.Dialer{
			Authorization: peeradapter.CapabilityAuthorizer{
				Credentials: directCredentialSource{credential: f.credential},
				Now:         func() time.Time { return f.now },
			},
			Now:             func() time.Time { return f.now },
			QUICDialTimeout: 300 * time.Millisecond,
		}
		ready, err := dialer.Connect(ctx, f.attempt(t, 3, ""))
		if err != nil {
			t.Fatalf("direct.Dialer.Connect (TCP/TLS fallback): %v", err)
		}
		defer ready.Close()

		ds := ready.(*direct.Session)
		if got := ds.TransportSession().Capabilities().TransportKind; got != "tcp-tls" {
			t.Fatalf("expected TCP/TLS fallback transport, got %q", got)
		}
		if snap, ok := ds.ConnectionSnapshot(time.Now()); !ok || snap.LocalProtocol != "tcp" || snap.RemoteProtocol != "tcp" {
			t.Fatalf("ConnectionSnapshot = %+v (ok=%v), want tcp", snap, ok)
		}
		res, err := ready.(clientruntime.ApplicationReadyPeerSession).ExecuteApplication(ctx, &apipb.CommandEnvelope{
			Command: &apipb.CommandEnvelope_TerminalList{TerminalList: &apipb.TerminalListCommand{}},
		})
		if err != nil || res.GetTerminalList() == nil {
			t.Fatalf("TerminalList over TCP/TLS fallback: res=%#v err=%v", res, err)
		}
	})
}

func TestDirectRouteControlBindingForQUICAndTCP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	for _, tc := range []struct {
		name        string
		disableQUIC bool
		wantKind    string
	}{
		{name: "QUIC", disableQUIC: false, wantKind: "quic"},
		{name: "TCPTLS", disableQUIC: true, wantKind: "tcp-tls"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := startDirectQUICFixture(t, tc.disableQUIC)
			const wantHandle uint64 = 4242

			var sawHandle atomic.Uint64
			var controlInvoked atomic.Int32
			dialer := &direct.Dialer{
				Authorization: peeradapter.CapabilityAuthorizer{
					Credentials: directCredentialSource{credential: f.credential},
					Now:         func() time.Time { return f.now },
				},
				RouteControl: func(networkHandle uint64) func(string, string, syscall.RawConn) error {
					sawHandle.Store(networkHandle)
					return func(_, _ string, raw syscall.RawConn) error {
						if raw != nil {
							controlInvoked.Add(1)
						}
						return nil
					}
				},
				DisableQUIC: tc.disableQUIC,
				Now:         func() time.Time { return f.now },
			}

			target := endpoint.Endpoint{
				ID: "direct-quic",
				DaemonIdentity: endpoint.DaemonIdentity{
					DeviceID:          f.identity.DeviceID,
					DeviceFingerprint: f.identity.Fingerprint,
				},
				Routes: map[endpoint.RouteID]endpoint.AccessRoute{
					"lan": {
						ID:                 "lan",
						Kind:               endpoint.RouteDirectWebRTCTCP,
						Enabled:            true,
						Source:             endpoint.SourceLAN,
						PolicySource:       endpoint.SourceLAN,
						CredentialRef:      "credential:direct-quic",
						SignalingAddresses: []string{f.signalingAddress},
						ICETCPAddresses:    []string{f.iceAddress},
						NetworkHandle:      wantHandle,
					},
				},
			}
			req, err := clientruntime.NewAttemptRequest(target, "lan", 1, clientruntime.ConnectIntentInteractive)
			if err != nil {
				t.Fatal(err)
			}
			ready, err := dialer.Connect(ctx, req)
			if err != nil {
				t.Fatalf("direct.Dialer.Connect (%s): %v", tc.name, err)
			}
			defer ready.Close()

			if got := ready.(*direct.Session).TransportSession().Capabilities().TransportKind; got != tc.wantKind {
				t.Fatalf("transport kind = %q, want %q", got, tc.wantKind)
			}
			if got := sawHandle.Load(); got != wantHandle {
				t.Fatalf("RouteControl handle = %d, want %d", got, wantHandle)
			}
			if got := controlInvoked.Load(); got == 0 {
				t.Fatalf("RouteControl socket hook was never invoked for %s", tc.name)
			}
		})
	}
}
