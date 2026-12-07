package server_test

import (
	"context"
	"testing"

	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
	"github.com/anytty/anytty/shared/transport/streammux"
	unixtransport "github.com/anytty/anytty/shared/transport/unix"
)

// newMemorySessionAccessClient opens the control stream and protocol client for
// a memory Session pair. The returned server Session is ready for ServeSession.
func newMemorySessionAccessClient(t testing.TB, ctx context.Context, clientName string) (*internalprotocol.Client, transport.Session) {
	t.Helper()
	clientSession, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatal(err)
	}
	control, err := clientSession.OpenStream(ctx, internalprotocol.ControlStreamSpec())
	if err != nil {
		_ = clientSession.Close()
		_ = serverSession.Close()
		t.Fatal(err)
	}
	client, err := internalprotocol.NewSessionClient(clientSession, control)
	if err != nil {
		_ = clientSession.Close()
		_ = serverSession.Close()
		t.Fatal(err)
	}
	return client, serverSession
}

// dialSessionAccessClient connects to the local access socket with the same
// transport.Session path production uses. Raw clients can no longer speak to
// Serve because the Unix listener always upgrades to a Session.
func dialSessionAccessClient(t testing.TB, ctx context.Context, socket, clientName string) *internalprotocol.Client {
	t.Helper()
	raw, err := unixtransport.DialContext(ctx, socket)
	if err != nil {
		t.Fatal(err)
	}
	session, err := unixtransport.NewSession(raw, socket, streammux.IDSpaceLow)
	if err != nil {
		t.Fatal(err)
	}
	control, err := session.OpenStream(ctx, internalprotocol.ControlStreamSpec())
	if err != nil {
		_ = session.Close()
		t.Fatal(err)
	}
	client, err := internalprotocol.NewSessionClient(session, control)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Hello(ctx, internalprotocol.Hello{Version: wire.Version, Client: clientName}); err != nil {
		_ = client.Close()
		t.Fatal(err)
	}
	return client
}
