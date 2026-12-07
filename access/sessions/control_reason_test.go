package sessions

import (
	"io"
	"sync"
	"testing"

	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
)

func TestCloseReasonAliasesTransportEnum(t *testing.T) {
	cases := []struct {
		name string
		got  CloseReason
		want transport.CloseReason
	}{
		{"unspecified", CloseReasonUnspecified, transport.CloseReasonUnspecified},
		{"normal", CloseReasonNormal, transport.CloseReasonNormal},
		{"auth_revoked", CloseReasonAuthRevoked, transport.CloseReasonAuthRevoked},
		{"auth_expired", CloseReasonAuthExpired, transport.CloseReasonAuthExpired},
		{"ephemeral_ended", CloseReasonEphemeralEnded, transport.CloseReasonEphemeralEnded},
		{"host_denied", CloseReasonHostDenied, transport.CloseReasonHostDenied},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if testCase.got != testCase.want {
				t.Fatalf("sessions value %d != transport value %d", testCase.got, testCase.want)
			}
			if got := transport.CloseReason(testCase.got); got != testCase.want {
				t.Fatalf("converted value = %d, want %d", got, testCase.want)
			}
		})
	}
	if CloseReasonUnspecified != 0 {
		t.Fatalf("CloseReasonUnspecified = %d, want zero value", CloseReasonUnspecified)
	}
}

func TestCloseReasonStringAndTerminal(t *testing.T) {
	cases := []struct {
		reason   CloseReason
		label    string
		terminal bool
	}{
		{CloseReasonUnspecified, "unspecified", false},
		{CloseReasonNormal, "normal", false},
		{CloseReasonAuthRevoked, "auth_revoked", true},
		{CloseReasonAuthExpired, "auth_expired", true},
		{CloseReasonEphemeralEnded, "ephemeral_ended", true},
		{CloseReasonHostDenied, "host_denied", true},
	}
	for _, testCase := range cases {
		if got := testCase.reason.String(); got != testCase.label {
			t.Errorf("CloseReason(%d).String() = %q, want %q", testCase.reason, got, testCase.label)
		}
		if got := testCase.reason.Terminal(); got != testCase.terminal {
			t.Errorf("CloseReason(%d).Terminal() = %t, want %t", testCase.reason, got, testCase.terminal)
		}
	}
	unknown := CloseReason(200)
	if got := unknown.String(); got != "unspecified" {
		t.Errorf("unknown CloseReason.String() = %q, want unspecified", got)
	}
	if unknown.Terminal() {
		t.Error("unknown CloseReason must not be terminal")
	}
}

type reasonedTestTransport struct {
	mu        sync.Mutex
	reason    transport.CloseReason
	reasoned  bool
	plainDone bool
}

var _ transport.Transport = (*reasonedTestTransport)(nil)
var _ transport.ReasonedCloser = (*reasonedTestTransport)(nil)

func (connection *reasonedTestTransport) Send([]byte) error { return nil }

func (connection *reasonedTestTransport) Recv() ([]byte, error) { return nil, io.EOF }

func (connection *reasonedTestTransport) Done() <-chan struct{} {
	done := make(chan struct{})
	close(done)
	return done
}

func (connection *reasonedTestTransport) Close() error {
	connection.mu.Lock()
	connection.plainDone = true
	connection.mu.Unlock()
	return nil
}

func (connection *reasonedTestTransport) CloseWithReason(reason transport.CloseReason) error {
	connection.mu.Lock()
	connection.reason = reason
	connection.reasoned = true
	connection.mu.Unlock()
	return nil
}

func TestTransportControlPrefersReasonedCloser(t *testing.T) {
	connection := &reasonedTestTransport{}
	control := &TransportControl{Transport: connection, Level: remoteauth.AccessLevelFull}
	if err := control.CloseWithReason(CloseReasonAuthRevoked); err != nil {
		t.Fatalf("CloseWithReason: %v", err)
	}
	connection.mu.Lock()
	defer connection.mu.Unlock()
	if !connection.reasoned || connection.reason != transport.CloseReasonAuthRevoked {
		t.Fatalf("reasoned close = %t reason = %s", connection.reasoned, connection.reason)
	}
	if connection.plainDone {
		t.Fatal("reason-aware transport also received legacy Close")
	}
}

func TestTransportControlFallsBackToClose(t *testing.T) {
	client, serverConn := memory.NewPair()
	defer client.Close()
	control := &TransportControl{Transport: serverConn, Level: remoteauth.AccessLevelFull}
	if err := control.CloseWithReason(CloseReasonAuthRevoked); err != nil {
		t.Fatalf("CloseWithReason: %v", err)
	}
	if _, err := client.Recv(); err == nil {
		t.Fatal("legacy transport was not closed through the fallback")
	}
}

func TestTransportControlNilIsSafe(t *testing.T) {
	var control *TransportControl
	if err := control.CloseWithReason(CloseReasonNormal); err != nil {
		t.Fatalf("nil control: %v", err)
	}
	control = &TransportControl{}
	if err := control.CloseWithReason(CloseReasonNormal); err != nil {
		t.Fatalf("nil transport: %v", err)
	}
}
