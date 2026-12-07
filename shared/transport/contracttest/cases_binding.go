package contracttest

import (
	"crypto/sha256"
	"testing"

	"github.com/anytty/anytty/shared/transport"
)

func testCloseReasonValues(t *testing.T) {
	t.Helper()
	if transport.CloseReasonUnspecified != 0 {
		t.Fatalf("contracttest: CloseReasonUnspecified = %d, want zero value", transport.CloseReasonUnspecified)
	}
	cases := []struct {
		reason   transport.CloseReason
		label    string
		terminal bool
	}{
		{transport.CloseReasonUnspecified, "unspecified", false},
		{transport.CloseReasonNormal, "normal", false},
		{transport.CloseReasonAuthRevoked, "auth_revoked", true},
		{transport.CloseReasonAuthExpired, "auth_expired", true},
		{transport.CloseReasonEphemeralEnded, "ephemeral_ended", true},
		{transport.CloseReasonHostDenied, "host_denied", true},
	}
	for _, testCase := range cases {
		if got := testCase.reason.String(); got != testCase.label {
			t.Errorf("contracttest: CloseReason(%d).String() = %q, want %q", testCase.reason, got, testCase.label)
		}
		if got := testCase.reason.Terminal(); got != testCase.terminal {
			t.Errorf("contracttest: CloseReason(%d).Terminal() = %t, want %t", testCase.reason, got, testCase.terminal)
		}
	}
	unknown := transport.CloseReason(200)
	if got := unknown.String(); got != "unspecified" {
		t.Errorf("contracttest: unknown CloseReason.String() = %q, want %q", got, "unspecified")
	}
	if unknown.Terminal() {
		t.Error("contracttest: unknown CloseReason must not be terminal")
	}
}

func testChannelBindingValues(t *testing.T) {
	t.Helper()
	hash := sha256.Sum256([]byte("contracttest-reference"))
	kinds := []transport.ChannelBindingKind{
		transport.ChannelBindingDTLSCertSHA256,
		transport.ChannelBindingTLSExporter,
		transport.ChannelBindingSSHHostKey,
		transport.ChannelBindingLocalUnix,
	}
	for _, kind := range kinds {
		binding := transport.ChannelBinding{Kind: kind, Hash: hash}
		if err := binding.Validate(); err != nil {
			t.Errorf("contracttest: valid binding %q rejected: %v", kind, err)
		}
	}
	invalid := []struct {
		name    string
		binding transport.ChannelBinding
	}{
		{"empty kind", transport.ChannelBinding{Hash: hash}},
		{"unknown kind", transport.ChannelBinding{Kind: "made-up", Hash: hash}},
		{"zero hash", transport.ChannelBinding{Kind: transport.ChannelBindingLocalUnix}},
		{"zero value", transport.ChannelBinding{}},
	}
	for _, testCase := range invalid {
		if err := testCase.binding.Validate(); err == nil {
			t.Errorf("contracttest: invalid binding %q was accepted", testCase.name)
		}
	}
}

func testLifecycle(t *testing.T, factory Factory) {
	t.Helper()
	client, server := newPair(t, factory)
	requireReliable(t, client, server)

	sessions := []struct {
		name    string
		session transport.Session
	}{
		{"client", client},
		{"server", server},
	}
	for _, entry := range sessions {
		requireOpen(t, entry.session)
		binding, err := entry.session.PeerBinding()
		if err != nil {
			t.Fatalf("contracttest: %s PeerBinding: %v", entry.name, err)
		}
		if err := binding.Validate(); err != nil {
			t.Errorf("contracttest: %s PeerBinding is invalid: %v", entry.name, err)
		}
		_ = entry.session.Stats()
	}
}

func testCloseWithReason(t *testing.T, factory Factory) {
	t.Helper()
	reasons := []transport.CloseReason{
		transport.CloseReasonAuthRevoked,
		transport.CloseReasonAuthExpired,
		transport.CloseReasonEphemeralEnded,
		transport.CloseReasonHostDenied,
	}
	for _, reason := range reasons {
		t.Run(reason.String(), func(t *testing.T) {
			client, server := newPair(t, factory)
			requireOpen(t, client)
			requireOpen(t, server)

			if err := client.CloseWithReason(reason); err != nil {
				t.Fatalf("contracttest: CloseWithReason(%s): %v", reason, err)
			}
			waitDone(t, client)
			waitDone(t, server)

			if got := client.CloseReason(); got != reason {
				t.Errorf("contracttest: local CloseReason = %s, want %s", got, reason)
			}
			if got := server.CloseReason(); got != reason {
				t.Errorf("contracttest: peer CloseReason = %s, want %s", got, reason)
			}
			if !reason.Terminal() {
				t.Errorf("contracttest: %s must be terminal", reason)
			}

			// Close must be idempotent and the first terminal reason wins.
			if err := client.CloseWithReason(transport.CloseReasonNormal); err != nil {
				t.Errorf("contracttest: second CloseWithReason: %v", err)
			}
			if err := client.Close(); err != nil {
				t.Errorf("contracttest: Close after CloseWithReason: %v", err)
			}
			if got := client.CloseReason(); got != reason {
				t.Errorf("contracttest: CloseReason after repeated close = %s, want %s", got, reason)
			}
			if got := server.CloseReason(); got != reason {
				t.Errorf("contracttest: peer CloseReason after repeated close = %s, want %s", got, reason)
			}
		})
	}
}

func testCloseNormal(t *testing.T, factory Factory) {
	t.Helper()
	client, server := newPair(t, factory)
	requireOpen(t, client)
	requireOpen(t, server)

	if err := client.Close(); err != nil {
		t.Fatalf("contracttest: Close: %v", err)
	}
	waitDone(t, client)
	waitDone(t, server)

	if got := client.CloseReason(); got != transport.CloseReasonNormal {
		t.Errorf("contracttest: local CloseReason = %s, want normal", got)
	}
	if got := server.CloseReason(); got != transport.CloseReasonNormal {
		t.Errorf("contracttest: peer CloseReason = %s, want normal", got)
	}
	if transport.CloseReasonNormal.Terminal() {
		t.Error("contracttest: CloseReasonNormal must not be terminal")
	}
	if err := client.Close(); err != nil {
		t.Errorf("contracttest: repeated Close: %v", err)
	}
}
